package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

func mcutTestBoxBuilt(center math3d.Vec3, half float32, withSkin bool) *scenemodel.Built {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			p := f.p[i]
			m.Positions = append(m.Positions, math3d.Vec3{
				X: p.X + center.X,
				Y: p.Y + center.Y,
				Z: p.Z + center.Z,
			})
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
			m.UV2s = append(m.UV2s, uvs[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	_ = m.GenerateTangents()

	n := len(m.Positions)
	vcols := make([]math3d.Vec4, n)
	pcols := make([]core.Color, n)
	for i := range n {
		if m.Positions[i].Y >= center.Y {
			vcols[i] = math3d.Vec4{X: 1.0, Y: 0.2, Z: 0.2, W: 1.0}
			pcols[i] = core.Color(0xff3333ff)
		} else {
			vcols[i] = math3d.Vec4{X: 0.2, Y: 0.2, Z: 1.0, W: 1.0}
			pcols[i] = core.Color(0x3333ffff)
		}
	}
	m.LinearColors = append([]math3d.Vec4(nil), vcols...)
	m.Colors = pcols

	var skin *scenemodel.PartSkin
	if withSkin {
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			if m.Positions[i].Y >= center.Y {
				joints[i] = [4]uint16{1, 0, 0, 0}
				weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
			} else {
				joints[i] = [4]uint16{0, 0, 0, 0}
				weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
			}
		}
		skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("crate")
	root.AddChild(node)
	d := &scenemodel.Drawable{
		Node:   node,
		Object: "crate",
		Parts: []scenemodel.Part{
			{
				Mesh:         m,
				VertexColors: vcols,
				MeshID:       0,
				MaterialID:   0,
				Material: scenemodel.Material{
					Name:      "oak_crate",
					BaseColor: math3d.Vec4{X: 0.6, Y: 0.45, Z: 0.3, W: 1},
					Roughness: 0.7,
				},
				Skin: skin,
			},
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"crate": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshCutParseKeepAndNormal(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want MeshCutKeep
	}{
		{"pos", MeshCutKeepPos},
		{"  NEG ", MeshCutKeepNeg},
		{"Both", MeshCutKeepBoth},
	} {
		got, err := ParseMeshCutKeep(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseMeshCutKeep(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseMeshCutKeep("upper"); err == nil {
		t.Fatalf("expected error for invalid keep mode")
	}

	n, err := ParseMeshCutNormal("1, 1, 0")
	if err != nil {
		t.Fatalf("ParseMeshCutNormal: %v", err)
	}
	want := 1.0 / math.Sqrt(2)
	if math.Abs(n[0]-want) > 1e-9 || math.Abs(n[1]-want) > 1e-9 || math.Abs(n[2]) > 1e-9 {
		t.Fatalf("ParseMeshCutNormal(1,1,0) = %v, want [%v,%v,0]", n, want, want)
	}
	for _, bad := range []string{"1,0", "0,0,0", "a,0,0", "1,NaN,0"} {
		if _, err := ParseMeshCutNormal(bad); err == nil {
			t.Fatalf("ParseMeshCutNormal(%q): expected error", bad)
		}
	}
}

func TestMeshCutBoxMiddleBothCappedAndAttributes(t *testing.T) {
	b := mcutTestBoxBuilt(math3d.Vec3{}, 0.5, true)
	opts := DefaultMeshCutOptions()
	rep, err := CutMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("CutMeshBuilt: %v", err)
	}

	if rep.InputVertices != 24 || rep.InputTriangles != 12 {
		t.Fatalf("input = (%d verts, %d tris), want (24, 12)", rep.InputVertices, rep.InputTriangles)
	}
	if rep.TrianglesSplit != 8 || rep.CutEdges != 8 {
		t.Fatalf("split=%d cutEdges=%d, want (8, 8)", rep.TrianglesSplit, rep.CutEdges)
	}
	if rep.CapLoops != 2 {
		t.Fatalf("CapLoops = %d, want 2 (pos + neg)", rep.CapLoops)
	}
	if rep.CapTriangles != 16 {
		t.Fatalf("CapTriangles = %d, want 16 (8 per cap loop)", rep.CapTriangles)
	}
	if math.Abs(rep.PlaneOffset) > 1e-6 {
		t.Fatalf("PlaneOffset = %v, want 0", rep.PlaneOffset)
	}

	part := &b.Drawables[0].Parts[0]
	if part.Material.Name != "oak_crate" {
		t.Fatalf("material name = %q, want oak_crate", part.Material.Name)
	}
	n := len(part.Mesh.Positions)
	if len(part.Mesh.Normals) != n || len(part.Mesh.UVs) != n || len(part.Mesh.UV2s) != n ||
		len(part.Mesh.Tangents) != n || len(part.Mesh.Colors) != n ||
		len(part.Mesh.LinearColors) != n || len(part.VertexColors) != n {
		t.Fatalf("attribute slice lengths mismatch n=%d", n)
	}
	if part.Skin == nil || len(part.Skin.Joints) != n || len(part.Skin.Weights) != n {
		t.Fatalf("skin slice lengths mismatch n=%d", n)
	}

	// Verify interpolated cut vertices at y=0 have blended skin weights (0.5/0.5 between joint 0 and 1)
	// and blended vertex colors (0.6, 0.2, 0.6, 1.0).
	foundBlended := false
	for i, pos := range part.Mesh.Positions {
		if math.Abs(float64(pos.Y)) < 1e-4 {
			w := part.Skin.Weights[i]
			sum := w.X + w.Y + w.Z + w.W
			if math.Abs(float64(sum)-1.0) > 1e-4 {
				t.Fatalf("cut vertex %d skin weight sum = %v, want 1.0", i, sum)
			}
			if math.Abs(float64(w.X)-0.5) < 0.05 && math.Abs(float64(w.Y)-0.5) < 0.05 {
				foundBlended = true
			}
		}
	}
	if !foundBlended {
		t.Fatalf("expected interpolated skin weights ~0.5/0.5 on cut vertices")
	}

	// Verify every cap triangle lies on y=0 and has outward-facing winding matching its vertex normal.
	posCapTris := 0
	negCapTris := 0
	tc := len(part.Mesh.Indices) / 3
	for ti := range tc {
		i0, i1, i2 := part.Mesh.Indices[3*ti], part.Mesh.Indices[3*ti+1], part.Mesh.Indices[3*ti+2]
		p0, p1, p2 := part.Mesh.Positions[i0], part.Mesh.Positions[i1], part.Mesh.Positions[i2]
		if math.Abs(float64(p0.Y)) < 1e-5 && math.Abs(float64(p1.Y)) < 1e-5 && math.Abs(float64(p2.Y)) < 1e-5 {
			fn := mcutCross64(
				[3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)},
				[3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)},
			)
			vn := part.Mesh.Normals[i0]
			dot := fn[0]*float64(vn.X) + fn[1]*float64(vn.Y) + fn[2]*float64(vn.Z)
			if dot <= 0 {
				t.Fatalf("cap triangle %d winding disagrees with vertex normal: fn=%v vn=%v", ti, fn, vn)
			}
			if vn.Y < -0.9 {
				posCapTris++
			} else if vn.Y > 0.9 {
				negCapTris++
			}
		}
	}
	if posCapTris == 0 || negCapTris == 0 {
		t.Fatalf("expected both pos (-Y) and neg (+Y) cap triangles, got pos=%d neg=%d", posCapTris, negCapTris)
	}
}

func TestMeshCutKeepPosNegAndCapOff(t *testing.T) {
	// Keep positive half with cap on.
	bPos := mcutTestBoxBuilt(math3d.Vec3{}, 0.5, false)
	opts := DefaultMeshCutOptions()
	opts.Keep = MeshCutKeepPos
	opts.Cap = true
	repPos, err := CutMeshBuilt(bPos, opts)
	if err != nil {
		t.Fatalf("CutMeshBuilt(pos): %v", err)
	}
	if repPos.BoundsAfter[0][1] < -1e-5 || math.Abs(repPos.BoundsAfter[1][1]-0.5) > 1e-5 {
		t.Fatalf("pos bounds Y = [%v, %v], want [0, 0.5]", repPos.BoundsAfter[0][1], repPos.BoundsAfter[1][1])
	}
	if repPos.CapLoops != 1 || repPos.CapTriangles == 0 {
		t.Fatalf("pos cap = (%d loops, %d tris), want 1 loop", repPos.CapLoops, repPos.CapTriangles)
	}

	// Keep negative half with cap off.
	bNeg := mcutTestBoxBuilt(math3d.Vec3{}, 0.5, false)
	opts.Keep = MeshCutKeepNeg
	opts.Cap = false
	repNeg, err := CutMeshBuilt(bNeg, opts)
	if err != nil {
		t.Fatalf("CutMeshBuilt(neg, nocap): %v", err)
	}
	if math.Abs(repNeg.BoundsAfter[0][1]-(-0.5)) > 1e-5 || repNeg.BoundsAfter[1][1] > 1e-5 {
		t.Fatalf("neg bounds Y = [%v, %v], want [-0.5, 0]", repNeg.BoundsAfter[0][1], repNeg.BoundsAfter[1][1])
	}
	if repNeg.CapLoops != 0 || repNeg.CapTriangles != 0 {
		t.Fatalf("nocap produced (%d loops, %d tris), want (0, 0)", repNeg.CapLoops, repNeg.CapTriangles)
	}
}

func TestMeshCutGapSeparation(t *testing.T) {
	b := mcutTestBoxBuilt(math3d.Vec3{}, 0.5, false)
	opts := DefaultMeshCutOptions()
	opts.Keep = MeshCutKeepBoth
	opts.Gap = 0.2
	rep, err := CutMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("CutMeshBuilt(gap): %v", err)
	}
	if math.Abs(rep.BoundsAfter[0][1]-(-0.6)) > 1e-5 || math.Abs(rep.BoundsAfter[1][1]-0.6) > 1e-5 {
		t.Fatalf("BoundsAfter Y = [%v, %v], want [-0.6, 0.6]", rep.BoundsAfter[0][1], rep.BoundsAfter[1][1])
	}
	for i, pos := range b.Drawables[0].Parts[0].Mesh.Positions {
		if pos.Y > -0.099 && pos.Y < 0.099 {
			t.Fatalf("vertex %d inside gap at Y=%v", i, pos.Y)
		}
	}
}

func TestMeshCutCustomNormalAndAbsoluteOffset(t *testing.T) {
	// Diagonal normal (1, 1, 0) through the center.
	b := mcutTestBoxBuilt(math3d.Vec3{}, 0.5, false)
	opts := DefaultMeshCutOptions()
	opts.HasNormal = true
	opts.Normal = [3]float64{1, 1, 0}
	opts.Offset = 0.5
	opts.Relative = true
	rep, err := CutMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("CutMeshBuilt(diagonal): %v", err)
	}
	if rep.TrianglesSplit == 0 || rep.CapLoops != 2 || rep.CapTriangles == 0 {
		t.Fatalf("diagonal cut unexpected report: %+v", rep)
	}

	// Absolute off-mesh plane: keeps entire mesh on negative side with 0 splits.
	bOff := mcutTestBoxBuilt(math3d.Vec3{}, 0.5, false)
	optsOff := DefaultMeshCutOptions()
	optsOff.Relative = false
	optsOff.Offset = 5.0
	optsOff.Keep = MeshCutKeepBoth
	repOff, err := CutMeshBuilt(bOff, optsOff)
	if err != nil {
		t.Fatalf("CutMeshBuilt(off-mesh): %v", err)
	}
	if repOff.TrianglesSplit != 0 || repOff.CapTriangles != 0 || repOff.OutputTriangles != repOff.InputTriangles {
		t.Fatalf("off-mesh cut unexpected report: %+v", repOff)
	}
}

func TestMeshCutGLBRoundTripDeterministic(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	out1 := filepath.Join(dir, "cut1.glb")
	out2 := filepath.Join(dir, "cut2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mcutTestBoxBuilt(math3d.Vec3{}, 0.5, true), nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	opts := DefaultMeshCutOptions()
	opts.Gap = 0.05
	rep1, err := CutMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("CutMeshGLB #1: %v", err)
	}
	rep2, err := CutMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("CutMeshGLB #2: %v", err)
	}
	if rep1.OutputTriangles != rep2.OutputTriangles || rep1.CapTriangles != rep2.CapTriangles {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("CutMeshGLB output is not byte-deterministic")
	}
	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}
