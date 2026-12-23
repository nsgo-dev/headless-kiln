package cmdv

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVikingCLISingleJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dragon.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"viking", "-type", "dragon-prow", "-seed", "19", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc vkngResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "viking" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected vkngResult: %+v", doc)
	}
	if doc.Kind != authormeshdecimate.VikingDragonProw || doc.Seed != 19 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 4 || !doc.HasUVs || !doc.HasTangents {
		t.Fatalf("unexpected geometry/material summary: %+v", doc)
	}

	glbData, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(glbData) < 12 || string(glbData[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(glbData))
	}
}

func TestVikingCLIAllKinds(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range authormeshdecimate.VikingKinds() {
		out := filepath.Join(dir, string(kind)+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"viking", "-type", string(kind), "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("viking -type %s: exit=%d stderr=%s", kind, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), string(kind)) {
			t.Errorf("stdout missing kind %q: %q", kind, stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", kind, err)
		}
	}
}

func TestVikingCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "gate.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"viking", "-type", "timber-gate", "-width", "6.0", "-depth", "2.0", "-height", "5.0",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc vkngResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Kind != authormeshdecimate.VikingTimberGate {
		t.Fatalf("unexpected kind: %+v", doc)
	}
}

func TestVikingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"viking"}},
		{"positional arg", []string{"viking", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"viking", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown kind", []string{"viking", "-type", "laser-sword", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"viking", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"viking", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"viking", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("%s: exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
