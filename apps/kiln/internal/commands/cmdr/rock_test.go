package cmdr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRockCLISingleAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "boulder.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"rock", "-o", out, "-preset", "boulder", "-seed", "7", "-subdiv", "3",
		"-flat-bottom", "-scale", "1.4,0.9,1.1", "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc rockResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "rock" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected rockResult: %+v", doc)
	}
	if doc.Stats == nil || doc.Stats.Preset != "boulder" || doc.Stats.Seed != 7 || doc.Stats.Subdiv != 3 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}
	if !doc.Stats.FlatBottom || !doc.Stats.HasUVs || !doc.Stats.HasTangents || !doc.Stats.HasMossVColor {
		t.Fatalf("expected flatBottom, UVs, tangents and mossVColor: %+v", doc.Stats)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(data) < 12 || string(data[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(data))
	}
}

func TestRockCLIBatchVariations(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "rocks")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"rock", "-preset", "cliff", "-seed", "10", "-subdiv", "2",
		"-count", "3", "-out-dir", outDir, "-moss-vcolor=false", "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc rockResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if !doc.OK || doc.Count != 3 || doc.OutDir != outDir || len(doc.Files) != 3 {
		t.Fatalf("unexpected batch result: %+v", doc)
	}

	var blobs [][]byte
	for i, entry := range doc.Files {
		wantName := filepath.Join(outDir, []string{"rock_000.glb", "rock_001.glb", "rock_002.glb"}[i])
		if entry.File != wantName {
			t.Errorf("file[%d] = %q, want %q", i, entry.File, wantName)
		}
		if entry.Stats.Seed != int64(10+i) {
			t.Errorf("seed[%d] = %d, want %d", i, entry.Stats.Seed, 10+i)
		}
		if entry.Stats.HasMossVColor {
			t.Errorf("file[%d] expected HasMossVColor=false", i)
		}
		b, err := os.ReadFile(entry.File)
		if err != nil {
			t.Fatalf("read %s: %v", entry.File, err)
		}
		if len(b) < 12 || string(b[:4]) != "glTF" {
			t.Fatalf("invalid GLB for %s", entry.File)
		}
		blobs = append(blobs, b)
	}
	if bytes.Equal(blobs[0], blobs[1]) || bytes.Equal(blobs[1], blobs[2]) {
		t.Fatal("batch variations should produce distinct GLB files")
	}
}

func TestRockCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"rock"}},
		{"positional arg", []string{"rock", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"both o and out-dir", []string{"rock", "-o", filepath.Join(dir, "a.glb"), "-out-dir", dir}},
		{"bad ext", []string{"rock", "-o", filepath.Join(dir, "a.obj")}},
		{"count with -o", []string{"rock", "-o", filepath.Join(dir, "a.glb"), "-count", "2"}},
		{"bad scale", []string{"rock", "-o", filepath.Join(dir, "a.glb"), "-scale", "1,2"}},
		{"unknown preset", []string{"rock", "-o", filepath.Join(dir, "a.glb"), "-preset", "lava"}},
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
	code := Run([]string{"rock", "-o", filepath.Join(dir, "a.glb"), "-preset", "lava", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "rock" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
