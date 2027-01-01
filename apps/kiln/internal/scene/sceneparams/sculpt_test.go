package sceneparams

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneglass"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// paintedSculpt is a two-material, three-colour sculpt: a skin body, a shell ellipsoid smooth-unioned onto it, a red mirrored leg with only a colour, and a painting subtract.
func paintedSculpt() *scenesculpt.SculptDoc {
	rough := 0.25
	metal := 0.6
	return &scenesculpt.SculptDoc{
		Version:    scenesculpt.SculptVersion,
		Name:       "beetle",
		Resolution: 28,
		Smoothness: 0.12,
		Mirror:     "x",
		Color:      "#e0b090",
		Materials:  []scenesculpt.SculptMaterial{{Name: "shell", Color: "#2b2b30", Roughness: &rough, Metallic: &metal}, {Name: "skin"}},
		Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "sphere", Pos: [3]float64{0, 0, 0.45}, Radius: 0.3, Material: "skin"},
			{Shape: "ellipsoid", Pos: [3]float64{0, 0, -0.1}, Radii: [3]float64{0.35, 0.28, 0.45}, Material: "shell"},
			{Shape: "capsule", A: [3]float64{0.3, -0.1, 0}, B: [3]float64{0.6, -0.4, 0}, Radius: 0.07, Color: "#c03020"},
			{Shape: "sphere", Op: "subtract", Pos: [3]float64{0, 0.28, -0.1}, Radius: 0.08, Color: "#2050c0"},
		},
	}
}

// TestSculptBlendWeights checks that Blend's weights are a partition of unity everywhere, that a point deep in one primitive belongs to it alone, and that a point on the plane between two equally near primitives is shared.
func TestSculptBlendWeights(t *testing.T) {
	doc := paintedSculpt()
	doc.Primitives = append(doc.Primitives, scenesculpt.SculptPrimitive{Shape: "box", Op: "intersect", Size: [3]float64{3, 3, 3}, K: new(0.0), Material: "skin"})
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(3, 5))
	w := make([]float64, f.Primitives())
	mir := make([]bool, f.Primitives())
	for range 4000 {
		x, y, z := rng.Float64()*2-1, rng.Float64()*2-1, rng.Float64()*2-1
		for _, minK := range []float64{0, 0.3} {
			f.Blend(x, y, z, minK, w, mir, false)
			sum := 0.0
			for i, wi := range w {
				if wi < 0 || wi > 1 {
					t.Fatalf("Blend(%v, %v, %v) weight %d = %v, want within [0, 1]", x, y, z, i, wi)
				}
				sum += wi
			}
			if math.Abs(sum-1) > 1e-9 {
				t.Fatalf("Blend(%v, %v, %v, minK %v) weights %v sum to %v, want 1", x, y, z, minK, w, sum)
			}
		}
	}
	// Deep inside the skin sphere, far from the shell, the skin owns everything; the leg mirrors, so the -x copy reports its reflection.
	f.Blend(0, 0, 0.7, 0, w, mir, false)
	if w[0] != 1 {
		t.Errorf("weights deep in the skin sphere = %v, want all on primitive 0", w)
	}
	f.Blend(-0.5, -0.3, 0, 0, w, mir, false)
	if w[2] != 1 || !mir[2] {
		t.Errorf("weights in the mirrored leg = %v (mirrored %v), want all on primitive 2 from its reflection", w, mir)
	}
}

// TestSculptBlendBand checks that colour is a primitive's own far from any blend and moves strictly between two colours inside the band where two equal spheres meet.
func TestSculptBlendBand(t *testing.T) {
	doc := &scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Smoothness: 0.2, Primitives: []scenesculpt.SculptPrimitive{
		{Shape: "sphere", Pos: [3]float64{-0.3, 0, 0}, Radius: 0.4, Color: "#ff0000"},
		{Shape: "sphere", Pos: [3]float64{0.3, 0, 0}, Radius: 0.4, Color: "#0000ff"},
	}}
	f, err := sceneclothedit2.CompileSculpt(doc, 24)
	if err != nil {
		t.Fatal(err)
	}
	w := make([]float64, 2)
	red := func(x float64) float64 {
		f.Blend(x, 0, 0, 0, w, nil, false)
		return w[0]
	}
	if r := red(-0.75); r != 1 {
		t.Errorf("red weight at the left sphere's far side = %v, want 1", r)
	}
	if r := red(0.75); r != 0 {
		t.Errorf("red weight at the right sphere's far side = %v, want 0", r)
	}
	if r := red(0); r != 0.5 {
		t.Errorf("red weight on the plane between equal spheres = %v, want 0.5", r)
	}
	prev := 2.0
	for x := -0.09; x <= 0.09; x += 0.03 {
		r := red(x)
		if r <= 0 || r >= 1 || r >= prev {
			t.Errorf("red weight at x = %v is %v, want strictly between 0 and 1 and falling (previous %v)", x, r, prev)
		}
		prev = r
	}

	// Painted on the extracted mesh, the far ends keep pure red and pure blue and the waist is a mix.
	sc, paint := paintSculpt(t, doc, 24)
	if !paint.VertexColors || len(paint.Materials) != 1 || paint.GLBMaterialNames != nil {
		t.Fatalf("paint = %+v, want vertex colours on one material with the exporter's names", paint)
	}
	p := sc.Built.Drawables[0].Parts[0]
	if p.Material.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
		t.Errorf("base colour = %v, want white for COLOR_0 to multiply", p.Material.BaseColor)
	}
	var pureRed, pureBlue, mixed bool
	for i, pos := range p.Mesh.Positions {
		c := p.VertexColors[i]
		switch {
		case pos.X < -0.6:
			pureRed = pureRed || c == math3d.Vec4{X: 1, W: 1}
		case pos.X > 0.6:
			pureBlue = pureBlue || c == math3d.Vec4{Z: 1, W: 1}
		case math.Abs(float64(pos.X)) < 0.03:
			mixed = mixed || (c.X > 0.2 && c.X < 0.8 && c.Z > 0.2 && c.Z < 0.8)
		}
	}
	if !pureRed || !pureBlue || !mixed {
		t.Errorf("painted colours: pure red %v, pure blue %v, mixed waist %v; want all", pureRed, pureBlue, mixed)
	}
}

// paintSculpt compiles, polygonises, wraps and paints doc the way kiln sculpt does with no modifiers.
func paintSculpt(t *testing.T, doc *scenesculpt.SculptDoc, res int) (*sceneclothedit1.Scene, scenesculpt.SculptPaint) {
	t.Helper()
	f, err := sceneclothedit2.CompileSculpt(doc, res)
	if err != nil {
		t.Fatal(err)
	}
	var sc *sceneclothedit1.Scene
	if len(f.Shells) > 0 {
		sc, _, err = scenefloristry.BuildSculptShellSceneCtx(context.Background(), doc.Name, f, scenesculpt.SculptSurfaceOptions{})
	} else {
		var mesh render3d.Mesh
		mesh, _, err = f.Polygonize()
		sc = sceneclothedit2.WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	}
	if err != nil {
		t.Fatal(err)
	}
	paint, err := sceneclinic.PaintSculpt(sc, f, math3d.Mat4Identity(), true)
	if err != nil {
		t.Fatal(err)
	}
	return sc, paint
}

// TestPaintSculptSplitsMaterials checks that a two-material sculpt splits into one part per material, in list order, with each material's roughness and metallic, and that painting is deterministic.
func TestPaintSculptSplitsMaterials(t *testing.T) {
	doc := paintedSculpt()
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	whole, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc, paint := paintSculpt(t, doc, 0)
	wantNames := []string{"default", "shell", "skin"}
	var names []string
	total := 0
	for _, m := range paint.Materials {
		names = append(names, m.Name)
		total += m.Triangles
	}
	if !slices.Equal(names, wantNames) || total != len(whole.Indices)/3 || !paint.VertexColors {
		t.Fatalf("paint = %+v, want materials %v covering all %d triangles, with vertex colours", paint, wantNames, len(whole.Indices)/3)
	}
	if !slices.Equal(paint.GLBMaterialNames, []string{"beetle_default", "beetle_shell", "beetle_skin"}) {
		t.Errorf("GLB material names = %v", paint.GLBMaterialNames)
	}
	parts := sc.Built.Drawables[0].Parts
	if len(parts) != 3 || sc.Built.Meshes != 3 || sc.Built.Materials != 3 {
		t.Fatalf("got %d parts (%d meshes, %d materials), want 3", len(parts), sc.Built.Meshes, sc.Built.Materials)
	}
	for i, p := range parts {
		if p.MeshID != uint32(i+1) || p.MaterialID != uint32(i+1) {
			t.Errorf("part %d ids = %d/%d, want %d", i, p.MeshID, p.MaterialID, i+1)
		}
		if len(p.Mesh.Indices)/3 != paint.Materials[i].Triangles || len(p.VertexColors) != len(p.Mesh.Positions) || len(p.Mesh.Normals) != len(p.Mesh.Positions) {
			t.Errorf("part %d: %d triangles, %d colours, %d normals for %d vertices", i, len(p.Mesh.Indices)/3, len(p.VertexColors), len(p.Mesh.Normals), len(p.Mesh.Positions))
		}
		for _, ix := range p.Mesh.Indices {
			if int(ix) >= len(p.Mesh.Positions) {
				t.Fatalf("part %d index %d out of range", i, ix)
			}
		}
	}
	if parts[1].Material.Roughness != 0.25 || parts[1].Material.Metallic != 0.6 || parts[2].Material.Roughness != 0.55 || parts[0].Material.Metallic != 0 {
		t.Errorf("materials = %+v / %+v / %+v, want shell 0.25/0.6 and the rest the document's 0.55/0", parts[0].Material, parts[1].Material, parts[2].Material)
	}
	sc2, paint2 := paintSculpt(t, doc, 0)
	for i := range parts {
		p, q := parts[i], sc2.Built.Drawables[0].Parts[i]
		if !slices.Equal(p.VertexColors, q.VertexColors) || !slices.Equal(p.Mesh.Indices, q.Mesh.Indices) || !slices.Equal(p.Mesh.Positions, q.Mesh.Positions) {
			t.Errorf("part %d differs between runs", i)
		}
	}
	if !slices.Equal(paint.Materials, paint2.Materials) {
		t.Errorf("paint differs between runs: %+v vs %+v", paint.Materials, paint2.Materials)
	}
}

// TestPaintSculptUnsplit checks that painting without a split, as kiln sculpt does for .obj and .stl, keeps the whole mesh as one part with its shared vertices (so it stays closed by index along the material seams) while still reporting every material's triangles.
func TestPaintSculptUnsplit(t *testing.T) {
	doc := paintedSculpt()
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	whole, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc := sceneclothedit2.WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: whole, Material: f.BaseMaterial()}})
	paint, err := sceneclinic.PaintSculpt(sc, f, math3d.Mat4Identity(), false)
	if err != nil {
		t.Fatal(err)
	}
	_, split := paintSculpt(t, doc, 0)
	if !slices.Equal(paint.Materials, split.Materials) || paint.GLBMaterialNames != nil || !paint.VertexColors {
		t.Fatalf("unsplit paint = %+v, want the split's materials %+v, no glTF names and vertex colours", paint, split.Materials)
	}
	parts := sc.Built.Drawables[0].Parts
	if len(parts) != 1 || len(parts[0].Mesh.Positions) != len(whole.Positions) || !slices.Equal(parts[0].Mesh.Indices, whole.Indices) {
		t.Fatalf("got %d parts, want the extracted mesh as one part", len(parts))
	}
	// Count edges by vertex index: a closed mesh uses every edge exactly twice.
	edges := map[[2]uint32]int{}
	idx := parts[0].Mesh.Indices
	for t3 := 0; t3 < len(idx); t3 += 3 {
		for k := range 3 {
			a, b := idx[t3+k], idx[t3+(k+1)%3]
			edges[[2]uint32{min(a, b), max(a, b)}]++
		}
	}
	for e, n := range edges {
		if n != 2 {
			t.Fatalf("edge %v is used %d times by index, want 2", e, n)
		}
	}
}

// TestSculptDefaultMaterialReference checks that `material: default` on a primitive names the document's own material, the same as leaving the key out.
func TestSculptDefaultMaterialReference(t *testing.T) {
	doc := paintedSculpt()
	doc.Primitives[0].Material = "default"
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if f.Prims[0].Mat != 0 || f.Materials[0].Name != scenesculpt.SculptDefaultMaterialName {
		t.Errorf("primitive 0 uses material %d (%q), want the document's material 0", f.Prims[0].Mat, f.Materials[f.Prims[0].Mat].Name)
	}
}

// TestSculptMaterialErrors checks each material and colour mistake is a *SculptFieldError naming its key.
func TestSculptMaterialErrors(t *testing.T) {
	two := 2.0
	for _, c := range []struct {
		name  string
		edit  func(d *scenesculpt.SculptDoc)
		field string
	}{
		{"unknown material", func(d *scenesculpt.SculptDoc) { d.Primitives[1].Material = "chitin" }, "primitives[1].material"},
		{"duplicate material", func(d *scenesculpt.SculptDoc) { d.Materials[1].Name = "shell" }, "materials[1].name"},
		{"reserved material name", func(d *scenesculpt.SculptDoc) { d.Materials[1].Name = " default " }, "materials[1].name"},
		{"empty material name", func(d *scenesculpt.SculptDoc) { d.Materials[0].Name = " " }, "materials[0].name"},
		{"bad material colour", func(d *scenesculpt.SculptDoc) { d.Materials[0].Color = "#12345" }, "materials[0].color"},
		{"material roughness", func(d *scenesculpt.SculptDoc) { d.Materials[1].Roughness = &two }, "materials[1].roughness"},
		{"clearcoat", func(d *scenesculpt.SculptDoc) { d.Materials[1].Clearcoat = &two }, "materials[1].clearcoat"},
		{"clearcoat roughness", func(d *scenesculpt.SculptDoc) { d.Materials[1].ClearcoatRoughness = &two }, "materials[1].clearcoatRoughness"},
		{"transmission", func(d *scenesculpt.SculptDoc) { d.Materials[1].Transmission = &two }, "materials[1].transmission"},
		{"ior of a solid colour", func(d *scenesculpt.SculptDoc) { d.Materials[1].IOR = &two }, "materials[1].ior"},
		{"ior", func(d *scenesculpt.SculptDoc) { d.Materials[1].Transmission, d.Materials[1].IOR = new(1.0), new(0.5) }, "materials[1].ior"},
		{"colour depth", func(d *scenesculpt.SculptDoc) {
			d.Materials[1].Transmission, d.Materials[1].ColorDepth = new(1.0), new(0.0)
		}, "materials[1].colorDepth"},
		{"double-sided glass", func(d *scenesculpt.SculptDoc) {
			d.Materials[1].Transmission, d.Materials[1].DoubleSided = new(1.0), true
		}, "materials[1].doubleSided"},
		{"sheen colour", func(d *scenesculpt.SculptDoc) { d.Materials[0].Sheen = &scenesculpt.SculptSheen{Color: "white"} }, "materials[0].sheen.color"},
		{"sheen strength", func(d *scenesculpt.SculptDoc) { d.Materials[0].Sheen = &scenesculpt.SculptSheen{Strength: &two} }, "materials[0].sheen.strength"},
		{"sheen roughness", func(d *scenesculpt.SculptDoc) { d.Materials[0].Sheen = &scenesculpt.SculptSheen{Roughness: &two} }, "materials[0].sheen.roughness"},
		{"subsurface amount", func(d *scenesculpt.SculptDoc) { d.Materials[0].Subsurface = &scenesculpt.SculptSubsurface{Amount: 2} }, "materials[0].subsurface.amount"},
		{"subsurface radius", func(d *scenesculpt.SculptDoc) {
			d.Materials[0].Subsurface = &scenesculpt.SculptSubsurface{Amount: 0.2, Radius: -1}
		}, "materials[0].subsurface.radius"},
		{"subsurface colour", func(d *scenesculpt.SculptDoc) {
			d.Materials[0].Subsurface = &scenesculpt.SculptSubsurface{Amount: 0.2, Color: "#12"}
		}, "materials[0].subsurface.color"},
		{"bad primitive colour", func(d *scenesculpt.SculptDoc) { d.Primitives[2].Color = "red" }, "primitives[2].color"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := paintedSculpt()
			c.edit(doc)
			_, err := sceneclothedit2.CompileSculpt(doc, 0)
			var fe *scenesculpt.SculptFieldError
			if !errors.As(err, &fe) || fe.Field != c.field {
				t.Errorf("error = %v, want a field error on %s", err, c.field)
			}
		})
	}
}

// TestSculptGlass checks that glass beside a body keeps its colour in its volume, over the way light goes through the ball or over colorDepth, and leaves the body's colour alone.
func TestSculptGlass(t *testing.T) {
	for _, depth := range []float64{0, 0.05} {
		glass := scenesculpt.SculptMaterial{Name: "glass", Color: "#2f8040", Transmission: new(1.0), IOR: new(1.33)}
		want := 4 * 0.25 / 3 * 1.33 * 1.33 / 1.5
		if depth > 0 {
			glass.ColorDepth = &depth
		}
		sc, _ := paintSculpt(t, &scenesculpt.SculptDoc{
			Version: scenesculpt.SculptVersion, Name: "eye", Resolution: 64, Color: "#e0b090",
			Materials: []scenesculpt.SculptMaterial{glass},
			Groups:    []scenesculpt.SculptGroup{{Name: "ball", Surface: "separate"}},
			Primitives: []scenesculpt.SculptPrimitive{
				{Shape: "sphere", Radius: 0.3},
				{Shape: "sphere", Pos: [3]float64{1, 0, 0}, Radius: 0.25, Material: "glass", Group: "ball"},
			},
		}, 64)
		parts := sc.Built.Drawables[0].Parts
		if len(parts) != 2 {
			t.Fatalf("%d parts, want the body and the glass", len(parts))
		}
		if body := parts[0].Material; body.Transmission != 0 || body.Volume != (scenemodel.MaterialVolume{}) {
			t.Errorf("the body is glass: %+v", body)
		}
		m := parts[1].Material
		if m.Transmission != 1 || m.IOR != 1.33 || m.Roughness > 0.05 || math.Abs(float64(m.Volume.ThicknessFactor)/want-1) > 0.03 {
			t.Errorf("glass: %+v, want light to go through %g", m, want)
		}
		if depth > 0 {
			want = depth
		}
		if left := glassvolume.After(&m, want); math.Abs(float64(left.Y)-0.2159) > 0.01 {
			t.Errorf("%v of the light is left after %g, want the colour", left, want)
		}
		for i, p := range parts[1].Mesh.Positions {
			if c := parts[1].VertexColors; p.X > 0.8 && c != nil && c[i].X < 0.99 {
				t.Fatalf("the glass is painted %v as well", c[i])
			}
		}
	}
}

// TestSculptGlassByName checks that glass a file only names is glass: in a closed shell of its own with the cut that follows it, in its primitive's colour, beside a body that stays whole.
func TestSculptGlassByName(t *testing.T) {
	doc := &scenesculpt.SculptDoc{
		Version: scenesculpt.SculptVersion, Name: "jar", Resolution: 64, Color: "#e0b090",
		Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "sphere", Radius: 0.3},
			{Shape: "sphere", Pos: [3]float64{0.3, 0, 0}, Radius: 0.25, Material: "glass", Color: "#2F8040"},
			{Shape: "sphere", Op: "subtract", Pos: [3]float64{0.3, 0.1, 0}, Radius: 0.2},
			{Shape: "sphere", Pos: [3]float64{-0.3, 0, 0}, Radius: 0.2},
		},
	}
	done, named := sceneglass.Complete(doc)
	if g := done.Primitives[1].Group; g == "" || done.Primitives[2].Group != g || done.Primitives[0].Group != "" || done.Primitives[3].Group != "" || doc.Primitives[1].Group != "" {
		t.Errorf("groups %q", []string{done.Primitives[0].Group, g, done.Primitives[2].Group, done.Primitives[3].Group})
	}
	if !slices.Equal(named, []string{"glass"}) {
		t.Errorf("glass by name: %q", named)
	}
	if again, named := sceneglass.Complete(done); len(named) != 0 || len(again.Groups) != 1 || len(again.Materials) != len(done.Materials) {
		t.Errorf("completing it again gives %d groups and %d materials", len(again.Groups), len(again.Materials))
	}
	sc, _ := paintSculpt(t, doc, 64)
	parts := sc.Built.Drawables[0].Parts
	if len(parts) != 2 {
		t.Fatalf("%d parts, want the body and the glass", len(parts))
	}
	m := parts[1].Material
	if tint := glassvolume.Tint(&m); m.Transmission != 1 || m.BaseColor.X < 0.999 || math.Abs(float64(tint.Y)-0.2159) > 0.01 {
		t.Errorf("glass: %+v", m)
	}
	// The wall is thinner than the ball it is cut from.
	if m.Volume.ThicknessFactor > 0.3 {
		t.Errorf("light goes through %g of a hollow glass", m.Volume.ThicknessFactor)
	}
	plain := &scenesculpt.SculptDoc{Materials: []scenesculpt.SculptMaterial{{Name: "glass", Clearcoat: new(1.0)}}, Primitives: []scenesculpt.SculptPrimitive{{Shape: "sphere", Radius: 1, Material: "glass"}}}
	if done, _ := sceneglass.Complete(plain); done != plain {
		t.Error("a lacquered material named glass was made to transmit light")
	}
}

// TestSculptGlassOnSolid checks that glass by name is glass only where there is something to see through it: the eyes of a head and the visor of a helmet stay what they were, a dome over a figure does not, and a file that says transmission always gets it.
func TestSculptGlassOnSolid(t *testing.T) {
	head := scenesculpt.SculptPrimitive{Shape: "sphere", Radius: 0.3}
	eye := scenesculpt.SculptPrimitive{Shape: "sphere", Pos: [3]float64{0.12, 0.05, 0.26}, Radius: 0.06, Material: "glass", Mirror: new(true)}
	visor := scenesculpt.SculptPrimitive{Shape: "ellipsoid", Pos: [3]float64{0, 0.05, 0.1}, Radii: [3]float64{0.24, 0.14, 0.24}, Material: "glass"}
	dome := scenesculpt.SculptPrimitive{Shape: "sphere", Radius: 0.5, Material: "glass"}
	hollow := scenesculpt.SculptPrimitive{Shape: "sphere", Op: "subtract", Radius: 0.47}
	beside := scenesculpt.SculptPrimitive{Shape: "sphere", Pos: [3]float64{0.6, 0, 0}, Radius: 0.2, Material: "glass"}
	for _, c := range []struct {
		name  string
		glass scenesculpt.SculptMaterial
		prims []scenesculpt.SculptPrimitive
		want  float32
	}{
		{"eyes", scenesculpt.SculptMaterial{Name: "glass", Color: "#e08a1e"}, []scenesculpt.SculptPrimitive{head, eye}, 0},
		{"visor", scenesculpt.SculptMaterial{Name: "glass", Color: "#e08a1e"}, []scenesculpt.SculptPrimitive{head, visor}, 0},
		{"undeclared", scenesculpt.SculptMaterial{Name: "other"}, []scenesculpt.SculptPrimitive{head, eye}, 0},
		{"dome", scenesculpt.SculptMaterial{Name: "glass"}, []scenesculpt.SculptPrimitive{head, dome, hollow}, 1},
		{"beside", scenesculpt.SculptMaterial{Name: "glass"}, []scenesculpt.SculptPrimitive{head, beside}, 1},
		{"said", scenesculpt.SculptMaterial{Name: "glass", Transmission: new(0.9)}, []scenesculpt.SculptPrimitive{head, eye}, 1},
		{"bent", scenesculpt.SculptMaterial{Name: "glass", IOR: new(1.33)}, []scenesculpt.SculptPrimitive{head, eye}, 1},
	} {
		f, err := sceneclothedit2.CompileSculpt(&scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Name: c.name, Resolution: 64, Mirror: "x", Materials: []scenesculpt.SculptMaterial{c.glass}, Primitives: c.prims}, 0)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := f.Materials[f.Prims[1].Mat].Mat.Transmission; got != c.want {
			t.Errorf("%s: transmission %g, want %g", c.name, got, c.want)
		}
		if separate := len(f.Shells) > 0; separate != (c.want > 0) {
			t.Errorf("%s: %d shells", c.name, len(f.Shells))
		}
	}
}

// legSculpt is a two-segment leg and a foot, each primitive bound to its own bone, with a 0.04 m geometric blend and a 0.08 m skin blend.
func legSculpt() *scenesculpt.SculptDoc {
	k0 := 0.0
	blend := 0.08
	return &scenesculpt.SculptDoc{
		Version: 1, Name: "leg", Resolution: 40, Smoothness: 0.04, SkinBlend: &blend,
		Bones: []scenesculpt.SculptBone{
			{Name: "hip", Head: [3]float64{0, 1, 0}, Tail: [3]float64{0, 0.55, 0}},
			{Name: "knee", Parent: "hip", Head: [3]float64{0, 0.55, 0}, Tail: [3]float64{0, 0.1, 0}},
			{Name: "ankle", Parent: "knee", Head: [3]float64{0, 0.1, 0}, Tail: [3]float64{0, 0, 0.15}},
		},
		Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "capsule", A: [3]float64{0, 1, 0}, B: [3]float64{0, 0.55, 0}, Radius: 0.09, RadiusB: 0.07, Bone: "hip"},
			{Shape: "capsule", A: [3]float64{0, 0.55, 0}, B: [3]float64{0, 0.1, 0}, Radius: 0.07, RadiusB: 0.05, Bone: "knee"},
			{Shape: "ellipsoid", Pos: [3]float64{0, 0.05, 0.06}, Radii: [3]float64{0.06, 0.05, 0.12}, Bone: "ankle", K: &k0},
		},
	}
}

// skinSculpt compiles, polygonises, wraps, paints and skins doc the way kiln sculpt does, with toWorld standing in for the mesh modifiers' transform (the vertices are moved by it first).
func skinSculpt(t *testing.T, doc *scenesculpt.SculptDoc, toWorld math3d.Mat4) (*sceneclothedit1.Scene, scenesculpt.SculptSkin) {
	t.Helper()
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range mesh.Positions {
		mesh.Positions[i] = toWorld.TransformPoint(p)
	}
	sc := sceneclothedit2.WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	if _, err := sceneclinic.PaintSculpt(sc, f, toWorld, true); err != nil {
		t.Fatal(err)
	}
	skin, err := scenesubway.SkinSculpt(sc, f, toWorld)
	if err != nil {
		t.Fatal(err)
	}
	return sc, skin
}

// boneWeight returns the weight vertex v of part p gives bone b.
func boneWeight(p *scenemodel.Part, v int, b uint16) float32 {
	w := p.Skin.Weights[v]
	var sum float32
	for k, wk := range [4]float32{w.X, w.Y, w.Z, w.W} {
		if p.Skin.Joints[v][k] == b {
			sum += wk
		}
	}
	return sum
}

// TestSkinSculptWeights checks the automatic weights of a boned sculpt: every vertex has at most four normalised influences, a vertex deep inside one bone's primitive follows that bone alone, vertices in the blend band around the knee follow both the hip and the knee, and skinning twice gives the same weights.
func TestSkinSculptWeights(t *testing.T) {
	sc, skin := skinSculpt(t, legSculpt(), math3d.Mat4Identity())
	d := sc.Built.Drawables[0]
	if d.Skin == nil || len(sc.Built.Skins) != 1 || sc.Built.Skins[0] != d.Skin || len(d.Skin.Joints) != 3 || d.Skin.WorldSpace {
		t.Fatalf("skin = %+v, want one hierarchical 3-joint skin on the drawable and in Built.Skins", d.Skin)
	}
	wantBones := []scenesculpt.SculptBoneInfo{{Name: "hip"}, {Name: "knee", Parent: "hip"}, {Name: "ankle", Parent: "knee"}}
	for i := range wantBones {
		if skin.Bones[i].Name != wantBones[i].Name || skin.Bones[i].Parent != wantBones[i].Parent || skin.Bones[i].InfluencedVertices == 0 {
			t.Errorf("bone %d = %+v, want %+v with influenced vertices", i, skin.Bones[i], wantBones[i])
		}
	}
	if skin.MaxInfluences < 2 || skin.MaxInfluences > 4 {
		t.Errorf("max influences = %d, want 2 to 4", skin.MaxInfluences)
	}
	p := &d.Parts[0]
	if len(p.Skin.Joints) != len(p.Mesh.Positions) || len(p.Skin.Weights) != len(p.Mesh.Positions) {
		t.Fatalf("part skin has %d joints and %d weights for %d vertices", len(p.Skin.Joints), len(p.Skin.Weights), len(p.Mesh.Positions))
	}
	var deepHip, deepKnee, band int
	for v, pos := range p.Mesh.Positions {
		w := p.Skin.Weights[v]
		if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-5 || w.X < 0 || w.Y < 0 || w.Z < 0 || w.W < 0 {
			t.Fatalf("vertex %d weights %v sum to %v", v, w, s)
		}
		for k, wk := range [4]float32{w.X, w.Y, w.Z, w.W} {
			if wk > 0 && int(p.Skin.Joints[v][k]) >= 3 {
				t.Fatalf("vertex %d names joint %d", v, p.Skin.Joints[v][k])
			}
		}
		switch y := pos.Y; {
		case y > 0.8:
			deepHip++
			if hw := boneWeight(p, v, 0); hw < 0.99 {
				t.Errorf("vertex %d at %v deep in the thigh weights the hip %v, want >= 0.99", v, pos, hw)
			}
		case y > 0.25 && y < 0.4:
			deepKnee++
			if kw := boneWeight(p, v, 1); kw < 0.99 {
				t.Errorf("vertex %d at %v deep in the shin weights the knee %v, want >= 0.99", v, pos, kw)
			}
		case math.Abs(float64(y)-0.55) < 0.02:
			if boneWeight(p, v, 0) > 0.05 && boneWeight(p, v, 1) > 0.05 {
				band++
			}
		}
	}
	if deepHip == 0 || deepKnee == 0 || band == 0 {
		t.Errorf("found %d thigh, %d shin and %d knee-band vertices weighting both bones; want some of each", deepHip, deepKnee, band)
	}
	sc2, skin2 := skinSculpt(t, legSculpt(), math3d.Mat4Identity())
	q := &sc2.Built.Drawables[0].Parts[0]
	if !slices.Equal(p.Skin.Joints, q.Skin.Joints) || !slices.Equal(p.Skin.Weights, q.Skin.Weights) || !slices.Equal(skin.Bones, skin2.Bones) {
		t.Error("skin weights differ between runs")
	}
}

// TestSkinSculptHardJointSmoothWeights checks that primitives joined with a hard edge (k = 0) still get weights that blend across the skin blend radius.
func TestSkinSculptHardJointSmoothWeights(t *testing.T) {
	doc := legSculpt()
	doc.Smoothness = 0
	sc, _ := skinSculpt(t, doc, math3d.Mat4Identity())
	p := &sc.Built.Drawables[0].Parts[0]
	mixed := 0
	for v, pos := range p.Mesh.Positions {
		if math.Abs(float64(pos.Y)-0.55) < 0.03 && boneWeight(p, v, 0) > 0.1 && boneWeight(p, v, 1) > 0.1 {
			mixed++
		}
	}
	if mixed == 0 {
		t.Error("no vertex at the hard knee joint weights both the hip and the knee; the skin blend radius should smooth them")
	}
}

// TestSkinSculptBindPose checks that every joint sits at its head moved by the mesh transform, under its parent bone with identity rotation and unit scale, and that each inverse bind matrix times its joint's rest world matrix is the identity, so the skinned mesh rests where it was extracted.
func TestSkinSculptBindPose(t *testing.T) {
	toWorld := math3d.Translate(math3d.Vec3{X: 0.5, Y: -0.2, Z: 1}).Mul(math3d.Scale(math3d.Vec3{X: 2, Y: 2, Z: 2}))
	sc, _ := skinSculpt(t, legSculpt(), toWorld)
	sk := sc.Built.Drawables[0].Skin
	heads := []math3d.Vec3{{Y: 1}, {Y: 0.55}, {Y: 0.1}}
	for i, j := range sk.Joints {
		want := toWorld.TransformPoint(heads[i])
		if got := j.WorldTransform().Pos; got.Sub(want).Len() > 1e-5 {
			t.Errorf("joint %s rests at %v, want %v", j.Name, got, want)
		}
		if j.Local.Rot != math3d.QuatIdentity() || j.Local.Scale != (math3d.Vec3{X: 1, Y: 1, Z: 1}) {
			t.Errorf("joint %s local = %+v, want identity rotation and unit scale", j.Name, j.Local)
		}
		wantParent := sc.Built.Layers["main"]
		if i > 0 {
			wantParent = sk.Joints[i-1]
		}
		if j.Parent() != wantParent {
			t.Errorf("joint %s parent = %v", j.Name, j.Parent())
		}
		m := sk.InverseBind[i].Mul(j.WorldMatrix())
		id := math3d.Mat4Identity()
		for k := range m {
			if math.Abs(float64(m[k]-id[k])) > 1e-5 {
				t.Fatalf("joint %s: IBM x rest = %v, want the identity", j.Name, m)
			}
		}
	}
}

// TestSkinSculptEnvelopeAndMirror checks that a primitive without a bone takes its weights from the bones' segments, a sculpt whose primitives bind no bone at all is weighted entirely that way, and a mirrored primitive's reflection follows its mirrorBone.
func TestSkinSculptEnvelopeAndMirror(t *testing.T) {
	doc := &scenesculpt.SculptDoc{
		Version: 1, Name: "crab", Resolution: 32, Smoothness: 0.05, Mirror: "x",
		Bones: []scenesculpt.SculptBone{
			{Name: "body", Head: [3]float64{0, 0.3, 0}, Tail: [3]float64{0, 0.5, 0}},
			{Name: "claw.L", Parent: "body", Head: [3]float64{0.2, 0.3, 0}, Tail: [3]float64{0.5, 0.3, 0}},
			{Name: "claw.R", Parent: "body", Head: [3]float64{-0.2, 0.3, 0}, Tail: [3]float64{-0.5, 0.3, 0}},
		},
		Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "sphere", Pos: [3]float64{0, 0.35, 0}, Radius: 0.2},
			{Shape: "capsule", A: [3]float64{0.2, 0.3, 0}, B: [3]float64{0.5, 0.3, 0}, Radius: 0.06, Bone: "claw.L", MirrorBone: "claw.R"},
		},
	}
	sc, skin := skinSculpt(t, doc, math3d.Mat4Identity())
	p := &sc.Built.Drawables[0].Parts[0]
	var leftTip, rightTip, body bool
	for v, pos := range p.Mesh.Positions {
		switch {
		case pos.X > 0.42:
			leftTip = true
			if w := boneWeight(p, v, 1); w < 0.99 {
				t.Errorf("vertex %d at %v on the left claw weights claw.L %v", v, pos, w)
			}
		case pos.X < -0.42:
			rightTip = true
			if w := boneWeight(p, v, 2); w < 0.99 {
				t.Errorf("vertex %d at %v on the mirrored claw weights claw.R %v", v, pos, w)
			}
		case math.Abs(float64(pos.X)) < 0.06 && pos.Y > 0.5:
			// The unbound body sphere's top is nearest the body bone's segment.
			body = true
			if w := boneWeight(p, v, 0); w < 0.5 {
				t.Errorf("vertex %d at %v on the unbound body weights body %v", v, pos, w)
			}
		}
	}
	if !leftTip || !rightTip || !body || skin.Bones[2].InfluencedVertices == 0 {
		t.Errorf("found left tip %v, right tip %v, body top %v, claw.R vertices %d", leftTip, rightTip, body, skin.Bones[2].InfluencedVertices)
	}

	// With no bone on any primitive, every weight comes from the envelope and still sums to 1.
	doc.Primitives[1].Bone, doc.Primitives[1].MirrorBone = "", ""
	sc, skin = skinSculpt(t, doc, math3d.Mat4Identity())
	p = &sc.Built.Drawables[0].Parts[0]
	for v := range p.Mesh.Positions {
		w := p.Skin.Weights[v]
		if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-5 {
			t.Fatalf("envelope vertex %d weights sum to %v", v, s)
		}
	}
	for _, b := range skin.Bones {
		if b.InfluencedVertices == 0 {
			t.Errorf("bone %s influences no vertex under envelope weights", b.Name)
		}
	}
}

// TestSkinSculptBoundCutTakesWeight checks that a subtract bound to a bone owns the surface it cuts in the weight fold whether or not it paints: the cavity wall follows the cut's bone, and adding a color to the cut, which only paints, leaves every weight unchanged.
func TestSkinSculptBoundCutTakesWeight(t *testing.T) {
	cavity := func(color string) *scenesculpt.SculptDoc {
		return &scenesculpt.SculptDoc{
			Version: 1, Name: "cav", Resolution: 32, Smoothness: 0.04,
			Bones: []scenesculpt.SculptBone{
				{Name: "body", Head: [3]float64{0, 0, 0}, Tail: [3]float64{0, 0.3, 0}},
				{Name: "mouth", Parent: "body", Head: [3]float64{0, 0.1, 0.2}, Tail: [3]float64{0, 0.1, 0.35}},
			},
			Primitives: []scenesculpt.SculptPrimitive{
				{Shape: "sphere", Pos: [3]float64{0, 0.15, 0}, Radius: 0.25, Bone: "body"},
				{Shape: "sphere", Op: "subtract", Pos: [3]float64{0, 0.1, 0.25}, Radius: 0.1, Bone: "mouth", Color: color},
			},
		}
	}
	sc, skin := skinSculpt(t, cavity(""), math3d.Mat4Identity())
	if skin.Bones[1].InfluencedVertices == 0 {
		t.Fatalf("bones = %+v: the uncoloured cut bound to mouth gave it no vertex", skin.Bones)
	}
	p := &sc.Built.Drawables[0].Parts[0]
	wall := 0
	for v, pos := range p.Mesh.Positions {
		// Vertices on the cavity wall lie on the cutting sphere, well inside the body sphere.
		dc := math.Sqrt(float64(pos.X*pos.X + (pos.Y-0.1)*(pos.Y-0.1) + (pos.Z-0.25)*(pos.Z-0.25)))
		if math.Abs(dc-0.1) < 0.01 && pos.Z < 0.18 {
			wall++
			if w := boneWeight(p, v, 1); w < 0.9 {
				t.Errorf("cavity wall vertex %d at %v weights mouth %v, want >= 0.9", v, pos, w)
			}
		}
	}
	if wall == 0 {
		t.Fatal("found no cavity wall vertex")
	}
	plain, err := sceneclothedit2.CompileSculpt(cavity(""), 0)
	if err != nil {
		t.Fatal(err)
	}
	colored, err := sceneclothedit2.CompileSculpt(cavity("#ff0000"), 0)
	if err != nil {
		t.Fatal(err)
	}
	sp, sc2 := scenesubway.NewSculptWeightScratch(plain), scenesubway.NewSculptWeightScratch(colored)
	for _, pos := range p.Mesh.Positions {
		x, y, z := float64(pos.X), float64(pos.Y), float64(pos.Z)
		j1, w1 := plain.BoneWeights(x, y, z, sp)
		j2, w2 := colored.BoneWeights(x, y, z, sc2)
		if j1 != j2 || w1 != w2 {
			t.Fatalf("at %v the uncoloured cut weights %v %v, the coloured one %v %v; color must not change weights", pos, j1, w1, j2, w2)
		}
	}
}

// TestSculptBoneErrors checks each skeleton mistake is a *SculptFieldError naming its key.
func TestSculptBoneErrors(t *testing.T) {
	zero := 0.0
	for _, c := range []struct {
		name  string
		edit  func(d *scenesculpt.SculptDoc)
		field string
	}{
		{"unknown bone", func(d *scenesculpt.SculptDoc) { d.Primitives[1].Bone = "shin" }, "primitives[1].bone"},
		{"parent after child", func(d *scenesculpt.SculptDoc) { d.Bones[1].Parent = "ankle" }, "bones[1].parent"},
		{"duplicate bone", func(d *scenesculpt.SculptDoc) { d.Bones[2].Name = "hip" }, "bones[2].name"},
		{"empty bone name", func(d *scenesculpt.SculptDoc) { d.Bones[0].Name = " " }, "bones[0].name"},
		{"slash in bone name", func(d *scenesculpt.SculptDoc) { d.Bones[0].Name = "leg/hip" }, "bones[0].name"},
		{"hash in bone name", func(d *scenesculpt.SculptDoc) { d.Bones[0].Name = "#0" }, "bones[0].name"},
		{"bone named like the mesh", func(d *scenesculpt.SculptDoc) { d.Bones[0].Name = "leg" }, "bones[0].name"},
		{"bone named like the root", func(d *scenesculpt.SculptDoc) { d.Bones[0].Name = "main" }, "bones[0].name"},
		{"zero-length bone", func(d *scenesculpt.SculptDoc) { d.Bones[2].Tail = d.Bones[2].Head }, "bones[2].tail"},
		{"nan head", func(d *scenesculpt.SculptDoc) { d.Bones[1].Head[0] = math.NaN() }, "bones[1].head"},
		{"too many bones", func(d *scenesculpt.SculptDoc) {
			for i := len(d.Bones); i <= 128; i++ {
				d.Bones = append(d.Bones, scenesculpt.SculptBone{Name: "b" + strings.Repeat("x", i), Head: [3]float64{0, 0, 0}, Tail: [3]float64{0, 1, 0}})
			}
		}, "bones"},
		{"mirrorBone without mirror", func(d *scenesculpt.SculptDoc) { d.Primitives[0].MirrorBone = "knee" }, "primitives[0].mirrorBone"},
		{"bone without bones", func(d *scenesculpt.SculptDoc) { d.Bones = nil }, "primitives[0].bone"},
		{"skinBlend", func(d *scenesculpt.SculptDoc) { d.SkinBlend = &zero }, "skinBlend"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := legSculpt()
			c.edit(doc)
			_, err := sceneclothedit2.CompileSculpt(doc, 0)
			var fe *scenesculpt.SculptFieldError
			if !errors.As(err, &fe) || fe.Field != c.field {
				t.Errorf("error = %v, want a field error on %s", err, c.field)
			}
		})
	}
}
