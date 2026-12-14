package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDescribe(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--describe"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	var d DescribeInfo
	if err := json.Unmarshal(stdout.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Adapter != "backbone-adapter-go" || d.Protocol != 1 || d.Language != "go" {
		t.Fatalf("%+v", d)
	}
	if d.Toolchain == nil || d.Toolchain.Name != "go" || d.Toolchain.Version == "" {
		t.Fatalf("toolchain %+v", d.Toolchain)
	}
}

func TestHarvestNotImplemented(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"harvest"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("TODO")) {
		t.Fatalf("stderr %s", stderr.String())
	}
}
