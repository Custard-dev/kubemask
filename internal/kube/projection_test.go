package kube

import (
	"bytes"
	"io"
	"testing"
)

func TestProjectionReader(t *testing.T) {
	input := []Object{{APIVersion: "v1", Kind: "Pod"}}
	fresh := func() *Projection {
		r, err := Project(input)
		if err != nil {
			t.Fatal(err)
		}
		return r.(*Projection)
	}
	raw, items := fresh().Take()
	if len(items) != 1 || items[0].Kind != "Pod" || len(raw) == 0 {
		t.Fatal("missing full projection")
	}
	full := fresh()
	b, err := io.ReadAll(full)
	if err != nil || !bytes.Equal(b, raw) {
		t.Fatal("reader changed the projected JSON")
	}
	if data, items := full.Take(); len(data) != 0 || items != nil {
		t.Fatal("projection read twice")
	}
	partial := fresh()
	if n, err := partial.Read(make([]byte, 7)); n != 7 || err != nil {
		t.Fatal(n, err)
	}
	if data, items := partial.Take(); !bytes.Equal(data, raw[7:]) || items != nil {
		t.Fatal("partial projection retained full objects")
	}
	if data, err := io.ReadAll(partial); err != nil || len(data) != 0 {
		t.Fatal("projection not consumed")
	}
	input[0].Spec.Selector = map[string]any{"invalid": func() {}}
	if r, err := Project(input); err == nil || r != nil {
		t.Fatal("invalid projection serialized")
	}
}
