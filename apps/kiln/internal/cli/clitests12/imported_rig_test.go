package clitests12

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// columnDAE is a Collada 1.4.1 document in metres with Z up: a square tube 2 m tall of three rings, the bottom ring on Bone, the middle one shared half and half and the top one on Bone.001, a metre above Bone, which the clip turns a quarter about X over a second.
func columnDAE() string {
	var pos, weights, polys []string
	for ring := range 3 {
		for _, c := range [][2]float64{{-0.2, -0.2}, {0.2, -0.2}, {0.2, 0.2}, {-0.2, 0.2}} {
			pos = append(pos, fmt.Sprintf("%g %g %d", c[0], c[1], ring))
			switch ring {
			case 0:
				weights = append(weights, "0 1")
			case 1:
				weights = append(weights, "0 2 1 2")
			default:
				weights = append(weights, "1 1")
			}
		}
	}
	for ring := range 2 {
		for s := range 4 {
			a, b := ring*4+s, ring*4+(s+1)%4
			polys = append(polys, fmt.Sprintf("%d %d %d %d", a, b, b+4, a+4))
		}
	}
	vcount := strings.Repeat("4 ", len(polys))
	counts := make([]string, 0, len(weights))
	for _, w := range weights {
		counts = append(counts, fmt.Sprint(len(strings.Fields(w))/2))
	}
	return `<?xml version="1.0" encoding="utf-8"?>
<COLLADA xmlns="http://www.collada.org/2005/11/COLLADASchema" version="1.4.1">
  <asset><unit name="meter" meter="1"/><up_axis>Z_UP</up_axis></asset>
  <library_geometries><geometry id="col" name="column"><mesh>
    <source id="col-pos"><float_array id="col-pos-a" count="36">` + strings.Join(pos, " ") + `</float_array><technique_common><accessor source="#col-pos-a" count="12" stride="3"/></technique_common></source>
    <vertices id="col-v"><input semantic="POSITION" source="#col-pos"/></vertices>
    <polylist count="8"><input semantic="VERTEX" source="#col-v" offset="0"/><vcount>` + vcount + `</vcount><p>` + strings.Join(polys, " ") + `</p></polylist>
  </mesh></geometry></library_geometries>
  <library_controllers><controller id="skin" name="Armature"><skin source="#col">
    <source id="skin-j"><Name_array id="skin-j-a" count="2">Bone Bone_001</Name_array><technique_common><accessor source="#skin-j-a" count="2"/></technique_common></source>
    <source id="skin-ibm"><float_array id="skin-ibm-a" count="32">1 0 0 0 0 1 0 0 0 0 1 0 0 0 0 1 1 0 0 0 0 1 0 0 0 0 1 -1 0 0 0 1</float_array><technique_common><accessor source="#skin-ibm-a" count="2" stride="16"/></technique_common></source>
    <source id="skin-w"><float_array id="skin-w-a" count="3">0 1 0.5</float_array><technique_common><accessor source="#skin-w-a" count="3"/></technique_common></source>
    <joints><input semantic="JOINT" source="#skin-j"/><input semantic="INV_BIND_MATRIX" source="#skin-ibm"/></joints>
    <vertex_weights count="12"><input semantic="JOINT" source="#skin-j" offset="0"/><input semantic="WEIGHT" source="#skin-w" offset="1"/><vcount>` + strings.Join(counts, " ") + `</vcount><v>` + strings.Join(weights, " ") + `</v></vertex_weights>
  </skin></controller></library_controllers>
  <library_animations><animation id="turn">
    <source id="turn-t"><float_array id="turn-t-a" count="2">0 1</float_array><technique_common><accessor source="#turn-t-a" count="2"/></technique_common></source>
    <source id="turn-a"><float_array id="turn-a-a" count="2">0 90</float_array><technique_common><accessor source="#turn-a-a" count="2"/></technique_common></source>
    <sampler id="turn-s"><input semantic="INPUT" source="#turn-t"/><input semantic="OUTPUT" source="#turn-a"/></sampler>
    <channel source="#turn-s" target="Bone_001/rx.ANGLE"/>
  </animation></library_animations>
  <library_visual_scenes><visual_scene id="s">
    <node id="Armature" name="Armature">
      <node id="Bone" name="Bone" sid="Bone" type="JOINT">
        <node id="Bone_001" name="Bone.001" sid="Bone_001" type="JOINT"><translate sid="t">0 0 1</translate><rotate sid="rx">1 0 0 0</rotate></node>
      </node>
    </node>
    <node id="column" name="column"><instance_controller url="#skin"><skeleton>#Bone</skeleton></instance_controller></node>
  </visual_scene></library_visual_scenes>
  <scene><instance_visual_scene url="#s"/></scene>
</COLLADA>
`
}

// TestRiggingCommandsReadCollada runs each command that names the model formats it takes on a skinned, animated .dae, which the shared model loader converts: rig transfers its weights, retarget carries its clip, skinbind binds it and copies its skeleton, and dqs and corrective pose it.
func TestRiggingCommandsReadCollada(t *testing.T) {
	dir := t.TempDir()
	dae := clitest1.WriteTestFile(t, filepath.Join(dir, "column.dae"), columnDAE())
	run := func(v any, args ...string) {
		t.Helper()
		code, st, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s\n%s", args[0], code, st, stderr)
		}
		clitest1.DecodeOne(t, st, v)
	}

	var rr clitintmask.RigResult
	run(&rr, "rig", clitest2.RigHuman, "-transfer-weights", dae, "-o", filepath.Join(dir, "human.glb"), "-json")
	if rr.Weights == nil || rr.Weights.Transferred == 0 || len(rr.Bones) != 2 {
		t.Errorf("rig -transfer-weights: weights %+v, bones %v; want the column's two bones transferred", rr.Weights, rr.Bones)
	}

	target := filepath.Join(dir, "target.glb")
	if code, st, stderr := clitest1.RunCapture(t, "convert", dae, "-o", target); code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	retargeted := filepath.Join(dir, "retargeted.glb")
	var rt clitintmask.RetargetResult
	run(&rt, "retarget", "-from", dae, "-to", target, "-bone-map", "Bone=Bone,Bone.001=Bone.001", "-no-root-scale", "-o", retargeted, "-json")
	doc, err := gltf.LoadFS(os.DirFS(dir), filepath.Base(retargeted))
	if err != nil {
		t.Fatal(err)
	}
	if len(rt.Bones) != 2 || len(doc.Animations) == 0 {
		t.Errorf("retarget: bones %+v, %d clips; want both bones paired and the clip written", rt.Bones, len(doc.Animations))
	}

	var sb clirestored.SkinbindResult
	run(&sb, "skinbind", dae, "-skeleton", "spine", "-bones", "2", "-o", filepath.Join(dir, "spine.glb"), "-json")
	if !sb.OK || sb.Bytes == 0 {
		t.Errorf("skinbind: %+v", sb)
	}
	sb = clirestored.SkinbindResult{}
	run(&sb, "skinbind", clitest2.RigHuman, "-rig", dae, "-o", filepath.Join(dir, "bound.glb"), "-json")
	if !sb.OK || sb.Rig != dae {
		t.Errorf("skinbind -rig: %+v", sb)
	}

	var dq clidraw.DqsResult
	run(&dq, "dqs", dae, "-clip", "animation", "-time", "1", "-o", filepath.Join(dir, "dqs.glb"), "-json")
	if !dq.OK || dq.Clip != "animation" || dq.Vertices == 0 {
		t.Errorf("dqs: %+v", dq)
	}
	var co clidraw.CorrectiveResult
	run(&co, "corrective", dae, "-clip", "animation", "-time", "1", "-o", filepath.Join(dir, "corrective.glb"), "-json")
	if !co.OK || co.Vertices == 0 {
		t.Errorf("corrective: %+v", co)
	}
}
