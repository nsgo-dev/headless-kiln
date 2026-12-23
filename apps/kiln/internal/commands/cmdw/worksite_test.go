package cmdw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorksiteCLIJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "crane.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"worksite", "-type", "crane-base", "-seed", "19", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc wrksResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "worksite" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected wrksResult: %+v", doc)
	}
	if doc.Kind != authormeshdecimate.WorksiteCraneBase || doc.Seed != 19 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 3 || !doc.HasUVs || !doc.HasTangents {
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

func TestWorksiteCLIAllKinds(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range authormeshdecimate.WorksiteKinds() {
		out := filepath.Join(dir, string(kind)+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"worksite", "-type", string(kind), "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("worksite -type %s: exit=%d stderr=%s", kind, code, stderr.String())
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

func TestWorksiteCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "scaffold.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"worksite", "-type", "scaffold-frame",
		"-width", "6.0", "-depth", "2.0", "-height", "6.2",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc wrksResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Kind != authormeshdecimate.WorksiteScaffoldFrame || doc.Width != 6.0 || doc.Depth != 2.0 || doc.Height != 6.2 {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestWorksiteCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"worksite"}},
		{"positional arg", []string{"worksite", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"worksite", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown kind", []string{"worksite", "-type", "excavator", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"worksite", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"worksite", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"worksite", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
