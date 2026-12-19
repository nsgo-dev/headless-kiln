package interact

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// prop is a test prop of separate boxes with outward winding, each its own island.
type prop struct {
	v [][3]float64
	t [][3]int32
}

func (p *prop) box(lo, hi vec) {
	base := int32(len(p.v))
	for k := range 2 {
		for j := range 2 {
			for i := range 2 {
				p.v = append(p.v, vec{[]float64{lo[0], hi[0]}[i], []float64{lo[1], hi[1]}[j], []float64{lo[2], hi[2]}[k]})
			}
		}
	}
	// Corners are indexed i + 2j + 4k for x, y and z; each quad runs counter-clockwise seen from outside.
	for _, q := range [][4]int32{{0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 2, 3, 1}, {4, 5, 7, 6}} {
		p.t = append(p.t, [3]int32{base + q[0], base + q[1], base + q[2]}, [3]int32{base + q[0], base + q[2], base + q[3]})
	}
}

// chair is a 0.46 m seat on four legs with a backrest along -Z, facing +Z.
func chair() *prop {
	p := &prop{}
	p.box(vec{-0.22, 0.42, -0.22}, vec{0.22, 0.46, 0.22})
	for _, x := range []float64{-0.22, 0.18} {
		for _, z := range []float64{-0.22, 0.18} {
			p.box(vec{x, 0, z}, vec{x + 0.04, 0.42, z + 0.04})
		}
	}
	p.box(vec{-0.22, 0.46, -0.22}, vec{0.22, 0.95, -0.18})
	return p
}

// bench is a backless 1.6 m bench along X on two end slabs.
func bench() *prop {
	p := &prop{}
	p.box(vec{-0.8, 0.41, -0.2}, vec{0.8, 0.45, 0.2})
	p.box(vec{-0.75, 0, -0.18}, vec{-0.69, 0.41, 0.18})
	p.box(vec{0.69, 0, -0.18}, vec{0.75, 0.41, 0.18})
	return p
}

// ladder is an upright ladder of six rungs at 0.3 m steps before a 1.9 m platform behind it along -Z.
func ladder() *prop {
	p := &prop{}
	for _, x := range []float64{-0.24, 0.2} {
		p.box(vec{x, 0, -0.02}, vec{x + 0.04, 2, 0.02})
	}
	for k := 1; k <= 6; k++ {
		y := 0.3 * float64(k)
		p.box(vec{-0.2, y - 0.015, -0.015}, vec{0.2, y + 0.015, 0.015})
	}
	p.box(vec{-0.5, 0, -1.5}, vec{0.5, 1.9, -0.25})
	return p
}

// cabinet is a 0.9 m cabinet with a bar handle standing 1 cm off its +Z face.
func cabinet() *prop {
	p := &prop{}
	p.box(vec{-0.4, 0, -0.3}, vec{0.4, 0.9, 0.3})
	p.box(vec{-0.08, 0.7, 0.31}, vec{0.08, 0.73, 0.34})
	return p
}

func ofKind(as []Anchor, kind string) []Anchor {
	var out []Anchor
	for _, a := range as {
		if a.Kind == kind {
			out = append(out, a)
		}
	}
	return out
}

func near(a, b vec, tol float64) bool {
	for k := range 3 {
		if math.Abs(a[k]-b[k]) > tol {
			return false
		}
	}
	return true
}

func TestChairSit(t *testing.T) {
	c := chair()
	got := Find(c.v, c.t, DefaultHeight)
	if len(got) != 1 {
		t.Fatalf("anchors = %+v, want one sit", got)
	}
	a := got[0]
	if a.Name != "socket_sit_0" || a.Kind != KindSit || a.Clip != "sit" || a.Height != DefaultHeight {
		t.Fatalf("anchor = %+v", a)
	}
	if a.Forward != (vec{0, 0, 1}) || a.Rotation != [4]float64{0, 0, 0, 1} {
		t.Errorf("forward %v rotation %v, want +Z away from the backrest", a.Forward, a.Rotation)
	}
	if !near(a.Contact, vec{0, 0.46, 0.02}, 0.06) || a.Position[1] != 0 || math.Abs(a.Position[2]-a.Contact[2]-0.1) > 1e-9 {
		t.Errorf("contact %v position %v", a.Contact, a.Position)
	}
	// A 2.4 m character's seat is 0.51 m or higher: the chair is too low for it.
	if got := Find(c.v, c.t, 2.4); len(ofKind(got, KindSit)) != 0 {
		t.Errorf("2.4 m character sits on a 0.46 m chair: %+v", got)
	}
}

func TestBenchSitsBothSides(t *testing.T) {
	b := bench()
	got := Find(b.v, b.t, DefaultHeight)
	sits := ofKind(got, KindSit)
	if len(sits) != 4 || len(got) != 4 {
		t.Fatalf("anchors = %+v, want two sits on each long side", got)
	}
	front, back := 0, 0
	for _, s := range sits {
		switch s.Forward {
		case vec{0, 0, 1}:
			front++
		case vec{0, 0, -1}:
			back++
		}
		if math.Abs(math.Abs(s.Contact[0])-0.4) > 0.06 || math.Abs(s.Contact[1]-0.45) > 1e-9 {
			t.Errorf("sit contact %v, want a quarter of the bench in from either end", s.Contact)
		}
	}
	if front != 2 || back != 2 {
		t.Errorf("%d front and %d back sits", front, back)
	}
}

func TestLadderEntryAndExit(t *testing.T) {
	l := ladder()
	got := Find(l.v, l.t, DefaultHeight)
	bottom, top := ofKind(got, KindLadderBottom), ofKind(got, KindLadderTop)
	if len(bottom) != 1 || len(top) != 1 {
		t.Fatalf("anchors = %+v, want one ladder entry and exit", got)
	}
	if b := bottom[0]; b.Clip != "climb" || b.Forward != (vec{0, 0, -1}) || !near(b.Position, vec{0, 0, 0.35}, 1e-6) || !near(b.Contact, vec{0, 0.315, 0}, 1e-6) {
		t.Errorf("bottom = %+v", b)
	}
	if e := top[0]; e.Forward != (vec{0, 0, -1}) || !near(e.Position, vec{0, 1.9, -0.3}, 1e-6) || !near(e.Contact, vec{0, 1.815, 0}, 1e-6) {
		t.Errorf("top = %+v, want the exit on the platform", e)
	}
	if g := ofKind(got, KindGrab); len(g) != 0 {
		t.Errorf("rungs read as handles: %+v", g)
	}
}

func TestCabinetGrabAndLean(t *testing.T) {
	c := cabinet()
	got := Find(c.v, c.t, DefaultHeight)
	grabs := ofKind(got, KindGrab)
	if len(grabs) != 1 {
		t.Fatalf("anchors = %+v, want one grab", got)
	}
	if g := grabs[0]; g.Clip != "interact" || g.Forward != (vec{0, 0, -1}) || g.Rotation != [4]float64{0, 1, 0, 0} || !near(g.Contact, vec{0, 0.715, 0.325}, 1e-6) || !near(g.Position, vec{0, 0, 0.725}, 1e-6) {
		t.Errorf("grab = %+v", g)
	}
	leans := ofKind(got, KindLean)
	if len(leans) != 4 {
		t.Fatalf("leans = %+v, want one on each side", leans)
	}
	for _, l := range leans {
		if l.Clip != "" || math.Abs(l.Contact[1]-0.9) > 1e-9 || l.Position[1] != 0 {
			t.Errorf("lean = %+v", l)
		}
	}
}

func TestLeaningLadderClimbsFromTheOpenSide(t *testing.T) {
	// Rungs step 0.1 m toward -Z per 0.3 m up: the ladder leans on something behind it, so the climber stands on +Z.
	p := &prop{}
	p.box(vec{-1, 0, -1}, vec{1, 0.01, 1})
	for k := range 5 {
		y, z := 0.3*float64(k+1), -0.1*float64(k+1)
		p.box(vec{-0.2, y - 0.015, z - 0.015}, vec{0.2, y + 0.015, z + 0.015})
	}
	got := Find(p.v, p.t, DefaultHeight)
	bottom, top := ofKind(got, KindLadderBottom), ofKind(got, KindLadderTop)
	if len(bottom) != 1 || len(top) != 1 || len(got) != 2 {
		t.Fatalf("anchors = %+v", got)
	}
	// The line of the rung tops meets the floor at z 0.005, 0.35 before which the climber stands.
	if b := bottom[0]; b.Forward != (vec{0, 0, -1}) || !near(b.Position, vec{0, 0, 0.355}, 1e-3) {
		t.Errorf("bottom = %+v", b)
	}
	if e := top[0]; !near(e.Position, vec{0, 1.515, -0.38}, 1e-3) {
		t.Errorf("top = %+v, want it on the top rung with no floor past it", e)
	}
}

func TestStackedHandlesAreNoLadder(t *testing.T) {
	p := &prop{}
	p.box(vec{-0.3, 0, -0.3}, vec{0.3, 1.2, 0.3})
	for _, y := range []float64{0.3, 0.6, 0.9} {
		p.box(vec{-0.15, y, 0.31}, vec{0.15, y + 0.03, 0.34})
	}
	got := Find(p.v, p.t, DefaultHeight)
	if len(ofKind(got, KindLadderBottom)) != 0 || len(ofKind(got, KindGrab)) != 3 {
		t.Fatalf("anchors = %+v, want three grabs and no ladder", got)
	}
}

func TestFindDeterministic(t *testing.T) {
	for _, p := range []*prop{chair(), bench(), ladder(), cabinet()} {
		a, b := Find(p.v, p.t, DefaultHeight), Find(p.v, p.t, DefaultHeight)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("two runs differ:\n%+v\n%+v", a, b)
		}
	}
}

// writeGLB writes p as one mesh node.
func writeGLB(t *testing.T, path string, p *prop) {
	t.Helper()
	pos := make([]math3d.Vec3, len(p.v))
	nrm := make([]math3d.Vec3, len(p.v))
	for i, v := range p.v {
		pos[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		nrm[i] = math3d.Vec3{Y: 1}
	}
	var idx []uint32
	for _, tr := range p.t {
		idx = append(idx, uint32(tr[0]), uint32(tr[1]), uint32(tr[2]))
	}
	root, obj := scene3d.NewNode("main"), scene3d.NewNode("prop")
	if err := root.AddChild(obj); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": obj},
		Drawables: []*scenemodel.Drawable{{Node: obj, Object: "prop", Parts: []scenemodel.Part{{
			Mesh: render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}, MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{Name: "wood", BaseColor: math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.2, W: 1}, Roughness: 0.7},
		}}}},
		Meshes: 1, Materials: 1,
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWriteSocketsAndSidecars(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cabinet.glb")
	writeGLB(t, in, cabinet())
	out := filepath.Join(dir, "out", "cabinet.glb")
	rep, err := Write(in, out, Options{Engines: []string{"unity", "unreal", "godot"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Counts[KindGrab] != 1 || rep.Counts[KindLean] != 4 || len(rep.Written) != 6 {
		t.Fatalf("report = %+v", rep)
	}
	glb, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	sockets, err := authorcrowd.ListSockets(glb)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]authormeshislands.SocketEntry{}
	for _, s := range sockets {
		byName[s.Name] = s
	}
	g, ok := byName["socket_grab_0"]
	if !ok || len(sockets) != 5 {
		t.Fatalf("sockets = %+v", sockets)
	}
	if !near(g.WorldPosition, vec{0, 0, 0.725}, 1e-6) || !near(g.WorldForward, vec{0, 0, -1}, 1e-6) {
		t.Errorf("grab socket at %v facing %v", g.WorldPosition, g.WorldForward)
	}

	var ue Sidecar
	data, err := os.ReadFile(filepath.Join(dir, "out", "cabinet.interact.unreal.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &ue); err != nil {
		t.Fatal(err)
	}
	ug := ofKind(ue.Anchors, KindGrab)
	if ue.Engine != "unreal" || ue.Height != 180 || len(ug) != 1 || !near(ug[0].Position, vec{0, 72.5, 0}, 1e-6) || !near(ug[0].Forward, vec{0, -1, 0}, 1e-6) {
		t.Errorf("unreal sidecar = %+v", ue)
	}
	script, err := os.ReadFile(filepath.Join(dir, "out", "cabinet_interact_unreal.py"))
	if err != nil || !strings.Contains(string(script), `"cabinet.interact.unreal.json"`) {
		t.Errorf("unreal script: %v\n%s", err, script)
	}

	// A rerun on its own output replaces its anchors instead of adding more.
	rep2, err := Write(out, filepath.Join(dir, "again.glb"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep2.Replaced) != 5 || len(rep2.Anchors) != 5 {
		t.Errorf("rerun replaced %v and found %d anchors", rep2.Replaced, len(rep2.Anchors))
	}
	glb2, _ := os.ReadFile(filepath.Join(dir, "again.glb"))
	if s2, _ := authorcrowd.ListSockets(glb2); len(s2) != 5 {
		t.Errorf("rerun sockets = %+v", s2)
	}
}
