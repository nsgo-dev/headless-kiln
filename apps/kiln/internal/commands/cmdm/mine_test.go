package cmdm

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestMineCLIAllPresetsAndScene(t *testing.T) {
	dir := t.TempDir()
	ores := scenevertex.MineOres()

	for i, mType := range scenevertex.MineTypes() {
		ore := ores[i%len(ores)]
		t.Run(mType, func(t *testing.T) {
			outPath := filepath.Join(dir, mType+".glb")
			scenePath := filepath.Join(dir, mType+".scene.yaml")
			var out, errBuf bytes.Buffer
			code := Run([]string{
				"mine",
				"-type", mType,
				"-ore", ore,
				"-seed", "19",
				"-scene", scenePath,
				"-o", outPath,
				"-json",
			}, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitOK {
				t.Fatalf("mine %s exited %d: stderr=%s stdout=%s", mType, code, errBuf.String(), out.String())
			}

			var doc mineResult
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("decode json for %s: %v\n%s", mType, err, out.String())
			}
			if !doc.OK || doc.Command != "mine" || doc.Type != mType || doc.Ore != ore {
				t.Fatalf("unexpected envelope for %s: %+v", mType, doc)
			}
			if doc.File != outPath || doc.SceneFile != scenePath || doc.Bytes <= 0 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh stats for %s: %+v", mType, doc)
			}
			if !doc.HasUVs || !doc.HasNormals || !doc.HasTangents {
				t.Fatalf("expected UVs/normals/tangents for %s: uv=%v nrm=%v tan=%v", mType, doc.HasUVs, doc.HasNormals, doc.HasTangents)
			}
			if doc.Bounds == nil || math.Abs(doc.Bounds.Min[1]) > 1e-3 {
				t.Fatalf("expected y=0 ground alignment for %s: %+v", mType, doc.Bounds)
			}

			rawGLB, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			if len(rawGLB) != doc.Bytes {
				t.Fatalf("bytes mismatch: disk=%d json=%d", len(rawGLB), doc.Bytes)
			}
			if _, err := gltf.Load(rawGLB, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", mType, err)
			}

			rawScene, err := os.ReadFile(scenePath)
			if err != nil {
				t.Fatalf("read %s: %v", scenePath, err)
			}
			scDoc, err := sceneformat.ParseWith(rawScene, sceneformat.ParseOptions{File: scenePath})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", mType, err)
			}
			if err := sceneformat.Validate(scDoc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", mType, err)
			}
		})
	}
}

func TestMineCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	glbA := filepath.Join(dir, "mine_a.glb")
	glbB := filepath.Join(dir, "mine_b.glb")
	for _, p := range []string{glbA, glbB} {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"mine",
			"-type", "mine-hoist",
			"-ore", "mithril",
			"-width", "2.8",
			"-depth", "2.4",
			"-height", "4.0",
			"-seed", "101",
			"-o", p,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("mine determinism run failed (%d): %s", code, errBuf.String())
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
		t.Fatalf("mine CLI output is not byte-identical")
	}
}

func TestMineCLIErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "mine.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"mine", "-json"}},
		{"bad extension", []string{"mine", "-o", filepath.Join(dir, "mine.obj"), "-json"}},
		{"positional arg", []string{"mine", "extra", "-o", validOut, "-json"}},
		{"unknown preset", []string{"mine", "-type", "quarry", "-o", validOut, "-json"}},
		{"unknown ore", []string{"mine", "-ore", "diamond", "-o", validOut, "-json"}},
		{"negative width", []string{"mine", "-width", "-2", "-o", validOut, "-json"}},
		{"zero depth", []string{"mine", "-depth", "0", "-o", validOut, "-json"}},
		{"negative height", []string{"mine", "-height", "-1", "-o", validOut, "-json"}},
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
			if doc.OK || doc.Command != "mine" || doc.Error == "" {
				t.Fatalf("unexpected error envelope: %+v", doc)
			}
		})
	}
}
