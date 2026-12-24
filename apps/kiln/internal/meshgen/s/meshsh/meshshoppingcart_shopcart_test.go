package meshsh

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

// mshpcTestPresets maps the builder's style names to the shoppingcart -preset values that run them.
var mshpcTestPresets = map[string]string{"grocery": "grocery", "flatbed": "platform", "double": "double"}

func TestMeshShopCartAllStylesJSON(t *testing.T) {
	styles := []string{"grocery", "flatbed", "double"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "shoppingcart",
				"-o", outPath,
				"-preset", mshpcTestPresets[style],
				"-material", "chrome",
				"-length", "1.12",
				"-width", "0.64",
				"-height", "1.06",
				"-seat=true",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh shoppingcart %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mshpcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != style || doc.Material != "chrome" || !doc.Seat || doc.Seed != 7 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials != 5 || doc.Submeshes != 5 {
				t.Fatalf("expected 5 material slots, got materials=%d submeshes=%d", doc.Materials, doc.Submeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d bytes=%d", doc.Vertices, doc.Triangles, doc.Bytes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("mesh not grounded at y=0: boundsMin=%v", doc.BoundsMin)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotL := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-0.64) > 1e-3 || math.Abs(gotH-1.06) > 1e-3 || math.Abs(gotL-1.12) > 1e-3 {
				t.Fatalf("unexpected bounds size (%.4f, %.4f, %.4f), want (0.64, 1.06, 1.12)", gotW, gotH, gotL)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != 5 {
				t.Fatalf("decoded materials = %d, want 5", len(g.Materials))
			}
		})
	}
}

func TestMeshShopCartSeatAndMaterialPresets(t *testing.T) {
	dir := t.TempDir()
	outWithSeat := filepath.Join(dir, "with_seat.glb")
	outNoSeat := filepath.Join(dir, "no_seat.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "shoppingcart",
		"-o", outWithSeat,
		"-preset", "grocery",
		"-material", "galvanized",
		"-seat=true",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("seat=true run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=grocery") ||
		!strings.Contains(stdout.String(), "mat=galvanized") ||
		!strings.Contains(stdout.String(), "seat=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "shoppingcart",
		"-o", outNoSeat,
		"-preset", "grocery",
		"-material", "galvanized",
		"-seat=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("seat=false run exit %d, stderr=%s", code, stderr.String())
	}

	bWithSeat, err := os.ReadFile(outWithSeat)
	if err != nil {
		t.Fatalf("read with_seat glb: %v", err)
	}
	bNoSeat, err := os.ReadFile(outNoSeat)
	if err != nil {
		t.Fatalf("read no_seat glb: %v", err)
	}
	if bytes.Equal(bWithSeat, bNoSeat) {
		t.Fatalf("expected different GLB geometry for -seat=true vs -seat=false")
	}

	presets := []string{"chrome", "galvanized", "painted", "weathered"}
	prevColor := make(map[string]float32, len(presets))
	for _, preset := range presets {
		built, _, err := mshpcBuild(mshpcOptions{
			style:    "flatbed",
			material: preset,
			length:   1.05,
			width:    0.60,
			height:   1.02,
			seat:     true,
			seed:     3,
		})
		if err != nil {
			t.Fatalf("mshpcBuild preset %s: %v", preset, err)
		}
		if len(built.Drawables[0].Parts) != 5 {
			t.Fatalf("preset %s: expected 5 parts, got %d", preset, len(built.Drawables[0].Parts))
		}
		prevColor[preset] = built.Drawables[0].Parts[0].Material.BaseColor.X
	}
	if prevColor["chrome"] == prevColor["painted"] {
		t.Fatalf("expected distinct frame base colors between chrome and painted presets")
	}
}

func TestMeshShopCartDeterminismAndValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	argsA := []string{"gen", "mesh", "shoppingcart", "-o", outA, "-preset", "grocery", "-seed", "42", "-json"}
	argsB := []string{"gen", "mesh", "shoppingcart", "-o", outB, "-preset", "grocery", "-seed", "42", "-json"}
	argsC := []string{"gen", "mesh", "shoppingcart", "-o", outC, "-preset", "grocery", "-seed", "99", "-json"}

	for _, args := range [][]string{argsA, argsB, argsC} {
		var outBuf, errBuf bytes.Buffer
		if code := Run(args, nil, &outBuf, &errBuf); code != ExitOK {
			t.Fatalf("run %v failed (%d): %s", args, code, errBuf.String())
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
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB bytes for identical seed and options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}

	for _, style := range []string{"grocery", "flatbed", "double"} {
		for _, seat := range []bool{false, true} {
			built, stats, err := mshpcBuild(mshpcOptions{
				style:    style,
				material: "weathered",
				length:   1.08,
				width:    0.62,
				height:   1.04,
				seat:     seat,
				seed:     13,
			})
			if err != nil {
				t.Fatalf("mshpcBuild %s seat=%t: %v", style, seat, err)
			}
			if math.Abs(stats.boundsMin[1]) > 1e-4 {
				t.Fatalf("%s seat=%t: not grounded at y=0 (minY=%.6f)", style, seat, stats.boundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3 (%d)", style, p.Material.Name, len(p.Mesh.Indices))
					}
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s: mismatched attribute counts", style, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d >= %d", style, p.Material.Name, idx, nVerts)
						}
					}
					for i, v := range p.Mesh.Positions {
						if !mshpcIsFinite(float64(v.X)) || !mshpcIsFinite(float64(v.Y)) || !mshpcIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s: non-finite position %v", style, p.Material.Name, v)
						}
						n := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal %v (len=%.4f)", style, p.Material.Name, n, nLen)
						}
						uv := p.Mesh.UVs[i]
						if !mshpcIsFinite(float64(uv.X)) || !mshpcIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s: non-finite UV %v", style, p.Material.Name, uv)
						}
					}
				}
			}
		}
	}
}

func TestMeshShopCartValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "shoppingcart", "-preset", "grocery"}},
		{"bad_ext", []string{"gen", "mesh", "shoppingcart", "-preset", "grocery", "-o", filepath.Join(dir, "out.obj")}},
		{"bad_style", []string{"gen", "mesh", "shoppingcart", "-o", validOut, "-preset", "trolley"}},
		{"bad_material", []string{"gen", "mesh", "shoppingcart", "-preset", "grocery", "-o", validOut, "-material", "wood"}},
		{"bad_length", []string{"gen", "mesh", "shoppingcart", "-preset", "platform", "-o", validOut, "-length", "0"}},
		{"bad_width", []string{"gen", "mesh", "shoppingcart", "-preset", "double", "-o", validOut, "-width", "-0.5"}},
		{"bad_height", []string{"gen", "mesh", "shoppingcart", "-preset", "grocery", "-o", validOut, "-height", "0"}},
		{"extra_arg", []string{"gen", "mesh", "shoppingcart", "-preset", "grocery", "-o", validOut, "extra"}},
		{"cart_scale", []string{"gen", "mesh", "shoppingcart", "-o", validOut, "-preset", "platform", "-scale", "2"}},
		{"cart_items", []string{"gen", "mesh", "shoppingcart", "-o", validOut, "-preset", "double", "-items"}},
		{"length_on_cart_preset", []string{"gen", "mesh", "shoppingcart", "-o", validOut, "-preset", "classic", "-length", "1.2"}},
		{"seat_on_cart_preset", []string{"gen", "mesh", "shoppingcart", "-o", validOut, "-preset", "flatbed", "-seat=false"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
