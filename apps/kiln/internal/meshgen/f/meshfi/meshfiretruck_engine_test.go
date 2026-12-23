package meshfi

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

// mfengTestPresets are the firetruck presets that build each fire engine style.
var mfengTestPresets = map[string]string{"ladder": "turntable", "pumper": "deck-gun", "crash": "crash"}

func TestMeshFireEngineAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"ladder", "pumper", "crash"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "firetruck",
				"-preset", mfengTestPresets[style],
				"-ladder-angle", "30",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh firetruck %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mfengResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != mfengTestPresets[style] {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 10 || doc.Materials < 10 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%d",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 2.5 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			defW, defD, defH := mfengStyleDefaults(style)
			built, _, err := mfengBuild(mfengOptions{
				Style:  style,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Elev:   30,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mfengBuild %s: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid counts: verts=%d indices=%d", style, p.MeshID, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %d mismatched attribute lengths", style, p.MeshID)
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s has non-finite position: %v", style, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s has non-unit normal %v (len=%.4f)", style, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s has non-finite UV: %v", style, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s index %d out of range [0,%d)", style, idx, nVerts)
						}
					}
				}
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s: %v", style, err)
			}
			if len(g.Materials) != doc.Materials {
				t.Fatalf("style %s: glTF materials %d != report %d", style, len(g.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshFireEngineFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical flags and seed produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "firetruck", "-preset", "turntable", "-ladder-angle", "35", "-seed", "99", "-o", p,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh firetruck determinism run exit %d: %s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB outputs")
	}

	// Different seed produces distinct GLB output.
	outC := filepath.Join(dir, "det_c.glb")
	var stdoutC, stderrC bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "firetruck", "-preset", "turntable", "-ladder-angle", "35", "-seed", "100", "-o", outC,
	}, nil, &stdoutC, &stderrC); code != ExitOK {
		t.Fatalf("gen mesh firetruck seed 100 run exit %d: %s", code, stderrC.String())
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seeds to produce distinct GLB outputs")
	}

	// Elevation variation check: raising -elev from 0 to 50 increases ladder height significantly.
	lW, lD, lH := mfengStyleDefaults("ladder")
	_, repFlat, err := mfengBuild(mfengOptions{Style: "ladder", Width: lW, Depth: lD, Height: lH, Elev: 0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build ladder elev=0: %v", err)
	}
	_, repHigh, err := mfengBuild(mfengOptions{Style: "ladder", Width: lW, Depth: lD, Height: lH, Elev: 50, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build ladder elev=50: %v", err)
	}
	if repHigh.BoundsMax[1] <= repFlat.BoundsMax[1]+2.0 {
		t.Fatalf("expected elevated ladder height > stowed+2m: flat=%.3f high=%.3f", repFlat.BoundsMax[1], repHigh.BoundsMax[1])
	}
	if math.Abs(repFlat.BoundsMin[1]) > 1e-4 || math.Abs(repHigh.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded y=0 across elevations: flat=%v high=%v", repFlat.BoundsMin, repHigh.BoundsMin)
	}

	// Crash tender turret elevation variation check.
	cW, cD, cH := mfengStyleDefaults("crash")
	_, repCrash0, err := mfengBuild(mfengOptions{Style: "crash", Width: cW, Depth: cD, Height: cH, Elev: 0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build crash elev=0: %v", err)
	}
	_, repCrash60, err := mfengBuild(mfengOptions{Style: "crash", Width: cW, Depth: cD, Height: cH, Elev: 60, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build crash elev=60: %v", err)
	}
	if repCrash60.BoundsMax[1] <= repCrash0.BoundsMax[1]+0.5 {
		t.Fatalf("expected elevated crash turret height > stowed+0.5m: flat=%.3f high=%.3f", repCrash0.BoundsMax[1], repCrash60.BoundsMax[1])
	}

	// Dimension override check: doubling -height doubles bounding box height.
	pW, pD, pH := mfengStyleDefaults("pumper")
	_, rep1, err := mfengBuild(mfengOptions{Style: "pumper", Width: pW, Depth: pD, Height: pH, Elev: 15, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build default pumper: %v", err)
	}
	_, rep2, err := mfengBuild(mfengOptions{Style: "pumper", Width: pW, Depth: pD, Height: pH * 2.0, Elev: 15, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build double-height pumper: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected doubled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Lit toggle check: -lit=true sets emissive light materials; -lit=false zeros emissive.
	builtLit, _, err := mfengBuild(mfengOptions{Style: "pumper", Width: pW, Depth: pD, Height: pH, Elev: 20, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("build pumper lit=true: %v", err)
	}
	builtOff, repOff, err := mfengBuild(mfengOptions{Style: "pumper", Width: pW, Depth: pD, Height: pH, Elev: 20, Lit: false, Seed: 5})
	if err != nil {
		t.Fatalf("build pumper lit=false: %v", err)
	}
	litEmissiveCount := 0
	for _, p := range builtLit.Drawables[0].Parts {
		em := p.Material.Emissive
		if em.X > 0 || em.Y > 0 || em.Z > 0 {
			litEmissiveCount++
		}
	}
	if litEmissiveCount < 3 {
		t.Fatalf("expected at least 3 emissive light materials when -lit=true, got %d", litEmissiveCount)
	}
	for _, p := range builtOff.Drawables[0].Parts {
		em := p.Material.Emissive
		if em.X != 0 || em.Y != 0 || em.Z != 0 {
			t.Fatalf("expected zero emissive on material %s when -lit=false, got %v", p.Material.Name, em)
		}
	}
	if math.Abs(repOff.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded y=0 with -lit=false: boundsMin=%v", repOff.BoundsMin)
	}

	// Plain-text stdout output check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "firetruck", "-preset", "deck-gun", "-lit=false", "-ladder-angle", "10", "-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh firetruck plain run exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=deck-gun") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFireEngineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "firetruck", "-preset", "turntable"},
		{"gen", "mesh", "firetruck", "-preset", "turntable", "extra.glb", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "turntable", "-width", "0", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "turntable", "-width", "-2.5", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "turntable", "-length", "0", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "turntable", "-height", "-1.0", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "turntable", "-ladder-angle", "-5", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "turntable", "-ladder-angle", "75", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "crash", "-ladder-yaw", "20", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "ladder", "-lit", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
