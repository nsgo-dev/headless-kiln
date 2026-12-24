package dismember

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Joints of the test arm, along +X: spine at the origin, upperarm at x = 1 and hand at x = 1.6.
const (
	jSpine = iota
	jUpper
	jHand
	jTip
)

// armWeights blends spine into upperarm between x = 0.8 and 1.2 and upperarm into hand between 1.4 and 1.8; tip, at the end, weighs on nothing.
func armWeights(x float32) ([4]uint16, math3d.Vec4) {
	ramp := func(x, a, b float32) float32 { return min(1, max(0, (x-a)/(b-a))) }
	if x < 1.3 {
		u := ramp(x, 0.8, 1.2)
		return [4]uint16{jSpine, jUpper}, math3d.Vec4{X: 1 - u, Y: u}
	}
	h := ramp(x, 1.4, 1.8)
	return [4]uint16{jUpper, jHand}, math3d.Vec4{X: 1 - h, Y: h}
}

// tubeMesh is a closed tube of radius 0.2 along +X from 0 to 2: rings every 0.1 of segs vertices, each end closed by a fan, wound counter-clockwise seen from outside. With open the ends stay open; with fin, a triangle stands on each edge of the ring at x = 1.
func tubeMesh(segs int, open, fin bool) render3d.Mesh {
	const rings = 21
	var m render3d.Mesh
	for r := range rings {
		x := float32(r) * 0.1
		for s := range segs {
			a := 2 * math.Pi * float64(s) / float64(segs)
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: 0.2 * float32(math.Cos(a)), Z: 0.2 * float32(math.Sin(a))})
		}
	}
	at := func(r, s int) uint32 { return uint32(r*segs + (s+segs)%segs) }
	for r := range rings - 1 {
		for s := range segs {
			a, b, c, d := at(r, s), at(r, s+1), at(r+1, s+1), at(r+1, s)
			m.Indices = append(m.Indices, a, b, c, a, c, d)
		}
	}
	if !open {
		c0 := uint32(len(m.Positions))
		m.Positions = append(m.Positions, math3d.Vec3{X: 0})
		c1 := uint32(len(m.Positions))
		m.Positions = append(m.Positions, math3d.Vec3{X: 2})
		for s := range segs {
			m.Indices = append(m.Indices, c0, at(0, s+1), at(0, s))
			m.Indices = append(m.Indices, c1, at(rings-1, s), at(rings-1, s+1))
		}
	}
	if fin {
		for s := range segs {
			p := m.Positions[at(10, s)].Add(m.Positions[at(10, s+1)]).Scale(0.5)
			tip := uint32(len(m.Positions))
			m.Positions = append(m.Positions, p.Add(p.Sub(math3d.Vec3{X: 1}).Scale(1.5)))
			m.Indices = append(m.Indices, at(10, s), at(10, s+1), tip)
		}
	}
	return m
}

// armScene is the tube skinned to spine, upperarm, hand and tip.
func armScene(t *testing.T, m render3d.Mesh) *scenemodel.Built {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("arm")
	_ = layer.AddChild(root)
	spine := scene3d.NewNode("spine")
	_ = root.AddChild(spine)
	upper := scene3d.NewNode("upperarm")
	upper.SetPosition(math3d.Vec3{X: 1})
	_ = spine.AddChild(upper)
	hand := scene3d.NewNode("hand")
	hand.SetPosition(math3d.Vec3{X: 0.6})
	_ = upper.AddChild(hand)
	tip := scene3d.NewNode("tip")
	tip.SetPosition(math3d.Vec3{X: 0.4})
	_ = hand.AddChild(tip)
	joints := []*scene3d.Node{spine, upper, hand, tip}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "arm", Joints: joints, InverseBind: ibms}
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		j, w := armWeights(p.X)
		ps.Joints = append(ps.Joints, j)
		ps.Weights = append(ps.Weights, w)
	}
	meshNode := scene3d.NewNode("tube")
	_ = root.AddChild(meshNode)
	return &scenemodel.Built{
		Nodes3D: nodes3D(layer, map[string]*scene3d.Node{"arm": root}),
		Drawables: []*scenemodel.Drawable{{
			Object: "arm", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps, Material: scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 0.4, Y: 0.7, Z: 0.3, W: 1}, Roughness: 0.6}}},
		}},
		Meshes: 1, Materials: 1,
	}
}

func applyArm(t *testing.T, cuts ...string) (*scenemodel.Built, *Result) {
	t.Helper()
	b := armScene(t, tubeMesh(12, false, false))
	res, err := Apply(b, Options{Cuts: cuts, Dome: DefaultDome, CapColor: DefaultCapColor})
	if err != nil {
		t.Fatal(err)
	}
	return b, res
}

// drawable returns the drawable on the node named name.
func drawable(b *scenemodel.Built, name string) *scenemodel.Drawable {
	for _, d := range b.Drawables {
		if d.Node != nil && d.Node.Name == name {
			return d
		}
	}
	return nil
}

type triKey [3][3]int64

// trianglesOf lists the triangles of ds by their welded corners, rotated to start at the smallest so winding is kept.
func trianglesOf(ds ...*scenemodel.Drawable) []triKey {
	var out []triKey
	for _, d := range ds {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
				k := [3][3]int64{weldKey(p.Mesh.Positions[i0]), weldKey(p.Mesh.Positions[i1]), weldKey(p.Mesh.Positions[i2])}
				for k[0] != slices.MinFunc(k[:], cmpKey) {
					k[0], k[1], k[2] = k[1], k[2], k[0]
				}
				out = append(out, k)
			})
		}
	}
	slices.SortFunc(out, func(a, b triKey) int {
		for i := range 3 {
			if c := cmpKey(a[i], b[i]); c != 0 {
				return c
			}
		}
		return 0
	})
	return out
}

func cmpKey(a, b [3]int64) int {
	for i := range 3 {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// openEdges counts the directed edges of tris with no opposite edge, and the edges used more than once in one direction: zero both for a closed, consistently wound surface.
func openEdges(tris []triKey) (open, doubled int) {
	count := map[[2][3]int64]int{}
	for _, t := range tris {
		for e := range 3 {
			count[[2][3]int64{t[e], t[(e+1)%3]}]++
		}
	}
	for e, n := range count {
		if n > 1 {
			doubled++
		}
		if count[[2][3]int64{e[1], e[0]}] != n {
			open++
		}
	}
	return open, doubled
}

// TestApplyCoversEveryTriangleOnce cuts the arm at upperarm and at hand, inside it: the body and the two pieces hold every original triangle exactly once, and the caps add the only new ones.
func TestApplyCoversEveryTriangleOnce(t *testing.T) {
	orig := trianglesOf(armScene(t, tubeMesh(12, false, false)).Drawables...)
	b, res := applyArm(t, "upperarm", "hand")
	got := trianglesOf(drawable(b, "tube"), drawable(b, "upperarm_piece"), drawable(b, "hand_piece"))
	if !slices.Equal(got, orig) {
		t.Fatalf("body and pieces hold %d triangles, the arm %d, or different ones", len(got), len(orig))
	}
	upper, hand := res.Manifest.Cuts[0], res.Manifest.Cuts[1]
	if upper.Parent != "" || hand.Parent != "upperarm" {
		t.Errorf("parents %q and %q", upper.Parent, hand.Parent)
	}
	if upper.Triangles == 0 || hand.Triangles == 0 || res.Triangles+upper.Triangles+hand.Triangles != len(orig) {
		t.Errorf("counts body %d, upperarm %d, hand %d of %d", res.Triangles, upper.Triangles, hand.Triangles, len(orig))
	}
	if upper.Loops != 1 || hand.Loops != 1 {
		t.Errorf("loops %d and %d, want one each", upper.Loops, hand.Loops)
	}
	// The cut follows the weights: the body ends near x = 1, the hand piece starts near 1.6.
	for _, v := range drawable(b, "tube").Parts[0].Mesh.Positions {
		if v.X > 1.15 {
			t.Fatalf("the body keeps a vertex at x = %v", v.X)
		}
	}
	for _, v := range drawable(b, "hand_piece").Parts[0].Mesh.Positions {
		if v.X < 1.45 {
			t.Fatalf("the hand piece reaches back to x = %v", v.X)
		}
	}
	if len(res.Diagnostics) != 0 {
		t.Errorf("diagnostics %+v", res.Diagnostics)
	}
}

// TestCapsCloseEachRegion checks that every region, closed by its caps, is watertight: the body with the upperarm stump, the upper arm with its cap and the hand stump, and the hand with its cap.
func TestCapsCloseEachRegion(t *testing.T) {
	b, res := applyArm(t, "upperarm", "hand")
	for _, region := range [][]string{
		{"tube", "upperarm_stump"},
		{"upperarm_piece", "upperarm_cap", "hand_stump"},
		{"hand_piece", "hand_cap"},
	} {
		var ds []*scenemodel.Drawable
		for _, name := range region {
			d := drawable(b, name)
			if d == nil {
				t.Fatalf("no node %s", name)
			}
			ds = append(ds, d)
		}
		if open, doubled := openEdges(trianglesOf(ds...)); open != 0 || doubled != 0 {
			t.Errorf("%v: %d open and %d doubled edges", region, open, doubled)
		}
	}
	for _, name := range []string{"upperarm_stump", "upperarm_cap"} {
		p := drawable(b, name).Parts[0]
		if p.Material.Name != DefaultCapMaterial || len(p.Mesh.UVs) != len(p.Mesh.Positions) || len(p.Mesh.Normals) != len(p.Mesh.Positions) {
			t.Errorf("%s: material %q, %d UVs and %d normals for %d vertices", name, p.Material.Name, len(p.Mesh.UVs), len(p.Mesh.Normals), len(p.Mesh.Positions))
		}
		for _, uv := range p.Mesh.UVs {
			if uv.X < -1e-4 || uv.X > 1+1e-4 || uv.Y < -1e-4 || uv.Y > 1+1e-4 {
				t.Fatalf("%s: UV %v outside [0, 1]", name, uv)
			}
		}
	}
	// The stump domes out toward where the arm was, past the seam at x = 1.
	stump := drawable(b, "upperarm_stump").Parts[0].Mesh.Positions
	if top := stump[len(stump)-1]; top.X <= 1.0 {
		t.Errorf("the stump's top is at x = %v, not domed out", top.X)
	}
	if n := res.normals["upperarm"]; n.X < 0.99 {
		t.Errorf("the stump faces %v, want +X", n)
	}
}

// TestPieceSkinsOnlyItsBones exports the upper arm as a standalone piece: its skin is the cut joint and the joints under it, the cut joint becomes a root at the origin, every vertex weighs only on the piece's joints, and the piece draws where it hung, moved by the cut joint's rest transform.
func TestPieceSkinsOnlyItsBones(t *testing.T) {
	b0 := armScene(t, tubeMesh(12, false, false))
	_, res := applyArm(t, "upperarm", "hand")
	p := res.Piece("upperarm")
	if p == nil || len(p.Drawables) != 1 {
		t.Fatalf("piece %+v", p)
	}
	d := p.Drawables[0]
	var names []string
	for _, j := range d.Skin.Joints {
		names = append(names, j.Name)
	}
	if !slices.Equal(names, []string{"upperarm", "hand", "tip"}) || !slices.Equal(res.Manifest.Cuts[0].Bones, names) {
		t.Fatalf("joints %v, manifest bones %v", names, res.Manifest.Cuts[0].Bones)
	}
	if w := d.Skin.Joints[0].WorldMatrix(); !w.ApproxEqual(math3d.Mat4Identity(), 1e-6) || d.Skin.Joints[0].Parent().Parent() != nil {
		t.Errorf("the root joint is at %v under %v", w, d.Skin.Joints[0].Parent())
	}
	if pos := d.Skin.Joints[1].WorldTransform().Pos; pos.Sub(math3d.Vec3{X: 0.6}).Len() > 1e-5 {
		t.Errorf("hand at %v, want 0.6 along the root", pos)
	}
	var tris int
	for _, part := range d.Parts {
		tris += len(part.Mesh.Indices) / 3
		for v := range part.Mesh.Positions {
			if x := part.Mesh.Positions[v].X; x < -0.25 || x > 1.05 {
				t.Errorf("vertex at x = %v, want the arm from its root", x)
			}
			w := part.Skin.Weights[v]
			if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-4 {
				t.Fatalf("weights %v sum to %v", w, s)
			}
			for k, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
				if x > 0 && int(part.Skin.Joints[v][k]) >= len(names) {
					t.Fatalf("vertex weighs on joint %d of %d", part.Skin.Joints[v][k], len(names))
				}
			}
		}
	}
	c := res.Manifest.Cuts[0]
	if want := c.Triangles + res.Manifest.Cuts[1].Triangles + c.CapTriangles; tris != want {
		t.Errorf("the piece has %d triangles, want %d", tris, want)
	}
	if c.Rest.Translation != [3]float64{1, 0, 0} {
		t.Errorf("rest %v", c.Rest)
	}
	// Moved back by its rest transform, the piece lies on the original arm's surface.
	orig := map[[3]int64]bool{}
	for _, v := range b0.Drawables[0].Parts[0].Mesh.Positions {
		orig[weldKey(v)] = true
	}
	for _, v := range d.Parts[0].Mesh.Positions {
		if !orig[weldKey(v.Add(math3d.Vec3{X: 1}))] {
			t.Fatalf("piece vertex %v is not on the arm", v)
		}
	}
	data, err := res.PieceGLB("upperarm")
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := scenelod.GlbParts(data)
	if err != nil {
		t.Fatal(err)
	}
	var entry Cut
	var extras map[string]json.RawMessage
	_ = json.Unmarshal(doc["extras"], &extras)
	if err := json.Unmarshal(extras[ExtrasKey], &entry); err != nil || entry.Joint != "upperarm" {
		t.Errorf("piece extras %s: %v", doc["extras"], err)
	}
}

// TestManifestRoundTrips annotates the export: the manifest in the root's extras decodes to the one Apply returned, the pieces carry their role, and the stumps and caps start hidden through KHR_node_visibility.
func TestManifestRoundTrips(t *testing.T) {
	b, res := applyArm(t, "upperarm", "hand")
	js, err := json.Marshal(res.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var back Manifest
	if err := json.Unmarshal(js, &back); err != nil || !reflect.DeepEqual(back, res.Manifest) {
		t.Fatalf("round trip %+v, %v", back, err)
	}
	data, err := Annotate(b, nil, res)
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := scenelod.GlbParts(data)
	if err != nil {
		t.Fatal(err)
	}
	var extras map[string]json.RawMessage
	_ = json.Unmarshal(doc["extras"], &extras)
	var fromGLB Manifest
	if err := json.Unmarshal(extras[ExtrasKey], &fromGLB); err != nil || !reflect.DeepEqual(fromGLB, res.Manifest) {
		t.Fatalf("extras manifest %+v, %v", fromGLB, err)
	}
	var used []string
	_ = json.Unmarshal(doc["extensionsUsed"], &used)
	if !slices.Contains(used, NodeVisibility) {
		t.Errorf("extensionsUsed %v", used)
	}
	var nodes []struct {
		Name       string `json:"name"`
		Extensions map[string]struct {
			Visible bool `json:"visible"`
		} `json:"extensions"`
		Extras map[string]nodeRole `json:"extras"`
	}
	_ = json.Unmarshal(doc["nodes"], &nodes)
	roles := map[string]string{}
	for _, n := range nodes {
		r, ok := n.Extras[ExtrasKey]
		if !ok {
			continue
		}
		roles[n.Name] = r.Role
		vis, hidden := n.Extensions[NodeVisibility]
		if (r.Role == "piece") == hidden || (hidden && vis.Visible) {
			t.Errorf("%s (%s): visibility %v %v", n.Name, r.Role, hidden, vis)
		}
	}
	want := map[string]string{"upperarm_piece": "piece", "upperarm_stump": "stump", "upperarm_cap": "cap", "hand_piece": "piece", "hand_stump": "stump", "hand_cap": "cap"}
	if !reflect.DeepEqual(roles, want) {
		t.Errorf("roles %v, want %v", roles, want)
	}
	// NSGo Game loads the stumps and caps hidden and the pieces shown.
	loaded, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range loaded.Nodes {
		if r, ok := want[n.Name]; ok && n.Hidden != (r != "piece") {
			t.Errorf("gltf.Load reads %s (%s) as hidden %v", n.Name, r, n.Hidden)
		}
	}
	if c := res.Manifest.Cuts[0]; !slices.Equal(c.Hide, []string{"upperarm_piece", "upperarm_cap", "hand_piece", "hand_cap", "hand_stump"}) || !slices.Equal(c.Show, []string{"upperarm_stump"}) {
		t.Errorf("upperarm hides %v and shows %v", c.Hide, c.Show)
	}
}

// TestApplyIsDeterministic cuts two copies of the arm and gets the same bytes, the standalone pieces included.
func TestApplyIsDeterministic(t *testing.T) {
	var outs [2][]byte
	var pieces [2][]byte
	for i := range outs {
		b, res := applyArm(t, "upperarm", "hand")
		var err error
		if outs[i], err = Annotate(b, nil, res); err != nil {
			t.Fatal(err)
		}
		if pieces[i], err = res.PieceGLB("hand"); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) || !bytes.Equal(pieces[0], pieces[1]) {
		t.Error("two cuts of the same arm differ")
	}
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Severity+" "+d.Code)
	}
	return out
}

// TestApplyDiagnostics reports a cut at a joint nothing weighs on, a cut across a fin where three faces meet an edge, and a cut across an open strip whose boundary never closes.
func TestApplyDiagnostics(t *testing.T) {
	_, res := applyArm(t, "tip")
	if got := codes(res.Diagnostics); !slices.Equal(got, []string{"error " + diag.CodeDismemberWeakBoundary}) {
		t.Errorf("tip: %v", got)
	}

	fin := armScene(t, tubeMesh(12, false, true))
	r, err := Apply(fin, Options{Cuts: []string{"upperarm"}, Dome: DefaultDome})
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(r.Diagnostics); !slices.Contains(got, "warning "+diag.CodeDismemberNonManifold) {
		t.Errorf("fin: %v", got)
	}

	// Half the tube: a strip cut across leaves two open chains, not loops.
	strip := tubeMesh(12, true, false)
	var idx []uint32
	for t := 0; t+2 < len(strip.Indices); t += 3 {
		if strip.Positions[strip.Indices[t]].Y >= -1e-6 && strip.Positions[strip.Indices[t+1]].Y >= -1e-6 && strip.Positions[strip.Indices[t+2]].Y >= -1e-6 {
			idx = append(idx, strip.Indices[t:t+3]...)
		}
	}
	strip.Indices = idx
	r, err = Apply(armScene(t, strip), Options{Cuts: []string{"upperarm"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(r.Diagnostics); !slices.Equal(got, []string{"warning " + diag.CodeDismemberCapOpen}) {
		t.Errorf("strip: %v", got)
	}
}

// TestApplyErrors refuses unknown and repeated joints, no cuts and a model without a skin.
func TestApplyErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		cuts []string
	}{
		{"unknown", []string{"wing"}},
		{"twice", []string{"hand", "hand"}},
		{"none", nil},
		{"empty", []string{" "}},
	} {
		if _, err := Apply(armScene(t, tubeMesh(8, false, false)), Options{Cuts: tc.cuts}); err == nil {
			t.Errorf("%s: no error", tc.name)
		}
	}
	b := armScene(t, tubeMesh(8, false, false))
	b.Drawables[0].Skin = nil
	if _, err := Apply(b, Options{Cuts: []string{"hand"}}); err == nil {
		t.Error("unskinned: no error")
	}
}
