package cmdp

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPoliceCLISingleJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "desk.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"police", "-kind", "detective-desk", "-seed", "11", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc polcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "police" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected polcResult: %+v", doc)
	}
	if doc.Kind != authorcore.PoliceDetectiveDesk || doc.Seed != 11 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 4 || !doc.HasUVs || !doc.HasTangents {
		t.Fatalf("unexpected geometry/material summary: %+v", doc)
	}

	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(raw) < 12 || string(raw[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(raw))
	}
}

func TestPoliceCLIAllKinds(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range authorcore.PoliceKinds() {
		out := filepath.Join(dir, kind+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"police", "-kind", kind, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("police -kind %s: exit=%d stderr=%s", kind, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), kind) {
			t.Errorf("stdout missing kind %q: %q", kind, stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", kind, err)
		}
	}
}

func TestPoliceCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "board.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"police", "-kind", "evidence-board",
		"-width", "2.2", "-depth", "0.8", "-height", "2.1",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc polcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Kind != authorcore.PoliceEvidenceBoard || doc.Bytes <= 0 {
		t.Fatalf("unexpected result: %+v", doc)
	}
}

func TestPoliceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"police"}},
		{"positional arg", []string{"police", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"police", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown kind", []string{"police", "-kind", "precinct-helicopter", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"police", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"police", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"police", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
