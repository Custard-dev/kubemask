package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/wonderg/kubemask/internal/kube"
	"github.com/wonderg/kubemask/pkg/kubemask"
)

func inspectCommand(file *string, opts *kubemask.Options) *cobra.Command {
	var live, workloads, endpoints, fail bool
	var contextName, format string
	c := &cobra.Command{Use: "inspect [FILE]", Short: "Explain Service selection with an anonymous local report", Args: cobra.MaximumNArgs(1)}
	f := c.Flags()
	f.StringVarP(&format, "output", "o", "text", "text or json")
	f.BoolVar(&fail, "fail-on-zero", false, "exit nonzero after reporting zero selector matches")
	f.BoolVar(&live, "live", false, "read a named Service and namespace Pods using kubectl")
	f.StringVar(&contextName, "context", "", "explicit kubectl context for --live")
	f.BoolVar(&workloads, "workloads", false, "also list workload templates and ReplicaSets with --live")
	f.BoolVar(&endpoints, "endpoints", false, "also list Service EndpointSlices with --live")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if format != "text" && format != "json" {
			return errors.New("choose --output text or json")
		}
		if opts.Pod != "" {
			return errors.New("inspect compares all supplied Pods, omit --pod")
		}
		var report kubemask.Report
		var err error
		if live {
			if *file != "" || len(args) != 0 {
				return errors.New("do not combine --live and file input")
			}
			collection, err := kube.Collect(cmd.Context(), contextName, opts.Service, workloads, endpoints)
			if err != nil {
				return err
			}
			report, err = kubemask.Inspect(collection.Input, opts.Service)
			if err != nil {
				return err
			}
			report.Scope = "namespace_reads"
			if report.Templates.Status == "not_supplied" {
				report.Templates.Status = collection.Templates
			}
			if report.EndpointSlices.Status == "not_supplied" {
				report.EndpointSlices.Status = collection.Slices
			}
		} else {
			if contextName != "" || workloads || endpoints {
				return errors.New("collector flags require --live")
			}
			filename, err := inputFile(*file, args)
			if err != nil {
				return err
			}
			in, closeInput, err := openInput(filename, cmd.InOrStdin())
			if err != nil {
				return err
			}
			defer closeInput()
			report, err = kubemask.Inspect(in, opts.Service)
			if err != nil {
				return err
			}
		}
		out := cmd.OutOrStdout()
		if format == "json" {
			err = json.NewEncoder(out).Encode(report)
		} else {
			err = printReport(out, report)
		}
		if err != nil {
			return err
		}
		if fail && report.Selection.Status == "zero_matches" {
			return errors.New("no matching Pods")
		}
		return nil
	}
	return c
}

func inputFile(file string, args []string) (string, error) {
	if len(args) == 1 {
		if file != "" {
			return "", errors.New("pass a file path or --file, not both")
		}
		file = args[0]
	}
	if file == "" {
		return "", errors.New("provide a YAML or JSON file or - for stdin")
	}
	return file, nil
}

func openInput(file string, stdin io.Reader) (io.Reader, func(), error) {
	if file == "-" {
		return stdin, func() {}, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, nil, errors.New("cannot open manifest")
	}
	// Read-only input. The manifest reader reports any read failure.
	return f, func() { _ = f.Close() }, nil
}

func printReport(out io.Writer, r kubemask.Report) error {
	s, c, t, e := r.Selection, r.Candidates, r.Templates, r.EndpointSlices
	text := fmt.Sprintf("Selection  %s (%s) — %d matching / %d Pods\n", s.Status, r.Scope, s.Matched, s.PodsExamined)
	if s.Matched > 0 {
		text += fmt.Sprintf("Pods       %d active and ready, %d unknown readiness, %d inactive\n", s.Ready, s.Unknown, s.Inactive)
	}
	if s.Status == "zero_matches" {
		text += fmt.Sprintf("Candidates %d one value, %d one missing key, %d multiple differences\nDefault reproduction  %s\n", c.OneValue, c.OneMissingKey, c.Multiple, r.Reproduction)
		var list strings.Builder
		for i, g := range c.Groups {
			fmt.Fprintf(&list, "Group %d    %d Pods, %d known controllers, %d missing keys, %d differing values\n", i+1, g.Pods, g.Controllers, g.Missing, g.Different)
		}
		text += list.String()
	}
	text += fmt.Sprintf("Templates  %s", t.Status)
	if t.Status == "observed" {
		text += fmt.Sprintf(" — %d matching, %d scaled to zero, %d unknown replica counts, %d DaemonSets", t.Matching, t.ScaledToZero, t.UnknownReplicas, t.DaemonSets)
	}
	text += "\nEndpointSlices  " + e.Status
	if e.Count > 0 {
		text += fmt.Sprintf(" — %d ready, %d unready, %d unknown, %d serving, %d terminating, publishNotReadyAddresses=%t", e.Ready, e.Unready, e.Unknown, e.Serving, e.Terminating, e.PublishNotReady)
	}
	text += "\n"
	for _, p := range r.NamedPorts {
		text += fmt.Sprintf("Named target at port index %d  %d resolved, %d missing, %d unknown Pods, %d matching slice ports\n", p.Index, p.Resolved, p.Missing, p.Unknown, p.SlicePorts)
	}
	switch {
	case t.AllScaledToZero && s.Status == "zero_matches":
		text += "Confirm the intended replica count before considering label changes.\n"
	case s.Status == "zero_matches":
		text += "Check workload intent and the completeness of the Pod set before choosing a candidate.\n"
	case s.Status == "matched":
		text += "Label matching alone cannot establish connectivity. Check endpoint readiness and ports.\n"
	default:
		text += "Pod selector comparison does not apply to this Service.\n"
	}
	_, err := io.WriteString(out, text)
	return err
}
