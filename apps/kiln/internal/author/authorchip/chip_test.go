package authorchip

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// planarUV is the box projection the test meshes are unwrapped with: each face's two other axes, offset by half a metre.
func planarUV(p, n cadcore.Vec3) math3d.Vec2 {
	ax := []float64{math.Abs(n.X), math.Abs(n.Y), math.Abs(n.Z)}
	switch slices.Index(ax, slices.Max(ax)) {
	case 0:
		return math3d.Vec2{X: float32(p.Z + 0.5), Y: float32(p.Y + 0.5)}
	case 1:
		return math3d.Vec2{X: float32(p.X + 0.5), Y: float32(p.Z + 0.5)}
	}
	return math3d.Vec2{X: float32(p.X + 0.5), Y: float32(p.Y + 0.5)}
}

// meshOf flattens pm into a render mesh with a vertex per face corner, flat normals, box-projected UVs and tangents, as a glTF exporter writes a hard-surface prop.
func meshOf(pm *cadcore.PolyMesh) render3d.Mesh {
	var m render3d.Mesh
	for _, f := range pm.Faces {
		n := pm.FaceNormalArea(f.Verts).Norm()
		for _, t := range pm.TriangulateFace(f.Verts) {
			for _, vi := range t {
				p := pm.Verts[vi]
				m.Indices = append(m.Indices, uint32(len(m.Positions)))
				m.Positions = append(m.Positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
				m.Normals = append(m.Normals, math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)})
				m.UVs = append(m.UVs, planarUV(p, n))
				m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, W: 1})
			}
		}
	}
	return m
}

func builtOf(m render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("prop")
	_ = root.AddChild(n)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "prop", Parts: []scenemodel.Part{{
			Mesh: m, MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{Name: "paint", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.5},
		}}}},
		Meshes: 2, Materials: 2,
	}
}

func cubeBuilt(t *testing.T) *scenemodel.Built {
	t.Helper()
	pm, err := cadcore.Box(1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	return builtOf(meshOf(pm))
}

// crateSolid is a crate-like box: a one metre cube whose sides and top are recessed 2 cm inside a 10 cm frame, so it has convex frame edges and concave panel edges.
func crateSolid(t *testing.T) *cadcore.PolyMesh {
	t.Helper()
	pm, _ := cadcore.Box(1, 1, 1)
	var tools []*cadcore.PolyMesh
	for _, at := range []cadcore.Vec3{{X: 0.5}, {X: -0.5}, {Z: 0.5}, {Z: -0.5}, {Y: 0.5}} {
		sz := cadcore.Vec3{X: 0.8, Y: 0.8, Z: 0.8}
		switch {
		case at.X != 0:
			sz.X = 0.04
		case at.Z != 0:
			sz.Z = 0.04
		default:
			sz.Y = 0.04
		}
		b, _ := cadcore.Box(sz.X, sz.Y, sz.Z)
		b.Translate(at)
		tools = append(tools, b)
	}
	out, err := cadcore.BooleanBatch(pm, tools, cadcore.BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// worldTris returns every triangle of the drawables in world space with its part's mask attribute per corner.
type wtri struct {
	p    [3]cadcore.Vec3
	uv   [3]math3d.Vec2
	mask [3]float32
	part int
}

func worldTris(b *scenemodel.Built) []wtri {
	var out []wtri
	for _, d := range b.Drawables {
		for pi, p := range d.Parts {
			m := p.Mesh
			mask := m.Custom[DefaultMaskAttribute]
			for i := 0; i+2 < len(m.Indices); i += 3 {
				var t wtri
				t.part = pi
				for k := range 3 {
					v := m.Indices[i+k]
					t.p[k] = vec3(m.Positions[v])
					if len(m.UVs) > 0 {
						t.uv[k] = m.UVs[v]
					}
					if len(mask.Data) > 0 {
						t.mask[k] = mask.Data[v]
					}
				}
				out = append(out, t)
			}
		}
	}
	return out
}

// assertClosed welds positions and checks every directed edge has exactly one opposite.
func assertClosed(t *testing.T, tris []wtri) {
	t.Helper()
	type pk [3]float32
	id := map[pk]int{}
	vid := func(p cadcore.Vec3) int {
		k := pk{float32(p.X), float32(p.Y), float32(p.Z)}
		if i, ok := id[k]; ok {
			return i
		}
		id[k] = len(id)
		return id[k]
	}
	edges := map[[2]int]int{}
	for _, tr := range tris {
		v := [3]int{vid(tr.p[0]), vid(tr.p[1]), vid(tr.p[2])}
		for k := range 3 {
			edges[[2]int{v[k], v[(k+1)%3]}]++
		}
	}
	for e, n := range edges {
		if n != 1 || edges[[2]int{e[1], e[0]}] != 1 {
			t.Fatalf("edge %v used %d times, reverse %d: not watertight", e, n, edges[[2]int{e[1], e[0]}])
		}
	}
}

func segDist(p, a, b cadcore.Vec3) float64 {
	ab := b.Sub(a)
	s := max(0, min(1, p.Sub(a).Dot(ab)/ab.LenSq()))
	return p.Sub(a.Add(ab.Scale(s))).Len()
}

// convexEdges lists the convex edges of pm sharper than 30 degrees.
func convexEdges(pm *cadcore.PolyMesh) [][2]cadcore.Vec3 {
	type fe struct {
		f []int
	}
	em := map[cadcore.EdgeKey][]int{}
	for fi, f := range pm.Faces {
		for i := range f.Verts {
			k := cadcore.MakeEdgeKey(f.Verts[i], f.Verts[(i+1)%len(f.Verts)])
			em[k] = append(em[k], fi)
		}
	}
	var out [][2]cadcore.Vec3
	for k, fs := range em {
		if len(fs) != 2 {
			continue
		}
		n1 := pm.FaceNormalArea(pm.Faces[fs[0]].Verts).Norm()
		n2 := pm.FaceNormalArea(pm.Faces[fs[1]].Verts).Norm()
		if n1.Dot(n2) > math.Cos(30*math.Pi/180) {
			continue
		}
		// convex when the second face's centroid is below the first face's plane
		var c cadcore.Vec3
		for _, v := range pm.Faces[fs[1]].Verts {
			c = c.Add(pm.Verts[v])
		}
		c = c.Scale(1 / float64(len(pm.Faces[fs[1]].Verts)))
		if c.Sub(pm.Verts[k.A]).Dot(n1) < 0 {
			out = append(out, [2]cadcore.Vec3{pm.Verts[k.A], pm.Verts[k.B]})
		}
	}
	return out
}

// onSurface reports whether p lies on a face of pm.
func onSurface(pm *cadcore.PolyMesh, p cadcore.Vec3) bool {
	for _, f := range pm.Faces {
		for _, tr := range pm.TriangulateFace(f.Verts) {
			bc := closestBary(p, [3]cadcore.Vec3{pm.Verts[tr[0]], pm.Verts[tr[1]], pm.Verts[tr[2]]})
			q := pm.Verts[tr[0]].Scale(bc[0]).Add(pm.Verts[tr[1]].Scale(bc[1])).Add(pm.Verts[tr[2]].Scale(bc[2]))
			if q.Sub(p).Len() < 1e-5 {
				return true
			}
		}
	}
	return false
}

// assertChipsOnEdges checks every vertex cut into the solid lies within reach of a convex edge, so no chip lands mid-face.
func assertChipsOnEdges(t *testing.T, pm *cadcore.PolyMesh, tris []wtri, reach float64) int {
	t.Helper()
	edges := convexEdges(pm)
	inside := 0
	for _, tr := range tris {
		for _, p := range tr.p {
			if onSurface(pm, p) {
				continue
			}
			inside++
			best := math.Inf(1)
			for _, e := range edges {
				best = min(best, segDist(p, e[0], e[1]))
			}
			if best > reach {
				t.Fatalf("chip vertex %v is %.4f m from the nearest convex edge, want <= %.4f", p, best, reach)
			}
		}
	}
	return inside
}

func downArea(tris []wtri, y float64) float64 {
	a := 0.0
	for _, tr := range tris {
		n := tr.p[1].Sub(tr.p[0]).Cross(tr.p[2].Sub(tr.p[0]))
		if n.Y < 0 && math.Abs(tr.p[0].Y-y) < 1e-6 && math.Abs(tr.p[1].Y-y) < 1e-6 && math.Abs(tr.p[2].Y-y) < 1e-6 {
			a += n.Len() / 2
		}
	}
	return a
}

func TestCubeChipsEdgesOnly(t *testing.T) {
	b := cubeBuilt(t)
	rep, err := ChipBuilt(b, nil, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Chips == 0 || !rep.WatertightBefore || !rep.WatertightAfter || rep.Shapes["chunk"] != rep.Chips {
		t.Fatalf("report %+v, want watertight stone chunks", rep)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter <= 12 || rep.ChipTriangles == 0 {
		t.Fatalf("triangles %d -> %d (%d chip), want growth", rep.TrianglesBefore, rep.TrianglesAfter, rep.ChipTriangles)
	}
	tris := worldTris(b)
	assertClosed(t, tris)
	pm, _ := cadcore.Box(1, 1, 1)
	if n := assertChipsOnEdges(t, pm, tris, 1.1*rep.SizeMax); n == 0 {
		t.Fatal("no vertex was cut into the cube")
	}
	if a := downArea(tris, -0.5); math.Abs(a-1) > 1e-6 {
		t.Fatalf("protected bottom face area %v, want the whole 1 m^2", a)
	}
	// Faces outside the chips keep the box projection's UVs and a zero mask; chip faces are masked 1 in a _chip material.
	parts := b.Drawables[0].Parts
	if len(parts) != 2 || parts[1].Material.Name != "paint_chip" || parts[1].MaterialID == parts[0].MaterialID || parts[0].MeshID == 1 {
		t.Fatalf("parts %d, chip material %q", len(parts), parts[len(parts)-1].Material.Name)
	}
	for _, tr := range tris {
		n := tr.p[1].Sub(tr.p[0]).Cross(tr.p[2].Sub(tr.p[0])).Norm()
		for k := range 3 {
			if tr.part == 0 {
				want := planarUV(tr.p[k], n)
				if tr.mask[k] != 0 || math.Abs(float64(want.X-tr.uv[k].X)) > 1e-5 || math.Abs(float64(want.Y-tr.uv[k].Y)) > 1e-5 {
					t.Fatalf("face vertex %v uv %v mask %v, want uv %v mask 0", tr.p[k], tr.uv[k], tr.mask[k], want)
				}
			} else if tr.mask[k] != 1 || tr.uv[k].X < -1e-5 || tr.uv[k].X > 1+1e-5 || tr.uv[k].Y < -1e-5 || tr.uv[k].Y > 1+1e-5 {
				t.Fatalf("chip vertex %v uv %v mask %v, want an in-island uv and mask 1", tr.p[k], tr.uv[k], tr.mask[k])
			}
		}
	}
	for _, p := range parts {
		if len(p.Mesh.Tangents) != len(p.Mesh.Positions) || len(p.Mesh.Normals) != len(p.Mesh.Positions) {
			t.Fatalf("part lost its normals or tangents: %d positions, %d normals, %d tangents", len(p.Mesh.Positions), len(p.Mesh.Normals), len(p.Mesh.Tangents))
		}
		if err := p.Mesh.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCrateChipsConvexEdgesOnly(t *testing.T) {
	crate := crateSolid(t)
	for _, preset := range []Preset{PresetStone, PresetWood, PresetMetal} {
		b := builtOf(meshOf(crate))
		opts := DefaultOptions()
		opts.Preset = preset
		rep, err := ChipBuilt(b, nil, opts)
		if err != nil {
			t.Fatalf("%s: %v", preset, err)
		}
		if rep.Chips == 0 || !rep.WatertightAfter {
			t.Fatalf("%s: report %+v", preset, rep)
		}
		tris := worldTris(b)
		assertClosed(t, tris)
		reach := 1.1 * rep.SizeMax
		if preset == PresetWood {
			reach = 1.6 * rep.SizeMax
		}
		assertChipsOnEdges(t, crate, tris, reach)
		if a := downArea(tris, -0.5); math.Abs(a-1) > 1e-6 {
			t.Fatalf("%s: protected bottom area %v, want 1", preset, a)
		}
	}
}

func TestPresetsDiffer(t *testing.T) {
	shapes := map[Preset][]string{PresetStone: {"chunk"}, PresetWood: {"splinter"}, PresetMetal: {"dent", "nick"}}
	var sigs []string
	for _, preset := range []Preset{PresetStone, PresetWood, PresetMetal} {
		b := cubeBuilt(t)
		opts := DefaultOptions()
		opts.Preset = preset
		rep, err := ChipBuilt(b, nil, opts)
		if err != nil {
			t.Fatal(err)
		}
		for s := range rep.Shapes {
			if !slices.Contains(shapes[preset], s) {
				t.Fatalf("%s cut a %s", preset, s)
			}
		}
		sigs = append(sigs, signature(b))
		if want := map[Preset]string{PresetStone: "paint_chip", PresetWood: "paint_chip", PresetMetal: "paint_chip"}[preset]; !slices.Contains(rep.ChipMaterials, want) {
			t.Fatalf("%s chip materials %v", preset, rep.ChipMaterials)
		}
		if preset == PresetMetal && b.Drawables[0].Parts[1].Material.Metallic != 1 {
			t.Fatal("metal chips should reveal bare metal")
		}
	}
	if sigs[0] == sigs[1] || sigs[1] == sigs[2] || sigs[0] == sigs[2] {
		t.Fatal("presets cut identical geometry")
	}
	if len(shapes) != 3 || len(PresetNames) != 3 {
		t.Fatal("presets changed")
	}
}

// signature is a stable text of every position, so runs can be compared.
func signature(b *scenemodel.Built) string {
	var sb strings.Builder
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			for _, v := range p.Mesh.Positions {
				sb.WriteString(math3dKey(v))
			}
			sb.WriteByte('|')
		}
	}
	return sb.String()
}

func math3dKey(v math3d.Vec3) string {
	return fmt.Sprintf("%08x%08x%08x,", math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z))
}

func TestSeedDeterminism(t *testing.T) {
	run := func(seed int64) (string, Report) {
		b := builtOf(meshOf(crateSolid(t)))
		opts := DefaultOptions()
		opts.Seed = seed
		rep, err := ChipBuilt(b, nil, opts)
		if err != nil {
			t.Fatal(err)
		}
		return signature(b), rep
	}
	a, ra := run(7)
	b, rb := run(7)
	c, _ := run(8)
	if a != b || ra.Chips != rb.Chips || ra.TrianglesAfter != rb.TrianglesAfter {
		t.Fatal("same seed gave different chips")
	}
	if a == c {
		t.Fatal("different seeds gave the same chips")
	}
}

func TestTriangleBudget(t *testing.T) {
	b := builtOf(meshOf(crateSolid(t)))
	free, err := ChipBuilt(b, nil, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	budget := free.TrianglesBefore + (free.TrianglesAfter-free.TrianglesBefore)/2
	b = builtOf(meshOf(crateSolid(t)))
	opts := DefaultOptions()
	opts.MaxTris = budget
	rep, err := ChipBuilt(b, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesAfter > budget || rep.Chips == 0 || rep.Chips >= free.Chips || rep.BudgetDropped == 0 || !rep.WatertightAfter {
		t.Fatalf("budget %d: %+v (unbounded %d chips, %d tris)", budget, rep, free.Chips, free.TrianglesAfter)
	}
	if got := len(worldTris(b)); got != rep.TrianglesAfter {
		t.Fatalf("report says %d triangles, mesh has %d", rep.TrianglesAfter, got)
	}
	opts.MaxTris = 10
	if _, err := ChipBuilt(builtOf(meshOf(crateSolid(t))), nil, opts); err == nil {
		t.Fatal("a budget below the input's triangles should fail")
	}
}

func TestProtectAndMask(t *testing.T) {
	b := cubeBuilt(t)
	opts := DefaultOptions()
	opts.Protect = nil
	opts.Amount = 1
	if _, err := ChipBuilt(b, nil, opts); err != nil {
		t.Fatal(err)
	}
	if a := downArea(worldTris(b), -0.5); a >= 1-1e-6 {
		t.Fatal("-protect none should let chips reach the bottom face")
	}
	opts = DefaultOptions()
	opts.Mask = Mask{Kind: MaskMaterial, Names: []string{"other"}}
	rep, err := ChipBuilt(cubeBuilt(t), nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Chips != 0 || rep.EdgeLength != 0 {
		t.Fatalf("a mask matching no material should leave no edge to chip: %+v", rep)
	}
	opts.Amount = 0
	opts.Mask = Mask{}
	if rep, err = ChipBuilt(cubeBuilt(t), nil, opts); err != nil || rep.Chips != 0 {
		t.Fatalf("-amount 0: %+v, %v", rep, err)
	}
}

func TestOpenAndSkinnedInput(t *testing.T) {
	pm, _ := cadcore.Box(1, 1, 1)
	pm.Faces = pm.Faces[1:]
	b := builtOf(meshOf(pm))
	rep, err := ChipBuilt(b, nil, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Chips != 0 || rep.WatertightBefore || len(rep.Skipped) != 1 || !strings.Contains(rep.Skipped[0].Reason, "open edges") {
		t.Fatalf("open box: %+v", rep)
	}
	b = cubeBuilt(t)
	b.Drawables[0].Parts[0].Skin = &scenemodel.PartSkin{}
	if _, err := ChipBuilt(b, nil, DefaultOptions()); err == nil || !strings.Contains(err.Error(), "skinned") {
		t.Fatalf("skinned input: %v", err)
	}
}

func TestParseFlags(t *testing.T) {
	if _, err := ParsePreset("glass"); err == nil {
		t.Fatal("unknown preset accepted")
	}
	ps, err := ParseProtect("bottom,+x,material:Rubber")
	if err != nil || len(ps) != 3 || ps[2].Material != "Rubber" {
		t.Fatalf("protect %v %v", ps, err)
	}
	if ps, err := ParseProtect("none"); err != nil || len(ps) != 0 {
		t.Fatalf("protect none %v %v", ps, err)
	}
	for _, bad := range []string{"side", "none,bottom", "material:"} {
		if _, err := ParseProtect(bad); err == nil {
			t.Fatalf("protect %q accepted", bad)
		}
	}
	if m, err := ParseMask("material:Wood|Metal"); err != nil || len(m.Names) != 2 {
		t.Fatalf("mask %v %v", m, err)
	}
	for _, bad := range []string{"attr:DIRT", "color:x", "texture:a.jpg", "weight"} {
		if _, err := ParseMask(bad); err == nil {
			t.Fatalf("mask %q accepted", bad)
		}
	}
	o := DefaultOptions()
	o.ChipColor = "red"
	if o.Validate() == nil {
		t.Fatal("bad chip colour accepted")
	}
}

// TestDrawItemsFollowCutGeometry checks that a part which had prebuilt LOD levels draws its cut mesh: the levels go, each draw item's mesh is the part's, and every MeshID is unique and inside b.Meshes.
func TestDrawItemsFollowCutGeometry(t *testing.T) {
	b := cubeBuilt(t)
	d := b.Drawables[0]
	p := &d.Parts[0]
	p.LODs = []scenemodel.PartLOD{{Mesh: p.Mesh, MeshID: p.MeshID}, {Mesh: p.Mesh, MeshID: 2, MinScreenRatio: 0.1}}
	b.Meshes = 3
	b.GeometryChanged(d)
	if items := b.AppendDrawItems(nil); len(items) != 1 || len(items[0].LODs) != 2 {
		t.Fatalf("setup: %d draw items, want one with two LOD levels", len(items))
	}
	if _, err := ChipBuilt(b, nil, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	items := b.AppendDrawItems(nil)
	if len(items) != len(d.Parts) {
		t.Fatalf("%d draw items for %d parts", len(items), len(d.Parts))
	}
	seen := map[uint32]bool{}
	for i, it := range items {
		if len(it.LODs) != 0 {
			t.Fatalf("draw item %d keeps %d stale LOD levels", i, len(it.LODs))
		}
		if it.MeshID != d.Parts[i].MeshID || int(it.MeshID) >= b.Meshes || seen[it.MeshID] {
			t.Fatalf("draw item %d mesh %d, part mesh %d, %d meshes", i, it.MeshID, d.Parts[i].MeshID, b.Meshes)
		}
		seen[it.MeshID] = true
	}
}
