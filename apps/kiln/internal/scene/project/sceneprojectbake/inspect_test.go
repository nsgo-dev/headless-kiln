package sceneprojectbake

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneinspect"
)

// inspectSize is the output size the inspect tests measure screen boxes at.
var inspectSize = scenescatter.InspectOptions{Width: 64, Height: 36}

// inspectFixture loads testdata/inspect/name.scene.yaml, which must build cleanly, and inspects it with o (Width and Height default to inspectSize). Diagnostic files are reduced to their base names.
func inspectFixture(t *testing.T, name string, o scenescatter.InspectOptions) (*sceneclothedit1.Scene, *scenescatter.Report, []diag.Diagnostic) {
	t.Helper()
	s, lds, err := sceneclothedit1.Load(filepath.Join("testdata", "inspect", name+".scene.yaml"), scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(lds) {
		t.Fatalf("Load(%s): %v\n%s", name, err, dump(lds))
	}
	if o.Width == 0 {
		o.Width, o.Height = inspectSize.Width, inspectSize.Height
	}
	rep, ds := sceneinspect.Inspect(s, o)
	if rep == nil {
		t.Fatalf("Inspect(%s) returned no report", name)
	}
	for i := range ds {
		ds[i].File = filepath.Base(ds[i].File)
	}
	return s, rep, ds
}

// codes returns the diagnostics with code.
func codes(ds []diag.Diagnostic, code string) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range ds {
		if d.Code == code {
			out = append(out, d)
		}
	}
	return out
}

func node(t *testing.T, rep *scenescatter.Report, id string) scenescatter.NodeInfo {
	t.Helper()
	for _, n := range rep.Nodes {
		if n.ID == id {
			return n
		}
	}
	t.Fatalf("no node %q", id)
	return scenescatter.NodeInfo{}
}

// inspectGolden is what testdata/inspect/*.inspect.json holds.
type inspectGolden struct {
	Report      *scenescatter.Report `json:"report"`
	Diagnostics []diag.Diagnostic    `json:"diagnostics"`
}

// TestInspectGolden pins the whole report of the two-box fixture with every node: bounds, screen boxes, triangle counts, islands and the shadow map. Rewrite it with go test ./internal/scene -run TestInspectGolden -update.
func TestInspectGolden(t *testing.T) {
	_, rep, ds := inspectFixture(t, "two-box", scenescatter.InspectOptions{Nodes: true})
	if ds == nil {
		ds = []diag.Diagnostic{}
	}
	got, err := json.MarshalIndent(inspectGolden{Report: rep, Diagnostics: ds}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", "inspect", "two-box.inspect.json")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/scene -run TestInspectGolden -update)", err)
	}
	if !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Errorf("report differs from %s (rerun with -update after checking it):\n%s", path, got)
	}
}

// TestInspectTwoBox checks the two-box facts independently of the golden.
func TestInspectTwoBox(t *testing.T) {
	_, rep, ds := inspectFixture(t, "two-box", scenescatter.InspectOptions{Nodes: true, AnimatedBy: func(id string) []string {
		if id == "stack" {
			return []string{"spin"}
		}
		return nil
	}})
	if len(ds) != 0 {
		t.Errorf("diagnostics on a clean scene:\n%s", dump(ds))
	}
	want := scenescatter.Counts{Objects: 6, Drawables: 3, Lights: 1, Cameras: 1, Vertices: 4 + 24 + 24, Triangles: 2 + 12 + 12, Meshes: 2, Materials: 1}
	if rep.Counts != want {
		t.Errorf("counts = %+v, want %+v", rep.Counts, want)
	}
	if rep.Camera == nil || rep.Camera.Object != "cam" || rep.Camera.FOVDeg != 45 || rep.Camera.Projection != "perspective" || rep.Camera.Position != (scenecore2.Vec{0, 1.5, 5}) || rep.Camera.Aspect != scenecore2.R4(64.0/36) {
		t.Errorf("camera = %+v", rep.Camera)
	}
	if ids := nodeIDs(rep); !slices.Equal(ids, []string{"cam", "sun", "ground", "stack", "box_a", "box_b"}) {
		t.Errorf("nodes in order %v", ids)
	}

	a := node(t, rep, "box_a")
	if a.Kind != "mesh" || a.Parent != "stack" || a.Line != lineOf(t, "inspect/two-box", "box_a", "box_a") || a.Triangles != 12 || a.DegenerateTriangles != 0 || !a.CastsShadow {
		t.Errorf("box_a = %+v", a)
	}
	if a.AABB == nil || *a.AABB != (scenecore4.Box{Min: scenecore2.Vec{-0.5, 0, -0.5}, Max: scenecore2.Vec{0.5, 1, 0.5}}) {
		t.Errorf("box_a aabb = %+v", a.AABB)
	}
	b := node(t, rep, "box_b")
	if b.World.RotDeg[1] != scenescatter.Rd(0.5) || b.World.Scale != (scenecore2.Vec{0.5, 0.5, 0.5}) || b.World.Pos != (scenecore2.Vec{0.25, 1.25, 0}) {
		t.Errorf("box_b world = %+v", b.World)
	}
	st := node(t, rep, "stack")
	if st.Kind != "group" || st.AABB != nil || st.SubtreeAABB == nil || st.SubtreeAABB.Max[1] != 1.5 || !slices.Equal(st.AnimatedBy, []string{"spin"}) {
		t.Errorf("stack = %+v", st)
	}
	for _, id := range []string{"ground", "box_a", "box_b"} {
		sc := node(t, rep, id).Screen
		if sc == nil || !sc.InFrustum || sc.BehindCamera || sc.BBoxPx == nil || sc.AreaFrac <= 0 || sc.AreaFrac > 1 {
			t.Fatalf("%s screen = %+v", id, sc)
		}
		px := sc.BBoxPx
		if px[0] < 0 || px[1] < 0 || px[2] > 64 || px[3] > 36 || px[0] >= px[2] || px[1] >= px[3] {
			t.Errorf("%s bboxPx = %v", id, *px)
		}
	}
	// box_b sits on box_a, so it is drawn higher in the image (smaller y).
	if node(t, rep, "box_b").Screen.BBoxPx[1] >= a.Screen.BBoxPx[1] {
		t.Error("box_b is not above box_a on screen")
	}
	if c := node(t, rep, "cam"); c.Kind != "camera" || c.Screen != nil || c.SubtreeAABB != nil {
		t.Errorf("cam = %+v", c)
	}
	if l := node(t, rep, "sun"); l.Kind != "light" {
		t.Errorf("sun = %+v", l)
	}

	if len(rep.Islands) != 1 || !rep.Islands[0].Grounded || !slices.Equal(rep.Islands[0].Members, []string{"ground", "box_a", "box_b"}) {
		t.Errorf("islands = %+v", rep.Islands)
	}

	if len(rep.Lights) != 1 {
		t.Fatalf("lights = %+v", rep.Lights)
	}
	sun := rep.Lights[0]
	// The scene spans [-2,0,-2]..[2,1.5,2]: diagonal 5.852, times 1.02 is 5.969, rounded up to a sixteenth of 8 is a 6 m wide map.
	if !sun.ShadowActive || sun.ShadowMapPx != 512 || sun.ShadowTexelWorld != scenecore2.R4(float32(6)/512) {
		t.Errorf("sun = %+v", sun)
	}
	if rep.WorldBounds == nil || *rep.WorldBounds != (scenecore4.Box{Min: scenecore2.Vec{-2, 0, -2}, Max: scenecore2.Vec{2, 1.5, 2}}) {
		t.Errorf("worldBounds = %+v", rep.WorldBounds)
	}
}

func nodeIDs(rep *scenescatter.Report) []string {
	ids := make([]string, len(rep.Nodes))
	for i, n := range rep.Nodes {
		ids[i] = n.ID
	}
	return ids
}

func TestFloatingPart(t *testing.T) {
	_, rep, ds := inspectFixture(t, "floating", scenescatter.InspectOptions{})
	fl := codes(ds, diag.CodeFloatingPart)
	if len(fl) != 1 {
		t.Fatalf("floating-part findings:\n%s", dump(ds))
	}
	d := fl[0]
	if d.Severity != diag.Warning || d.Stage != diag.StageScene || d.Object != "lamp" || d.Line != lineOf(t, "inspect/floating", "lamp", "lamp") || d.Column == 0 {
		t.Errorf("finding = %+v", d)
	}
	// The bulb (x 0..0.2, bottom y 2.2) is the island's closest point to the ground island: it is right above the edge of the peg (x 0.2..0.4, top y 1.1).
	if d.Suggest == nil || d.Suggest.Object != "lamp" || d.Suggest.PosDelta != [3]float32{0, -1.1, 0} {
		t.Errorf("suggest = %+v", d.Suggest)
	}
	want := []scenescatter.Island{{Members: []string{"ground", "table", "peg"}, Grounded: true}, {Members: []string{"shade", "bulb"}, Grounded: false}}
	if len(rep.Islands) != len(want) {
		t.Fatalf("islands = %+v", rep.Islands)
	}
	for i := range want {
		if !slices.Equal(rep.Islands[i].Members, want[i].Members) || rep.Islands[i].Grounded != want[i].Grounded {
			t.Errorf("island %d = %+v, want %+v", i, rep.Islands[i], want[i])
		}
	}

	// Applying the suggested move makes the lamp rest on the table.
	data, err := os.ReadFile(filepath.Join("testdata", "inspect", "floating.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(string(data), "      - id: lamp\n        x: 0.1\n", "      - id: lamp\n        x: 0.1\n        \"y\": -1.1\n", 1)
	if moved == string(data) {
		t.Fatal("fixture layout changed")
	}
	path := filepath.Join(t.TempDir(), "moved.scene.yaml")
	if err := os.WriteFile(path, []byte(moved), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r2, ds2 := sceneinspect.Inspect(s, inspectSize)
	if len(codes(ds2, diag.CodeFloatingPart)) != 0 || len(r2.Islands) != 1 || !r2.Islands[0].Grounded {
		t.Errorf("after the move: islands %+v\n%s", r2.Islands, dump(ds2))
	}
}

// TestFloatingByHull checks that islands are measured by the drawables' convex hulls, not their bounds: a leaning rod whose bounds overlap the table's but which passes 0.54 m from it floats, and the suggested move is the shortest one, along the corner's normal to the rod, after which it touches.
func TestFloatingByHull(t *testing.T) {
	_, rep, ds := inspectFixture(t, "leaning", scenescatter.InspectOptions{})
	want := []scenescatter.Island{{Members: []string{"ground", "table"}, Grounded: true}, {Members: []string{"rod"}, Grounded: false}}
	if len(rep.Islands) != len(want) {
		t.Fatalf("islands = %+v", rep.Islands)
	}
	for i := range want {
		if !slices.Equal(rep.Islands[i].Members, want[i].Members) || rep.Islands[i].Grounded != want[i].Grounded {
			t.Errorf("island %d = %+v, want %+v", i, rep.Islands[i], want[i])
		}
	}
	fl := codes(ds, diag.CodeFloatingPart)
	if len(fl) != 1 || fl[0].Object != "rod" || fl[0].Suggest == nil {
		t.Fatalf("floating-part findings:\n%s", dump(ds))
	}
	// The table's corner (0.5, 1) lies on the rod's perpendicular through its centre, 0.4*sqrt(2) from its axis, so the gap is that less half the rod's 0.05 width, straight down and to the left at 45 degrees.
	d := fl[0].Suggest.PosDelta
	gap := 0.4*math.Sqrt2 - 0.025
	if math.Abs(float64(d[0])+gap/math.Sqrt2) > 1e-3 || math.Abs(float64(d[1])+gap/math.Sqrt2) > 1e-3 || math.Abs(float64(d[2])) > 1e-3 {
		t.Errorf("suggested move %v, want about (%.4f, %.4f, 0)", d, -gap/math.Sqrt2, -gap/math.Sqrt2)
	}
}

func TestFramingChecks(t *testing.T) {
	_, rep, ds := inspectFixture(t, "framing", scenescatter.InspectOptions{Nodes: true})
	check := func(code, severity, object string) {
		t.Helper()
		got := codes(ds, code)
		if len(got) != 1 || got[0].Object != object || got[0].Severity != severity || got[0].Line != lineOf(t, "inspect/framing", object, object) {
			t.Errorf("%s: got\n%s", code, dump(got))
		}
	}
	check(diag.CodeOutsideView, diag.Error, "far_left")
	check(diag.CodeBehindCamera, diag.Warning, "post")
	check(diag.CodeTooSmall, diag.Warning, "pebble")
	if len(ds) != 3 {
		t.Errorf("want exactly the three framing findings:\n%s", dump(ds))
	}
	if sc := node(t, rep, "far_left").Screen; sc.InFrustum || sc.BBoxPx != nil || sc.AreaFrac != 0 {
		t.Errorf("far_left screen = %+v", sc)
	}
	if sc := node(t, rep, "post").Screen; !sc.InFrustum || !sc.BehindCamera {
		t.Errorf("post screen = %+v", sc)
	}
	if sc := node(t, rep, "pebble").Screen; !sc.InFrustum || sc.AreaFrac*64*36 >= scenescatter.TooSmallPx {
		t.Errorf("pebble screen = %+v", sc)
	}
}

func TestCameraInsideAndNoLights(t *testing.T) {
	_, _, ds := inspectFixture(t, "inside", scenescatter.InspectOptions{})
	in := codes(ds, diag.CodeCameraInside)
	if len(in) != 1 || in[0].Object != "room" || in[0].Severity != diag.Warning || in[0].Line != lineOf(t, "inspect/inside", "room", "room") {
		t.Errorf("camera-inside:\n%s", dump(ds))
	}
	nl := codes(ds, diag.CodeNoLights)
	if len(nl) != 1 || nl[0].Severity != diag.Warning || nl[0].Object != "" || nl[0].File != "inside.scene.yaml" {
		t.Errorf("no-lights:\n%s", dump(ds))
	}
	if diag.HasErrors(ds) {
		t.Errorf("errors:\n%s", dump(ds))
	}
}

func TestCoarseShadow(t *testing.T) {
	_, rep, ds := inspectFixture(t, "coarse", scenescatter.InspectOptions{})
	cs := codes(ds, diag.CodeCoarseShadow)
	if len(cs) != 1 || cs[0].Severity != diag.Info || cs[0].Object != "sun" || cs[0].Field != "layers[0].objects[1].light.shadows" || cs[0].Line != lineOf(t, "inspect/coarse", "sun", "shadows") {
		t.Fatalf("coarse-shadow:\n%s", dump(ds))
	}
	if !strings.Contains(cs[0].Message, `"dice"`) {
		t.Errorf("message does not name the smallest caster: %s", cs[0].Message)
	}
	// The ground's 200 m diagonal (283 m) gives a 320 m shadow map: 0.625 m per texel against a 0.2 m die.
	if rep.Lights[0].ShadowTexelWorld != 0.625 {
		t.Errorf("texel = %v", rep.Lights[0].ShadowTexelWorld)
	}
	// 4096 texels give 0.078 m, still more than a quarter of the die; 8192 give 0.039 m.
	if !strings.Contains(cs[0].Fix, "-shadow-res 8192 (0.0391 m per texel)") || !strings.Contains(cs[0].Fix, "light.shadow.maxDistance") {
		t.Errorf("fix = %s", cs[0].Fix)
	}

	// At -shadow-res 8192 the die's shadow is fine.
	_, rep, ds = inspectFixture(t, "coarse", scenescatter.InspectOptions{ShadowRes: 8192})
	if len(codes(ds, diag.CodeCoarseShadow)) != 0 || rep.Lights[0].ShadowMapPx != 8192 {
		t.Errorf("at 8192: lights %+v, findings:\n%s", rep.Lights, dump(ds))
	}
}

// TestCoarseShadowNamesPart checks that coarse-shadow on a model object names the glTF node whose size it reports, not only the model.
func TestCoarseShadowNamesPart(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	parts, _, err := sceneclothedit1.Load(write("parts.scene.yaml", "version: 4\nname: Parts\nlayers:\n  - name: main\n    objects:\n      - id: body\n        \"y\": 0.25\n        scaleX: 0.5\n        scaleY: 0.5\n        scaleZ: 0.5\n        mesh: box\n      - id: eye\n        \"y\": 0.4\n        posZ: 0.26\n        scaleX: 0.02\n        scaleY: 0.02\n        scaleZ: 0.02\n        mesh: box\n"), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneexportglb.ExportGLB(parts.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	write("models/parts.glb", string(glb))
	data, err := os.ReadFile(filepath.Join("testdata", "inspect", "coarse.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(data), "      - id: dice\n", "      - id: asset\n        model: models/parts.glb\n        x: 0.6\n      - id: dice\n", 1)
	s, lds, err := sceneclothedit1.Load(write("asset.scene.yaml", src), scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(lds) {
		t.Fatalf("Load: %v\n%s", err, dump(lds))
	}
	_, ds := sceneinspect.Inspect(s, inspectSize)
	cs := codes(ds, diag.CodeCoarseShadow)
	if len(cs) != 1 || !strings.Contains(cs[0].Message, `"asset"/eye (0.02 m across)`) {
		t.Errorf("coarse-shadow:\n%s", dump(ds))
	}
}

// TestShadowMaxDistance checks that light.shadow.maxDistance shrinks the measured shadow map as the renderer fits it: the scene's bounds clipped to the cube of that half-width around the camera.
func TestShadowMaxDistance(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "inspect", "coarse.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(data), "          shadows: true\n", "          shadows: true\n          shadow:\n            maxDistance: 3\n", 1)
	if src == string(data) {
		t.Fatal("fixture layout changed")
	}
	path := filepath.Join(t.TempDir(), "near.scene.yaml")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s, lds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(lds) {
		t.Fatalf("Load: %v\n%s", err, dump(lds))
	}
	rep, ds := sceneinspect.Inspect(s, inspectSize)
	if len(codes(ds, diag.CodeCoarseShadow)) != 0 {
		t.Errorf("coarse-shadow with maxDistance 3:\n%s", dump(ds))
	}
	// The camera at (0, 0.6, 1.5): x -3..3, y 0..0.2, z -1.5..4.5, an 8.49 m diagonal, give a 9 m map.
	if got, want := rep.Lights[0].ShadowTexelWorld, scenecore2.R4(9.0/512); got != want {
		t.Errorf("texel = %v, want %v", got, want)
	}
}

func TestNoCamera(t *testing.T) {
	_, rep, ds := inspectFixture(t, "nocam", scenescatter.InspectOptions{Nodes: true})
	nc := codes(ds, diag.CodeNoCamera)
	if len(nc) != 1 || nc[0].Severity != diag.Error || nc[0].Stage != diag.StageScene {
		t.Errorf("no-camera:\n%s", dump(ds))
	}
	if rep.Camera != nil || rep.Nodes[0].Screen != nil || len(codes(ds, diag.CodeNoLights)) != 0 {
		t.Errorf("report = %+v\n%s", rep, dump(ds))
	}
}

func TestInspectNotBuilt(t *testing.T) {
	if rep, ds := sceneinspect.Inspect(nil, inspectSize); rep != nil || ds != nil {
		t.Error("Inspect(nil) reported something")
	}
	if rep, ds := sceneinspect.Inspect(&sceneclothedit1.Scene{}, inspectSize); rep != nil || ds != nil {
		t.Error("Inspect of an unbuilt scene reported something")
	}
}

// TestInspectStable checks that two inspections of the same scene give the same bytes.
func TestInspectStable(t *testing.T) {
	var outs [2][]byte
	for i := range outs {
		_, rep, ds := inspectFixture(t, "floating", scenescatter.InspectOptions{Nodes: true})
		b, err := json.Marshal(inspectGolden{Report: rep, Diagnostics: ds})
		if err != nil {
			t.Fatal(err)
		}
		outs[i] = b
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two inspections differ")
	}
}
