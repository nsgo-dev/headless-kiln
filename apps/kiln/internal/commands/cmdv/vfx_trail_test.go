package cmdv

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestVFXTrailTypesCLIJSONAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		name       string
		args       []string
		wantType   string
		wantBlades int
		wantTex    bool
	}{
		{
			name:       "slash_arc_textured",
			args:       []string{"-type", "slash-arc", "-arc-deg", "150", "-inner-radius", "0.6", "-outer-radius", "1.6", "-tilt", "15", "-twist-deg", "20", "-segments", "32", "-head-color", "#88ffff", "-tail-color", "#1133ff", "-emissive", "3.0", "-with-texture", "-seed", "3"},
			wantType:   "slash-arc",
			wantBlades: 1,
			wantTex:    true,
		},
		{
			name:       "spin_vortex",
			args:       []string{"-type", "spin-vortex", "-turns", "1.5", "-height", "2.0", "-inner-radius", "0.5", "-outer-radius", "1.4", "-segments", "48"},
			wantType:   "spin-vortex",
			wantBlades: 1,
		},
		{
			name:       "thrust_cone",
			args:       []string{"-type", "thrust-cone", "-height", "2.2", "-blades", "4", "-twist-deg", "45", "-segments", "24"},
			wantType:   "thrust-cone",
			wantBlades: 5, // cone + 4 velocity-fin speed-lines
		},
		{
			name:       "projectile_ribbon",
			args:       []string{"-type", "projectile-ribbon", "-points", "0,0.2,0;0,1.2,1.5;0,0.3,3.0", "-segments", "28", "-twist-deg", "30"},
			wantType:   "projectile-ribbon",
			wantBlades: 2, // crossed X-section planes
		},
		{
			name:       "claw_swipe",
			args:       []string{"-type", "claw-swipe", "-blades", "3", "-arc-deg", "140", "-height", "0.5", "-segments", "28"},
			wantType:   "claw-swipe",
			wantBlades: 3,
		},
		{
			name:       "shockwave_ring",
			args:       []string{"-type", "shockwave-ring", "-inner-radius", "0.5", "-outer-radius", "1.9", "-height", "0.7", "-segments", "48"},
			wantType:   "shockwave-ring",
			wantBlades: 2, // ground ring + flared skirt
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outA := filepath.Join(dir, tc.name+"_a.glb")
			outB := filepath.Join(dir, tc.name+"_b.glb")

			runOnce := func(outPath string) vfxTrailResult {
				var out, errBuf bytes.Buffer
				fullArgs := append([]string{"vfx"}, tc.args...)
				fullArgs = append(fullArgs, "-o", outPath, "-json")
				code := Run(fullArgs, bytes.NewReader(nil), &out, &errBuf)
				if code != ExitOK {
					t.Fatalf("vfx %s exited %d: stderr=%s stdout=%s", tc.name, code, errBuf.String(), out.String())
				}
				var doc vfxTrailResult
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
			if resA.Type != tc.wantType {
				t.Fatalf("type = %q, want %q", resA.Type, tc.wantType)
			}
			if resA.Blades != tc.wantBlades {
				t.Fatalf("blades = %d, want %d", resA.Blades, tc.wantBlades)
			}
			if resA.HasTexture != tc.wantTex {
				t.Fatalf("hasTexture = %v, want %v", resA.HasTexture, tc.wantTex)
			}
			if resA.VFXTrailStats != resB.VFXTrailStats {
				t.Fatalf("non-deterministic stats: %+v vs %+v", resA.VFXTrailStats, resB.VFXTrailStats)
			}
			if resA.Vertices == 0 || resA.Triangles == 0 || !resA.HasUVs || !resA.HasTangents || !resA.HasVertexColors {
				t.Fatalf("missing geometry/attributes: %+v", resA.VFXTrailStats)
			}
			if resA.AlphaMin > 1e-5 || resA.AlphaMax < 1.0-1e-5 {
				t.Fatalf("expected alpha range [0,1], got [%v, %v]", resA.AlphaMin, resA.AlphaMax)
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

func TestVFXTrailTypesCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := [][]string{
		{"vfx"},
		{"vfx", "-type", "slash-arc"},
		{"vfx", "-o", out},
		{"vfx", "-type", "slash-arc", "-o", filepath.Join(dir, "bad.obj")},
		{"vfx", "-type", "slash-arc", "-o", out, "extra_arg"},
		{"vfx", "-type", "slash-arc", "-radius", "1", "-o", out},
		{"vfx", "-type", "spin-vortex", "-color", "#ffffff", "-o", out},
		{"vfx", "-type", "vortex", "-turns", "2", "-o", out},
		{"vfx", "-type", "slash", "-head-color", "#ffffff", "-o", out},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, bytes.NewReader(nil), &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
