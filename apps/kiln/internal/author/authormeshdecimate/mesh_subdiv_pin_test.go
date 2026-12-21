package authormeshdecimate

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// subdivOpenQuad is a 2x2 open quad in the XZ plane facing +Y whose normals all lean toward +Z, so recomputed normals differ from the input ones.
func subdivOpenQuad() render3d.Mesh {
	lean := math3d.Vec3{Y: 0.6, Z: 0.8}
	return render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1, Z: -1}, {X: 1, Z: -1}, {X: 1, Z: 1}, {X: -1, Z: 1}},
		Normals:   []math3d.Vec3{lean, lean, lean, lean},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 2, 1, 0, 3, 2},
	}
}

func TestSubdivPinBoundariesKeepsBorder(t *testing.T) {
	for _, scheme := range []SubdivScheme{SubdivLoop, SubdivCatmull} {
		t.Run(string(scheme), func(t *testing.T) {
			pinned, rep, err := SubdivMesh(subdivOpenQuad(), SubdivOptions{Scheme: scheme, Levels: 2, CreaseAngleDeg: 180, PinBoundaries: true})
			if err != nil {
				t.Fatal(err)
			}
			if !rep.PinBoundaries {
				t.Fatalf("report does not record pinned boundaries: %+v", rep)
			}
			if b := rep.Bounds; math.Abs(b.Min[0]+1) > 1e-6 || math.Abs(b.Max[0]-1) > 1e-6 || math.Abs(b.Min[2]+1) > 1e-6 || math.Abs(b.Max[2]-1) > 1e-6 {
				t.Fatalf("pinned bounds %v..%v, want the input's [-1, 1] square", b.Min, b.Max)
			}
			for i := range 4 {
				if p, want := pinned.Positions[i], subdivOpenQuad().Positions[i]; p != want {
					t.Fatalf("pinned corner %d moved to %v, want %v", i, p, want)
				}
			}

			free, _, err := SubdivMesh(subdivOpenQuad(), SubdivOptions{Scheme: scheme, Levels: 2, CreaseAngleDeg: 180})
			if err != nil {
				t.Fatal(err)
			}
			if free.Positions[0] == subdivOpenQuad().Positions[0] && scheme == SubdivLoop {
				t.Fatalf("unpinned loop corner stayed at %v; the test no longer tells pinned from free borders", free.Positions[0])
			}
		})
	}
}

func TestSubdivKeepNormalsInterpolatesInput(t *testing.T) {
	kept, rep, err := SubdivMesh(subdivOpenQuad(), SubdivOptions{Scheme: SubdivSimple, Levels: 1, CreaseAngleDeg: 180, KeepNormals: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.KeepNormals || len(kept.Normals) != len(kept.Positions) {
		t.Fatalf("report %+v, %d normals for %d vertices", rep, len(kept.Normals), len(kept.Positions))
	}
	for i, n := range kept.Normals {
		if math.Abs(float64(n.Y)-0.6) > 1e-5 || math.Abs(float64(n.Z)-0.8) > 1e-5 {
			t.Fatalf("normal %d = %v, want the input's (0, 0.6, 0.8)", i, n)
		}
	}

	recomputed, _, err := SubdivMesh(subdivOpenQuad(), SubdivOptions{Scheme: SubdivSimple, Levels: 1, CreaseAngleDeg: 180})
	if err != nil {
		t.Fatal(err)
	}
	if n := recomputed.Normals[0]; math.Abs(float64(n.Y)-1) > 1e-5 {
		t.Fatalf("recomputed normal %v, want +Y", n)
	}
}
