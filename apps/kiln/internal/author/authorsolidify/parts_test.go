package authorsolidify

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// twoMaterialCube is a cube of half size h as two parts: its sides and bottom, red and moved by joint 1, and its top, without vertex colours, its UVs 10 along and moved by joint 2. With topFirst the top is the first part.
func twoMaterialCube(h float32, topFirst bool) (b *scenemodel.Built, rest, top int) {
	part := func(id uint32, joint uint16, keep func(f cubeFace) bool) scenemodel.Part {
		p := scenemodel.Part{Mesh: profileTestCube(h, keep), MaterialID: id, Skin: &scenemodel.PartSkin{}}
		for range p.Mesh.Positions {
			p.Skin.Joints = append(p.Skin.Joints, [4]uint16{joint})
			p.Skin.Weights = append(p.Skin.Weights, math3d.Vec4{X: 1})
		}
		return p
	}
	sides := part(7, 1, func(f cubeFace) bool { return f.n.Z <= 0 })
	for range sides.Mesh.Positions {
		sides.VertexColors = append(sides.VertexColors, math3d.Vec4{X: 1, W: 1})
	}
	lid := part(9, 2, func(f cubeFace) bool { return f.n.Z > 0 })
	for i := range lid.Mesh.UVs {
		lid.Mesh.UVs[i].X += 10
	}
	if topFirst {
		return cubeBuilt(lid, sides), 1, 0
	}
	return cubeBuilt(sides, lid), 0, 1
}

func builtMeshes(b *scenemodel.Built) []render3d.Mesh {
	var out []render3d.Mesh
	for _, p := range b.Drawables[0].Parts {
		out = append(out, p.Mesh)
	}
	return out
}

func TestBevelTreatsEdgesBetweenMaterialsAsInnerEdges(t *testing.T) {
	const h, w = 1.0, 0.2
	for _, opts := range []BevelOptions{
		{Width: w, Segments: 1, AngleDeg: 30},
		{Width: w, Segments: 3, AngleDeg: 30, WeightedNormals: true},
		{Width: w, Segments: 4, AngleDeg: 30, Profile: BevelProfile{Kind: BevelProfileSuperellipse, Shape: 0.7}},
		{Width: w, Segments: 3, AngleDeg: 30, Affect: BevelAffectVertices},
		{Width: w, Segments: 2, AngleDeg: 30, Solidify: 0.5, Offset: -1, FillRim: true},
	} {
		whole := cubeBuilt(scenemodel.Part{Mesh: profileTestCube(h, nil)})
		want, err := BevelBuilt(whole, opts)
		if err != nil {
			t.Fatal(err)
		}
		for _, topFirst := range []bool{false, true} {
			b, rest, top := twoMaterialCube(h, topFirst)
			got, err := BevelBuilt(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			if got.Parts != 2 || got.BeveledEdges != want.BeveledEdges || got.BeveledVertices != want.BeveledVertices || got.RimQuads != want.RimQuads || got.After.Triangles != want.After.Triangles {
				t.Errorf("%+v: two materials give %+v, one gives %+v", opts, got, want)
			}
			if bd, nm := openEdges(builtMeshes(b)...); bd != 0 || nm != 0 {
				t.Errorf("%+v: %d open and %d non-manifold edges", opts, bd, nm)
			}
			if a, b := signedVolume(builtMeshes(b)...), signedVolume(builtMeshes(whole)...); math.Abs(a-b) > 1e-5 {
				t.Errorf("%+v: volume %.6f, want %.6f", opts, a, b)
			}
			// The sides cover more than the top, so the new faces between them are the sides'.
			checkTwoMaterialCube(t, b, rest, top)
			for _, p := range b.Drawables[0].Parts[top].Mesh.Positions {
				if opts.Solidify == 0 && math.Abs(float64(p.Z)-h) > 1e-6 {
					t.Errorf("%+v: the top has a vertex at %v", opts, p)
					break
				}
			}
		}
	}
}

// checkTwoMaterialCube fails when a part of twoMaterialCube has lost an attribute or taken values of the other's.
func checkTwoMaterialCube(t *testing.T, b *scenemodel.Built, rest, top int) {
	t.Helper()
	for pi, want := range map[int]struct {
		u0    float32
		joint uint16
	}{rest: {0, 1}, top: {10, 2}} {
		p := b.Drawables[0].Parts[pi]
		n := len(p.Mesh.Positions)
		if n == 0 || len(p.Mesh.UVs) != n || len(p.Mesh.Normals) != n || p.Skin == nil || len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
			t.Fatalf("part %d has %d vertices, %d UVs, %d normals and skin %v", pi, n, len(p.Mesh.UVs), len(p.Mesh.Normals), p.Skin != nil)
		}
		for i := range n {
			uv := p.Mesh.UVs[i]
			if uv.X < want.u0-1e-5 || uv.X > want.u0+1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
				t.Fatalf("part %d: UV %v at %v is not on its texture", pi, uv, p.Mesh.Positions[i])
			}
			if p.Skin.Joints[i][0] != want.joint || p.Skin.Weights[i].X != 1 {
				t.Fatalf("part %d: vertex %v is moved by %v %v", pi, p.Mesh.Positions[i], p.Skin.Joints[i], p.Skin.Weights[i])
			}
			if l := p.Mesh.Normals[i].LenSq(); math.Abs(float64(l)-1) > 1e-4 {
				t.Fatalf("part %d: normal %v at %v", pi, p.Mesh.Normals[i], p.Mesh.Positions[i])
			}
		}
	}
	if b.Drawables[0].Parts[top].VertexColors != nil {
		t.Fatal("the top took vertex colours")
	}
	colors := b.Drawables[0].Parts[rest].VertexColors
	if len(colors) != len(b.Drawables[0].Parts[rest].Mesh.Positions) {
		t.Fatal("the sides lost their vertex colours")
	}
	for _, c := range colors {
		if (c != math3d.Vec4{X: 1, W: 1}) {
			t.Fatalf("the sides have a vertex coloured %v", c)
		}
	}
}

func TestBevelMaterialsNameTheSideOfNewFaces(t *testing.T) {
	const h, w = 1.0, 0.2
	b, rest, top := twoMaterialCube(h, false)
	if _, err := BevelBuilt(b, BevelOptions{Width: w, Segments: 3, AngleDeg: 30, Materials: []uint32{9}}); err != nil {
		t.Fatal(err)
	}
	if bd, nm := openEdges(builtMeshes(b)...); bd != 0 || nm != 0 {
		t.Fatalf("%d open and %d non-manifold edges", bd, nm)
	}
	checkTwoMaterialCube(t, b, rest, top)
	low, high := float32(h), float32(-h)
	for _, p := range b.Drawables[0].Parts[top].Mesh.Positions {
		low = min(low, p.Z)
	}
	for _, p := range b.Drawables[0].Parts[rest].Mesh.Positions {
		high = max(high, p.Z)
	}
	if math.Abs(float64(low)-(h-w)) > 1e-5 || math.Abs(float64(high)-(h-w)) > 1e-5 {
		t.Fatalf("the top goes down to %v and the sides up to %v, want both at %v", low, high, h-w)
	}
}

// Two closed boxes of different materials, one on the other, touch without being one surface.
func TestBevelKeepsSolidsThatTouchApart(t *testing.T) {
	boxes := func(heights ...float32) []scenemodel.Part {
		var parts []scenemodel.Part
		for i, z := range heights {
			m := profileTestCube(1, nil)
			for k := range m.Positions {
				m.Positions[k].Z += z
			}
			parts = append(parts, scenemodel.Part{Mesh: m, MaterialID: uint32(i)})
		}
		return parts
	}
	b := cubeBuilt(boxes(0, 2)...)
	rep, err := BevelBuilt(b, BevelOptions{Width: 0.2, Segments: 2, AngleDeg: 30})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledEdges != 24 {
		t.Fatalf("beveled %d edges, want all 12 of both boxes", rep.BeveledEdges)
	}
}

func TestSolidifyHasNoRimBetweenMaterials(t *testing.T) {
	for _, complex := range []bool{false, true} {
		opts := SolidifyOptions{Thickness: 0.2, Offset: 0, Even: true, Rim: true, Complex: complex}
		b, rest, top := twoMaterialCube(1, false)
		rep, err := SolidifyBuilt(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Parts != 2 || rep.RimQuads != 0 || rep.BoundaryEdges != 0 || rep.TrianglesAfter != 24 {
			t.Errorf("complex %v: %+v, want two closed shells", complex, rep)
		}
		if bd, nm := openEdges(builtMeshes(b)...); bd != 0 || nm != 0 {
			t.Errorf("complex %v: %d open and %d non-manifold edges", complex, bd, nm)
		}
		// Walls 0.2 thick on either side of a cube 2 on edge.
		if got, want := signedVolume(builtMeshes(b)...), math.Pow(2.2, 3)-math.Pow(1.8, 3); math.Abs(got-want) > 1e-4 {
			t.Errorf("complex %v: volume %.5f, want %.5f", complex, got, want)
		}
		checkTwoMaterialCube(t, b, rest, top)
	}

	// An open box keeps the rim at its opening, in the material there.
	open := func(onlyRim bool) ([]scenemodel.Part, SolidifyReport) {
		front := profileTestCube(1, func(f cubeFace) bool { return f.n.Y < 0 })
		others := profileTestCube(1, func(f cubeFace) bool { return f.n.Y >= 0 && f.n.Z <= 0 })
		b := cubeBuilt(scenemodel.Part{Mesh: front, MaterialID: 0}, scenemodel.Part{Mesh: others, MaterialID: 1})
		rep, err := SolidifyBuilt(b, SolidifyOptions{Thickness: 0.2, Offset: -1, Even: true, Rim: true, OnlyRim: onlyRim})
		if err != nil {
			t.Fatal(err)
		}
		return b.Drawables[0].Parts, rep
	}
	parts, rep := open(false)
	if rep.RimQuads != 4 || len(parts[0].Mesh.Indices)/3 != 6 || len(parts[1].Mesh.Indices)/3 != 22 {
		t.Errorf("an open box has %d rim quads and parts of %d and %d triangles", rep.RimQuads, len(parts[0].Mesh.Indices)/3, len(parts[1].Mesh.Indices)/3)
	}
	if bd, nm := openEdges(parts[0].Mesh, parts[1].Mesh); bd != 0 || nm != 0 {
		t.Errorf("an open box has %d open and %d non-manifold edges", bd, nm)
	}
	parts, _ = open(true)
	if len(parts[0].Mesh.Indices)/3 != 2 || len(parts[1].Mesh.Indices)/3 != 6 {
		t.Errorf("the rim alone has %d and %d triangles, want 2 and 6", len(parts[0].Mesh.Indices)/3, len(parts[1].Mesh.Indices)/3)
	}

	// The back of an open box, no part of the opening, has no rim.
	b := cubeBuilt(scenemodel.Part{Mesh: profileTestCube(1, func(f cubeFace) bool { return f.n.Z < 0 })}, scenemodel.Part{Mesh: profileTestCube(1, func(f cubeFace) bool { return f.n.Z == 0 }), MaterialID: 1})
	if _, err := SolidifyBuilt(b, SolidifyOptions{Thickness: 0.2, Offset: -1, Rim: true, OnlyRim: true}); err != nil || len(b.Drawables) != 1 || len(b.Drawables[0].Parts) != 1 || b.Drawables[0].Parts[0].MaterialID != 1 || len(b.Drawables[0].Parts[0].Mesh.Indices)/3 != 8 {
		t.Errorf("the rim of a box open at the front alone: %v, %+v", err, b.Drawables)
	}
	b, _, _ = twoMaterialCube(1, false)
	if _, err := SolidifyBuilt(b, SolidifyOptions{Thickness: 0.2, Rim: true, OnlyRim: true}); err == nil {
		t.Error("a closed box has a rim")
	}
}

func TestWireHasOneStrutWhereMaterialsMeet(t *testing.T) {
	openFront := func(f cubeFace) bool { return f.n.Y >= 0 }
	for _, opts := range []WireframeOptions{
		{Thickness: 0.05, SkipDiagonals: true, Joints: true, Replace: true},
		{Thickness: 0.05, MinAngleDeg: 30, Joints: true, Replace: true},
		{Thickness: 0.05, SkipDiagonals: true},
		{Thickness: 0.05, SkipDiagonals: true, BoundaryOnly: true, Replace: true},
	} {
		whole := cubeBuilt(scenemodel.Part{Mesh: profileTestCube(1, openFront)})
		want, err := WireframeBuilt(whole, opts)
		if err != nil {
			t.Fatal(err)
		}
		b := cubeBuilt(
			scenemodel.Part{Mesh: profileTestCube(1, func(f cubeFace) bool { return openFront(f) && f.n.Z <= 0 }), MaterialID: 7},
			scenemodel.Part{Mesh: profileTestCube(1, func(f cubeFace) bool { return f.n.Z > 0 }), MaterialID: 9},
		)
		got, err := WireframeBuilt(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if got.Parts != 2 || want.Parts != 1 {
			t.Errorf("%+v: reports %d and %d parts, want 2 and 1", opts, got.Parts, want.Parts)
		}
		got.Parts = want.Parts
		// Which end of a strut comes first turns its cross-section, so the bounds may differ a little.
		got.Before, got.After.BoundsMin, got.After.BoundsMax = want.Before, want.After.BoundsMin, want.After.BoundsMax
		if got != want {
			t.Errorf("%+v: two materials give %+v, one gives %+v", opts, got, want)
		}
		parts := b.Drawables[0].Parts
		if extra := len(parts) - 1; opts.Replace && extra != 0 || !opts.Replace && (extra != 2 || parts[0].MaterialID != 7 || parts[1].MaterialID != 9) {
			t.Errorf("%+v: leaves %d parts", opts, len(parts))
		}
		// Without hubs the ends of two struts can touch along an edge at a corner, in one material as in two.
		_, nm := openEdges(builtMeshes(b)...)
		if _, wantNM := openEdges(builtMeshes(whole)...); nm != wantNM || opts.Joints && nm != 0 {
			t.Errorf("%+v: %d edges have more than two faces, want %d", opts, nm, wantNM)
		}
	}
}

func TestWireOfBoundariesSkipsClosedObjects(t *testing.T) {
	opts := WireframeOptions{Thickness: 0.05, SkipDiagonals: true, BoundaryOnly: true, Replace: true}
	b, _, _ := twoMaterialCube(1, false)
	if _, err := WireframeBuilt(b, opts); err == nil {
		t.Error("a closed box of two materials has boundary edges")
	}
	b, _, _ = twoMaterialCube(1, false)
	open := cubeBuilt(scenemodel.Part{Mesh: profileTestCube(1, func(f cubeFace) bool { return f.n.Y >= 0 })}).Drawables[0]
	b.Drawables = append(b.Drawables, open)
	if rep, err := WireframeBuilt(b, opts); err != nil || rep.Struts != 4 || len(b.Drawables) != 1 || b.Drawables[0] != open {
		t.Errorf("beside an open box: %v, %d struts on %d objects, want 4 on the open one", err, rep.Struts, len(b.Drawables))
	}
}

// Solids of different materials that stand on each other are two surfaces, but the edges they share are still one edge each.
func TestWireHasOneStrutWhereSolidsTouch(t *testing.T) {
	upper := profileTestCube(1, nil)
	for i := range upper.Positions {
		upper.Positions[i].Z += 2
	}
	b := cubeBuilt(scenemodel.Part{Mesh: profileTestCube(1, nil)}, scenemodel.Part{Mesh: upper, MaterialID: 1})
	rep, err := WireframeBuilt(b, WireframeOptions{Thickness: 0.05, SkipDiagonals: true, Joints: true, Replace: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Struts != 20 || rep.Joints != 12 || len(b.Drawables[0].Parts) != 1 {
		t.Errorf("%d struts, %d joints and %d parts, want 20, 12 and 1", rep.Struts, rep.Joints, len(b.Drawables[0].Parts))
	}
}

// leastFacing is the smallest cosine between a triangle and the normals at its corners.
func leastFacing(meshes ...render3d.Mesh) float64 {
	least := 1.0
	for _, m := range meshes {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			n, _ := solidTriNormal(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
			for _, v := range m.Indices[i : i+3] {
				q := m.Normals[v]
				least = min(least, solidDot(n, [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}))
			}
		}
	}
	return least
}

func TestSolidifyKeepsHardAndSmoothEdges(t *testing.T) {
	openFront := func(f cubeFace) bool { return f.n.Y >= 0 }
	round := func(keep func(cubeFace) bool, sign float32) render3d.Mesh {
		m := profileTestCube(1, keep)
		for i, p := range m.Positions {
			m.Normals[i] = p.Scale(sign / p.Len())
		}
		return m
	}
	for _, opts := range []SolidifyOptions{
		{Thickness: 0.2, Offset: -1, Even: true, Rim: true},
		{Thickness: 0.2, Offset: 0, Even: true, Rim: true},
		{Thickness: 0.2, Offset: 1, Even: true, Rim: true, FlipNormals: true},
		{Thickness: 0.2, Offset: 0, Rim: true, Complex: true},
		{Thickness: 0.2, Offset: 0, Rim: true, Complex: true, FlipNormals: true},
	} {
		two, _, _ := twoMaterialCube(1, false)
		for name, b := range map[string]*scenemodel.Built{
			"one material":  cubeBuilt(scenemodel.Part{Mesh: profileTestCube(1, nil)}),
			"two materials": two,
			"open":          cubeBuilt(scenemodel.Part{Mesh: profileTestCube(1, openFront)}),
		} {
			if _, err := SolidifyBuilt(b, opts); err != nil {
				t.Fatal(err)
			}
			if d := leastFacing(builtMeshes(b)...); d < 0.9999 {
				t.Errorf("%+v, %s: a flat face has a normal %.4f off it", opts, name, d)
			}
		}

		// The normals of a round source stay round, the inner ones facing in.
		out, _, err := SolidifyMesh(round(nil, 1), opts)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range out.Positions {
			if d := math.Abs(float64(p.Dot(out.Normals[i]) / p.Len())); d < 0.9999 {
				t.Errorf("%+v: the normal at %v is %v", opts, p, out.Normals[i])
				break
			}
		}
		if d := leastFacing(out); d < 0.5 {
			t.Errorf("%+v: a normal of the round box is turned away from its face: %.4f", opts, d)
		}

		// Normals that face into the source are not worth keeping.
		out, _, err = SolidifyMesh(round(nil, -1), opts)
		if err != nil {
			t.Fatal(err)
		}
		if d := leastFacing(out); d < 0.5 {
			t.Errorf("%+v: a normal stays turned away from its face: %.4f", opts, d)
		}
	}
}
