package cmdsk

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

func TestSkateparkCLISingleJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "half-pipe.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"skatepark", "-type", "half-pipe", "-seed", "19", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc sktpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "skatepark" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected sktpResult: %+v", doc)
	}
	if doc.Kind != authorcore.SkateparkHalfPipe || doc.Seed != 19 {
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

func TestSkateparkCLIAllKinds(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range authorcore.SkateparkKinds() {
		out := filepath.Join(dir, kind+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"skatepark", "-type", kind, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("skatepark -type %s: exit=%d stderr=%s", kind, code, stderr.String())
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

func TestSkateparkCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "funbox.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"skatepark", "-type", "funbox-ledge",
		"-width", "5.2", "-depth", "7.4", "-height", "1.3",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc sktpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Kind != authorcore.SkateparkFunboxLedge {
		t.Fatalf("unexpected kind: %+v", doc)
	}
	if doc.Height < 1.2 || doc.Height > 1.4 {
		t.Errorf("expected height near 1.3, got %.3f", doc.Height)
	}
}

func TestSkateparkCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"skatepark"}},
		{"positional arg", []string{"skatepark", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"skatepark", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown kind", []string{"skatepark", "-type", "mega-ramp", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"skatepark", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"skatepark", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"skatepark", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
