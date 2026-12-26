package cmdsi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestCLISignAllTypesAndJSON(t *testing.T) {
	dir := t.TempDir()

	for _, st := range sceneprop.SignTypes() {
		t.Run(st, func(t *testing.T) {
			out := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"sign",
				"-type", st,
				"-text", "INN",
				"-icon", "shield",
				"-seed", "5",
				"-o", out,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln gen mesh sign -type %s failed (exit %d): stderr=%s stdout=%s", st, code, stderr.String(), stdout.String())
			}

			var doc signResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "sign" || doc.Type != st {
				t.Errorf("unexpected JSON header: ok=%v cmd=%q type=%q", doc.OK, doc.Command, doc.Type)
			}
			if doc.Text != "INN" || doc.Icon != "shield" {
				t.Errorf("unexpected text/icon: %q / %q", doc.Text, doc.Icon)
			}
			if !doc.HasDisplayTexture || !doc.HasTangents || doc.Triangles == 0 {
				t.Errorf("unexpected geometry flags: tex=%v tan=%v tris=%d", doc.HasDisplayTexture, doc.HasTangents, doc.Triangles)
			}
			if st == sceneprop.SignTypeWarBanner && !doc.HasWindColors {
				t.Error("expected HasWindColors=true for war-banner")
			}
			if (st == sceneprop.SignTypeNeonSign || st == sceneprop.SignTypeHoloKiosk) && !doc.HasEmissiveTexture {
				t.Errorf("expected HasEmissiveTexture=true for %s", st)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			if len(data) < 128 || string(data[:4]) != "glTF" {
				t.Fatalf("invalid GLB file: %d bytes", len(data))
			}
		})
	}
}

func TestCLISignCustomFlagsAndErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"sign",
		"-type", "tavern-sign",
		"-text", "TAVERN",
		"-icon", "potion",
		"-bg-color", "#3b2314",
		"-fg-color", "#ffe28a",
		"-emissive", "1.5",
		"-width", "1.1",
		"-height", "0.75",
		"-seed", "99",
		"-o", out,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom sign failed (exit %d): %s", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Error("expected human-readable summary on stdout")
	}

	// Usage errors with -json produce a single JSON failure envelope.
	errCases := [][]string{
		{"sign", "-json"},
		{"sign", "-o", filepath.Join(dir, "bad.obj"), "-json"},
		{"sign", "-type", "unknown", "-o", out, "-json"},
		{"sign", "-icon", "unknown", "-o", out, "-json"},
		{"sign", "extra-arg", "-o", out, "-json"},
		{"sign", "-depth-layer", "NaN", "-o", out, "-json"},
		{"sign", "-depth-layer", "-20", "-o", out, "-json"},
	}
	for i, args := range errCases {
		stdout.Reset()
		stderr.Reset()
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("case %d (%v): exit=%d, want ExitUsage", i, args, code)
		}
		var doc clikit.Result
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Errorf("case %d: invalid JSON error output: %v\nraw: %s", i, err, stdout.String())
		}
		if doc.OK {
			t.Errorf("case %d: expected ok=false", i)
		}
	}
}

// TestCLISignDepthLayer holds -depth-layer to the sign_display material's extras.depthLayer, as NSGo Game's glTF loader reads it, leaving the other materials and the default output unlayered.
func TestCLISignDepthLayer(t *testing.T) {
	dir := t.TempDir()
	layers := func(args ...string) map[string]float32 {
		t.Helper()
		out := filepath.Join(dir, "sign.glb")
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"sign", "-o", out}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("kiln gen mesh sign %v: exit %d: %s", args, code, stderr.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]float32{}
		for _, m := range doc.Materials {
			layer, err := m.DepthLayer()
			if err != nil {
				t.Fatalf("material %q: %v", m.Name, err)
			}
			got[m.Name] = layer
		}
		return got
	}
	for name, layer := range layers() {
		if layer != 0 {
			t.Errorf("default sign: material %q has depthLayer %v, want 0", name, layer)
		}
	}
	got := layers("-depth-layer", "1.5")
	if got[sceneprop.SignDisplayMaterial] != 1.5 {
		t.Errorf("-depth-layer 1.5: %s reads back %v, want 1.5 (materials %v)", sceneprop.SignDisplayMaterial, got[sceneprop.SignDisplayMaterial], got)
	}
	for name, layer := range got {
		if name != sceneprop.SignDisplayMaterial && layer != 0 {
			t.Errorf("-depth-layer 1.5: material %q has depthLayer %v, want 0", name, layer)
		}
	}
}
