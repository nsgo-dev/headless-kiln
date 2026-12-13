package anim

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

const (
	sweepScene    = "testdata/sweep.scene.yaml"
	sweepCutscene = "testdata/sweep.cutscene.yaml"
	// header starts the inline cutscenes: 2 s on the sweep scene, which project copies next to them.
	header = "version: 2\nkind: timeline\nscene: sweep.scene.yaml\nlength: 2s\ntracks:\n"
	// pedalling turns the crank twice in 2 s and the right pedal back by as much, keeping it level.
	pedalling = "type: animation\nversion: 1\nlength: 2\ntracks:\n  - {target: crank, property: rotZ, keys: [{time: 0, value: 0}, {time: 2, value: -12.566371}]}\n  - {target: pedal_r, property: rotZ, keys: [{time: 0, value: 0}, {time: 2, value: 12.566371}]}\n"
	// pedalTrack plays pedalling over the whole cutscene.
	pedalTrack = "  - id: pedal\n    kind: animation\n    target: bike\n    clips:\n      - {start: 0s, duration: 2s, animation: pedal.animation.yaml}\n"
)

// animation returns an animation file of the given length (seconds) whose tracks are the YAML list items given.
func animation(length string, loop bool, tracks ...string) string {
	s := "type: animation\nversion: 1\nlength: " + length + "\n"
	if loop {
		s += "loop: true\n"
	}
	s += "tracks:\n"
	for _, tr := range tracks {
		s += "  - " + tr + "\n"
	}
	return s
}

// animTrack is an animation track playing file on target for the whole cutscene.
func animTrack(id, target, file string) string {
	return "  - id: " + id + "\n    kind: animation\n    target: " + target + "\n    clips:\n      - {start: 0s, duration: 2s, animation: " + file + "}\n"
}

// ikTrack is an ik track on the chain upper, lower, end for the whole cutscene; goal is the clip's target or targetPos and pole.
func ikTrack(id, upper, lower, end, goal string) string {
	return "  - id: " + id + "\n    kind: ik\n    upper: " + upper + "\n    lower: " + lower + "\n    end: " + end + "\n    clips:\n      - {start: 0s, duration: 2s, " + goal + "}\n"
}

// legTrack drives the sweep scene's leg to the right pedal with a pole that keeps the knee forward.
var legTrack = ikTrack("leg", "hip", "knee", "ankle", "target: pedal_r_foot, pole: [0.6, 0.8, 0.1]")

// project writes the sweep scene and files (name -> content) into a new directory and returns it.
func project(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["sweep.scene.yaml"] = readFile(t, sweepScene)
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// loadScene loads a scene file, failing on any error.
func loadScene(t *testing.T, path string) *scene.Scene {
	t.Helper()
	sc, ds, err := scene.Load(path, scene.LoadOptions{})
	if err != nil {
		t.Fatalf("scene.Load: %v %v", err, ds)
	}
	return sc
}

// loadCutscene writes the cutscene text and files into a project and loads it against the sweep scene there.
func loadCutscene(t *testing.T, text string, files map[string]string, o Options) (*scene.Scene, *Clip, []diag.Diagnostic) {
	t.Helper()
	if files == nil {
		files = map[string]string{}
	}
	files["test.cutscene.yaml"] = text
	dir := project(t, files)
	sc := loadScene(t, filepath.Join(dir, "sweep.scene.yaml"))
	c, ds, err := Load(filepath.Join(dir, "test.cutscene.yaml"), sc, o)
	if err != nil {
		t.Fatal(err)
	}
	return sc, c, ds
}

// mustLoad is loadCutscene failing on any diagnostic.
func mustLoad(t *testing.T, text string, files map[string]string, o Options) (*scene.Scene, *Clip) {
	t.Helper()
	sc, c, ds := loadCutscene(t, text, files, o)
	if len(ds) != 0 || c == nil {
		t.Fatalf("Load: %v", ds)
	}
	return sc, c
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// lineOf returns the 1-based line of text holding marker.
func lineOf(t *testing.T, text, marker string) int {
	t.Helper()
	i := strings.Index(text, marker)
	if i < 0 {
		t.Fatalf("marker %q not in the text", marker)
	}
	return strings.Count(text[:i], "\n") + 1
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code)
	}
	return out
}

// only returns the single diagnostic with code, failing when there is not exactly one.
func only(t *testing.T, ds []diag.Diagnostic, code string) diag.Diagnostic {
	t.Helper()
	var found []diag.Diagnostic
	for _, d := range ds {
		if d.Code == code {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d %s diagnostics in %v", len(found), code, ds)
	}
	return found[0]
}

func TestLoadClean(t *testing.T) {
	sc := loadScene(t, sweepScene)
	c, ds, err := Load(sweepCutscene, sc, Options{})
	if err != nil || len(ds) != 0 || c == nil {
		t.Fatalf("Load: %v %v", err, ds)
	}
	if c.FPS != DefaultFPS || c.Frames != 24 || c.Loop || c.Length() != 2*time.Second || !c.FramesExact() || c.Root != "testdata" {
		t.Errorf("clip = fps %d frames %d loop %v length %v root %q", c.FPS, c.Frames, c.Loop, c.Length(), c.Root)
	}
	var paths []string
	for _, a := range c.Anims {
		paths = append(paths, a.Path)
	}
	if !slices.Equal(paths, []string{"spin.animation.yaml", "bob.animation.yaml"}) {
		t.Errorf("animation files %v", paths)
	}
	for id, want := range map[string][]string{"crank": {ByAnimation}, "pelican": {ByAnimation}, "hip": {ByIK}, "knee": {ByIK}, "ankle": nil, "bike": nil} {
		if got := c.AnimatedBy(id); !slices.Equal(got, want) {
			t.Errorf("AnimatedBy(%s) = %v, want %v", id, got, want)
		}
	}
	if _, ok := c.Camera(0); ok || c.CameraTrack(0) != "" {
		t.Error("a cutscene without a camera track has no camera")
	}
}

func TestTime(t *testing.T) {
	short := strings.Replace(header, "2s", "300ms", 1) + "  - id: empty\n    kind: animation\n    target: bike\n    clips: []\n"
	_, c := mustLoad(t, short, nil, Options{FPS: 12})
	if c.Frames != 4 || c.FramesExact() {
		t.Errorf("300 ms at 12 fps: %d frames, exact %v", c.Frames, c.FramesExact())
	}
	if c.Time(1) != 0 || c.Time(2) != 83333333 || c.Time(13) != time.Second {
		t.Errorf("times %v %v %v", c.Time(1), c.Time(2), c.Time(13))
	}
	_, c = mustLoad(t, short, nil, Options{FPS: 10})
	if c.Frames != 3 || !c.FramesExact() {
		t.Errorf("300 ms at 10 fps: %d frames, exact %v", c.Frames, c.FramesExact())
	}
}

// worldTransforms returns every built object's world transform, in document order.
func worldTransforms(sc *scene.Scene) []math3d.Transform {
	var out []math3d.Transform
	for _, id := range sc.Order {
		if n := sc.Built.Objects[id]; n != nil {
			out = append(out, n.WorldTransform())
		}
	}
	return out
}

func TestPosePure(t *testing.T) {
	sc := loadScene(t, sweepScene)
	c, ds, err := Load(sweepCutscene, sc, Options{})
	if err != nil || c == nil {
		t.Fatalf("Load: %v %v", err, ds)
	}
	rest := worldTransforms(sc)
	c.Pose(700 * time.Millisecond)
	a := worldTransforms(sc)
	c.Pose(1900 * time.Millisecond)
	c.Pose(300 * time.Millisecond)
	c.Pose(700 * time.Millisecond)
	if b := worldTransforms(sc); !slices.Equal(a, b) {
		t.Error("the pose at 0.7 s depends on the poses before it")
	}
	if slices.Equal(a, rest) {
		t.Error("the pose at 0.7 s is the rest pose")
	}
	c.Reset()
	if got := worldTransforms(sc); !slices.Equal(got, rest) {
		t.Error("Reset does not restore the rest pose")
	}
}

func TestIKReachesTarget(t *testing.T) {
	sc, c := mustLoad(t, header+pedalTrack+legTrack, map[string]string{"pedal.animation.yaml": pedalling}, Options{})
	ankle, foot := sc.Built.Objects["ankle"], sc.Built.Objects["pedal_r_foot"]
	for n := 1; n <= c.Frames; n++ {
		c.Pose(c.Time(n))
		if d := pos(ankle).sub(pos(foot)).len(); d > 1e-4 {
			t.Errorf("frame %d: ankle %.3g m off the pedal", n, d)
		}
	}
}

func TestLoadDiagnostics(t *testing.T) {
	bob := animation("1", false, `{property: "y", keys: [{time: 0, value: 1}]}`)
	tests := []struct {
		name     string
		text     string
		files    map[string]string
		code     string
		file     string // the file the diagnostic is in, relative to the project; "" for the cutscene
		field    string
		object   string
		marker   string // text on the line the diagnostic points at
		fixWants string
	}{
		{"cutscene parse", header + "  - id: x\n    kind: wobble\n", nil, diag.CodeAnimParse, "", "", "", "kind: wobble", ""},
		{"bad duration", header + "  - id: cam\n    kind: camera\n    clips:\n      - {start: 0s, duration: oops, action: shot}\n", nil, diag.CodeAnimParse, "", "tracks[0].clips[0].duration", "", "duration: oops", ""},
		{"2D action", header + "  - id: cam\n    kind: camera\n    clips:\n      - {start: 0s, duration: 1s, action: pan, target: pelican}\n", nil, diag.CodeAnimRejected, "", "tracks[0].clips[0].action", "", "action: pan", "3D actions"},
		{"missing animation", header + animTrack("bob", "pelican", "nope.animation.yaml"), nil, diag.CodeMissingAsset, "", "tracks[0].clips[0].animation", "", "nope.animation.yaml", "nope.animation.yaml"},
		{"animation outside the root", header + animTrack("bob", "pelican", "../bob.animation.yaml"), nil, diag.CodeAnimParse, "", "tracks[0].clips[0].animation", "", "../bob", "no .."},
		{"animation parse", header + animTrack("bob", "pelican", "bob.animation.yaml"), map[string]string{"bob.animation.yaml": "type: animation\nversion: 1\nlength: 1\ntracks: 3\n"}, diag.CodeAnimParse, "bob.animation.yaml", "", "", "tracks: 3", ""},
		{"keys invalid", header + animTrack("bob", "pelican", "bob.animation.yaml"), map[string]string{"bob.animation.yaml": animation("1", false, `{property: "y", keys: [{time: 1, value: 1}, {time: 0, value: 0}]}`)}, diag.CodeKeysInvalid, "bob.animation.yaml", "", "", "keys:", ""},
		{"bad property", header + animTrack("bob", "pelican", "bob.animation.yaml"), map[string]string{"bob.animation.yaml": animation("1", false, `{property: alpha, keys: [{time: 0, value: 1}]}`)}, diag.CodeAnimBadProp, "bob.animation.yaml", "tracks[0].property", "pelican", "alpha", "rotations are radians"},
		{"unknown track target", header + animTrack("bob", "pelicna", "bob.animation.yaml"), map[string]string{"bob.animation.yaml": bob}, diag.CodeAnimNodeMissing, "", "tracks[0].target", "pelicna", "target: pelicna", `"pelican"`},
		{"unknown key target", header + animTrack("bob", "pelican", "bob.animation.yaml"), map[string]string{"bob.animation.yaml": animation("1", false, `{target: hipp, property: rotZ, keys: [{time: 0, value: 1}]}`)}, diag.CodeAnimNodeMissing, "bob.animation.yaml", "tracks[0].target", "hipp", "hipp", `"hip"`},
		{"ik chain broken", header + ikTrack("leg", "hip", "ankle", "toe", "targetPos: [0, 0.4, 0.1], pole: [0.6, 0.8, 0.1]"), nil, diag.CodeIKChainBroken, "", "tracks[0].lower", "ankle", "lower: ankle", "child"},
		{"ik target in chain", header + ikTrack("leg", "hip", "knee", "ankle", "target: toe, pole: [0.6, 0.8, 0.1]"), nil, diag.CodeIKTargetInChain, "", "tracks[0].clips[0].target", "toe", "target: toe", "outside"},
		{"scaled joint", header + ikTrack("leg", "stretch", "shin2", "foot2", "targetPos: [2, 0.4, 0], pole: [2, 1, 1]"), nil, diag.CodeScaledJoint, "", "tracks[0].upper", "stretch", "upper: stretch", "uniformly"},
		{"simulation", header + "  - id: fall\n    kind: simulation\n    clips:\n      - {start: 0s, duration: 1s}\n", nil, diag.CodeAnimUnsupported, "", "tracks[0]", "", "id: fall", "rigid bodies"},
		{"rejected by the player", header + "  - id: cam\n    kind: camera\n    clips:\n      - {start: 0s, duration: 1s, action: useCamera, target: bike}\n", nil, diag.CodeAnimRejected, "", "tracks[0].clips[0]", "", "useCamera", "timeline player"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{}
			for k, v := range tc.files {
				files[k] = v
			}
			_, c, ds := loadCutscene(t, tc.text, files, Options{})
			if c != nil {
				t.Error("a cutscene with errors gives no clip")
			}
			d := only(t, ds, tc.code)
			if len(ds) != 1 {
				t.Errorf("diagnostics %v", ds)
			}
			file, text := "test.cutscene.yaml", tc.text
			if tc.file != "" {
				file, text = tc.file, tc.files[tc.file]
			}
			if d.Severity != diag.Error || d.Stage != diag.StageAnim || filepath.Base(d.File) != file || d.Message == "" || d.Fix == "" {
				t.Errorf("diagnostic %+v", d)
			}
			if tc.field != "" && d.Field != tc.field || d.Object != tc.object {
				t.Errorf("field %q object %q, want %q %q", d.Field, d.Object, tc.field, tc.object)
			}
			if want := lineOf(t, text, tc.marker); d.Line != want || d.Column < 1 {
				t.Errorf("at %d:%d, want line %d (%s)", d.Line, d.Column, want, d.String())
			}
			if !strings.Contains(d.Fix, tc.fixWants) {
				t.Errorf("fix %q does not contain %q", d.Fix, tc.fixWants)
			}
		})
	}
}

// TestSilentFeatures holds the warnings for what a cutscene asks that kiln cannot play or find: a state clip, the state of a move3d clip, and sound and music files that do not exist. The clip still plays, though NSGo Game's player refuses a 3D state clip nothing would play, so the move3d still moves the bike.
func TestSilentFeatures(t *testing.T) {
	text := header +
		"  - id: idle\n    kind: actor\n    target: bike\n    clips:\n      - {start: 0s, duration: 1s, action: state, state: idle}\n" +
		"      - {start: 1s, duration: 1s, action: move3d, state: walk, toPos: [0, 0, 1]}\n" +
		"  - id: sfx\n    kind: sound\n    clips:\n      - {start: 0s, duration: 1s, source: audio/bell.wav}\n      - {start: 1s, duration: 1s, source: audio/here.wav}\n      - {start: 1s, duration: 1s, source: \"asset:audio/packed.wav\"}\n" +
		"  - id: bgm\n    kind: music\n    clips:\n      - {start: 0s, duration: 2s, source: audio/theme.ogg}\n"
	sc, c, ds := loadCutscene(t, text, map[string]string{"audio/here.wav": "RIFF"}, Options{})
	if c == nil {
		t.Fatalf("warnings keep the clip: %v", ds)
	}
	c.Pose(2 * time.Second)
	if z := sc.Built.Objects["bike"].WorldTransform().Pos.Z; math.Abs(float64(z)-1) > 1e-4 {
		t.Errorf("bike at z %g after the move3d, want 1", z)
	}
	want := []struct{ code, field, marker string }{
		{diag.CodeAnimUnsupported, "tracks[0].clips[0].action", "action: state"},
		{diag.CodeAnimUnsupported, "tracks[0].clips[1].state", "state: walk"},
		{diag.CodeMissingAsset, "tracks[1].clips[0].source", "bell.wav"},
		{diag.CodeMissingAsset, "tracks[2].clips[0].source", "theme.ogg"},
	}
	if len(ds) != len(want) {
		t.Fatalf("diagnostics %v, want %d", ds, len(want))
	}
	for _, w := range want {
		i := slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Field == w.field })
		if i < 0 {
			t.Errorf("no diagnostic on %s in %v", w.field, ds)
			continue
		}
		d := ds[i]
		if d.Code != w.code || d.Severity != diag.Warning || d.Line != lineOf(t, text, w.marker) || d.Fix == "" {
			t.Errorf("%s: want a %s warning on the line of %q", d.String(), w.code, w.marker)
		}
	}
}

// TestRejectedNestedCutscene holds the placement of a refusal inside a clip: the player's field path for a nested cutscene it cannot read, tracks[0].clips[0].cutscene, puts the finding on that clip.
func TestRejectedNestedCutscene(t *testing.T) {
	text := header + "  - id: c\n    kind: control\n    clips:\n      - {start: 0s, duration: 1s, cutscene: missing.cutscene.yaml}\n"
	_, c, ds := loadCutscene(t, text, nil, Options{})
	if c != nil {
		t.Error("a cutscene with errors gives no clip")
	}
	d := only(t, ds, diag.CodeAnimRejected)
	if d.Field != "tracks[0].clips[0]" || d.Line != lineOf(t, text, "missing.cutscene.yaml") {
		t.Errorf("%s: want field tracks[0].clips[0] on the clip's line", d.String())
	}
}

func TestLoadVideoCutscene(t *testing.T) {
	_, c, ds := loadCutscene(t, "version: 2\nkind: video\nsource: intro.mp4\n", nil, Options{})
	if d := only(t, ds, diag.CodeAnimParse); c != nil || d.Field != "kind" || d.Fix != fixKind {
		t.Errorf("clip %v, diagnostic %+v", c, d)
	}
}

func TestSceneMatch(t *testing.T) {
	bob := animation("1", false, `{property: "y", keys: [{time: 0, value: 1}]}`)

	// A cutscene of an NSGo Game project names the scene and its animations from the project root, above the cutscene's directory.
	files := map[string]string{
		"cutscenes/ride.cutscene.yaml": strings.Replace(header, "sweep.scene.yaml", "scenes/sweep.scene.yaml", 1) + animTrack("bob", "pelican", "anims/bob.animation.yaml"),
		"anims/bob.animation.yaml":     bob,
	}
	dir := project(t, files)
	if err := os.MkdirAll(filepath.Join(dir, "scenes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "sweep.scene.yaml"), filepath.Join(dir, "scenes", "sweep.scene.yaml")); err != nil {
		t.Fatal(err)
	}
	sc := loadScene(t, filepath.Join(dir, "scenes", "sweep.scene.yaml"))
	c, ds, err := Load(filepath.Join(dir, "cutscenes", "ride.cutscene.yaml"), sc, Options{})
	if err != nil || len(ds) != 0 || c == nil {
		t.Fatalf("project cutscene: %v %v", err, ds)
	}
	// Paths use / on every system.
	if root := filepath.ToSlash(dir); c.Root != root || c.Anims[0].File != root+"/anims/bob.animation.yaml" {
		t.Errorf("root %q, animation %q", c.Root, c.Anims[0].File)
	}

	// A cutscene written for another scene still plays, with a warning, and resolves from its own directory.
	text := strings.Replace(header, "sweep.scene.yaml", "other.scene.yaml", 1) + animTrack("bob", "pelican", "bob.animation.yaml")
	_, c, ds = loadCutscene(t, text, map[string]string{"bob.animation.yaml": bob}, Options{})
	d := only(t, ds, diag.CodeAnimSceneMismatch)
	if c == nil || len(ds) != 1 || d.Severity != diag.Warning || d.Field != "scene" || d.Line != lineOf(t, text, "scene:") || !strings.Contains(d.Fix, "set scene: sweep.scene.yaml") {
		t.Errorf("clip %v, diagnostics %v", c != nil, ds)
	}
}

func TestCamera(t *testing.T) {
	cams := "  - id: shots\n    kind: camera\n    clips:\n      - {start: 500ms, duration: 500ms, action: shot, pos: [0, 1, 5], lookAt: [0, 1, 0]}\n      - {start: 1500ms, duration: 500ms, action: shot, pos: [0, 1, 6], lookAt: [0, 1, 0]}\n"
	_, c := mustLoad(t, header+cams, nil, Options{Aspect: 2})
	for _, tc := range []struct {
		t    time.Duration
		z    float32 // 0 when the scene's camera is used
		name string
	}{
		// Before the first camera clip starts, the scene's camera.
		{0, 0, ""},
		{700 * time.Millisecond, 5, "shots"},
		// Between clips the player holds the last clip's final pose.
		{time.Second, 5, "shots"},
		{1400 * time.Millisecond, 5, "shots"},
		{2 * time.Second, 6, "shots"},
	} {
		c.Pose(tc.t)
		cam, ok := c.Camera(tc.t)
		if ok != (tc.z != 0) || ok && math.Abs(float64(cam.Pos.Z-tc.z)) > 1e-5 {
			t.Errorf("t=%v: camera %v %+v, want z %v", tc.t, ok, cam, tc.z)
		}
		if c.CameraTrack(tc.t) != tc.name {
			t.Errorf("t=%v: track %q, want %q", tc.t, c.CameraTrack(tc.t), tc.name)
		}
	}

	// A later camera track whose clip has started takes the view from an earlier one, as the player evaluates tracks in file order.
	late := "  - id: late\n    kind: camera\n    clips:\n      - {start: 1s, duration: 200ms, action: shot, pos: [0, 1, 7], lookAt: [0, 1, 0]}\n"
	_, c = mustLoad(t, header+cams+late, nil, Options{Aspect: 2})
	for _, tc := range []struct {
		t    time.Duration
		z    float32
		name string
	}{{700 * time.Millisecond, 5, "shots"}, {1100 * time.Millisecond, 7, "late"}, {2 * time.Second, 7, "late"}} {
		c.Pose(tc.t)
		if cam, ok := c.Camera(tc.t); !ok || math.Abs(float64(cam.Pos.Z-tc.z)) > 1e-5 || c.CameraTrack(tc.t) != tc.name {
			t.Errorf("two tracks, t=%v: camera %v %+v track %q, want z %v on %q", tc.t, ok, cam, c.CameraTrack(tc.t), tc.z, tc.name)
		}
	}
}

// TestCameraBlendOutHolds checks that a shot that ended before blendOut is held until blendOut blends it into the scene's camera, with no cut back to the scene's camera in between.
func TestCameraBlendOutHolds(t *testing.T) {
	text := strings.Replace(header, "length: 2s\n", "length: 2s\nblendOut: 500ms\n", 1) +
		"  - id: top\n    kind: camera\n    clips:\n      - {start: 0s, duration: 500ms, action: shot, pos: [0, 5, 0.01], lookAt: [0, 0, 0]}\n"
	sc, c := mustLoad(t, text, nil, Options{FPS: 12, Aspect: 2})
	scene, ok := sc.Built.ActiveCamera(2)
	if !ok {
		t.Fatal("the sweep scene has no camera")
	}
	prevY := float32(math.Inf(1))
	for n := 1; n <= c.Frames; n++ {
		tt := c.Time(n)
		c.Pose(tt)
		cam, ok := c.Camera(tt)
		if !ok || c.CameraTrack(tt) != "top" {
			t.Fatalf("frame %d (t=%v): camera %v, track %q", n, tt, ok, c.CameraTrack(tt))
		}
		// The camera stays on the shot until blendOut, then only descends towards the scene's camera.
		if cam.Pos.Y > prevY+1e-5 || tt <= 1500*time.Millisecond && math.Abs(float64(cam.Pos.Y-5)) > 1e-5 {
			t.Errorf("frame %d (t=%v): camera at %+v after y %v", n, tt, cam.Pos, prevY)
		}
		prevY = cam.Pos.Y
	}
	c.Pose(c.Length())
	if cam, _ := c.Camera(c.Length()); cam.Pos.Sub(scene.Pos).Len() > 1e-4 {
		t.Errorf("blendOut ends at %+v, not on the scene's camera at %+v", cam.Pos, scene.Pos)
	}
}

// TestMirrorSide swaps the side an event names in whole words, keeping their case, inside nested data too, and leaves words that only contain a side alone.
func TestMirrorSide(t *testing.T) {
	for in, want := range map[string]string{
		"left": "right", "Right": "Left", "LEFT": "RIGHT", "hit_l": "hit_r", "footR": "footL", "LeftHand": "RightHand",
		"step.left.heel": "step.right.heel", "cleft": "cleft", "hit": "hit", "": "", "r2": "l2", "URL": "URL",
	} {
		if got := mirrorSide(in); got != want {
			t.Errorf("mirrorSide(%q) = %q, want %q", in, got, want)
		}
	}
	data := map[string]any{"side": "left", "hands": []any{"hand_l", 2.0}, "foot": map[string]any{"name": "Right"}}
	got := mirrorSideValue(data).(map[string]any)
	if got["side"] != "right" || got["hands"].([]any)[0] != "hand_r" || got["hands"].([]any)[1] != 2.0 || got["foot"].(map[string]any)["name"] != "Left" || data["side"] != "left" {
		t.Errorf("mirrorSideValue = %v, want the sides swapped in a copy", got)
	}
}

func TestVRMRolePrecedence(t *testing.T) {
	doc := &gltf.Document{
		Nodes:      []gltf.Node{{Name: "Hips"}, {Name: "J_Bip_L_UpperLeg"}, {Name: "LeftFoot"}, {Name: "RightFoot"}},
		Extensions: map[string]json.RawMessage{"VRMC_vrm": json.RawMessage(`{"humanoid":{"humanBones":{"leftUpperLeg":{"node":1},"leftFoot":{"node":3},"rightFoot":{"node":2},"spine":{"node":70},"chest":{}}}}`)},
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	m, err := boneMap(doc, rig, nil, "rig")
	if err != nil {
		t.Fatal(err)
	}
	if m.Bones["Hips"] != "Hips" || m.Bones["LeftUpperLeg"] != "J_Bip_L_UpperLeg" || m.Bones["RightFoot"] != "LeftFoot" || m.Bones["LeftFoot"] != "RightFoot" || m.Bones["Spine"] != "" || m.Bones["Chest"] != "" {
		t.Fatalf("unexpected inferred roles %v", m.Bones)
	}
	custom := &anim3d.BoneMap{Bones: map[string]string{"LeftFoot": "LeftFoot"}}
	if got, err := boneMap(doc, rig, custom, "rig"); err != nil || got != custom || len(got.Bones) != 1 {
		t.Fatalf("explicit map overridden: %v, %v", got, err)
	}
}

func TestTimelineCloth(t *testing.T) {
	dir := project(t, map[string]string{"pedal.animation.yaml": pedalling, "test.cutscene.yaml": header + pedalTrack})
	src := strings.Replace(readFile(t, sweepScene), "      - id: bike", `      - id: curtain
        "y": 2
        rotX: 1.5707963
        components:
          cloth3d:
            width: 1.5
            height: 1.2
            cols: 12
            rows: 12
            mass: 0.8
            bendCompliance: 0.02
            pins: [topLeft, topRight]
            wind: [0, 0, 6]
      - id: bike`, 1)
	path := filepath.Join(dir, "sweep.scene.yaml")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	sc := loadScene(t, path)
	c, ds, err := Load(filepath.Join(dir, "test.cutscene.yaml"), sc, Options{FPS: 24})
	if err != nil || c == nil || diag.HasErrors(ds) {
		t.Fatalf("load timeline: %v %v", err, ds)
	}
	cloth := sc.Built.Cloths["curtain"]
	if cloth == nil {
		t.Fatal("curtain missing")
	}
	vertices := func() [][3]float64 { return scene.ObjectWorldMesh(sc, "curtain").Verts }
	rest := vertices()
	if len(rest) == 0 {
		t.Fatal("curtain mesh missing")
	}
	pin := cloth.Grid.Index(0, 0)
	corner := cloth.SoftWorld.Particles[pin].Pos
	c.Pose(time.Second)
	posed := vertices()
	if cloth.Steps() != int64(cloth.Rate) || slices.Equal(posed, rest) {
		t.Fatalf("cloth did not advance: %d steps", cloth.Steps())
	}
	if cloth.SoftWorld.Particles[pin].Pos != corner {
		t.Fatal("pinned corner moved")
	}
	rev := cloth.Revision()
	c.Pose(time.Second)
	if cloth.Revision() != rev {
		t.Fatal("repeated pose re-simulated")
	}
	c.Pose(3 * time.Second)
	if cloth.Steps() != int64(2*cloth.Rate) {
		t.Fatal("pose exceeded timeline length")
	}
	c.Pose(time.Second)
	if !slices.Equal(posed, vertices()) {
		t.Fatal("rewinding changed the drape")
	}
	c.Pose(-time.Second)
	if cloth.Steps() != 0 || !slices.Equal(rest, vertices()) {
		t.Fatal("negative time did not restore rest mesh")
	}
	c.Pose(time.Second / 2)
	c.Reset()
	if cloth.Steps() != 0 || !slices.Equal(rest, vertices()) {
		t.Fatal("reset left cloth deformed")
	}
}

func TestTimelineRigidBody(t *testing.T) {
	dir := project(t, map[string]string{"test.cutscene.yaml": header + `  - id: falling
    kind: simulation
    clips:
      - {start: 0s, duration: 2s}
`})
	src := strings.Replace(readFile(t, sweepScene), "      - id: bike", `      - id: platform
        mesh: box
        components:
          body3d: {kind: static}
          collider3d: {shape: box, width: 10, height: 1, depth: 10}
      - id: ball
        mesh: sphere
        "y": 3
        components:
          body3d: {kind: dynamic, mass: 1}
          collider3d: {shape: sphere, radius: 0.5}
      - id: bike`, 1)
	path := filepath.Join(dir, "sweep.scene.yaml")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	sc := loadScene(t, path)
	c, ds, err := Load(filepath.Join(dir, "test.cutscene.yaml"), sc, Options{})
	if err != nil || c == nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	if !slices.Contains(c.AnimatedBy("ball"), BySimulation) || slices.Contains(c.AnimatedBy("platform"), BySimulation) {
		t.Fatal("wrong physics bindings")
	}
	y := func() float32 { return sc.Built.Objects["ball"].WorldTransform().Pos.Y }
	c.Pose(300 * time.Millisecond)
	fall := y()
	if fall >= 3 || fall <= 1 {
		t.Fatalf("fall: %v", fall)
	}
	c.Pose(1800 * time.Millisecond)
	if math.Abs(float64(y()-1)) > 0.04 {
		t.Fatalf("contact: %v", y())
	}
	c.Pose(300 * time.Millisecond)
	if y() != fall {
		t.Fatalf("seek: %v != %v", y(), fall)
	}
	c.Reset()
	if y() != 3 {
		t.Fatalf("reset: %v", y())
	}
}
