package sceneinspect_test

import (
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneinspect"
)

// thing is a group of boxes, each a centre and a size, at a place in the room.
type thing struct {
	at    [3]float32
	rotY  float32
	extra string // more keys of the group
	boxes [][6]float32
}

func (th thing) yaml(id string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "      - id: %s\n        x: %g\n        \"y\": %g\n        posZ: %g\n        rotY: %g\n%s        children:\n", id, th.at[0], th.at[1], th.at[2], th.rotY, th.extra)
	for i, x := range th.boxes {
		fmt.Fprintf(&b, "          - {id: %s_%d, mesh: box, x: %g, \"y\": %g, posZ: %g, scaleX: %g, scaleY: %g, scaleZ: %g}\n", id, i, x[0], x[1], x[2], x[3], x[4], x[5])
	}
	return b.String()
}

// study is a room of 5 by 4 m with furniture that stands, lies, hangs and leans as it should.
func study() map[string]thing {
	legs := func(x, z, h float32) [][6]float32 {
		return [][6]float32{{-x, h / 2, -z, .05, h, .05}, {x, h / 2, -z, .05, h, .05}, {-x, h / 2, z, .05, h, .05}, {x, h / 2, z, .05, h, .05}}
	}
	return map[string]thing{
		"shell": {boxes: [][6]float32{
			{0, -.05, 0, 5, .1, 4},
			{0, 2.85, 0, 5, .1, 4},
			{0, 1.4, -2.1, 5.4, 2.8, .2},
			{-2.6, 1.4, 0, .2, 2.8, 4},
			{2.6, 1.4, 0, .2, 2.8, 4},
		}},
		"desk":     {at: [3]float32{0, 0, -1.5}, boxes: append(legs(.7, .3, .75), [6]float32{0, .77, 0, 1.5, .04, .7})},
		"chair":    {at: [3]float32{0, 0, -.7}, rotY: 3, boxes: append(legs(.2, .2, .45), [6]float32{0, .47, 0, .45, .04, .45}, [6]float32{0, .74, -.2, .45, .5, .04})},
		"bookcase": {at: [3]float32{-2.3, 0, .4}, rotY: math.Pi / 2, boxes: [][6]float32{{-.6, 1, 0, .04, 2, .35}, {.6, 1, 0, .04, 2, .35}, {0, .1, 0, 1.2, .04, .35}, {0, 1.9, 0, 1.2, .04, .35}}},
		"books":    {at: [3]float32{-.4, .79, -1.5}, rotY: .3, boxes: [][6]float32{{0, .02, 0, .2, .04, .28}, {.01, .06, 0, .2, .04, .28}, {0, .1, 0, .19, .04, .27}}},
		"picture":  {at: [3]float32{.6, 1.6, -1.985}, boxes: [][6]float32{{0, 0, 0, .6, .4, .02}, {0, .21, 0, .64, .02, .03}, {0, -.21, 0, .64, .02, .03}}},
		"pendant":  {at: [3]float32{1, 2.8, .5}, boxes: [][6]float32{{0, -.01, 0, .1, .02, .1}, {0, -.3, 0, .01, .6, .01}, {0, -.65, 0, .3, .12, .3}}},
	}
}

func inspectRoom(t *testing.T, room map[string]thing) []diag.Diagnostic {
	t.Helper()
	return inspectFrom(t, room, `"y": 1.5, posZ: 7`, diag.CodeFloatingPart, diag.CodeSunkPart, diag.CodeInWall)
}

// inspectFrom returns the diagnostics of codes kiln check gives for room seen by a camera at the place at gives.
func inspectFrom(t *testing.T, room map[string]thing, at string, codes ...string) []diag.Diagnostic {
	t.Helper()
	var b strings.Builder
	b.WriteString("version: 4\nname: room\nlayers:\n  - name: main\n    objects:\n      - {id: cam, " + at + ", camera: {fov: 45, current: true}}\n      - {id: sun, rotX: -1, light: {kind: directional}}\n")
	for _, id := range slices.Sorted(maps.Keys(room)) {
		b.WriteString(room[id].yaml(id))
	}
	path := filepath.Join(t.TempDir(), "room.scene.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("%v %v\n%s", err, ds, b.String())
	}
	_, ds = sceneinspect.Inspect(sc, scenescatter.InspectOptions{Width: 64, Height: 36})
	return slices.DeleteFunc(ds, func(d diag.Diagnostic) bool {
		return !slices.Contains(codes, d.Code)
	})
}

// TestContacts misplaces one thing of the room at a time and holds that check finds it and no other, says how far it is off, and that the room is right again after the move check suggests.
func TestContacts(t *testing.T) {
	if ds := inspectRoom(t, study()); len(ds) > 0 {
		t.Fatalf("a room in order: %v", ds)
	}
	for _, tc := range []struct {
		name, id string
		at       [3]float32
		code     string
		says     string     // in the message
		move     [3]float32 // suggested
		beside   []string   // things that move with it
	}{
		{"books over the desk", "books", [3]float32{-.4, 1.01, -1.5}, diag.CodeFloatingPart, `0.22 m above "desk"`, [3]float32{0, -.22, 0}, nil},
		{"books beside the desk", "books", [3]float32{1.5, .79, -1}, diag.CodeFloatingPart, `0.79 m above "shell"`, [3]float32{0, -.79, 0}, nil},
		{"chair in the floor", "chair", [3]float32{0, -.2, -.7}, diag.CodeSunkPart, `0.2 m into "shell"`, [3]float32{0, .2, 0}, nil},
		{"chair on the underside of the floor", "chair", [3]float32{0, -.1, -.7}, diag.CodeSunkPart, `0.1 m into "shell"`, [3]float32{0, .1, 0}, nil},
		{"chair a finger in the floor", "chair", [3]float32{0, -.04, -.7}, diag.CodeSunkPart, `0.04 m into "shell"`, [3]float32{0, .04, 0}, nil},
		{"chair over the floor", "chair", [3]float32{0, .05, -.7}, diag.CodeFloatingPart, `0.05 m above "shell"`, [3]float32{0, -.05, 0}, nil},
		{"bookcase through the wall", "bookcase", [3]float32{-2.6, 0, .4}, diag.CodeInWall, `0.275 m in a wall of "shell"`, [3]float32{.275, 0, 0}, nil},
		{"bookcase half in the wall", "bookcase", [3]float32{-2.45, 0, .4}, diag.CodeInWall, `0.125 m in a wall of "shell"`, [3]float32{.125, 0, 0}, nil},
		{"bookcase mostly behind the wall", "bookcase", [3]float32{-2.65, 0, .4}, diag.CodeInWall, `0.325 m in a wall of "shell"`, [3]float32{.325, 0, 0}, nil},
		{"bookcase behind the inside of the wall", "bookcase", [3]float32{-2.7, 0, .4}, diag.CodeInWall, `0.375 m in a wall of "shell"`, [3]float32{.375, 0, 0}, nil},
		{"picture off the wall", "picture", [3]float32{.6, 1.6, -1.8}, diag.CodeFloatingPart, `0.185 m from "shell"`, [3]float32{0, 0, -.185}, nil},
		{"pendant under the ceiling", "pendant", [3]float32{1, 2.65, .5}, diag.CodeFloatingPart, `0.15 m from "shell"`, [3]float32{0, .15, 0}, nil},
		{"desk with its books", "desk", [3]float32{0, .1, -1.5}, diag.CodeFloatingPart, `0.1 m above "shell" together with "books"`, [3]float32{0, -.1, 0}, []string{"books"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			room := study()
			shift := [3]float32{}
			for i := range shift {
				shift[i] = tc.at[i] - room[tc.id].at[i]
			}
			move := func(id string, by [3]float32) {
				th := room[id]
				for i := range by {
					th.at[i] += by[i]
				}
				room[id] = th
			}
			for _, id := range append(tc.beside, tc.id) {
				move(id, shift)
			}
			ds := inspectRoom(t, room)
			if len(ds) != 1+len(tc.beside) {
				t.Fatalf("%d findings, want %d:\n%v", len(ds), 1+len(tc.beside), ds)
			}
			for _, d := range ds {
				if d.Suggest == nil {
					t.Fatalf("no suggested move: %s", d)
				}
				move(d.Suggest.Object, d.Suggest.PosDelta)
				if d.Object != tc.id {
					continue
				}
				if d.Code != tc.code || !strings.Contains(d.Message, tc.says) {
					t.Errorf("found %s, want %s ... %s", d, tc.code, tc.says)
				}
				for i, v := range tc.move {
					if math.Abs(float64(d.Suggest.PosDelta[i]-v)) > .003 {
						t.Errorf("suggests %v, want %v", d.Suggest.PosDelta, tc.move)
						break
					}
				}
			}
			if ds := inspectRoom(t, room); len(ds) > 0 {
				t.Errorf("after the suggested move: %v", ds)
			}
		})
	}
}

// TestContactsMeant holds that check says nothing about things out of contact because of what they are or what the scene says of them.
func TestContactsMeant(t *testing.T) {
	hung := thing{at: [3]float32{1.2, 1.2, .8}, boxes: study()["books"].boxes}
	with := func(extra string) thing { th := hung; th.extra = extra; return th }
	post := thing{at: [3]float32{1.2, -.3, .8}, boxes: [][6]float32{{0, .6, 0, .1, 1.2, .1}, {0, 1.2, 0, .4, .1, .1}, {0, 1.3, 0, .1, .1, .1}}}
	for name, room := range map[string]map[string]thing{
		"placed on purpose":  {"cup": with("        groups: [placed-on-purpose]\n")},
		"a falling body":     {"cup": with("        components: {body3d: {mass: 1}}\n")},
		"a post in the soil": {"post": post},
	} {
		t.Run(name, func(t *testing.T) {
			all := study()
			maps.Copy(all, room)
			if ds := inspectRoom(t, all); len(ds) > 0 {
				t.Errorf("%v", ds)
			}
		})
	}
	hill := study()
	hill["hill"] = thing{at: [3]float32{1.4, 0, .8}, boxes: [][6]float32{{0, .3, 0, 1.4, .6, 1.4}}}
	hill["cup"] = thing{at: [3]float32{1.4, .1, .8}, boxes: hung.boxes}
	if ds := inspectRoom(t, hill); len(ds) != 1 || ds[0].Code != diag.CodeSunkPart || ds[0].Object != "cup" || math.Abs(float64(ds[0].Suggest.PosDelta[1]-.5)) > .003 {
		t.Errorf("a cup out of sight in a hill: %v", ds)
	}
	sunk := study()
	desk := sunk["desk"]
	desk.at[1] = -.1
	sunk["desk"] = desk
	if ds := inspectRoom(t, sunk); len(ds) != 1 || ds[0].Object != "desk" {
		t.Errorf("a desk sunk away from its books: %v", ds)
	}
	all := study()
	all["cup"] = with("        components: {body3d: {kind: static}}\n")
	if ds := inspectRoom(t, all); len(ds) != 1 {
		t.Errorf("a static body in the air: %v", ds)
	}
	if ds := inspectRoom(t, map[string]thing{"cup": hung}); len(ds) > 0 {
		t.Errorf("one thing in the void: %v", ds)
	}
}

// TestContactsOnUnevenGround holds that a tree that stands at the foot of a slope, at the edge of the ground, is neither sunk into the slope nor in the wall that the side of the ground is, though its crown reaches into both.
func TestContactsOnUnevenGround(t *testing.T) {
	land := thing{boxes: [][6]float32{{0, -.5, 0, 6, 1, 6}, {2.5, .5, 0, 1, 1, 6}, {2.75, 1, 0, .5, 2, 6}}}
	acacia := thing{at: [3]float32{1.6, -.05, 0}, boxes: [][6]float32{{0, 2, 0, .2, 4, .2}, {.3, 1.9, 0, 3, 2.2, 1}, {.3, 3.5, 0, 2, .5, 1}, {.85, 1.1, -.8, .9, .3, .4}, {.85, 1.1, .8, .9, .3, .4}}}
	if ds := inspectRoom(t, map[string]thing{"land": land, "acacia": acacia}); len(ds) > 0 {
		t.Errorf("a tree on uneven ground: %v", ds)
	}
	acacia.at[1] = -.5
	if ds := inspectRoom(t, map[string]thing{"land": land, "acacia": acacia}); len(ds) != 1 || ds[0].Code != diag.CodeSunkPart || math.Abs(float64(ds[0].Suggest.PosDelta[1]-.5)) > .003 {
		t.Errorf("the same tree half a metre in the ground: %v", ds)
	}
}

// TestContactsOfLandscape holds that the tiles of a landscape may cut into one another.
func TestContactsOfLandscape(t *testing.T) {
	tile := [][6]float32{{0, -5, 0, 100, 10, 100}, {0, 2, 0, 20, 4, 20}, {30, 1, 0, 5, 2, 5}}
	if ds := inspectRoom(t, map[string]thing{"px": {boxes: tile}, "pz": {at: [3]float32{95, 1, 3}, boxes: tile}}); len(ds) > 0 {
		t.Errorf("%v", ds)
	}
}

// TestCameraInRoom holds that a camera in the air of a room, with walls on all sides, is not told to leave it, and that one in or against a wall is.
func TestCameraInRoom(t *testing.T) {
	for at, want := range map[string]string{
		`"y": 1.5, posZ: 1.5`:                 "",
		`"y": 1.5, posZ: 0.5, rotY: 1`:        "",
		`x: 2.4, "y": 1.5, posZ: .5, rotY: 1`: diag.CodeBehindCamera,
		`x: 2.6, "y": 1.5, posZ: .5, rotY: 1`: diag.CodeCameraInside,
	} {
		ds := inspectFrom(t, study(), at, diag.CodeBehindCamera, diag.CodeCameraInside)
		if want == "" && len(ds) > 0 || want != "" && !slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Code == want }) {
			t.Errorf("camera at %s: %v, want %q", at, ds, want)
		}
	}
}
