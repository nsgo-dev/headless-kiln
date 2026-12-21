package clitests3

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// TestClipMoves bakes each swim, tread, crawl, prone, carry, push and pull clip onto a rigged humanoid with its contact events and report.
func TestClipMoves(t *testing.T) {
	rig := traversalRig(t)
	for _, tc := range []struct {
		args   []string
		events []string
		travel bool
	}{
		{[]string{"swim", "-water-height", "1.2"}, []string{"stroke"}, true},
		{[]string{"swim", "-stroke", "breaststroke", "-cycles", "2"}, []string{"stroke"}, true},
		{[]string{"tread"}, nil, false},
		{[]string{"crawl", "-travel-speed", "0.3"}, []string{"knee_plant", "hand_plant"}, true},
		{[]string{"prone", "-in-place"}, []string{"forearm_plant", "knee_plant"}, false},
		{[]string{"carry", "-load", "1"}, []string{"footstep"}, true},
		{[]string{"push", "-load", "0"}, []string{"footstep"}, true},
		{[]string{"pull"}, []string{"footstep"}, true},
	} {
		code, r := clitest3.ClipOn(t, rig, append(tc.args, "-springs", "off")...)
		if code != clicore.ExitOK || r.Gait == nil {
			t.Fatalf("clip %v: exit %d %s", tc.args, code, r.Error)
		}
		g := r.Gait
		if g.PlantError > 1e-3 || g.HandError > 1e-3 || g.Duration <= 0 {
			t.Errorf("clip %v report = %+v", tc.args, g)
		}
		if moved := math.Abs(g.Speed) > 0 && !g.InPlace; moved != tc.travel {
			t.Errorf("clip %v: travels %v (speed %g, in place %v), want %v", tc.args, moved, g.Speed, g.InPlace, tc.travel)
		}
		switch tc.args[0] {
		case "swim":
			if tc.args[1] == "-water-height" && math.Abs(g.WaterHeight-1.2) > 1e-9 {
				t.Errorf("clip %v: water height %g, want 1.2", tc.args, g.WaterHeight)
			}
		case "carry":
			if g.Load != 1 {
				t.Errorf("clip %v: load %g, want 1", tc.args, g.Load)
			}
		}
		var names []string
		for _, e := range glbClipEvents(t, rig, r.Clip) {
			if !slices.Contains(names, e.Name) {
				names = append(names, e.Name)
			}
		}
		for _, want := range tc.events {
			if !slices.Contains(names, want) {
				t.Errorf("clip %v: events %v lack %s", tc.args, names, want)
			}
		}
	}
}

func TestClipMoveFlags(t *testing.T) {
	rig := traversalRig(t)
	for _, tc := range []struct {
		args []string
		msg  string
	}{
		{[]string{"swim", "-stroke", "butterfly", rig}, "-stroke must be freestyle or breaststroke"},
		{[]string{"carry", "-load", "1.5", rig}, "-load must be 0 to 1"},
		{[]string{"tread", "-water-height", "-1", rig}, "-water-height must be finite and not negative"},
		{[]string{"swim", "-water-height", "0.3", rig}, "too shallow"},
		{[]string{"crawl", "-load", "0.5", rig}, "does not take -load"},
		{[]string{"tread", "-stroke", "breaststroke", rig}, "does not take -stroke"},
		{[]string{"push", "-water-height", "1", rig}, "does not take -water-height"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, tc.args...)...)
		if code == clicore.ExitOK || !strings.Contains(st+stderr, tc.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant an error mentioning %q", tc.args, code, st, stderr, tc.msg)
		}
	}
}

// TestClipPair bakes a handshake onto one rig, both clips into one output, and a takedown onto two copies of it, each clip into its own, with the pair's sidecar, the shared events on both clips at the same times and the report's offset.
func TestClipPair(t *testing.T) {
	rig := traversalRig(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "pair.glb")
	code, st, stderr := clitest1.RunCapture(t, "clip", "pair", "handshake", "-rig-a", rig, "-o", out, "-springs", "off", "-json")
	var r clispatial.ClipResult
	clitest1.DecodeOne(t, st, &r)
	if code != clicore.ExitOK || r.Pair == nil {
		t.Fatalf("clip pair handshake: exit %d %s %s", code, r.Error, stderr)
	}
	p := r.Pair
	if p.Kind != "handshake" || p.Distance <= 0 || p.Offset.Translation[2] != p.Distance || p.Offset.Yaw != 180 || p.ContactError > 0.01 || p.Frames < 10 {
		t.Errorf("pair report = %+v", p)
	}
	if !slices.Equal(clipNames(t, out), []string{"handshake_a", "handshake_b"}) || r.Clip != "handshake_a" || p.Roles[1].Output != out {
		t.Errorf("clips %v, clip %q, roles %+v", clipNames(t, out), r.Clip, p.Roles)
	}
	sidecar := filepath.Join(dir, "pair.pair.json")
	data, err := os.ReadFile(sidecar)
	if err != nil || !slices.Contains(r.Sidecars, sidecar) {
		t.Fatalf("sidecar %v: %v", r.Sidecars, err)
	}
	var side struct {
		Version int                  `json:"version"`
		Offset  animbvh.PairOffset   `json:"offset"`
		Events  []animcore.GaitEvent `json:"events"`
	}
	if err := json.Unmarshal(data, &side); err != nil || side.Version != 1 || side.Offset != p.Offset || len(side.Events) != len(p.Events) {
		t.Errorf("sidecar %s: %v %+v", data, err, side)
	}
	a, b := glbClipEvents(t, out, "handshake_a"), glbClipEvents(t, out, "handshake_b")
	for _, e := range p.Events {
		for _, evs := range [][]anim3d.ClipEvent{a, b} {
			if !slices.ContainsFunc(evs, func(c anim3d.ClipEvent) bool { return c.Name == e.Name && math.Abs(float64(c.Time)-e.Time) < 1e-6 }) {
				t.Errorf("event %s at %g s missing from %v", e.Name, e.Time, evs)
			}
		}
	}

	rigB := filepath.Join(dir, "b.glb")
	src, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rigB, src, 0o644); err != nil {
		t.Fatal(err)
	}
	outB := filepath.Join(dir, "b.clips.glb")
	code, st, stderr = clitest1.RunCapture(t, "clip", "pair", "takedown", "-rig-a", rig, "-rig-b", rigB, "-o", out, "-name", "shove", "-duration", "2", "-springs", "off", "-json")
	r = clispatial.ClipResult{}
	clitest1.DecodeOne(t, st, &r)
	if code != clicore.ExitOK || r.Pair == nil {
		t.Fatalf("clip pair takedown: exit %d %s %s", code, r.Error, stderr)
	}
	if r.Pair.Duration != 2 || !slices.Contains(clipNames(t, out), "shove_a") || !slices.Equal(clipNames(t, outB), []string{"shove_b"}) || r.Pair.Roles[1].Output != outB || r.Pair.ContactError > 0.01 {
		t.Errorf("takedown: %+v, clips %v and %v", r.Pair, clipNames(t, out), clipNames(t, outB))
	}
	if !slices.ContainsFunc(glbClipEvents(t, outB, "shove_b"), func(c anim3d.ClipEvent) bool { return c.Name == "footstep" }) {
		t.Errorf("B's knockdown lost its footsteps: %v", glbClipEvents(t, outB, "shove_b"))
	}
}

func TestClipPairFlags(t *testing.T) {
	rig := traversalRig(t)
	other := filepath.Join(t.TempDir(), "other.glb")
	for _, tc := range []struct {
		args []string
		msg  string
	}{
		{[]string{"pair", "tango", "-rig-a", rig}, "clip pair takes a kind, handshake, high_five, hug, takedown, throw, lift"},
		{[]string{"pair", "hug"}, "clip pair needs -rig-a"},
		{[]string{"pair", "hug", "-rig-a", "a.fbx"}, "-rig-a \"a.fbx\" must be a .glb"},
		{[]string{"pair", "hug", "-rig-a", rig, "-rig-b", other, "-o", other, "-o-b", other}, "-o-b must name another file than -o"},
		{[]string{"pair", "hug", "-rig-a", rig, "-duration", "-1"}, "-duration must be above 0"},
		{[]string{"pair", "hug", "-rig-a", rig, "-expressions", "face.yaml"}, "does not take -expressions"},
		{[]string{"pair", "hug", "-rig-a", rig, "-dir", "left"}, "clip pair does not take -dir"},
		{[]string{"walk", "-rig-b", rig, rig}, "clip walk does not take -rig-b"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, tc.args...)...)
		if code == clicore.ExitOK || !strings.Contains(st+stderr, tc.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant an error mentioning %q", tc.args, code, st, stderr, tc.msg)
		}
	}
}
