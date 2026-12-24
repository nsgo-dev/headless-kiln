package meshma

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

// mpstbTestStyles maps the builder's style names to the mailbox -style values that run them.
var mpstbTestStyles = map[string]string{mpstbStyleAmerican: "american", mpstbStyleBritish: "british", mpstbStyleJapanese: "twin-slot"}

func TestMeshPostboxPropStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		defaultMat   string
		minSubmeshes int
	}{
		{mpstbStyleAmerican, mpstbMatPostalBlue, 7},
		{mpstbStyleBritish, mpstbMatRoyalRed, 7},
		{mpstbStyleJapanese, mpstbMatRoyalRed, 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "mailbox",
				"-style", mpstbTestStyles[tc.name],
				"-open-angle", "20",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mpstbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.defaultMat {
				t.Fatalf("style %s: material=%q, want %q", tc.name, doc.Material, tc.defaultMat)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if len(doc.Materials) != doc.Submeshes {
				t.Fatalf("style %s: materials list len=%d, want %d", tc.name, len(doc.Materials), doc.Submeshes)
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

			built, _, err := mpstbBuildScene(mpstbOptions{
				Style: tc.name,
				Open:  0.35,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mpstbBuildScene(%s): %v", tc.name, err)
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
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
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
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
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

func TestMeshPostboxPropDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "mailbox",
			"-style", "british",
			"-width", "0.55",
			"-depth", "0.55",
			"-height", "1.70",
			"-open-angle", "21.6",
			"-material", "vintage-green",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("british run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=british") {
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

	// -open articulation: 0.0 vs 1.0 produces distinct geometry for every style.
	for _, style := range []string{mpstbStyleAmerican, mpstbStyleBritish, mpstbStyleJapanese} {
		outClosed := filepath.Join(dir, style+"_closed.glb")
		outOpen := filepath.Join(dir, style+"_open.glb")
		if _, err := mpstbWriteGLB(outClosed, mpstbOptions{Style: style, Open: 0.0, Seed: 3}); err != nil {
			t.Fatalf("mpstbWriteGLB(%s closed): %v", style, err)
		}
		if _, err := mpstbWriteGLB(outOpen, mpstbOptions{Style: style, Open: 1.0, Seed: 3}); err != nil {
			t.Fatalf("mpstbWriteGLB(%s open): %v", style, err)
		}
		bClosed, err := os.ReadFile(outClosed)
		if err != nil {
			t.Fatalf("read %s closed: %v", style, err)
		}
		bOpen, err := os.ReadFile(outOpen)
		if err != nil {
			t.Fatalf("read %s open: %v", style, err)
		}
		if bytes.Equal(bClosed, bOpen) {
			t.Fatalf("style %s: expected -open=0.0 and -open=1.0 to produce distinct chute geometry", style)
		}
	}

	// Material presets produce distinct GLB outputs.
	presets := []string{
		mpstbMatPostalBlue,
		mpstbMatRoyalRed,
		mpstbMatWeathered,
		mpstbMatVintageGreen,
		mpstbMatBrushedSteel,
	}
	var prev []byte
	for _, mat := range presets {
		outMat := filepath.Join(dir, "mat_"+mat+".glb")
		rep, err := mpstbWriteGLB(outMat, mpstbOptions{Style: mpstbStyleAmerican, Material: mat, Seed: 5})
		if err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("material preset mismatch: got %q, want %q", rep.Material, mat)
		}
		cur, err := os.ReadFile(outMat)
		if err != nil {
			t.Fatalf("read %s: %v", mat, err)
		}
		if prev != nil && bytes.Equal(prev, cur) {
			t.Fatalf("expected distinct GLB for material preset %s", mat)
		}
		prev = cur
	}

	// Custom dimensions scale the bounding box.
	_, repSmall, err := mpstbBuildScene(mpstbOptions{Style: mpstbStyleJapanese, Width: 0.40, Depth: 0.40, Height: 1.10, Seed: 1})
	if err != nil {
		t.Fatalf("small japanese: %v", err)
	}
	_, repTall, err := mpstbBuildScene(mpstbOptions{Style: mpstbStyleJapanese, Width: 0.80, Depth: 0.70, Height: 2.10, Seed: 1})
	if err != nil {
		t.Fatalf("tall japanese: %v", err)
	}
	if repTall.BoundsMax[1] <= repSmall.BoundsMax[1]+0.8 {
		t.Fatalf("expected custom height to scale mesh: small=%v tall=%v", repSmall.BoundsMax, repTall.BoundsMax)
	}
}

func TestMeshPostboxPropValidationErrorsAndHelp(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "mesh", "mailbox", "-style", "american"}},
		{"bad style", []string{"gen", "mesh", "mailbox", "-style", "futuristic", "-o", out}},
		{"bad material", []string{"gen", "mesh", "mailbox", "-style", "american", "-material", "neon-pink", "-o", out}},
		{"width too small", []string{"gen", "mesh", "mailbox", "-style", "american", "-width", "0.1", "-o", out}},
		{"depth too large", []string{"gen", "mesh", "mailbox", "-style", "american", "-depth", "5.0", "-o", out}},
		{"height too small", []string{"gen", "mesh", "mailbox", "-style", "american", "-height", "0.2", "-o", out}},
		{"open negative", []string{"gen", "mesh", "mailbox", "-style", "american", "-open-angle", "-1", "-o", out}},
		{"open past the chute", []string{"gen", "mesh", "mailbox", "-style", "british", "-open-angle", "55", "-o", out}},
		{"positional arg", []string{"gen", "mesh", "mailbox", "-style", "american", "-o", out, "extra"}},
		{"mailbox flag", []string{"gen", "mesh", "mailbox", "-style", "twin-slot", "-flag-up", "-o", out}},
		{"material on mailbox style", []string{"gen", "mesh", "mailbox", "-style", "wall", "-material", "weathered", "-o", out}},
		{"width on mailbox style", []string{"gen", "mesh", "mailbox", "-style", "suburban", "-width", "0.5", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -h is reserved for help and exits 0.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "mailbox", "-h"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("-h failed: exit=%d stderr=%s", code, stderr.String())
	}
}
