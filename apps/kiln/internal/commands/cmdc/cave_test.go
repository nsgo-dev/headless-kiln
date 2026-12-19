package cmdc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func TestCaveCLIAllStylesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	for _, style := range scenevertex.CaveStyles() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var out, errBuf bytes.Buffer
			code := Run([]string{
				"cave",
				"-style", style,
				"-length", "14",
				"-width", "4.8",
				"-height", "3.8",
				"-voxel-size", "0.5",
				"-roughness", "0.3",
				"-stalactites", "6",
				"-branches", "1",
				"-seed", "11",
				"-o", outPath,
				"-json",
			}, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitOK {
				t.Fatalf("cave %s exited %d: stderr=%s stdout=%s", style, code, errBuf.String(), out.String())
			}

			var doc caveResult
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\n%s", err, out.String())
			}
			if !doc.OK || doc.Command != "cave" || doc.Style != style {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.File != outPath || doc.Bytes <= 0 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if !doc.HasUVs || !doc.HasNormals || !doc.HasTangents {
				t.Fatalf("expected UVs/normals/tangents: uv=%v nrm=%v tan=%v", doc.HasUVs, doc.HasNormals, doc.HasTangents)
			}
			if doc.Entrance.Name != "entrance" || doc.Exit.Name != "exit" {
				t.Fatalf("expected entrance and exit portals: %+v %+v", doc.Entrance, doc.Exit)
			}
			if len(doc.Waypoints) < 8 || len(doc.Sockets) < 2 {
				t.Fatalf("expected populated waypoints (%d) and sockets (%d)", len(doc.Waypoints), len(doc.Sockets))
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			if len(raw) != doc.Bytes || string(raw[:4]) != "glTF" {
				t.Fatalf("invalid GLB file: len=%d reported=%d", len(raw), doc.Bytes)
			}
		})
	}

	// Verify byte-for-byte determinism across two CLI runs.
	glbA := filepath.Join(dir, "det_a.glb")
	glbB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{glbA, glbB} {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"cave",
			"-style", "mineshaft",
			"-length", "12",
			"-voxel-size", "0.5",
			"-seed", "77",
			"-o", p,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("cave determinism run failed (%d): %s", code, errBuf.String())
		}
	}
	bytesA, err := os.ReadFile(glbA)
	if err != nil {
		t.Fatalf("read glbA: %v", err)
	}
	bytesB, err := os.ReadFile(glbB)
	if err != nil {
		t.Fatalf("read glbB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("CLI cave output is not byte-identical")
	}
}

func TestCaveCLIErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "cave.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"cave", "-json"}},
		{"bad extension", []string{"cave", "-o", filepath.Join(dir, "cave.obj"), "-json"}},
		{"unknown style", []string{"cave", "-style", "swamp", "-o", validOut, "-json"}},
		{"positional arg", []string{"cave", "extra", "-o", validOut, "-json"}},
		{"invalid length", []string{"cave", "-length", "1", "-o", validOut, "-json"}},
		{"negative branches", []string{"cave", "-branches", "-2", "-o", validOut, "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := Run(tc.args, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s stdout=%s)", ExitUsage, code, errBuf.String(), out.String())
			}
			var doc clikit.Result
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("expected valid JSON error envelope: %v\n%s", err, out.String())
			}
			if doc.OK || doc.Command != "cave" || doc.Error == "" {
				t.Fatalf("unexpected error envelope: %+v", doc)
			}
		})
	}
}
