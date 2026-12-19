package cmdsh

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

func TestShrineCLISingleAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "wayshrine.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"shrine", "-type", "wayshrine", "-alignment", "holy",
		"-emissive", "3.5", "-scale", "1.2", "-seed", "11",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc shrineResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "shrine" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected shrineResult: %+v", doc)
	}
	if doc.Type != "wayshrine" || doc.Alignment != "holy" || doc.Emissive != 3.5 || doc.Seed != 11 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 3 || !doc.HasUVs || !doc.HasTangents {
		t.Fatalf("unexpected geometry/material summary: %+v", doc)
	}
	if len(doc.Sockets) == 0 || doc.Sockets[0].Name != "socket_interact" {
		t.Fatalf("expected socket_interact in JSON sockets, got %+v", doc.Sockets)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(data) < 12 || string(data[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(data))
	}
}

func TestShrineCLIAllTypesAndAlignments(t *testing.T) {
	dir := t.TempDir()
	alignments := scenewaterbody.ShrineAlignments()
	for i, st := range scenewaterbody.ShrineTypes() {
		al := alignments[i%len(alignments)]
		out := filepath.Join(dir, st+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"shrine", "-type", st, "-alignment", al, "-seed", "3", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("shrine -type %s -alignment %s: exit=%d stderr=%s", st, al, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), st) || !strings.Contains(stdout.String(), al) {
			t.Errorf("stdout missing type/alignment: %q", stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", st, err)
		}
	}
}

func TestShrineCLIEmissiveZero(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dark_portal.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"shrine", "-type", "portal-gate", "-alignment", "void",
		"-emissive", "0", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc shrineResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Emissive != 0 {
		t.Fatalf("expected emissive=0, got %v", doc.Emissive)
	}
}

func TestShrineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"shrine"}},
		{"positional arg", []string{"shrine", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"shrine", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"shrine", "-type", "tower", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown alignment", []string{"shrine", "-alignment", "cyber", "-o", filepath.Join(dir, "a.glb")}},
		{"negative emissive", []string{"shrine", "-emissive", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"bad scale", []string{"shrine", "-scale", "-2", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"shrine", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "shrine" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
