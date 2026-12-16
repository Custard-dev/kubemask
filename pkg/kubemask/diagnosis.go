package kubemask

import (
	"github.com/wonderg/kubemask/internal/kube"
)

// Diagnosis summarizes only selected Pods and matching Deployment templates.
type Diagnosis struct {
	Regular            ContainerHealth `json:"regular"`
	Init               ContainerHealth `json:"init"`
	AffectedPods       int             `json:"affectedPods"`
	UnscheduledPods    int             `json:"unscheduledPods"`
	MissingStatusPods  int             `json:"missingStatusPods"`
	StalledDeployments int             `json:"stalledDeployments"`
	UnknownRollouts    int             `json:"unknownRollouts"`
}

// ContainerHealth counts instances. A previous termination is historical evidence.
type ContainerHealth struct {
	Observed   int            `json:"observed"`
	Ready      int            `json:"ready"`
	Unready    int            `json:"unready"`
	Unknown    int            `json:"unknown"`
	Restarts   int64          `json:"restarts"`
	Waiting    map[string]int `json:"waiting,omitempty"`
	Terminated map[string]int `json:"terminated,omitempty"`
	Previous   map[string]int `json:"previous,omitempty"`
}

func countReason(dst *map[string]int, reason string) {
	switch reason {
	case "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "InvalidImageName", "CreateContainerConfigError", "CreateContainerError", "ContainerCreating", "PodInitializing", "RunContainerError", "OOMKilled", "Completed", "Error", "ContainerCannotRun", "StartError", "ContainerStatusUnknown":
	default:
		reason = "Other"
	}
	if *dst == nil {
		*dst = map[string]int{}
	}
	(*dst)[reason]++
}

func (h *ContainerHealth) observe(statuses []kube.ContainerStatus) bool {
	affected := false
	for _, c := range statuses {
		h.Observed++
		switch {
		case c.Ready == nil:
			h.Unknown++
		case *c.Ready:
			h.Ready++
		default:
			h.Unready++
		}
		if c.Restarts > 0 {
			h.Restarts += int64(c.Restarts)
		}
		if w := c.State.Waiting; w != nil {
			countReason(&h.Waiting, w.Reason)
			affected = true
		}
		if t := c.State.Terminated; t != nil {
			countReason(&h.Terminated, t.Reason)
			if t.ExitCode != nil && *t.ExitCode != 0 || t.Reason == "OOMKilled" || t.Reason == "Error" {
				affected = true
			}
		}
		if t := c.Last.Terminated; t != nil {
			countReason(&h.Previous, t.Reason)
		}
	}
	return affected
}

func (s *snapshot) diagnose(a analysis) *Diagnosis {
	d := &Diagnosis{}
	for _, p := range a.matching {
		o := s.objects["Pod/"+p.id()]
		st := o.Status
		if o.Metadata.DeletionTimestamp != "" || st.Phase == "Succeeded" || st.Phase == "Failed" {
			continue
		}
		active := d.Regular.observe(st.Regular)
		initAffected := d.Init.observe(st.Init)
		if active || initAffected {
			d.AffectedPods++
		}
		if len(st.Regular) == 0 || len(st.Regular) < len(o.Spec.Containers) || len(st.Init) < len(o.Spec.Init) {
			d.MissingStatusPods++
		}
		for _, c := range st.Conditions {
			if c.Type == "PodScheduled" && c.Status == "False" {
				d.UnscheduledPods++
				break
			}
		}
	}
	for _, o := range s.objects {
		if o.Kind != "Deployment" || o.Metadata.Namespace != a.svc.ns || !matches(a.svc.fields, o.Spec.Template.Metadata.Labels) {
			continue
		}
		if o.Metadata.Generation <= 0 || o.Status.Observed < o.Metadata.Generation {
			d.UnknownRollouts++
			continue
		}
		observed := false
		for _, c := range o.Status.Conditions {
			if c.Type == "Progressing" {
				observed = c.Status == "True" || c.Status == "False"
				if c.Status == "False" && c.Reason == "ProgressDeadlineExceeded" {
					d.StalledDeployments++
				}
				break
			}
		}
		if !observed {
			d.UnknownRollouts++
		}
	}
	return d
}
