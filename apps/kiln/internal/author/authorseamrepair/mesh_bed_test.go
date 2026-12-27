package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBedAllStyles(t *testing.T) {
	styles := []string{"inn", "canopy", "bunk", "bedroll", "scifi"}
	heights := make(map[string]float64, len(styles))

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshBedOptions()
			opts.Style = style

			built, rep, err := BuildMeshBed(opts)
			if err != nil {
				t.Fatalf("BuildMeshBed(%s): %v", style, err)
			}
			if rep.Style != style || rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: BoundsMin[1]=%g", style, rep.BoundsMin[1])
			}
			heights[style] = rep.BoundsMax[1] - rep.BoundsMin[1]
			if heights[style] <= 0.1 {
				t.Fatalf("%s height too small: %g", style, heights[style])
			}

			parts := built.Drawables[0].Parts
			if len(parts) < 2 {
				t.Fatalf("%s expected multi-material parts, got %d", style, len(parts))
			}

			hasEmissive := false
			for _, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s/%s invalid mesh counts: pos=%d idx=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s/%s attribute length mismatch: pos=%d nrm=%d uv=%d",
						style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mbedIsFinite(float64(p.X)) || !mbedIsFinite(float64(p.Y)) || !mbedIsFinite(float64(p.Z)) {
						t.Fatalf("%s/%s non-finite position at %d: %v", style, part.Material.Name, i, p)
					}
					n := m.Normals[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s non-unit normal at %d: len=%g (%v)", style, part.Material.Name, i, nl, n)
					}
					uv := m.UVs[i]
					if !mbedIsFinite(float64(uv.X)) || !mbedIsFinite(float64(uv.Y)) {
						t.Fatalf("%s/%s non-finite UV at %d: %v", style, part.Material.Name, i, uv)
					}
				}

				// Verify triangle indices are in bounds and winding matches outward vertex normals.
				for i := 0; i < len(m.Indices); i += 3 {
					i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
					if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
						t.Fatalf("%s/%s out-of-range index at tri %d", style, part.Material.Name, i/3)
					}
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					fn := mbedVecCross(e1, e2)
					if mbedVecLen(fn) < 1e-12 {
						continue
					}
					fn = mbedVecNorm(fn)
					n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
					avgN := mbedVecNorm([3]float64{
						float64(n0.X + n1.X + n2.X),
						float64(n0.Y + n1.Y + n2.Y),
						float64(n0.Z + n1.Z + n2.Z),
					})
					if mbedVecDot(fn, avgN) <= 0 {
						t.Fatalf("%s/%s inverted winding on tri %d: faceN=%v avgN=%v", style, part.Material.Name, i/3, fn, avgN)
					}
				}

				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
			}

			if style == "scifi" && !hasEmissive {
				t.Fatalf("scifi style must include an emissive status header strip material")
			}
			if style != "scifi" && hasEmissive {
				t.Fatalf("style %s should not include emissive material", style)
			}
		})
	}

	if !(heights["canopy"] > heights["bunk"] && heights["bunk"] > heights["inn"] && heights["inn"] > heights["bedroll"]) {
		t.Fatalf("unexpected style height ordering: %+v", heights)
	}
}

func TestMeshBedPillowsAndBlanketToggles(t *testing.T) {
	// Pillows: 0 < 1 < 2 vertices & triangles.
	var prevTris int
	for p := 0; p <= 2; p++ {
		opts := DefaultMeshBedOptions()
		opts.Style = "inn"
		opts.Pillows = p
		_, rep, err := BuildMeshBed(opts)
		if err != nil {
			t.Fatalf("pillows=%d: %v", p, err)
		}
		if rep.Pillows != p {
			t.Fatalf("expected Pillows=%d, got %d", p, rep.Pillows)
		}
		if p > 0 && rep.Triangles <= prevTris {
			t.Fatalf("expected triangles to increase with pillows=%d (%d <= %d)", p, rep.Triangles, prevTris)
		}
		prevTris = rep.Triangles
	}

	// Blanket toggle on inn: false removes bed_blanket material and reduces triangles.
	optsOn := DefaultMeshBedOptions()
	optsOn.Style = "inn"
	optsOn.Blanket = true
	_, repOn, err := BuildMeshBed(optsOn)
	if err != nil {
		t.Fatalf("blanket=true: %v", err)
	}

	optsOff := DefaultMeshBedOptions()
	optsOff.Style = "inn"
	optsOff.Blanket = false
	_, repOff, err := BuildMeshBed(optsOff)
	if err != nil {
		t.Fatalf("blanket=false: %v", err)
	}
	if repOff.Triangles >= repOn.Triangles {
		t.Fatalf("expected blanket=false to have fewer triangles (%d >= %d)", repOff.Triangles, repOn.Triangles)
	}
	if !slices.Contains(repOn.Materials, "bed_blanket") {
		t.Fatalf("expected bed_blanket in materials when blanket=true: %v", repOn.Materials)
	}
	if slices.Contains(repOff.Materials, "bed_blanket") {
		t.Fatalf("did not expect bed_blanket in materials when blanket=false: %v", repOff.Materials)
	}
}

func TestMeshBedDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := DefaultMeshBedOptions()
	opts.Style = "canopy"
	opts.Pillows = 2
	opts.Seed = 42

	if _, err := WriteMeshBedGLB(outA, opts); err != nil {
		t.Fatalf("WriteMeshBedGLB A: %v", err)
	}
	if _, err := WriteMeshBedGLB(outB, opts); err != nil {
		t.Fatalf("WriteMeshBedGLB B: %v", err)
	}

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshBedGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshBedGLB C: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	dataC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}

	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("same seed produced different GLB bytes")
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}

	g, err := gltf.Load(dataA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Meshes) == 0 || len(g.Materials) < 3 {
		t.Fatalf("unexpected glTF structure: meshes=%d materials=%d", len(g.Meshes), len(g.Materials))
	}
}

func TestMeshBedRoundTripAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"inn", "canopy", "bunk", "bedroll", "scifi"} {
		out := filepath.Join(dir, style+".glb")
		opts := DefaultMeshBedOptions()
		opts.Style = style
		opts.FrameColor = "#334455"
		opts.SheetColor = "#f0efe9"
		opts.BlanketColor = "#225588"
		rep, err := WriteMeshBedGLB(out, opts)
		if err != nil {
			t.Fatalf("WriteMeshBedGLB(%s): %v", style, err)
		}
		if rep.Output != out {
			t.Fatalf("expected Output=%q, got %q", out, rep.Output)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("gltf.Load(%s): %v", style, err)
		}
		if len(g.Materials) != len(rep.Materials) {
			t.Fatalf("%s material count mismatch: gltf=%d rep=%d", style, len(g.Materials), len(rep.Materials))
		}
	}
}

func TestMeshBedValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshBedOptions)
	}{
		{name: "bad style", mutate: func(o *MeshBedOptions) { o.Style = "hammock" }},
		{name: "length too small", mutate: func(o *MeshBedOptions) { o.Length = 0.2 }},
		{name: "length nan", mutate: func(o *MeshBedOptions) { o.Length = math.NaN() }},
		{name: "width too small", mutate: func(o *MeshBedOptions) { o.Width = 0.1 }},
		{name: "width inf", mutate: func(o *MeshBedOptions) { o.Width = math.Inf(1) }},
		{name: "pillows negative", mutate: func(o *MeshBedOptions) { o.Pillows = -1 }},
		{name: "pillows too many", mutate: func(o *MeshBedOptions) { o.Pillows = 3 }},
		{name: "bad frame color", mutate: func(o *MeshBedOptions) { o.FrameColor = "wood" }},
		{name: "bad sheet color", mutate: func(o *MeshBedOptions) { o.SheetColor = "#123" }},
		{name: "bad blanket color", mutate: func(o *MeshBedOptions) { o.BlanketColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBedOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshBed(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBedGLB("", DefaultMeshBedOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

// TestMeshBedSciFiColors holds the scifi style to a cool metal frame and blanket of its own instead of the inn's wood and red wool.
func TestMeshBedSciFiColors(t *testing.T) {
	opts := DefaultMeshBedOptions()
	opts.Style = "scifi"
	built, _, err := BuildMeshBed(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range built.Drawables[0].Parts {
		if c := p.Material.BaseColor; c.Z < c.X {
			t.Errorf("scifi %s is the warm color %v", p.Material.Name, c)
		}
	}
}
