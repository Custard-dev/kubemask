package kubemask

import (
	"regexp"
	"strings"
)

// KubeMask only supports the equality selectors used by v1 Services.
// See https://kubernetes.io/docs/concepts/overview/working-with-objects/labels/
var (
	dnsLabel  = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	labelPart = regexp.MustCompile(`^[A-Za-z0-9]([-_.A-Za-z0-9]*[A-Za-z0-9])?$`)
)

func validDNSLabel(s string) bool { return len(s) <= 63 && dnsLabel.MatchString(s) }

func validSubdomain(s string) bool {
	if len(s) > 253 {
		return false
	}
	for part := range strings.SplitSeq(s, ".") {
		if !dnsLabel.MatchString(part) {
			return false
		}
	}
	return true
}

func validLabelPart(s string) bool { return len(s) <= 63 && labelPart.MatchString(s) }

func validLabelKey(s string) bool {
	prefix, name, qualified := strings.Cut(s, "/")
	if !qualified {
		return validLabelPart(s)
	}
	return validSubdomain(prefix) && validLabelPart(name)
}

func matches(selector, fields map[string]string) bool {
	if len(selector) == 0 {
		return false
	}
	for k, expected := range selector {
		if value, ok := fields[k]; !ok || value != expected {
			return false
		}
	}
	return true
}
