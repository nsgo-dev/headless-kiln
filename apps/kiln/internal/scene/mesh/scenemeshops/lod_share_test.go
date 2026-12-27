package scenemeshops

import (
	"context"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	standLegRadius = 0.05
	standStuds     = 150
)

// makeStudStand builds a stand of four eight-sided legs, 28 triangles each, under a ring of standStuds small spheres of 80 triangles each: the legs carry the shape and the studs nearly all the triangles.
func makeStudStand() *scenemodel.Built {
	appendMesh := func(dst *render3d.Mesh, m render3d.Mesh, at math3d.Vec3) {
		base := uint32(len(dst.Positions))
		for _, p := range m.Positions {
			dst.Positions = append(dst.Positions, p.Add(at))
		}
		dst.Normals = append(dst.Normals, m.Normals...)
		for _, i := range m.Indices {
			dst.Indices = append(dst.Indices, base+i)
		}
	}
	const sides = 8
	var leg render3d.Mesh
	ring := func(y float32, n func(a float64) math3d.Vec3) {
		for i := range sides {
			a := 2 * math.Pi * float64(i) / sides
			leg.Positions = append(leg.Positions, math3d.Vec3{X: float32(standLegRadius * math.Cos(a)), Y: y, Z: float32(standLegRadius * math.Sin(a))})
			leg.Normals = append(leg.Normals, n(a))
		}
	}
	out := func(a float64) math3d.Vec3 { return math3d.Vec3{X: float32(math.Cos(a)), Z: float32(math.Sin(a))} }
	ring(0, out)
	ring(1, out)
	ring(0, func(float64) math3d.Vec3 { return math3d.Vec3{Y: -1} })
	ring(1, func(float64) math3d.Vec3 { return math3d.Vec3{Y: 1} })
	for i := range uint32(sides) {
		j := (i + 1) % sides
		leg.Indices = append(leg.Indices, i, sides+i, j, j, sides+i, sides+j)
	}
	for i := uint32(1); i+1 < sides; i++ {
		leg.Indices = append(leg.Indices, 2*sides, 2*sides+i, 2*sides+i+1, 3*sides, 3*sides+i+1, 3*sides+i)
	}
	var legs, studs render3d.Mesh
	for _, x := range []float32{-0.5, 0.5} {
		for _, z := range []float32{-0.5, 0.5} {
			appendMesh(&legs, leg, math3d.Vec3{X: x, Z: z})
		}
	}
	stud := makeTestUVSphereMesh(6, 8, 0.01)
	stud.UVs = nil
	for i := range standStuds {
		a := 2 * math.Pi * float64(i) / standStuds
		appendMesh(&studs, stud, math3d.Vec3{X: float32(0.7 * math.Cos(a)), Y: 1.05, Z: float32(0.7 * math.Sin(a))})
	}
	b := makeLODGenBuiltMesh("stand", legs)
	b.Drawables[0].Parts[0].Material.Name = "legs"
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, scenemodel.Part{MeshID: 2, MaterialID: 2, Mesh: studs, Material: scenemodel.Material{Name: "studs"}})
	return b
}

// thinnestLeg returns the narrowest width, in X or Z, of the legs of m, the mesh of makeStudStand's first part, halfway up.
func thinnestLeg(m render3d.Mesh) float64 {
	type box struct{ minX, maxX, minZ, maxZ float64 }
	legs := map[[2]bool]*box{}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		for k := range 3 {
			p, q := m.Positions[m.Indices[t+k]], m.Positions[m.Indices[t+(k+1)%3]]
			if (p.Y-0.5)*(q.Y-0.5) >= 0 {
				continue
			}
			f := (0.5 - p.Y) / (q.Y - p.Y)
			x, z := float64(p.X+f*(q.X-p.X)), float64(p.Z+f*(q.Z-p.Z))
			key := [2]bool{x > 0, z > 0}
			b := legs[key]
			if b == nil {
				b = &box{x, x, z, z}
				legs[key] = b
			}
			b.minX, b.maxX, b.minZ, b.maxZ = min(b.minX, x), max(b.maxX, x), min(b.minZ, z), max(b.maxZ, z)
		}
	}
	if len(legs) != 4 {
		return 0
	}
	width := math.Inf(1)
	for _, b := range legs {
		width = min(width, b.maxX-b.minX, b.maxZ-b.minZ)
	}
	return width
}

// TestLODGenSharesTrianglesByError holds a level's triangles to coming from the part whose shape misses them least: the legs of a stand keep their thickness while its studs, which have nearly all the triangles, give them up. One ratio for both parts thins the legs.
func TestLODGenSharesTrianglesByError(t *testing.T) {
	b := makeStudStand()
	whole := thinnestLeg(b.Drawables[0].Parts[0].Mesh)
	opts := scenelod.LODGenOptions{Ratios: []float64{1, 0.45, 0.18}}
	chain, err := BuildLODChain(context.Background(), b, opts)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(chain.Levels); i++ {
		rep, parts := chain.Reports[i], chain.Levels[i].Parts[b.Drawables[0]]
		if got := thinnestLeg(parts[0].Mesh); got < 0.8*whole {
			t.Errorf("LOD%d: a leg is %.4f wide of %.4f, want at least 80%%", i, got, whole)
		}
		if float64(rep.Triangles) > 1.02*float64(rep.TargetTriangles) || float64(rep.Triangles) < 0.9*float64(rep.TargetTriangles) {
			t.Errorf("LOD%d has %d triangles, want about the %d asked", i, rep.Triangles, rep.TargetTriangles)
		}
	}
	again, err := BuildLODChain(context.Background(), b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(chain.Reports, again.Reports) {
		t.Errorf("a second run reports %+v, the first %+v", again.Reports, chain.Reports)
	}

	if _, err := ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{DecimateRatio: 0.18}); err != nil {
		t.Fatal(err)
	}
	if got := thinnestLeg(b.Drawables[0].Parts[0].Mesh); got >= 0.8*whole {
		t.Fatalf("one ratio for every part leaves the legs %.4f wide of %.4f, so the test no longer tells sharing apart", got, whole)
	}
}

// TestLODGenStopsAtEachPartsFewest asks for fewer triangles than the studs' pieces can come down to, which must not cost the legs more than their own share of the ratio.
func TestLODGenStopsAtEachPartsFewest(t *testing.T) {
	b := makeStudStand()
	legs, studs := &b.Drawables[0].Parts[0], &b.Drawables[0].Parts[1]
	total := partTriangles(legs) + partTriangles(studs)
	s := newLODShares(b, scenemesh.MeshProcessOptions{}, 2)
	fewest, err := s.at(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	budget := fewest[1] / 2
	targets, err := s.targets(context.Background(), budget)
	if err != nil {
		t.Fatal(err)
	}
	if targets[studs] != fewest[1] {
		t.Errorf("the studs keep %d triangles, want the %d they cannot go below", targets[studs], fewest[1])
	}
	if share := budget * partTriangles(legs) / total; targets[legs] > max(share, fewest[0]) {
		t.Errorf("the legs keep %d triangles, more than their share %d and their fewest %d", targets[legs], share, fewest[0])
	}

	// A budget the model is within already leaves every part whole.
	if targets, err = s.targets(context.Background(), total); err != nil {
		t.Fatal(err)
	}
	if targets[legs] != partTriangles(legs) || targets[studs] != partTriangles(studs) {
		t.Errorf("a budget of all %d triangles gives %v", total, targets)
	}
}

// TestLODGenKeepsSharesOutOfReach adds a ball to the stand and asks for fewer triangles than the studs' pieces can come down to: the ball gives up what its share of the ratio asks and no more, since that would not reach the budget either and would cost it its shape.
func TestLODGenKeepsSharesOutOfReach(t *testing.T) {
	b := makeStudStand()
	ball := makeTestUVSphereMesh(20, 32, 0.5)
	ball.UVs = nil
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, scenemodel.Part{MeshID: 3, MaterialID: 3, Mesh: ball, Material: scenemodel.Material{Name: "ball"}})
	s := newLODShares(b, scenemesh.MeshProcessOptions{}, 2)
	fewest, err := s.at(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, budget := range []int{fewest[1] / 2, fewest[1] * 2 / 3, fewest[1] * 9 / 10} {
		targets, err := s.targets(context.Background(), budget)
		if err != nil {
			t.Fatal(err)
		}
		share := int(math.Round(float64(budget) * float64(s.parts[2].tris) / float64(s.total)))
		if got := targets[&b.Drawables[0].Parts[2]]; got != share {
			t.Errorf("of %d triangles the ball keeps %d, want its share %d", budget, got, share)
		}
	}
}

// TestLODSharesFollowNodeScale gives two copies of one mesh to nodes of different scale: the smaller one, whose errors come out smaller in the world, gives up more.
func TestLODSharesFollowNodeScale(t *testing.T) {
	b := makeLODGenBuiltMesh("big", makeTestUVSphereMesh(20, 32, 1))
	small := makeLODGenBuiltMesh("small", makeTestUVSphereMesh(20, 32, 1)).Drawables[0]
	small.Node.SetScale(math3d.Vec3{X: 0.1, Y: 0.1, Z: 0.1})
	b.Drawables = append(b.Drawables, small)
	s := newLODShares(b, scenemesh.MeshProcessOptions{}, 3.5)
	tris := partTriangles(&small.Parts[0])
	targets, err := s.targets(context.Background(), tris)
	if err != nil {
		t.Fatal(err)
	}
	if got := targets[&small.Parts[0]] + targets[&b.Drawables[0].Parts[0]]; got > tris || got < tris*9/10 {
		t.Errorf("the spheres share %d triangles, want about %d", got, tris)
	}
	if big, small := targets[&b.Drawables[0].Parts[0]], targets[&small.Parts[0]]; small*2 > big {
		t.Errorf("the sphere a tenth the size keeps %d triangles, the other %d", small, big)
	}
}

// TestMeasureLODThinning reports legs turned to blades, and neither legs that kept their thickness nor studs flattened by less than a screen shows.
func TestMeasureLODThinning(t *testing.T) {
	b := makeStudStand()
	d := b.Drawables[0]
	chain, err := BuildLODChain(context.Background(), b, scenelod.LODGenOptions{Ratios: []float64{1, 0.45, 0.18}})
	if err != nil {
		t.Fatal(err)
	}
	MeasureLODThinning(b, chain, scenelod.DefaultLODPixelError, scenelod.DefaultLODReferenceHeight)
	for _, lv := range chain.Levels {
		if len(lv.Report.ThinParts) > 0 {
			t.Errorf("LOD%d reports %+v thinned", lv.Report.Level, lv.Report.ThinParts)
		}
	}

	squash := func(m render3d.Mesh, by float32, center func(p math3d.Vec3) math3d.Vec3) render3d.Mesh {
		m.Positions = append([]math3d.Vec3(nil), m.Positions...)
		for i, p := range m.Positions {
			c := center(p)
			m.Positions[i].X = c.X + (p.X-c.X)*by
		}
		return m
	}
	parts := chain.Levels[2].Parts[d]
	source := chain.Levels[0].Parts[d]
	parts[0].Mesh = squash(source[0].Mesh, 0.1, func(p math3d.Vec3) math3d.Vec3 {
		return math3d.Vec3{X: float32(math.Copysign(0.5, float64(p.X)))}
	})
	parts[1].Mesh = squash(source[1].Mesh, 0.1, func(p math3d.Vec3) math3d.Vec3 {
		step := 2 * math.Pi / standStuds
		a := math.Round(math.Atan2(float64(p.Z), float64(p.X))/step) * step
		return math3d.Vec3{X: float32(0.7 * math.Cos(a))}
	})
	// At this size the legs' loss is several pixels wide and the studs' less than one.
	chain.Reports[2].ScreenSize = 0.05
	MeasureLODThinning(b, chain, scenelod.DefaultLODPixelError, scenelod.DefaultLODReferenceHeight)
	got := chain.Reports[2].ThinParts
	if len(got) != 1 || got[0].Object != "stand" || got[0].Part != "legs" || got[0].Share < 0.3 {
		t.Errorf("LOD2 reports %+v thinned, want the legs over much of their surface", got)
	}
	if len(chain.Reports[1].ThinParts) > 0 {
		t.Errorf("LOD1 reports %+v thinned", chain.Reports[1].ThinParts)
	}
	if &d.Parts[0].Mesh.Positions[0] == &source[0].Mesh.Positions[0] {
		t.Error("the measurement left the model holding LOD0's parts")
	}
}
