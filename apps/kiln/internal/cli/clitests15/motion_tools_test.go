package clitests15

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
)

// motionJSON runs kiln with args and -json and decodes its document into v.
func motionJSON(t *testing.T, v any, args ...string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append(slices.Clone(args), "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln %s: exit %d\n%s\n%s", strings.Join(args, " "), code, stdout, stderr)
	}
	clitest1.DecodeOne(t, stdout, v)
}

// motionStat is what the tests here read of an animstat clip.
type motionStat struct {
	Name            string     `json:"name"`
	RootDelta       [3]float64 `json:"rootDelta"`
	LoopRotErrorDeg float64    `json:"loopRotErrorDeg"`
}

func motionStats(t *testing.T, path string) map[string]motionStat {
	t.Helper()
	var doc struct{ Clips []motionStat }
	motionJSON(t, &doc, "animstat", path)
	out := map[string]motionStat{}
	for _, c := range doc.Clips {
		out[c.Name] = c
	}
	return out
}

// motionAdult is autorig's adult at factor times its size, its soles on the ground, rigged by kiln rig with flags, by default with the joints along the world axes.
func motionAdult(t *testing.T, dir, name string, factor float64, flags ...string) string {
	t.Helper()
	data, err := os.ReadFile(clitest2.RigHuman)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	points := map[int][3]float64{}
	low := math.Inf(1)
	for i, l := range lines {
		if f := strings.Fields(l); len(f) == 4 && f[0] == "v" {
			var p [3]float64
			for k := range p {
				if p[k], err = strconv.ParseFloat(f[k+1], 64); err != nil {
					t.Fatal(err)
				}
			}
			points[i], low = p, min(low, p[1])
		}
	}
	for i, p := range points {
		lines[i] = fmt.Sprintf("v %.9g %.9g %.9g", p[0]*factor, (p[1]-low)*factor, p[2]*factor)
	}
	src := clitest1.WriteTestFile(t, filepath.Join(dir, name+".obj"), strings.Join(lines, "\n"))
	rig, _ := clitest4.RigModel(t, dir, src, flags...)
	return rig
}

// TestMotionToolsOnAnAdult walks an adult that kiln rig rigged through the motion tools: a clip whose length float32 rounds down keeps its last frame in a .bvh, a foot held off the floor by its ankle counts as planted, the root still travels once it is extracted, and a loop stays closed through contact IK.
func TestMotionToolsOnAnAdult(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	rig := motionAdult(t, dir, "adult", 1)
	kid := motionAdult(t, dir, "kid", 0.6)
	var ignore map[string]any
	motionJSON(t, &ignore, "clip", "walk", rig, "-cadence", "116.13", "-o", at("walk.glb"))
	motionJSON(t, &ignore, "clip", "walk", rig, "-cadence", "116.13", "-in-place", "-o", at("inplace.glb"))
	motionJSON(t, &ignore, "clip", "idle", rig, "-duration", "2", "-o", at("idle.glb"))
	walk := motionStats(t, at("walk.glb"))["walk"]
	if walk.RootDelta[2] < 0.5 {
		t.Fatalf("the walk travels %v", walk.RootDelta)
	}

	t.Run("bvh", func(t *testing.T) {
		bones := motionAdult(t, dir, "bones", 1, "-orient", "bone")
		motionJSON(t, &ignore, "clip", "walk", bones, "-cadence", "116.13", "-o", at("bones-walk.glb"))
		for name, src := range map[string]string{"world axes": at("walk.glb"), "along the bones": at("bones-walk.glb")} {
			var bvh struct {
				Frames int
				End    float64
			}
			motionJSON(t, &bvh, "bvh", src, "-o", at("walk.bvh"))
			if bvh.Frames != 32 || math.Abs(bvh.End-31./30) > 1e-4 {
				t.Errorf("%s: a walk of 32 frames, 31/30 s, is %d frames to %g s in the .bvh", name, bvh.Frames, bvh.End)
			}
			// Every foot's End Site is on the floor: the joints' offsets down one leg add up to the height the hips stand at.
			if low := bvhLowest(t, at("walk.bvh")); math.Abs(low) > 0.005 {
				t.Errorf("%s: the lowest End Site is at %.3f m, want it on the floor", name, low)
			}
			// The end sites carry the leg's whole length, so the walk scales through the .bvh as it does straight from the .glb.
			motionJSON(t, &ignore, "retarget", "-from", src, "-to", kid, "-o", at("direct.glb"))
			motionJSON(t, &ignore, "retarget", "-from", at("walk.bvh"), "-to", kid, "-o", at("through.glb"))
			travel := func(path string) float64 {
				for _, c := range motionStats(t, path) {
					return c.RootDelta[2]
				}
				t.Fatalf("%s has no clip", path)
				return 0
			}
			direct, through := travel(at("direct.glb")), travel(at("through.glb"))
			if math.Abs(through/direct-1) > 0.01 {
				t.Errorf("%s: the child walks %.4f m through the .bvh and %.4f m straight from the .glb", name, through, direct)
			}
		}
	})

	t.Run("extracted root", func(t *testing.T) {
		motionJSON(t, &ignore, "rootmotion", at("walk.glb"), "-mode", "extract", "-o", at("extracted.glb"))
		got := motionStats(t, at("extracted.glb"))["walk"]
		if math.Abs(got.RootDelta[2]-walk.RootDelta[2]) > 1e-3 {
			t.Errorf("after rootmotion -mode extract the root travels %v, before it %v", got.RootDelta, walk.RootDelta)
		}
	})

	t.Run("planted feet", func(t *testing.T) {
		var traj struct {
			ContactEvents []struct{ Node string }
			Tracks        []struct {
				NodeName     string
				ContactBelow float64
			}
		}
		motionJSON(t, &traj, "animtraj", at("walk.glb"), "-o", at("traj.json"))
		feet := map[string]bool{}
		for _, e := range traj.ContactEvents {
			feet[e.Node] = true
		}
		if !feet["LeftFoot"] || !feet["RightFoot"] {
			t.Errorf("animtraj reports contacts of %v, want both feet", feet)
		}

		// The floor runs faster than the walk, so the feet slide until rigik holds them.
		speed := walk.RootDelta[2] / (31. / 30) * 1.18
		motionJSON(t, &ignore, "rootmotion", at("inplace.glb"), "-mode", "bake", "-velocity", fmt.Sprintf("0,0,%.4f", speed), "-o", at("slide.glb"))
		var ik struct {
			LeftLockWindows, RightLockWindows           []any
			FootSlideBeforeMeters, FootSlideAfterMeters float64
			Diagnostics                                 []diag.Diagnostic
		}
		motionJSON(t, &ik, "rigik", at("slide.glb"), "-o", at("held.glb"))
		if len(ik.LeftLockWindows) == 0 || len(ik.RightLockWindows) == 0 || ik.FootSlideBeforeMeters < 0.01 || ik.FootSlideAfterMeters > 0.1*ik.FootSlideBeforeMeters || len(ik.Diagnostics) != 0 {
			t.Errorf("rigik with its defaults = %+v, want both feet held", ik)
		}
		before, after := motionStats(t, at("slide.glb"))["walk"], motionStats(t, at("held.glb"))["walk"]
		if after.LoopRotErrorDeg > before.LoopRotErrorDeg+0.05 {
			t.Errorf("rigik opens the loop from %.3f to %.3f degrees", before.LoopRotErrorDeg, after.LoopRotErrorDeg)
		}
		// A walk whose feet are already planted keeps its loop, and its soles, which roll from heel to toe, stay out of the floor.
		motionJSON(t, &ignore, "rigik", at("walk.glb"), "-o", at("kept.glb"))
		if got := motionStats(t, at("kept.glb"))["walk"]; got.LoopRotErrorDeg > 0.05 {
			t.Errorf("rigik opens a planted walk's loop to %.3f degrees", got.LoopRotErrorDeg)
		}
		for k := range 31 {
			at30 := fmt.Sprintf("%.4f", float64(k)/30)
			var posed struct {
				Scene struct {
					WorldBounds struct{ Min [3]float64 }
				}
			}
			motionJSON(t, &ignore, "pose", at("kept.glb"), "-clip", "walk", "-t", at30, "-o", at("posed.glb"))
			motionJSON(t, &posed, "inspect", at("posed.glb"))
			if low := posed.Scene.WorldBounds.Min[1]; low < -0.005 {
				t.Errorf("rigik puts the feet of a planted walk %.3f m under the floor at %s s", -low, at30)
			}
		}
		// Feet that never come down are said not to.
		motionJSON(t, &ik, "rigik", at("slide.glb"), "-floor-y", "-1", "-height-thresh", "0.001", "-speed-thresh", "0.0001", "-o", at("none.glb"))
		if !slices.ContainsFunc(ik.Diagnostics, func(d diag.Diagnostic) bool {
			return d.Code == diag.CodeNoFootContact && d.Severity == diag.Warning
		}) {
			t.Errorf("rigik that plants no foot = %+v, want a %s warning", ik, diag.CodeNoFootContact)
		}
		// Asked only to turn a swimmer's head, rigik has nothing to say of its feet.
		motionJSON(t, &ignore, "clip", "swim", rig, "-o", at("swim.glb"))
		motionJSON(t, &ik, "rigik", at("swim.glb"), "-o", at("none.glb"))
		if len(ik.Diagnostics) != 1 || ik.Diagnostics[0].Code != diag.CodeNoFootContact {
			t.Errorf("rigik on a swim = %+v, want a %s warning", ik.Diagnostics, diag.CodeNoFootContact)
		}
		ik.Diagnostics = nil
		motionJSON(t, &ik, "rigik", at("swim.glb"), "-look-at", "0,1,5", "-o", at("none.glb"))
		if len(ik.Diagnostics) != 0 {
			t.Errorf("rigik -look-at on a swim = %+v, want no warning", ik.Diagnostics)
		}
	})

	t.Run("contact IK keeps the loop", func(t *testing.T) {
		motionJSON(t, &ignore, "retarget", "-from", at("inplace.glb"), "-to", kid, "-ik", "feet", "-o", at("contact.glb"))
		if got := motionStats(t, at("contact.glb"))["walk"]; got.LoopRotErrorDeg > 0.05 {
			t.Errorf("retarget -ik feet leaves the loop open by %.3f degrees", got.LoopRotErrorDeg)
		}
	})

	t.Run("hand reach", func(t *testing.T) {
		var ik struct {
			Constraints []struct {
				Effector    string
				Bones       []string
				MaxResidual float64
			}
		}
		motionJSON(t, &ik, "ikchain", at("idle.glb"), "-ik", "tip=RightHand; chain=2; target=-0.2,1.2,0.3", "-o", at("reach.glb"))
		if len(ik.Constraints) != 1 || ik.Constraints[0].Effector != "head" || slices.Contains(ik.Constraints[0].Bones, "RightHand") || ik.Constraints[0].MaxResidual > 0.01 {
			t.Errorf("a hand without a child bone, on a rig that does not point along its bones, reaches with %+v; want its wrist on the target", ik.Constraints)
		}
	})

	t.Run("trajectory format", func(t *testing.T) {
		motionJSON(t, &ignore, "animtraj", at("walk.glb"), "-o", at("traj.csv"))
		if data, err := os.ReadFile(at("traj.csv")); err != nil || json.Valid(data) || !strings.Contains(strings.SplitN(string(data), "\n", 2)[0], ",") {
			t.Errorf("-o traj.csv wrote %.60q (%v), want a table", data, err)
		}
		if code, _, stderr := clitest1.RunCapture(t, "animtraj", at("walk.glb"), "-format", "json", "-o", at("other.csv")); code != clicore.ExitUsage || !strings.Contains(stderr, ".csv") {
			t.Errorf("-format json with -o other.csv: exit %d, %s; want a usage error", code, stderr)
		}
	})

	t.Run("merged names", func(t *testing.T) {
		motionJSON(t, &ignore, "clip", "run", at("walk.glb"), "-o", at("knight.glb"))
		motionJSON(t, &ignore, "animmerge", at("knight.glb"), at("knight.glb"), "-o", at("merged.glb"))
		names := motionStats(t, at("merged.glb"))
		for _, want := range []string{"walk", "run", "knight_walk", "knight_run"} {
			if _, ok := names[want]; !ok {
				t.Errorf("animmerge of a file's two clips onto clips of their names has no %s: %v", want, names)
			}
		}
	})

	t.Run("spring on a fall", func(t *testing.T) {
		motionJSON(t, &ignore, "clip", "death", rig, "-o", at("death.glb"))
		bake := func(loop ...string) (doc struct {
			Looped      bool
			OpenDeg     float64
			LoopProblem string
			Diagnostics []diag.Diagnostic
		}) {
			motionJSON(t, &doc, append([]string{"spring", at("death.glb"), "-clip", "death", "-joints", "Head", "-o", at("fall.glb")}, loop...)...)
			return doc
		}
		if doc := bake("-loop"); doc.Looped || doc.OpenDeg < 1 || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeLoopSeam {
			t.Errorf("spring -loop on a clip that ends lying down = %+v, want it not looped and a %s warning", doc, diag.CodeLoopSeam)
		}
		// A fall plays once, so nothing is wrong with it unless a loop was asked for.
		if doc := bake(); doc.Looped || doc.LoopProblem == "" || len(doc.Diagnostics) != 0 {
			t.Errorf("spring without -loop = %+v, want it not looped, the reason and no warning", doc)
		}
		if doc := bake("-loop=false"); doc.Looped || len(doc.Diagnostics) != 0 {
			t.Errorf("spring -loop=false = %+v, want no warning", doc)
		}
	})

	t.Run("uneven pair", func(t *testing.T) {
		code, _, stderr := clitest1.RunCapture(t, "clip", "pair", "takedown", "-rig-a", rig, "-rig-b", kid, "-o", at("pair.glb"))
		if code == clicore.ExitOK || !strings.Contains(stderr, "similar height") {
			t.Errorf("a pair of an adult and a child: exit %d, %s; want both heights named", code, stderr)
		}
	})
}

// bvhLowest is the height of the lowest End Site of the rest pose of the .bvh at path.
func bvhLowest(t *testing.T, path string) float64 {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	low := math.Inf(1)
	var heights []float64
	y, end := 0.0, false
	for line := range strings.Lines(string(text)) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "End":
			end = true
		case "{":
			heights = append(heights, y)
		case "}":
			y = heights[len(heights)-1]
			heights = heights[:len(heights)-1]
		case "OFFSET":
			v, err := strconv.ParseFloat(f[2], 64)
			if err != nil {
				t.Fatal(err)
			}
			y += v
			if end {
				low, end = min(low, y), false
			}
		case "MOTION":
			return low
		}
	}
	t.Fatal("the .bvh has no MOTION")
	return 0
}

// TestQuadrupedHipsMirror rigs the generated quadruped, whose belly hangs below the top of its hind legs, at the default resolution: its hips and shoulders mirror each other and its trot runs straight ahead, with a tail that swings around in a loop.
func TestQuadrupedHipsMirror(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	var ignore map[string]any
	motionJSON(t, &ignore, "gen", "mesh", "creature", "-type", "quadruped", "-o", at("beast.glb"))
	rig, rep := clitest4.RigModel(t, dir, at("beast.glb"), "-template", "quadruped")
	// The beast is built of solids that each move with one bone, so a bone inside the next one's solid, such as a shoulder blade, holds no vertex.
	if slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.Severity != diag.Info }) {
		t.Errorf("rig reports %+v", rep.Diagnostics)
	}
	// Its knees and ankles turn about the middle of the balls between the solids, or the shin would part from the foot.
	for _, b := range rep.Bones {
		if !strings.HasSuffix(b.Name, "LowerLeg") && !strings.HasSuffix(b.Name, "Foot") {
			continue
		}
		if !slices.ContainsFunc(rep.Pieces, func(p sceneautorig.AutoRigPiece) bool {
			for a := range 3 {
				if math.Abs(p.Max[a]-p.Min[a]-p.Max[1]+p.Min[1]) > 0.004 || math.Abs((p.Min[a]+p.Max[a])/2-b.Head[a]) > 0.004 {
					return false
				}
			}
			return true
		}) {
			t.Errorf("%s turns about %v, where no ball of the beast is", b.Name, b.Head)
		}
	}
	motionJSON(t, &ignore, "clip", "quadruped", rig, "-gait", "trot", "-o", at("trot.glb"))
	trot := motionStats(t, at("trot.glb"))["trot"]
	if trot.RootDelta[2] < 0.5 || math.Abs(trot.RootDelta[0]) > 0.01*trot.RootDelta[2] {
		t.Errorf("the trot travels %v, want straight ahead", trot.RootDelta)
	}

	// Its legs end in toes, which point forward and not down, and stand on the floor too.
	motionJSON(t, &ignore, "bvh", at("trot.glb"), "-o", at("trot.bvh"))
	if low := bvhLowest(t, at("trot.bvh")); math.Abs(low) > 0.01 {
		t.Errorf("the lowest End Site of the trot is at %.3f m, want it on the floor", low)
	}

	var spring struct {
		Looped      bool
		SeamDeg     float64
		Diagnostics []diag.Diagnostic
	}
	motionJSON(t, &spring, "spring", at("trot.glb"), "-clip", "trot", "-joints", "Tail*", "-o", at("tail.glb"))
	if got := motionStats(t, at("tail.glb"))["trot"]; !spring.Looped || got.LoopRotErrorDeg > 0.1 || len(spring.Diagnostics) != 0 {
		t.Errorf("the baked tail of a trot that travels = %+v with its loop open by %.3f degrees, want it closed", spring, got.LoopRotErrorDeg)
	}
}

// writeShiftGLB writes a square whose clip, slide, moves it 6 m along +X by a morph target.
func writeShiftGLB(t *testing.T, path string) {
	t.Helper()
	var bin []byte
	floats := func(v ...float32) {
		for _, x := range v {
			b := math.Float32bits(x)
			bin = append(bin, byte(b), byte(b>>8), byte(b>>16), byte(b>>24))
		}
	}
	floats(-.5, 0, 0, .5, 0, 0, .5, 1, 0, -.5, 0, 0, .5, 1, 0, -.5, 1, 0)
	for range 6 {
		floats(0, 0, 1)
	}
	for range 6 {
		floats(6, 0, 0)
	}
	floats(0, 1)
	floats(0, 1)
	js := fmt.Sprintf(`{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"name":"card","mesh":0}],
"meshes":[{"name":"card","weights":[0],"primitives":[{"attributes":{"POSITION":0,"NORMAL":1},"targets":[{"POSITION":2}]}]}],
"animations":[{"name":"slide","samplers":[{"input":3,"output":4}],"channels":[{"sampler":0,"target":{"node":0,"path":"weights"}}]}],
"accessors":[{"bufferView":0,"componentType":5126,"count":6,"type":"VEC3","min":[-0.5,0,0],"max":[0.5,1,0]},{"bufferView":1,"componentType":5126,"count":6,"type":"VEC3"},{"bufferView":2,"componentType":5126,"count":6,"type":"VEC3","min":[6,0,0],"max":[6,0,0]},{"bufferView":3,"componentType":5126,"count":2,"type":"SCALAR","min":[0],"max":[1]},{"bufferView":4,"componentType":5126,"count":2,"type":"SCALAR"}],
"bufferViews":[{"buffer":0,"byteOffset":0,"byteLength":72},{"buffer":0,"byteOffset":72,"byteLength":72},{"buffer":0,"byteOffset":144,"byteLength":72},{"buffer":0,"byteOffset":216,"byteLength":8},{"buffer":0,"byteOffset":224,"byteLength":8}],
"buffers":[{"byteLength":%d}]}`, len(bin))
	if err := os.WriteFile(path, clitest1.PackAnimTestGLB([]byte(js), bin), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFramesFollowMorphClips renders a clip that moves its model by a morph target out of the space its rest pose takes, from a named view: every frame shows it.
func TestFramesFollowMorphClips(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shift.glb")
	writeShiftGLB(t, path)
	out := filepath.Join(dir, "frames")
	code, stdout, stderr := clitest1.RunCapture(t, "frames", path, "-clip", "slide", "-fps", "2", "-size", "64x36", "-view", "front", "-device", "cpu", "-o", out, "-json")
	if code != clicore.ExitOK || strings.Contains(stdout, `"empty-render"`) {
		t.Fatalf("frames: exit %d\n%s\n%s", code, stdout, stderr)
	}
	files := clitest1.FrameFiles(t, out)
	if len(files) < 2 {
		t.Fatalf("frames wrote %v", files)
	}
}

// TestSpriteLoopOfFloat32Clip bakes a looping sheet from a clip of 23 frames at 30 per second, a length float32 rounds down: 23 frames at 30 per second, 46 at 60 and the nearest whole number, 5 of 5.4, at 7.
func TestSpriteLoopOfFloat32Clip(t *testing.T) {
	dir := t.TempDir()
	rig := motionAdult(t, dir, "adult", 1)
	walk := filepath.Join(dir, "walk.glb")
	var ignore map[string]any
	motionJSON(t, &ignore, "clip", "walk", rig, "-in-place", "-cadence", "156", "-o", walk)
	for fps, want := range map[string]int{"30": 23, "60": 46, "7": 5} {
		var doc struct{ FramesPerDir int }
		motionJSON(t, &doc, "sprite", walk, "-clip", "walk", "-dirs", "1", "-fps", fps, "-size", "16", "-loop", "-o", filepath.Join(dir, "walk"+fps+".png"))
		if doc.FramesPerDir != want {
			t.Errorf("at %s frames per second the loop has %d frames, want %d", fps, doc.FramesPerDir, want)
		}
	}
}

// TestSpriteLoopTravel bakes a walk with root motion and the same walk in place: the figure stays in the middle of its cells and is drawn at the same size in both.
func TestSpriteLoopTravel(t *testing.T) {
	dir := t.TempDir()
	rig := motionAdult(t, dir, "adult", 1)
	var sheets []image.Image
	for _, args := range [][]string{{"-in-place"}, nil} {
		walk, sheet := filepath.Join(dir, fmt.Sprintf("walk%d.glb", len(args))), filepath.Join(dir, fmt.Sprintf("walk%d.png", len(args)))
		var ignore map[string]any
		motionJSON(t, &ignore, append([]string{"clip", "walk", rig, "-o", walk}, args...)...)
		motionJSON(t, &ignore, "sprite", walk, "-clip", "walk", "-dirs", "2", "-start-angle", "90", "-fps", "8", "-size", "32", "-fit", "-loop", "-o", sheet)
		sheets = append(sheets, clitest4.DecodeExportPNG(t, sheet))
	}
	still, going := sheets[0], sheets[1]
	if still.Bounds() != going.Bounds() {
		t.Fatalf("the sheets are %v and %v", still.Bounds(), going.Bounds())
	}
	differ, drawn := 0, 0
	for y := range still.Bounds().Dy() {
		for x := range still.Bounds().Dx() {
			_, _, _, a := still.At(x, y).RGBA()
			_, _, _, b := going.At(x, y).RGBA()
			if a > 0x8000 {
				drawn++
			}
			if (a > 0x8000) != (b > 0x8000) {
				differ++
			}
		}
	}
	if drawn == 0 || differ > drawn/12 {
		t.Errorf("%d of %d pixels of the travelling walk's sheet are not where the walk in place has them", differ, drawn)
	}
}
