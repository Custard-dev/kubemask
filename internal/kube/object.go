// Package kube defines the small, private subset of Kubernetes objects needed
// for local analysis. Never serialize these types to a report or provider.
package kube

type Object struct {
	APIVersion  string     `json:"apiVersion"`
	Kind        string     `json:"kind"`
	Metadata    Metadata   `json:"metadata"`
	Spec        Spec       `json:"spec,omitzero"`
	Status      Status     `json:"status,omitzero"`
	AddressType string     `json:"addressType,omitempty"`
	Endpoints   []Endpoint `json:"endpoints,omitempty"`
	Ports       []Port     `json:"ports,omitempty"`
}

type Metadata struct {
	Namespace         string            `json:"namespace,omitempty"`
	Name              string            `json:"name,omitempty"`
	UID               string            `json:"uid,omitempty"`
	Labels            map[string]string `json:"labels,omitempty"`
	DeletionTimestamp string            `json:"deletionTimestamp,omitempty"`
	Owners            []Owner           `json:"ownerReferences,omitempty"`
}
type Owner struct {
	Controller bool   `json:"controller,omitempty"`
	UID        string `json:"uid,omitempty"`
}
type Spec struct {
	Type       string         `json:"type,omitempty"`
	Selector   map[string]any `json:"selector,omitempty"`
	Publish    bool           `json:"publishNotReadyAddresses,omitempty"`
	Ports      []Port         `json:"ports,omitempty"`
	Containers []Container    `json:"containers,omitempty"`
	Init       []Container    `json:"initContainers,omitempty"`
	Replicas   *int           `json:"replicas,omitempty"`
	Template   struct {
		Metadata Metadata `json:"metadata,omitzero"`
	} `json:"template,omitzero"`
}
type Status struct {
	Phase      string      `json:"phase,omitempty"`
	Conditions []Condition `json:"conditions,omitempty"`
	Desired    *int        `json:"desiredNumberScheduled,omitempty"`
}
type Condition struct {
	Type   string `json:"type"`
	Status string `json:"status"`
}
type Container struct {
	Restart string `json:"restartPolicy,omitempty"`
	Ports   []Port `json:"ports,omitempty"`
}
type Port struct {
	Name          string `json:"name,omitempty"`
	Protocol      string `json:"protocol,omitempty"`
	Target        any    `json:"targetPort,omitempty"`
	Number        *int   `json:"port,omitempty"`
	ContainerPort int    `json:"containerPort,omitempty"`
}
type Endpoint struct {
	Conditions struct {
		Ready       *bool `json:"ready,omitempty"`
		Serving     *bool `json:"serving,omitempty"`
		Terminating *bool `json:"terminating,omitempty"`
	} `json:"conditions,omitzero"`
	Target struct {
		Kind string `json:"kind,omitempty"`
		UID  string `json:"uid,omitempty"`
	} `json:"targetRef,omitzero"`
}
