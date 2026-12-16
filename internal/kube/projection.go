package kube

import (
	"encoding/json"
	"errors"
	"io"
)

// Projection is a single-use collector result. Its JSON representation
// defines the exact byte budget even when inspection reuses typed objects.
type Projection struct {
	data    []byte
	objects []Object
}

// Project encodes the collector's private, filtered objects as one v1 List.
// The caller transfers ownership and must not mutate objects afterward.
func Project(objects []Object) (io.Reader, error) {
	data, err := json.Marshal(struct {
		APIVersion string   `json:"apiVersion"`
		Kind       string   `json:"kind"`
		Items      []Object `json:"items"`
	}{"v1", "List", objects})
	if err != nil {
		return nil, errors.New("could not project Kubernetes objects")
	}
	return &Projection{data: data, objects: objects}, nil
}

// Read supports the ordinary io.Reader contract. Once any bytes have
// been read, the original objects no longer represent the remaining input.
func (p *Projection) Read(buf []byte) (int, error) {
	if len(p.data) == 0 {
		return 0, io.EOF
	}
	n := copy(buf, p.data)
	if n > 0 {
		p.objects = nil
		p.data = p.data[n:]
	}
	return n, nil
}

// Take drains the reader and transfers any complete projection to inspection.
func (p *Projection) Take() ([]byte, []Object) {
	data, items := p.data, p.objects
	*p = Projection{}
	return data, items
}
