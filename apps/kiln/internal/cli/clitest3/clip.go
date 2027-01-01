package clitest3

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// clipRig scaffolds kiln init -template skinned in a temporary directory and builds its rig.glb there, returning the directory.
func ClipRig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "skinned", dir); code != clicore.ExitOK {
		t.Fatalf("init: exit %d\n%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", filepath.Join(dir, "rig.sculpt.yaml"), "-o", filepath.Join(dir, "rig.glb")); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s", code, stderr)
	}
	return dir
}

// clipRun runs kiln clip with args on the template's rig.glb, writing it in place, and returns its report.
func ClipRun(t *testing.T, dir string, args ...string) clispatial.ClipResult {
	t.Helper()
	rig := filepath.Join(dir, "rig.glb")
	code, st, stderr := clitest1.RunCapture(t, append(append([]string{"clip"}, args...), "-o", rig, "-json", rig)...)
	var r clispatial.ClipResult
	clitest1.DecodeOne(t, st, &r)
	if code != clicore.ExitOK {
		t.Fatalf("clip %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

// playClip writes a cutscene playing the rig's clip on the template scene's hero for length and loads both, returning the cutscene path, the scene and the bound cutscene.
func PlayClip(t *testing.T, dir, clip string, length time.Duration) (string, *sceneclothedit1.Scene, *animimport.Clip) {
	t.Helper()
	cut := filepath.Join(dir, clip+".cutscene.yaml")
	body := fmt.Sprintf("version: 2\nkind: timeline\nscene: skinned.scene.yaml\nlength: %s\ntracks:\n  - id: play\n    kind: animation\n    target: hero\n    clips:\n      - {start: 0s, duration: %s, gltfClip: %s}\n", length, length, clip)
	clitest1.WriteTestFile(t, cut, body)
	sc, ds, err := sceneclothedit1.Load(filepath.Join(dir, "skinned.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load scene: %v %v", err, ds)
	}
	c, ds, err := animimport.Load(cut, sc, animimport.Options{FPS: 30})
	if err != nil || c == nil || diag.HasErrors(ds) {
		t.Fatalf("load cutscene: %v %v", err, ds)
	}
	return cut, sc, c
}

// heroJoints returns the world position of each of the hero model's joints in its current pose.
func HeroJoints(sc *sceneclothedit1.Scene) map[string]math3d.Vec3 {
	mdl := sc.Built.Models["hero"]
	out := map[string]math3d.Vec3{}
	for i, n := range mdl.Doc.Nodes {
		if slices.Contains(clitest1.ClipJoints, n.Name) || n.Name == "hand_l" || n.Name == "hand_r" {
			out[n.Name] = mdl.Nodes[i].WorldMatrix().TransformPoint(math3d.Vec3{})
		}
	}
	return out
}

// HeroPoint returns where p, a point of the hero model at rest that moves with joint, is in its current pose.
func HeroPoint(sc *sceneclothedit1.Scene, joint string, p math3d.Vec3) math3d.Vec3 {
	mdl := sc.Built.Models["hero"]
	for i, n := range mdl.Doc.Nodes {
		if n.Name == joint {
			inv, _ := n.WorldMatrix.Inverse()
			return mdl.Nodes[i].WorldMatrix().TransformPoint(inv.TransformPoint(p))
		}
	}
	return p
}

// animContactCodes runs check -anim-contacts on the cutscene and returns the anim-* codes it reports.
func AnimContactCodes(t *testing.T, dir, cut string) []string {
	t.Helper()
	_, st, _ := clitest1.RunCapture(t, "check", filepath.Join(dir, "skinned.scene.yaml"), "-anim", cut, "-anim-contacts", "-fps", "30", "-json")
	var r clicore.JSONResult
	clitest1.DecodeOne(t, st, &r)
	var codes []string
	for _, d := range r.Diagnostics {
		if strings.HasPrefix(string(d.Code), "anim-") || strings.HasPrefix(string(d.Code), "skin-") {
			codes = append(codes, string(d.Code)+": "+d.Message)
		}
	}
	return codes
}

// glbPoser poses a .glb's clips by name and reads its joints' model-space positions.
type GlbPoser struct {
	Doc    *gltf.Document `json:"-" yaml:"-" xml:"-"`
	Player *anim3d.Player
}

func (g *GlbPoser) Pose(t *testing.T, clip string, at float64) map[string]math3d.Vec3 {
	t.Helper()
	if err := g.Player.PlayByName(clip); err != nil {
		t.Fatal(err)
	}
	g.Player.Seek(time.Duration(math.Round(at * float64(time.Second))))
	out := map[string]math3d.Vec3{}
	for i, n := range g.Doc.Nodes {
		if slices.Contains(clitest1.ClipJoints, n.Name) {
			out[n.Name] = g.Player.WorldTransform(i).TransformPoint(math3d.Vec3{})
		}
	}
	return out
}

// ClipReverse writes clip played backwards onto rig.glb in dir as the clip name, with the command clip reverse names in its place.
func ClipReverse(t *testing.T, dir, clip, name string) {
	t.Helper()
	runOnRig(t, dir, "animreverse", "-clip", clip, "-name", name, "-append", "-replace")
}

// ClipRetime writes start to end seconds of clip (end 0: all of it) at speed onto rig.glb in dir as the clip name, with the commands clip retime names in its place.
func ClipRetime(t *testing.T, dir, clip, name string, speed, start, end float64) {
	t.Helper()
	runOnRig(t, dir, "animspeed", "-clip", clip, "-speed", fmt.Sprint(speed), "-name", name, "-append", "-replace")
	if end > 0 {
		runOnRig(t, dir, "animtrim", "-clip", name, "-start", fmt.Sprint(start/speed), "-end", fmt.Sprint(end/speed))
	}
}

// ClipMirror writes the mirror image of clip onto rig.glb in dir as the clip name, with the command clip mirror names in its place.
func ClipMirror(t *testing.T, dir, clip, name string) animslice.AnimMirrorReport {
	t.Helper()
	var r animslice.AnimMirrorReport
	reportOnRig(t, dir, &r, "animmirror", "-clip", clip, "-name", name, "-append", "-replace", "-from-rest")
	return r
}

// ClipJoin writes clip and then next onto rig.glb in dir as the clip name, lined up at the hips unless args hold another -anchor, with the command clip join names in its place, and returns its length and the seam of next.
func ClipJoin(t *testing.T, dir, clip, next, name string, args ...string) (float64, animslice.AnimConcatSegment) {
	t.Helper()
	if !slices.Contains(args, "-anchor") {
		args = append([]string{"-anchor", "hips"}, args...)
	}
	var r animslice.AnimConcatReport
	reportOnRig(t, dir, &r, "animconcat", append([]string{"-clips", clip + "," + next, "-name", name, "-replace"}, args...)...)
	if r.OutName != name || len(r.Segments) != 2 || r.Segments[1].Clip != next {
		t.Fatalf("joining %s and %s as %s: %+v", clip, next, name, r)
	}
	return r.Duration, r.Segments[1]
}

// ClipLoop writes clip, closed into a cycle, onto rig.glb in dir as the clip name, with the commands clip loop names in its place.
func ClipLoop(t *testing.T, dir, clip, name string, args ...string) animimport.AnimLoopReport {
	t.Helper()
	if !slices.Contains(args, "-mode") {
		args = append([]string{"-mode", "stride"}, args...)
	}
	copyArgs := []string{"-clone", clip + "=" + name}
	raw, err := os.ReadFile(filepath.Join(dir, "rig.glb"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := modelfile.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == name }) {
		copyArgs = append(copyArgs, "-exclude", name)
	}
	runOnRig(t, dir, "animcopy", copyArgs...)
	var r animimport.AnimLoopReport
	reportOnRig(t, dir, &r, "animloop", append([]string{"-clip", name}, args...)...)
	if r.Clip != name {
		t.Fatalf("looping %s as %s: %+v", clip, name, r)
	}
	return r
}

func reportOnRig(t *testing.T, dir string, report any, command string, args ...string) {
	t.Helper()
	rig := filepath.Join(dir, "rig.glb")
	code, st, stderr := clitest1.RunCapture(t, append(append([]string{command, rig}, args...), "-o", rig, "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("%s %v: exit %d %s%s", command, args, code, st, stderr)
	}
	clitest1.DecodeOne(t, st, report)
}

func runOnRig(t *testing.T, dir, command string, args ...string) {
	t.Helper()
	rig := filepath.Join(dir, "rig.glb")
	if code, st, stderr := clitest1.RunCapture(t, append(append([]string{command, rig}, args...), "-o", rig)...); code != clicore.ExitOK {
		t.Fatalf("%s %v: exit %d %s%s", command, args, code, st, stderr)
	}
}
