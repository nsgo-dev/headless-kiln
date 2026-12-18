package cmdw

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWeatherCLIAllTypesJSONAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		name      string
		args      []string
		wantType  string
		wantBlend string
		wantTex   bool
		wantForks bool
	}{
		{
			name:      "rain_sheets_textured",
			args:      []string{"-type", "rain-sheets", "-radius", "5", "-height", "9", "-density", "1.2", "-wind-tilt", "18", "-color", "#cce8ff", "-emissive", "0.4", "-with-texture", "-seed", "3"},
			wantType:  "rain-sheets",
			wantBlend: "alpha",
			wantTex:   true,
		},
		{
			name:      "snow_drift_textured",
			args:      []string{"-type", "snow-drift", "-radius", "6", "-height", "7", "-density", "1.0", "-with-texture", "-seed", "4"},
			wantType:  "snow-drift",
			wantBlend: "alpha",
			wantTex:   true,
		},
		{
			name:      "sandstorm_dust",
			args:      []string{"-type", "sandstorm-dust", "-radius", "8", "-height", "3", "-wind-tilt", "22", "-seed", "5"},
			wantType:  "sandstorm-dust",
			wantBlend: "alpha",
		},
		{
			name:      "falling_leaves",
			args:      []string{"-type", "falling-leaves", "-radius", "5", "-height", "6", "-density", "1.1", "-seed", "6"},
			wantType:  "falling-leaves",
			wantBlend: "alpha",
		},
		{
			name:      "ash_embers",
			args:      []string{"-type", "ash-embers", "-radius", "4", "-height", "6", "-emissive", "3.5", "-seed", "7"},
			wantType:  "ash-embers",
			wantBlend: "additive",
		},
		{
			name:      "lightning_bolt",
			args:      []string{"-type", "lightning-bolt", "-radius", "2", "-height", "12", "-density", "1.5", "-with-texture", "-seed", "8"},
			wantType:  "lightning-bolt",
			wantBlend: "additive",
			wantTex:   true,
			wantForks: true,
		},
		{
			name:      "fog_cards",
			args:      []string{"-type", "fog-cards", "-radius", "7", "-height", "2.5", "-density", "1.0", "-seed", "9"},
			wantType:  "fog-cards",
			wantBlend: "alpha",
		},
		{
			name:      "god_rays_textured",
			args:      []string{"-type", "god-rays", "-radius", "4", "-height", "10", "-wind-tilt", "28", "-with-texture", "-seed", "10"},
			wantType:  "god-rays",
			wantBlend: "additive",
			wantTex:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outA := filepath.Join(dir, tc.name+"_a.glb")
			outB := filepath.Join(dir, tc.name+"_b.glb")

			runOnce := func(outPath string) weatherResult {
				var out, errBuf bytes.Buffer
				fullArgs := append([]string{"weather"}, tc.args...)
				fullArgs = append(fullArgs, "-o", outPath, "-json")
				code := Run(fullArgs, bytes.NewReader(nil), &out, &errBuf)
				if code != ExitOK {
					t.Fatalf("weather %s exited %d: stderr=%s stdout=%s", tc.name, code, errBuf.String(), out.String())
				}
				var doc weatherResult
				if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
					t.Fatalf("decode json: %v\n%s", err, out.String())
				}
				return doc
			}

			resA := runOnce(outA)
			resB := runOnce(outB)

			if !resA.OK || resA.Command != "weather" {
				t.Fatalf("unexpected envelope: %+v", resA.Result)
			}
			if resA.Type != tc.wantType {
				t.Fatalf("type = %q, want %q", resA.Type, tc.wantType)
			}
			if resA.BlendMode != tc.wantBlend {
				t.Fatalf("blendMode = %q, want %q", resA.BlendMode, tc.wantBlend)
			}
			if resA.HasTexture != tc.wantTex {
				t.Fatalf("hasTexture = %v, want %v", resA.HasTexture, tc.wantTex)
			}
			if tc.wantForks && resA.Branches == 0 {
				t.Fatalf("expected lightning-bolt branches > 0")
			}
			if resA.ScrollUV[0] == 0 && resA.ScrollUV[1] == 0 {
				t.Fatalf("expected non-zero scrollUV vector, got %v", resA.ScrollUV)
			}
			if resA.WeatherFXStats != resB.WeatherFXStats {
				t.Fatalf("non-deterministic stats: %+v vs %+v", resA.WeatherFXStats, resB.WeatherFXStats)
			}
			if resA.Vertices == 0 || resA.Triangles == 0 || !resA.HasUVs || !resA.HasTangents || !resA.HasVertexColors {
				t.Fatalf("missing geometry/attributes: %+v", resA.WeatherFXStats)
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

func TestWeatherCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := [][]string{
		{"weather"},
		{"weather", "-type", "rain-sheets"},
		{"weather", "-o", out},
		{"weather", "-type", "rain-sheets", "-o", filepath.Join(dir, "bad.obj")},
		{"weather", "-type", "rain-sheets", "-o", out, "extra_arg"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, bytes.NewReader(nil), &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
