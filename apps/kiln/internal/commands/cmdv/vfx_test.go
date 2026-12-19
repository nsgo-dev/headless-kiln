package cmdv

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"os"
	"path/filepath"
	"testing"
)

func TestVFXCLIAllTypesJSONAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "slash",
			args: []string{"-type", "slash", "-radius", "1.4", "-width", "0.4", "-arc-deg", "160", "-segments", "32", "-taper", "1.0", "-color", "#44ddff", "-emissive", "2.5"},
			want: "slash",
		},
		{
			name: "shockwave",
			args: []string{"-type", "shockwave", "-radius", "1.2", "-width", "0.35", "-height", "0.2", "-segments", "48", "-color", "#ff8833", "-emissive", "3.0"},
			want: "shockwave",
		},
		{
			name: "beam_crossed",
			args: []string{"-type", "beam", "-length", "3.5", "-radius", "0.18", "-segments", "24", "-jagged", "0.22", "-seed", "13", "-crossed", "-color", "#99eeff", "-emissive", "4.0"},
			want: "beam",
		},
		{
			name: "vortex",
			args: []string{"-type", "vortex", "-height", "2.8", "-radius-bottom", "0.2", "-radius-top", "1.1", "-twist-deg", "360", "-segments", "32", "-rings", "24"},
			want: "vortex",
		},
		{
			name: "aura_hemi",
			args: []string{"-type", "aura", "-radius", "1.3", "-hemi", "-segments", "32", "-rings", "16", "-color", "#55ffaa", "-emissive", "1.8"},
			want: "aura",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outA := filepath.Join(dir, tc.name+"_a.glb")
			outB := filepath.Join(dir, tc.name+"_b.glb")

			runOnce := func(outPath string) vfxResult {
				var out, errBuf bytes.Buffer
				fullArgs := append([]string{"vfx"}, tc.args...)
				fullArgs = append(fullArgs, "-o", outPath, "-json")
				code := Run(fullArgs, bytes.NewReader(nil), &out, &errBuf)
				if code != ExitOK {
					t.Fatalf("vfx %s exited %d: stderr=%s stdout=%s", tc.name, code, errBuf.String(), out.String())
				}
				var doc vfxResult
				if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
					t.Fatalf("decode json: %v\n%s", err, out.String())
				}
				return doc
			}

			resA := runOnce(outA)
			resB := runOnce(outB)

			if !resA.OK || resA.Command != "vfx" {
				t.Fatalf("unexpected envelope: %+v", resA.Result)
			}
			if resA.Type != tc.want {
				t.Fatalf("expected type %q, got %q", tc.want, resA.Type)
			}
			if resA.VFXMeshStats != resB.VFXMeshStats {
				t.Fatalf("non-deterministic stats: %+v vs %+v", resA.VFXMeshStats, resB.VFXMeshStats)
			}
			if resA.Vertices == 0 || resA.Triangles == 0 || !resA.HasUVs || !resA.HasTangents || !resA.HasVertexColors {
				t.Fatalf("missing geometry/metadata: %+v", resA.VFXMeshStats)
			}
			if resA.UVFlow == "" || resA.AlphaFade == "" {
				t.Fatalf("expected UVFlow and AlphaFade metadata: %+v", resA.VFXMeshStats)
			}
			if resA.Meshes != 1 || resA.Materials != 1 || resA.Bytes == 0 {
				t.Fatalf("unexpected GLB counts: meshes=%d materials=%d bytes=%d", resA.Meshes, resA.Materials, resA.Bytes)
			}

			bytesA, err := os.ReadFile(outA)
			if err != nil {
				t.Fatalf("read outA: %v", err)
			}
			bytesB, err := os.ReadFile(outB)
			if err != nil {
				t.Fatalf("read outB: %v", err)
			}
			if !bytes.Equal(bytesA, bytesB) {
				t.Fatalf("GLB outputs for %s are not byte-identical", tc.name)
			}
		})
	}
}

func TestVFXCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := [][]string{
		{"vfx"},
		{"vfx", "-type", "slash"},
		{"vfx", "-o", out},
		{"vfx", "-type", "slash", "-o", filepath.Join(dir, "bad.obj")},
		{"vfx", "-type", "slash", "-o", out, "extra_arg"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, bytes.NewReader(nil), &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}

	// Unknown type fails cleanly with -json envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"vfx", "-type", "unknown", "-o", out, "-json"}, bytes.NewReader(nil), &stdout, &stderr); code != ExitFailed {
		t.Fatalf("expected ExitFailed, got %d", code)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected valid json failure envelope: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "vfx" || env.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}
