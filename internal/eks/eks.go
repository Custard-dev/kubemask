// Package eks optionally joins a verified Kubernetes context to read-only EKS health data.
package eks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Options must be explicitly supplied. Never infer a profile, cluster or region.
type Options struct {
	Enabled, NodeGroups      bool
	Profile, Region, Cluster string
}

var (
	nameRE   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$`)
	regionRE = regexp.MustCompile(`^[a-z]{2}(-[a-z0-9]+)+-[0-9]+$`)
	nodeRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,252}$`)
)

// Validate rejects incomplete opt-ins before collection starts.
func (o Options) Validate(live bool) error {
	if !o.Enabled {
		if o != (Options{}) {
			return errors.New("AWS and node group options require --eks")
		}
		return nil
	}
	if !live || !nameRE.MatchString(o.Profile) || !regionRE.MatchString(o.Region) || len(o.Region) > 64 || !nameRE.MatchString(o.Cluster) {
		return errors.New("--eks requires --live, --aws-profile, --aws-region and --eks-cluster with explicit valid values")
	}
	return nil
}

// Report contains no AWS identifiers, configuration or free-form messages.
type Report struct {
	Status      string            `json:"status"`
	Cluster     *Health           `json:"cluster,omitempty"`
	AddonStatus string            `json:"addonStatus,omitempty"`
	Addons      map[string]Health `json:"addons,omitempty"`
	NodeGroups  *Groups           `json:"nodeGroups,omitempty"`
}

// Health separates read failures from provider-reported status and issue codes.
type Health struct {
	Status string         `json:"status"`
	Issues map[string]int `json:"issues,omitempty"`
}

// Groups counts mapping coverage separately from the health of the resolved groups.
type Groups struct {
	Status        string   `json:"status"`
	AssignedNodes int      `json:"assignedNodes"`
	LinkedNodes   int      `json:"linkedNodes"`
	Groups        []Health `json:"groups,omitempty"`
}

// Inspect limits each sample to one cluster, two add-on pages, four add-ons,
// six individually named Nodes and four linked managed groups.
func Inspect(ctx context.Context, o Options, clusterContext string, nodes []string) *Report {
	if !o.Enabled || o.Validate(true) != nil || strings.TrimSpace(clusterContext) == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	r := &Report{}
	local, status := command(ctx, "kubectl", "--context="+clusterContext, "config", "view", "--minify", "--output=jsonpath={.clusters[0].cluster.server}")
	if status != "" {
		r.Status = "context_unavailable"
		return r
	}
	var d struct{ Cluster resource }
	if status = o.read(ctx, &d, "describe-cluster", "--name", o.Cluster); status != "" {
		r.Status = status
		return r
	}
	endpoint := strings.TrimSpace(string(local))
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.TrimSuffix(endpoint, "/") != strings.TrimSuffix(d.Cluster.Endpoint, "/") {
		r.Status = "context_mismatch"
		return r
	}
	r.Status = "observed"
	h := d.Cluster.summary()
	r.Cluster = &h
	r.Addons, r.AddonStatus = o.addons(ctx)
	if o.NodeGroups {
		r.NodeGroups = o.groups(ctx, clusterContext, nodes)
	}
	return r
}

type resource struct {
	Endpoint      string
	Status        string
	AddonName     string
	NodegroupName string
	Health        struct{ Issues []struct{ Code string } }
}

func (v resource) summary() Health {
	h := Health{Status: v.Status}
	switch h.Status {
	case "ACTIVE", "UPDATING", "CREATING", "DELETING", "FAILED", "DEGRADED", "CREATE_FAILED", "DELETE_FAILED", "DEGRADED_WITH_RECOVERY", "UPDATE_FAILED", "PENDING":
	default:
		h.Status = "unknown"
	}
	h.Issues = make(map[string]int)
	for _, issue := range v.Health.Issues {
		code := issue.Code
		switch code {
		case "InsufficientNumberOfReplicas", "AccessDenied", "AddonPermissionFailure",
			"ClusterUnreachable", "ConfigurationConflict", "AdmissionRequestDenied",
			"InternalFailure", "UnsupportedAddonModification", "K8sResourceNotFound",
			"ResourceNotFound", "NodeCreationFailure", "PodEvictionFailure",
			"AsgInstanceLaunchFailures", "InstanceLimitExceeded", "InsufficientFreeAddresses",
			"IpNotAvailable", "IamRoleNotFound", "Ec2SubnetNotFound",
			"Ec2SecurityGroupNotFound", "ClusterUnreachableException", "VpcResourceLimitExceeded",
			"UnsupportedVersion", "SubnetNotFound", "SecurityGroupNotFound",
			"StsRegionalEndpointDisabled", "KmsKeyNotFound", "KmsKeyDisabled",
			"KmsKeyAccessDenied", "InsufficientRolePermissions", "MisconfiguredSecurityGroup",
			"AutoScalingGroupNotFound", "AutoScalingGroupInvalidConfiguration", "Ec2LaunchTemplateVersionMismatch",
			"IamInstanceProfileNotFound", "NodeTerminationFailure", "InstanceTypeNotSupported",
			"UnsupportedConfiguration":
		default:
			code = "Other"
		}
		h.Issues[code]++
	}
	return h
}

func (o Options) addons(ctx context.Context) (map[string]Health, string) {
	var names []string
	var token string
	for page := 0; page < 2; page++ {
		args := []string{"list-addons", "--cluster-name", o.Cluster, "--no-paginate", "--max-results", "100"}
		if token != "" {
			args = append(args, "--next-token", token)
		}
		var list struct {
			Addons    []string
			NextToken string
		}
		if status := o.read(ctx, &list, args...); status != "" {
			return nil, status
		}
		if list.Addons == nil {
			return nil, "unavailable"
		}
		names = append(names, list.Addons...)
		token = list.NextToken
		if token == "" {
			break
		}
		if strings.Contains(token, "://") || strings.HasPrefix(token, "-") || len(token) > 4096 {
			return nil, "unavailable"
		}
	}
	if token != "" {
		return nil, "limited"
	}
	out := map[string]Health{}
	for _, name := range []string{"vpc-cni", "coredns", "kube-proxy", "aws-ebs-csi-driver"} {
		h := Health{Status: "not_managed"}
		if slices.Contains(names, name) {
			var d struct{ Addon resource }
			if status := o.read(ctx, &d, "describe-addon", "--cluster-name", o.Cluster, "--addon-name", name); status != "" {
				h.Status = status
			} else if d.Addon.AddonName != name {
				h.Status = "unavailable"
			} else {
				h = d.Addon.summary()
			}
		}
		out[name] = h
	}
	return out, "observed"
}

func (o Options) groups(ctx context.Context, clusterContext string, nodes []string) *Groups {
	g := &Groups{Status: "no_assigned_nodes", AssignedNodes: len(nodes)}
	if len(nodes) == 0 {
		return g
	}
	g.Status = "observed"
	var groups []string
	for _, name := range nodes[:min(6, len(nodes))] {
		if !nodeRE.MatchString(name) {
			g.Status = "unavailable"
			continue
		}
		b, status := command(ctx, "kubectl", "--context="+clusterContext, "--request-timeout=8s", "get", "node", name, "--output=json")
		if status != "" {
			g.Status = status
			continue
		}
		var n struct {
			Kind     string
			Metadata struct {
				Name   string
				Labels map[string]string
			}
		}
		if json.Unmarshal(b, &n) != nil || n.Kind != "Node" || n.Metadata.Name != name {
			g.Status = "unavailable"
			continue
		}
		id := n.Metadata.Labels["eks.amazonaws.com/nodegroup"]
		if !nameRE.MatchString(id) {
			continue
		}
		g.LinkedNodes++
		if !slices.Contains(groups, id) {
			groups = append(groups, id)
		}
	}
	if len(groups) == 0 && g.Status == "observed" {
		g.Status = "unmapped"
	}
	if (g.Status == "observed" || g.Status == "unmapped") && (len(nodes) > 6 || len(groups) > 4) {
		g.Status = "limited"
	}
	slices.Sort(groups)
	for _, id := range groups[:min(4, len(groups))] {
		var d struct{ Nodegroup resource }
		h := Health{}
		if status := o.read(ctx, &d, "describe-nodegroup", "--cluster-name", o.Cluster, "--nodegroup-name", id); status != "" {
			h.Status = status
		} else if d.Nodegroup.NodegroupName != id {
			h.Status = "unavailable"
		} else {
			h = d.Nodegroup.summary()
		}
		g.Groups = append(g.Groups, h)
	}
	return g
}

func (o Options) read(ctx context.Context, dst any, args ...string) string {
	prefix := []string{"--profile", o.Profile, "--region", o.Region, "--output", "json", "--cli-connect-timeout", "4", "--cli-read-timeout", "8", "eks"}
	b, status := command(ctx, "aws", append(prefix, args...)...)
	if status != "" {
		return status
	}
	if json.Unmarshal(b, dst) != nil {
		return "unavailable"
	}
	return ""
}

type bounded struct {
	buf       bytes.Buffer
	remaining int
}

func (b *bounded) Write(p []byte) (int, error) {
	if len(p) > b.remaining {
		return 0, io.ErrShortBuffer
	}
	b.remaining -= len(p)
	return b.buf.Write(p)
}

func command(parent context.Context, bin string, args ...string) ([]byte, string) {
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	path, err := exec.LookPath(bin)
	if err != nil || !filepath.IsAbs(path) {
		return nil, "unavailable"
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(os.Environ(), "AWS_MAX_ATTEMPTS=1", "AWS_PAGER=", "AWS_CLI_AUTO_PROMPT=off")
	cmd.WaitDelay = time.Second
	out, diag := bounded{remaining: 2 << 20}, bounded{remaining: 32 << 10}
	cmd.Stdout = &out
	cmd.Stderr = &diag
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, "timeout"
		}
		return nil, failure(diag.buf.String())
	}
	return out.buf.Bytes(), ""
}

func failure(message string) string {
	s := strings.ToLower(message)
	switch {
	case strings.Contains(s, "expired"):
		return "expired"
	case strings.Contains(s, "invalidclienttokenid"), strings.Contains(s, "unrecognizedclient"), strings.Contains(s, "invalidtoken"):
		return "invalid_token"
	case strings.Contains(s, "accessdenied"), strings.Contains(s, "not authorized"), strings.Contains(s, "forbidden"):
		return "denied"
	case strings.Contains(s, "timeout"), strings.Contains(s, "timed out"):
		return "timeout"
	case strings.Contains(s, "credentials"), strings.Contains(s, "unauthorized"), strings.Contains(s, "sso session"):
		return "authentication_failed"
	default:
		return "unavailable"
	}
}
