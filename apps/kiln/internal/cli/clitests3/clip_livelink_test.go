package clitests3

import (
	"maps"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestParseShapeMap(t *testing.T) {
	dir := t.TempDir()
	file := clitest1.WriteTestFile(t, filepath.Join(dir, "map.yaml"), "EyeBlinkLeft: Blink_L\nJawOpen: mouthOpen\n")
	for _, spec := range []string{"EyeBlinkLeft=Blink_L, JawOpen=mouthOpen", file} {
		m, err := clispatial.ParseShapeMap(spec)
		if err != nil || !maps.Equal(m, map[string]string{"EyeBlinkLeft": "Blink_L", "JawOpen": "mouthOpen"}) {
			t.Fatalf("%s: %v %v", spec, m, err)
		}
	}
	for _, bad := range []string{"JawOpen", "JawOpen=", "=a", "a=b,a=c", clitest1.WriteTestFile(t, filepath.Join(dir, "bad.yaml"), "a: ''\n")} {
		if _, err := clispatial.ParseShapeMap(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestClipFaceLiveLink(t *testing.T) {
	for _, args := range [][]string{
		{"face", "-shape-map", "a=b", "rig.glb"},
		{"face", "-expressions", "x.animation.yaml", "-smooth", "1", "rig.glb"},
		{"face", "-livelink", "x.csv", "-livelink-fps", "0", "rig.glb"},
		{"walk", "-livelink-fps", "30", "rig.glb"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"clip"}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("clip %v: exit %d", args, code)
		}
	}
	dir, node := clitest4.FaceClipRig(t)
	csv, err := filepath.Abs("../anim/animconstraints/testdata/face.livelink.csv")
	if err != nil {
		t.Fatal(err)
	}
	r := clitest3.ClipRun(t, dir, "face", "-livelink", csv, "-shape-map", "EyeBlinkLeft=blinkLeft", "-fps", "20", "-name", "capture")
	rep := r.LiveLink
	if rep == nil || r.Clip != "capture" || rep.Keys != 7 {
		t.Fatalf("report %+v", r)
	}
	if !maps.Equal(rep.Shapes, map[string]string{"EyeBlinkLeft": "blinkLeft", "JawOpen": "jawOpen"}) || !slices.Equal(rep.Unmatched, []string{"MouthSmileLeft", "TongueOut"}) {
		t.Fatalf("shapes %v, unmatched %v", rep.Shapes, rep.Unmatched)
	}
	if rep.Bones["Head"] == "" {
		t.Fatalf("no head joint: %+v", rep)
	}
	doc := clitest2.LoadGLBDoc(t, filepath.Join(dir, "rig.glb"))
	ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "capture" })
	if ai < 0 {
		t.Fatal("missing capture clip")
	}
	names := doc.Meshes[doc.Nodes[node].Mesh].MorphTargetNames()
	jaw := slices.Index(names, "jawOpen")
	var head bool
	for _, ch := range doc.Animations[ai].Channels {
		switch {
		case ch.Path == gltf.PathWeights && ch.TargetNode == node:
			// JawOpen reaches 0.8 at 0.2 s, key 4.
			if got := ch.Values[4*ch.Stride+jaw]; math.Abs(float64(got)-0.8) > 1e-5 {
				t.Fatalf("jawOpen at 0.2 s: %g", got)
			}
		case ch.Path == gltf.PathRotation && doc.Nodes[ch.TargetNode].Name == rep.Bones["Head"]:
			head = true
		}
	}
	if !head {
		t.Fatal("no head rotation channel")
	}
}
