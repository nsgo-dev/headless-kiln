package meshbu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBuoyMarkerStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		preset       string
		defaultMat   string
		minSubmeshes int
	}{
		{mbuymStyleChannel, "channel-lantern", mbuymMatPresetPortRed, 7},
		{mbuymStyleWeather, "weather-sensor", mbuymMatPresetHazardYellow, 8},
		{mbuymStyleMooring, "naval-mooring", mbuymMatPresetNavalGrey, 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "buoy",
				"-preset", tc.preset,
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbuymResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.defaultMat {
				t.Fatalf("style %s expected default material %q, got %q", tc.name, tc.defaultMat, doc.Material)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected lit=true and hasEmissive=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			built, _, err := mbuymBuildBuoyMarker(mbuymOptions{
				Style: tc.name,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mbuymBuildBuoyMarker(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if !mbuymIsFinite(float64(v.X)) || !mbuymIsFinite(float64(v.Y)) || !mbuymIsFinite(float64(v.Z)) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if !mbuymIsFinite(float64(uv.X)) || !mbuymIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBuoyMarkerDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "buoy",
			"-preset", "channel-lantern",
			"-diameter", "2.8",
			"-height", "6.0",
			"-color", "starboard-green",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("channel run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=channel-lantern") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// All material presets build cleanly.
	presets := []string{
		mbuymMatPresetPortRed,
		mbuymMatPresetStarboardGreen,
		mbuymMatPresetHazardYellow,
		mbuymMatPresetNavalGrey,
		mbuymMatPresetWeatheredSteel,
	}
	for _, preset := range presets {
		_, rep, err := mbuymBuildBuoyMarker(mbuymOptions{
			Style:    mbuymStyleChannel,
			Material: preset,
			Lit:      true,
			Seed:     3,
		})
		if err != nil {
			t.Fatalf("preset %s failed: %v", preset, err)
		}
		if rep.Material != preset || !rep.HasEmissive {
			t.Fatalf("preset %s unexpected report: %+v", preset, rep)
		}
	}

	// -lit=false removes emissive materials cleanly.
	_, repLit, err := mbuymBuildBuoyMarker(mbuymOptions{
		Style: mbuymStyleWeather,
		Lit:   true,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("mbuymBuildBuoyMarker lit: %v", err)
	}
	_, repDark, err := mbuymBuildBuoyMarker(mbuymOptions{
		Style: mbuymStyleWeather,
		Lit:   false,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("mbuymBuildBuoyMarker unlit: %v", err)
	}
	if !repLit.HasEmissive || repDark.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%t unlit=%t", repLit.HasEmissive, repDark.HasEmissive)
	}

	// Dimension scaling affects bounds.
	_, repSmall, err := mbuymBuildBuoyMarker(mbuymOptions{
		Style: mbuymStyleMooring, Diameter: 1.5, Height: 2.5, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("small mooring: %v", err)
	}
	_, repLarge, err := mbuymBuildBuoyMarker(mbuymOptions{
		Style: mbuymStyleMooring, Diameter: 4.0, Height: 7.0, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("large mooring: %v", err)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]*1.8 {
		t.Fatalf("expected taller height to scale bounds: small=%v large=%v", repSmall.BoundsMax, repLarge.BoundsMax)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0]-repSmall.BoundsMin[0])*1.8 {
		t.Fatalf("expected wider diameter to scale bounds: small=%v..%v large=%v..%v", repSmall.BoundsMin, repSmall.BoundsMax, repLarge.BoundsMin, repLarge.BoundsMax)
	}

	// Different seeds produce distinct output.
	outS1 := filepath.Join(dir, "s1.glb")
	outS2 := filepath.Join(dir, "s2.glb")
	if _, err := mbuymWriteGLB(outS1, mbuymOptions{Style: mbuymStyleWeather, Lit: true, Seed: 11}); err != nil {
		t.Fatalf("seed 11: %v", err)
	}
	if _, err := mbuymWriteGLB(outS2, mbuymOptions{Style: mbuymStyleWeather, Lit: true, Seed: 99}); err != nil {
		t.Fatalf("seed 99: %v", err)
	}
	b1, _ := os.ReadFile(outS1)
	b2, _ := os.ReadFile(outS2)
	if bytes.Equal(b1, b2) {
		t.Fatalf("expected different seeds to produce distinct geometry")
	}
}

func TestMeshBuoyMarkerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "buoy", "-preset", "channel-lantern"}},
		{"positional_arg", []string{"gen", "mesh", "buoy", "-preset", "channel-lantern", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "buoy", "-preset", "unknown", "-o", out}},
		{"bad_material", []string{"gen", "mesh", "buoy", "-preset", "channel-lantern", "-color", "neon-pink", "-o", out}},
		{"diameter_too_small", []string{"gen", "mesh", "buoy", "-preset", "channel-lantern", "-diameter", "0.2", "-o", out}},
		{"diameter_too_large", []string{"gen", "mesh", "buoy", "-preset", "channel-lantern", "-diameter", "20", "-o", out}},
		{"height_too_small", []string{"gen", "mesh", "buoy", "-preset", "channel-lantern", "-height", "0.5", "-o", out}},
		{"height_too_large", []string{"gen", "mesh", "buoy", "-preset", "channel-lantern", "-height", "50", "-o", out}},
		{"buoy_only_flag", []string{"gen", "mesh", "buoy", "-preset", "naval-mooring", "-scale", "2", "-o", out}},
		{"bell_only_flag", []string{"gen", "mesh", "buoy", "-preset", "weather-sensor", "-width", "2", "-o", out}},
		{"marker_only_flag", []string{"gen", "mesh", "buoy", "-preset", "spar", "-diameter", "2", "-o", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}

	// Verify -h is reserved for help and exits OK.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "buoy", "-preset", "channel-lantern", "-h"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("help -h expected ExitOK, got %d (stderr=%s)", code, stderr.String())
	}
}
