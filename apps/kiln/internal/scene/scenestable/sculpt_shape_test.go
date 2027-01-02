package scenestable

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestMorphSculptPosesDrawable checks MorphSculpt gives the sculpt's drawable its shapes as named morph targets, so a weight set on the drawable, as a morph.<name> track sets it, moves the mesh by the target.
func TestMorphSculptPosesDrawable(t *testing.T) {
	data := []byte("version: 1\nresolution: 16\nprimitives:\n  - {name: head, shape: sphere, radius: 0.1}\nshapes:\n  - {name: puff, primitives: {head: {radius: 0.12}}}\n")
	doc, ds := sceneparams.ParseSculpt("puff.sculpt.yaml", data)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	shapes, err := CompileSculptShapes(doc, 0, f)
	if err != nil {
		t.Fatal(err)
	}
	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc := sceneclothedit2.WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	m, err := MorphSculpt(sc, f, shapes, math3d.Mat4Identity(), data)
	if err != nil {
		t.Fatal(err)
	}
	d := sc.Built.Drawables[0]
	if got := d.MorphTargetNames(); !slices.Equal(got, []string{"puff"}) {
		t.Fatalf("drawable morph targets %q, want [puff]", got)
	}
	if err := d.SetMorphWeights([]float32{1}); err != nil {
		t.Fatal(err)
	}
	posed, _ := d.PosedMesh(0)
	moved := 0
	for v, p := range mesh.Positions {
		want := p.Add(m.Targets[0][0].Positions[v])
		if posed.Positions[v].Sub(want).Len() > 1e-6 {
			t.Fatalf("vertex %d posed at %v, want %v", v, posed.Positions[v], want)
		}
		if posed.Positions[v] != p {
			moved++
		}
	}
	if moved == 0 {
		t.Fatal("the puff shape at weight 1 moves no vertex")
	}
}

// TestCoverSculptShape checks a shape that swells a covered body carries the same plates out with it, though the body it makes would take more of them.
func TestCoverSculptShape(t *testing.T) {
	doc, ds := sceneparams.ParseSculpt("scales.sculpt.yaml", []byte("version: 1\nresolution: 48\nprimitives:\n  - {name: body, shape: sphere, radius: 0.1}\n  - {name: scales, shape: panel, thickness: 0.01, k: 0, cover: {on: body, size: 0.06}}\nshapes:\n  - {name: puff, primitives: {body: {radius: 0.16}}}\n"))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	shapes, err := CompileSculptShapes(doc, 0, f)
	if err != nil {
		t.Fatal(err)
	}
	g := shapes[0].Field
	if len(g.Prims) != len(f.Prims) || len(f.Prims) < 10 {
		t.Fatalf("the shape has %d primitives, the sculpt %d", len(g.Prims), len(f.Prims))
	}
	for i := 1; i < len(f.Prims); i++ {
		a, b := scenesculpt.PlateFace(&f.Prims[i]), scenesculpt.PlateFace(&g.Prims[i])
		if scale := scenesculpt.Norm3(b) / scenesculpt.Norm3(a); scale < 1.4 || scale > 1.65 {
			t.Errorf("%s goes from %v to %v, want about 1.6 times as far out", f.Paths[i], a, b)
		}
	}
}
