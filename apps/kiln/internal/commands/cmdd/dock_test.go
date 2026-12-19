package cmdd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDockCLIAllTypes(t *testing.T) {
	dir := t.TempDir()
	for _, dType := range sceneobject.DockTypes() {
		t.Run(dType, func(t *testing.T) {
			outPath := filepath.Join(dir, dType+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"dock",
				"-type", dType,
				"-theme", "coastal",
				"-deck-height", "1.2",
				"-water-depth", "2.5",
				"-seed", "11",
				"-o", outPath,
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln dock -type %s failed (exit %d): %s", dType, code, stderr.String())
			}

			var doc dockResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "dock" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Type != dType || doc.Theme != "coastal" {
				t.Fatalf("unexpected type/theme: got %s/%s", doc.Type, doc.Theme)
			}
			if doc.Triangles == 0 || doc.Vertices == 0 || doc.Bytes == 0 {
				t.Fatalf("empty output stats: %+v", doc)
			}
			if !doc.HasTangents {
				t.Fatalf("%s: expected hasTangents=true", dType)
			}
			if math.Abs(doc.Bounds.Min[1]-(-2.5)) > 0.05 {
				t.Errorf("%s: expected Bounds.Min[1] ~= -2.5, got %.3f", dType, doc.Bounds.Min[1])
			}
			if doc.Bounds.Max[1] < 1.2-0.02 {
				t.Errorf("%s: expected Bounds.Max[1] >= 1.2, got %.3f", dType, doc.Bounds.Max[1])
			}
			if dType == sceneobject.DockTypeLighthouse && !doc.HasEmissive {
				t.Errorf("lighthouse: expected hasEmissive=true")
			}
			if dType == sceneobject.DockTypeCrane && !slices.Contains(doc.Nodes, "crane_yaw") {
				t.Errorf("crane: expected crane_yaw node, got %v", doc.Nodes)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			if len(raw) != doc.Bytes || !bytes.Equal(raw[:4], []byte("glTF")) {
				t.Fatalf("invalid GLB file written for %s", dType)
			}
		})
	}
}

func TestDockCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"dock", "-type", "pier", "-theme", "wooden", "-length", "10", "-width", "3.5", "-seed", "99", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln dock failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "generated dock pier") {
			t.Fatalf("unexpected human output: %s", stdout.String())
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("kiln dock outputs are not byte-for-byte deterministic")
	}
}

func TestDockCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"dock", "-type", "pier"}},
		{"bad ext", []string{"dock", "-type", "pier", "-o", filepath.Join(dir, "out.obj")}},
		{"positional arg", []string{"dock", "extra", "-o", outPath}},
		{"bad type", []string{"dock", "-type", "aircraft-carrier", "-o", outPath}},
		{"bad theme", []string{"dock", "-theme", "neon", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
