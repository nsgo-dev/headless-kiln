package clitests6

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// Scene fixtures of the scene package's inspect tests.
const (
	twoBoxScene  = "../scene/project/sceneprojectbake/testdata/inspect/two-box.scene.yaml"
	twoBoxGolden = "../scene/project/sceneprojectbake/testdata/inspect/two-box.inspect.json"
	framingScene = "../scene/project/sceneprojectbake/testdata/inspect/framing.scene.yaml"
	// basicScene is the render package's basic scene: a lit, grounded scene with nothing wrong.
	basicScene = "../render/renderanime/testdata/basic.scene.yaml"
)

// inspectDoc runs kiln inspect -json with args and returns the exit code and the document.
func inspectDoc(t *testing.T, args ...string) (int, cliassemble3.InspectResult, string) {
	t.Helper()
	full := append([]string{"inspect"}, args...)
	full = append(full, "-json")
	code, stdout, stderr := clitest1.RunCapture(t, full...)
	if code == clicore.ExitUsage {
		t.Fatalf("kiln %s: usage error; stderr:\n%s", strings.Join(full, " "), stderr)
	}
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc, stdout
}

// TestInspectMatchesGolden checks that kiln inspect -json -nodes reports exactly what the scene package's golden holds for the two-box scene: AABBs, screen boxes, triangles, islands and the shadow map.
func TestInspectMatchesGolden(t *testing.T) {
	code, doc, _ := inspectDoc(t, twoBoxScene, "-nodes", "-size", "64x36")
	if code != clicore.ExitOK || !doc.OK || doc.Command != "inspect" || doc.Version != 1 {
		t.Fatalf("exit %d, document %+v", code, doc.JSONResult)
	}
	if doc.Scene.File != twoBoxScene || doc.Scene.Counts == nil || doc.Scene.GOARCH == "" || doc.Animation != nil || doc.Tracks != nil || doc.Render != nil {
		t.Errorf("scene = %+v", doc.Scene)
	}
	for i := range doc.Diagnostics {
		doc.Diagnostics[i].File = filepath.Base(doc.Diagnostics[i].File)
	}
	got, err := json.MarshalIndent(struct {
		Report      *scenescatter.Report `json:"report"`
		Diagnostics []diag.Diagnostic    `json:"diagnostics"`
	}{
		Report: &scenescatter.Report{
			Counts: *doc.Scene.Counts, WorldBounds: doc.Scene.WorldBounds, Camera: doc.Camera,
			Nodes: doc.Nodes, Lights: doc.Lights, Islands: doc.Islands,
		},
		Diagnostics: doc.Diagnostics,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(twoBoxGolden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append(got, '\n'), bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Errorf("kiln inspect differs from %s:\n%s", twoBoxGolden, got)
	}
}

// TestInspectStable checks that kiln inspect writes the same bytes twice, with the animation sweep and tracks.
func TestInspectStable(t *testing.T) {
	args := []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-track", "crate", "-nodes", "-t", "0.1"}
	_, _, first := inspectDoc(t, args...)
	_, _, second := inspectDoc(t, args...)
	if first != second {
		t.Errorf("two runs differ:\n%s\n---\n%s", first, second)
	}
}

// TestInspectTrack checks -track: the crate, 0.7 m from the spinner's axis, circles it at 360 degrees per second.
func TestInspectTrack(t *testing.T) {
	code, doc, _ := inspectDoc(t, clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-track", "crate,spinner,crate", "-nodes", "-frame", "2")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc.Diagnostics)
	}
	if doc.Animation == nil || doc.Animation.FPS != 12 || doc.Animation.Frames != 3 {
		t.Fatalf("animation = %+v", doc.Animation)
	}
	if len(doc.Tracks) != 2 || len(doc.Tracks["crate"]) != 3 || len(doc.Tracks["spinner"]) != 3 {
		t.Fatalf("tracks = %v", doc.Tracks)
	}
	for n, p := range doc.Tracks["crate"] {
		a := 2 * math.Pi * float64(n) / 12
		want := scenecore2.Vec{clicore.Round4(float32(0.7 * math.Cos(a))), 0.3, clicore.Round4(float32(-0.7 * math.Sin(a)))}
		for k := range p {
			if math.Abs(p[k]-want[k]) > 2e-4 {
				t.Errorf("frame %d: crate at %v, want %v", n+1, p, want)
				break
			}
		}
	}
	if sp := doc.Tracks["spinner"]; sp[0] != sp[2] || sp[0] != (scenecore2.Vec{0, 0.3, 0}) {
		t.Errorf("spinner track = %v", sp)
	}
	if doc.Scene.Frame != 2 || math.Abs(doc.Scene.Time-1.0/12) > 1e-9 {
		t.Errorf("pose: frame %d time %v", doc.Scene.Frame, doc.Scene.Time)
	}
	for _, n := range doc.Nodes {
		switch n.ID {
		case "crate":
			if n.World.Pos != doc.Tracks["crate"][1] {
				t.Errorf("crate at %v, its track says %v at frame 2", n.World.Pos, doc.Tracks["crate"][1])
			}
		case "spinner":
			if !slices.Equal(n.AnimatedBy, []string{"animation"}) {
				t.Errorf("spinner animatedBy = %v", n.AnimatedBy)
			}
		}
	}
	// The sweep ran: the spinner's geometry is off its axis.
	if !clitest2.HasCode(doc.Diagnostics, diag.CodePivotOffAxis) {
		t.Errorf("no sweep findings: %+v", doc.Diagnostics)
	}
}

// TestInspectRender checks -render: the stats, the same pixels kiln render gives, and which nodes survived culling.
func TestInspectRender(t *testing.T) {
	code, doc, _ := inspectDoc(t, clitest1.SpinScene, "-render", "-nodes", "-size", clitest1.TinySize)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc.Diagnostics)
	}
	r := doc.Render
	if r == nil || r.Width != 32 || r.Height != 18 || r.SS != 1 || r.VisibleItems != 2 || r.Triangles == 0 || len(r.PixelSHA256) != 64 {
		t.Fatalf("render = %+v", r)
	}
	if _, still := clitest4.RenderJSON(t); still.PixelSHA256 != r.PixelSHA256 {
		t.Errorf("inspect -render hashes %s, kiln render %s", r.PixelSHA256, still.PixelSHA256)
	}
	want := map[string]bool{"cam": false, "cam_up": false, "sun": false, "ground": true, "spinner": false, "crate": true, "crate_box": false}
	for _, n := range doc.Nodes {
		if n.VisibleAfterRender == nil || *n.VisibleAfterRender != want[n.ID] {
			t.Errorf("%s visibleAfterRender = %v, want %v", n.ID, n.VisibleAfterRender, want[n.ID])
		}
	}

	// Without -render there is no render object and no visibleAfterRender.
	_, plain, _ := inspectDoc(t, clitest1.SpinScene, "-nodes", "-size", clitest1.TinySize)
	if plain.Render != nil || plain.Nodes[0].VisibleAfterRender != nil {
		t.Errorf("render without -render: %+v", plain.Render)
	}
}

// TestInspectRenderEmpty checks that a camera aimed away from everything gives outside-view on the CPU and empty-render once rendered.
func TestInspectRenderEmpty(t *testing.T) {
	code, doc, _ := inspectDoc(t, clitest1.SpinScene, "-camera", "cam_up", "-render", "-size", clitest1.TinySize)
	if code != clicore.ExitFailed || doc.OK {
		t.Fatalf("exit %d ok %v", code, doc.OK)
	}
	if !clitest2.HasCode(doc.Diagnostics, diag.CodeEmptyRender) || !clitest2.HasCode(doc.Diagnostics, diag.CodeOutsideView) || doc.Render == nil || doc.Render.VisibleItems != 0 {
		t.Errorf("diagnostics %+v, render %+v", doc.Diagnostics, doc.Render)
	}
	if doc.Camera == nil || doc.Camera.Object != "cam_up" {
		t.Errorf("camera = %+v", doc.Camera)
	}
}

// TestInspectText checks the text form: a summary, then every diagnostic as a file:line:col line, on stdout.
func TestInspectText(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "inspect", framingScene, "-size", "64x36")
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d; stderr:\n%s", code, stderr)
	}
	for _, want := range []string{
		"scene: 6 objects, 4 drawables",
		"camera: cam at [0, 1, 5]",
		"light: sun directional",
		"islands: ",
		framingScene + ":21:9: error outside-view: \"far_left\"",
		framingScene + ":25:9: warning behind-camera: ",
		framingScene + ":33:9: warning too-small: ",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if stderr != "" {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestInspectInputErrors(t *testing.T) {
	// A broken animation is reported, and the scene is still inspected.
	code, doc, _ := inspectDoc(t, clitest1.SpinScene, "-anim", clitest1.BadAnim)
	if code != clicore.ExitFailed || !clitest2.HasCode(doc.Diagnostics, diag.CodeAnimNodeMissing) || doc.Scene.Counts == nil {
		t.Errorf("bad anim: exit %d, %+v", code, doc)
	}
	// A missing file is a failure with one JSON document.
	code, doc, _ = inspectDoc(t, "testdata/missing.scene.yaml")
	if code != clicore.ExitFailed || doc.OK || doc.Error == "" {
		t.Errorf("missing file: exit %d, %+v", code, doc.JSONResult)
	}
	// An unknown -track id is an error from the sweep.
	code, doc, _ = inspectDoc(t, clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-track", "crat")
	if code != clicore.ExitFailed || !clitest2.HasCode(doc.Diagnostics, diag.CodeAnimNodeMissing) {
		t.Errorf("unknown track: exit %d, %+v", code, doc.Diagnostics)
	}
}

func TestInspectUsageErrors(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"no scene", nil},
		{"two scenes", []string{clitest1.SpinScene, clitest1.SpinScene}},
		{"-t without -anim", []string{clitest1.SpinScene, "-t", "1"}},
		{"-frame without -anim", []string{clitest1.SpinScene, "-frame", "1"}},
		{"-track without -anim", []string{clitest1.SpinScene, "-track", "crate"}},
		{"empty -track", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-track", " , "}},
		{"-frame past the end", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-frame", "4"}},
		{"-t and -frame", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-t", "0", "-frame", "1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, stderr := clitest1.RunCapture(t, append([]string{"inspect"}, c.args...)...)
			if code != clicore.ExitUsage || stdout != "" || !strings.Contains(stderr, "usage: kiln inspect") {
				t.Errorf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
			}
		})
	}
}

func TestParseIDs(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
		bad  bool
	}{
		{"", nil, false},
		{"a", []string{"a"}, false},
		{" a, b ,a,,c", []string{"a", "b", "c"}, false},
		{",", nil, true},
	} {
		got, err := clicore.ParseIDs(c.in)
		if (err != nil) != c.bad || !slices.Equal(got, c.want) {
			t.Errorf("parseIDs(%q) = %v, %v", c.in, got, err)
		}
	}
}

// TestCheckCleanScene checks that kiln check passes the render package's basic scene: exit 0, info lines and one line of what was checked.
func TestCheckCleanScene(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "check", basicScene)
	if code != clicore.ExitOK || stderr != "" {
		t.Fatalf("exit %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	stdout, passed, _ := strings.Cut(stdout, "ok; checked: ")
	if passed == "" || strings.Count(passed, "\n") != 1 {
		t.Errorf("last line %q does not say what was checked", passed)
	}
	for line := range strings.Lines(stdout) {
		if !strings.HasPrefix(line, basicScene+":") || !strings.Contains(line, ": info ") {
			t.Errorf("unexpected line %q", line)
		}
	}
	code, stdout, _ = clitest1.RunCapture(t, "check", basicScene, "-json")
	var doc cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK || doc.Command != "check" || doc.Scene != basicScene || diag.HasErrors(doc.Diagnostics) {
		t.Errorf("exit %d, %+v", code, doc)
	}
}

// TestCheckFindings checks that kiln check reports scene, framing, anim and sweep findings as file:line:col lines and exits 1 on an error.
func TestCheckFindings(t *testing.T) {
	code, stdout, _ := clitest1.RunCapture(t, "check", framingScene, "-size", "64x36")
	if code != clicore.ExitFailed || !strings.Contains(stdout, framingScene+":21:9: error outside-view: ") {
		t.Errorf("framing: exit %d\n%s", code, stdout)
	}

	code, stdout, _ = clitest1.RunCapture(t, "check", clitest1.SpinScene, "-anim", clitest1.BadAnim)
	if code != clicore.ExitFailed || !strings.Contains(stdout, clitest1.BadAnim+":8:") || !strings.Contains(stdout, "error anim-node-missing") {
		t.Errorf("bad anim: exit %d\n%s", code, stdout)
	}

	// The sweep runs over every frame: the spinner's off-axis geometry is a warning, so the check passes. That the spinner hangs over the ground is the animation's business.
	code, stdout, _ = clitest1.RunCapture(t, "check", clitest1.SpinScene, "-anim", clitest1.SpinAnim)
	if code != clicore.ExitOK || !strings.Contains(stdout, "testdata/spin.animation.yaml:6:5: warning pivot-off-axis: ") || strings.Contains(stdout, "floating-part") {
		t.Errorf("spin: exit %d\n%s", code, stdout)
	}

	code, stdout, _ = clitest1.RunCapture(t, "check", clitest1.SpinScene, "-anim", clitest1.BadAnim, "-json")
	var doc cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitFailed || doc.OK || doc.Anim != clitest1.BadAnim || !clitest2.HasCode(doc.Diagnostics, diag.CodeAnimNodeMissing) {
		t.Errorf("json: exit %d, %+v", code, doc)
	}
}

// TestCheckStable checks that kiln check prints the same findings twice.
func TestCheckStable(t *testing.T) {
	_, first, _ := clitest1.RunCapture(t, "check", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-json")
	_, second, _ := clitest1.RunCapture(t, "check", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-json")
	if first != second {
		t.Errorf("two runs differ:\n%s\n---\n%s", first, second)
	}
}

func TestCheckUsageErrors(t *testing.T) {
	for _, args := range [][]string{{}, {clitest1.SpinScene, "-t", "1"}, {clitest1.SpinScene, "-ss", "4"}} {
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"check"}, args...)...)
		if code != clicore.ExitUsage || stdout != "" {
			t.Errorf("check %v: exit %d, stdout %q, stderr:\n%s", args, code, stdout, stderr)
		}
	}
}

// TestInspectCameraTrack checks that inspect names the cutscene camera track a pose is seen through as cameraTrack, the key render -json and manifest.json use, and leaves out the camera object.
func TestInspectCameraTrack(t *testing.T) {
	cut := filepath.Join(t.TempDir(), "shot.cutscene.yaml")
	text := "version: 2\nkind: timeline\nlength: 250ms\ntracks:\n  - id: overhead\n    kind: camera\n    clips:\n      - {start: 0s, duration: 250ms, action: shot, pos: [0, 4, 0.01], lookAt: [0, 0, 0]}\n"
	if err := os.WriteFile(cut, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	_, doc, stdout := inspectDoc(t, clitest1.SpinScene, "-anim", cut, "-frame", "2", "-size", clitest1.TinySize)
	if doc.Camera == nil || doc.Camera.CameraTrack != "overhead" || doc.Camera.Object != "" || !strings.Contains(stdout, `"cameraTrack": "overhead"`) {
		t.Errorf("camera = %+v", doc.Camera)
	}
}

// TestRefusesOtherKilnFiles checks that a cutscene, animation clip, material, texture or other kiln file, or a STEP file kiln only writes, passed where a scene is expected is a usage error that says what the file is and how to pass it, not a schema error for each of its top-level keys.
func TestRefusesOtherKilnFiles(t *testing.T) {
	for _, tt := range []struct {
		file, want string
		cmds       []string
	}{
		{"ride.cutscene.yaml", "is a cutscene, not a scene: pass it with -anim", []string{"check", "inspect"}},
		{"spin.animation.yaml", "is an animation clip, not a scene", []string{"check", "inspect"}},
		{"Chrome.Material.yaml", "is a material, not a scene", []string{"check", "inspect", "render"}},
		{"staves.texture.yaml", "is a texture, not a scene: make its maps and material with kiln texture", []string{"check", "inspect", "render"}},
		{"hand.fist-l.pose.yaml", "is a *.pose.yaml file, not a scene: pose library entries", []string{"check", "inspect"}},
		{"bracket.step", "is a STEP file, which kiln writes but does not read", []string{"check", "inspect", "render"}},
	} {
		path := filepath.Join(t.TempDir(), tt.file)
		if err := os.WriteFile(path, []byte("version: 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, cmd := range tt.cmds {
			code, _, stderr := clitest1.RunCapture(t, cmd, path)
			if code != clicore.ExitUsage || !strings.Contains(stderr, tt.want) {
				t.Errorf("kiln %s %s: exit %d, stderr %q; want a usage error containing %q", cmd, tt.file, code, stderr, tt.want)
			}
		}
	}
}

// TestInspectListsClipsAndMaterials holds kiln inspect to naming a model's animation clips, with their lengths and channels, and its materials, so an agent need not read the glTF itself.
func TestInspectListsClipsAndMaterials(t *testing.T) {
	_, doc, stdout := inspectDoc(t, clitest2.RetargetKnight)
	if len(doc.Clips) != 12 {
		t.Fatalf("clips = %+v, want the knight's 12", doc.Clips)
	}
	if c := doc.Clips[1]; c.Model != "knight" || c.Name != "Walk" || c.Duration != 0.8 || c.Channels != 8 {
		t.Errorf("second clip = %+v, want knight's Walk, 0.8 s over 8 channels", c)
	}
	if doc.Scene.Asset == nil || !slices.Contains(doc.Scene.Asset.MaterialNames, "SteelArmor") || len(doc.Scene.Asset.MaterialNames) != doc.Scene.Asset.Materials {
		t.Errorf("asset = %+v, want the SteelArmor material among one name per material", doc.Scene.Asset)
	}
	if !strings.Contains(stdout, `"name": "Walk"`) || !strings.Contains(stdout, `"materialNames"`) {
		t.Errorf("JSON lacks the clips or material names:\n%.600s", stdout)
	}
	code, text, stderr := clitest1.RunCapture(t, "inspect", clitest2.RetargetKnight)
	if code != clicore.ExitOK || !strings.Contains(text, "\nclip Walk: 0.8 s, 8 channels\n") || !strings.Contains(text, "  materials: ") {
		t.Errorf("kiln inspect: exit %d, stdout %q, stderr %q", code, text, stderr)
	}
}
