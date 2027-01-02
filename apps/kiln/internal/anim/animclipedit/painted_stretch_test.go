package animclipedit

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// paintedStrip is a strip 1 m tall whose upper half is the colour top and follows the joint Arm, which its clip lifts by up; the lower half is red and follows Body.
func paintedStrip(top math3d.Vec4, up float32) *gltf.Document {
	p := gltf.Primitive{Mode: gltf.ModeTriangles, Material: -1}
	for r := range 11 {
		for c := range 2 {
			p.Positions = append(p.Positions, math3d.Vec3{X: float32(c) * 0.5, Y: float32(r) / 10})
			col, j := math3d.Vec4{X: 1, W: 1}, uint16(0)
			if r > 5 {
				col, j = top, 1
			}
			p.Colors0 = append(p.Colors0, col)
			p.Joints0 = append(p.Joints0, [4]uint16{j})
			p.Weights0 = append(p.Weights0, math3d.Vec4{X: 1})
		}
		if r > 0 {
			a := uint32(2*r - 2)
			p.Indices = append(p.Indices, a, a+1, a+2, a+1, a+3, a+2)
		}
	}
	one := math3d.Vec3{X: 1, Y: 1, Z: 1}
	still := math3d.Quat{W: 1}
	return &gltf.Document{
		Nodes: []gltf.Node{
			{Name: "Strip", Parent: -1, Mesh: 0, Skin: 0, Camera: -1, Light: -1, Scale: one, Rotation: still},
			{Name: "Body", Parent: -1, Mesh: -1, Skin: -1, Camera: -1, Light: -1, Scale: one, Rotation: still},
			{Name: "Arm", Parent: -1, Mesh: -1, Skin: -1, Camera: -1, Light: -1, Scale: one, Rotation: still},
		},
		Meshes: []gltf.Mesh{{Primitives: []gltf.Primitive{p}}},
		Skins:  []gltf.Skin{{Joints: []int{1, 2}, Skeleton: -1, InverseBindMatrices: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()}}},
		Animations: []gltf.Animation{{Name: "lift", Duration: 1, Channels: []gltf.AnimationChannel{{
			TargetNode: 2, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: []float32{0, 1}, Values: []float32{0, 0, 0, 0, up, 0}, Stride: 3,
		}}}},
	}
}

func TestFindPaintedStretch(t *testing.T) {
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	got, ok, err := FindPaintedStretch(paintedStrip(white, 0.3))
	if err != nil || !ok {
		t.Fatalf("a stripe's edge pulled to 4 times its length: %v, %v", ok, err)
	}
	if got.Clip != "lift" || got.Edges != 2 || math.Abs(got.Ratio-4) > 0.01 || got.Time != 1 || math.Abs(got.At[1]-0.55) > 1e-3 || math.Abs(got.Posed[1]-0.7) > 1e-3 || !slices.Equal(got.Bones, []string{"Body", "Arm"}) {
		t.Errorf("got %+v, want 2 edges, the worst 4 times as long at 1 s at 0.55 m between Body and Arm", got)
	}
	if got, ok, err := FindPaintedStretch(paintedStrip(white, 0.05)); ok || err != nil {
		t.Errorf("an edge half as long again: %+v, %v", got, err)
	}
	if got, ok, err := FindPaintedStretch(paintedStrip(math3d.Vec4{X: 0.9, W: 1}, 0.3)); ok || err != nil {
		t.Errorf("nearly one colour: %+v, %v", got, err)
	}
	furry := paintedStrip(white, 0.3)
	coat := furry.Meshes[0].Primitives[0]
	coat.Material = 0
	furry.Materials = []gltf.Material{{Name: furcoat.PartName}}
	furry.Meshes[0].Primitives = append(furry.Meshes[0].Primitives, coat)
	if got, ok, err := FindPaintedStretch(furry); ok || err != nil {
		t.Errorf("a stripe under fur: %+v, %v", got, err)
	}
	// A sheet of one colour on either side follows the strip's lift.
	covered := paintedStrip(white, 0.3)
	for _, z := range []float32{-0.02, 0.02} {
		sheet := covered.Meshes[0].Primitives[0]
		sheet.Positions, sheet.Colors0 = nil, nil
		for _, p := range covered.Meshes[0].Primitives[0].Positions {
			sheet.Positions = append(sheet.Positions, math3d.Vec3{X: 4*p.X - 1, Y: p.Y, Z: z})
		}
		covered.Meshes[0].Primitives = append(covered.Meshes[0].Primitives, sheet)
	}
	if got, ok, err := FindPaintedStretch(covered); ok || err != nil {
		t.Errorf("a stripe between two sheets: %+v, %v", got, err)
	}
	still := paintedStrip(white, 0.3)
	still.Animations = nil
	if got, ok, err := FindPaintedStretch(still); ok || err != nil {
		t.Errorf("a model with no clips: %+v, %v", got, err)
	}
}
