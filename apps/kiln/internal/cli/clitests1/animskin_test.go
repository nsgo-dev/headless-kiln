package clitests1

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// skinCheckSculpt is a mirrored figure in a T-pose with its arms along ±X, and skinCheckShirt a shirt over its torso and upper arms.
const skinCheckSculpt = `version: 1
name: human
resolution: 48
smoothness: 0.03
mirror: x
skinBlend: 0.04
bones:
  - {name: hips, head: [0, 0.95, 0], tail: [0, 1.1, 0]}
  - {name: spine, parent: hips, head: [0, 1.1, 0], tail: [0, 1.45, 0]}
  - {name: head, parent: spine, head: [0, 1.5, 0], tail: [0, 1.75, 0]}
  - {name: thigh_l, parent: hips, head: [0.1, 0.92, 0], tail: [0.1, 0.5, 0.01]}
  - {name: shin_l, parent: thigh_l, head: [0.1, 0.5, 0.01], tail: [0.1, 0.08, 0]}
  - {name: thigh_r, parent: hips, head: [-0.1, 0.92, 0], tail: [-0.1, 0.5, 0.01]}
  - {name: shin_r, parent: thigh_r, head: [-0.1, 0.5, 0.01], tail: [-0.1, 0.08, 0]}
  - {name: upperarm_l, parent: spine, head: [0.2, 1.4, 0], tail: [0.45, 1.4, 0]}
  - {name: forearm_l, parent: upperarm_l, head: [0.45, 1.4, 0], tail: [0.68, 1.4, 0]}
  - {name: upperarm_r, parent: spine, head: [-0.2, 1.4, 0], tail: [-0.45, 1.4, 0]}
  - {name: forearm_r, parent: upperarm_r, head: [-0.45, 1.4, 0], tail: [-0.68, 1.4, 0]}
primitives:
  - {shape: ellipsoid, pos: [0, 0.98, 0], radii: [0.17, 0.1, 0.11], bone: hips}
  - {shape: capsule, a: [0, 1.08, 0], b: [0, 1.38, 0], radius: 0.15, bone: spine}
  - {shape: sphere, pos: [0, 1.6, 0.01], radius: 0.11, bone: head}
  - {shape: capsule, a: [0.1, 0.9, 0], b: [0.1, 0.5, 0.01], radius: 0.07, radiusB: 0.055, bone: thigh_l, mirrorBone: thigh_r}
  - {shape: capsule, a: [0.1, 0.5, 0.01], b: [0.1, 0.08, 0], radius: 0.05, radiusB: 0.04, bone: shin_l, mirrorBone: shin_r}
  - {shape: capsule, a: [0.2, 1.4, 0], b: [0.45, 1.4, 0], radius: 0.045, radiusB: 0.04, bone: upperarm_l, mirrorBone: upperarm_r}
  - {shape: capsule, a: [0.45, 1.4, 0], b: [0.68, 1.4, 0], radius: 0.04, radiusB: 0.03, bone: forearm_l, mirrorBone: forearm_r}
`

const skinCheckShirt = `version: 1
name: shirt
resolution: 48
smoothness: 0.03
mirror: x
primitives:
  - {shape: capsule, a: [0, 1.0, 0], b: [0, 1.38, 0], radius: 0.155}
  - {shape: capsule, a: [0.2, 1.4, 0], b: [0.5, 1.4, 0], radius: 0.05}
`

// writeSkinCheckFixture writes the figure as human.glb, the figure in the shirt as outfit.glb, a scene of each and one cutscene per animation, each turning one joint of the figure by one property from 0 to the given value over a second. It returns the directory.
func writeSkinCheckFixture(t *testing.T, anims map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("human.sculpt.yaml", skinCheckSculpt)
	write("shirt.sculpt.yaml", skinCheckShirt)
	write("outfit.assembly.yaml", `version: 1
name: outfit
parts:
  - {id: body, sculpt: human.sculpt.yaml}
  - {id: shirt, sculpt: shirt.sculpt.yaml, conformTo: body, conformOffset: 0.005, transferSkinFrom: body}
`)
	if code, out, errOut := clitest1.RunCapture(t, "sculpt", filepath.Join(dir, "human.sculpt.yaml"), "-o", filepath.Join(dir, "human.glb")); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s\n%s", code, out, errOut)
	}
	if code, out, errOut := clitest1.RunCapture(t, "assemble", filepath.Join(dir, "outfit.assembly.yaml"), "-o", filepath.Join(dir, "outfit.glb")); code != clicore.ExitOK {
		t.Fatalf("assemble: exit %d\n%s\n%s", code, out, errOut)
	}
	for _, model := range []string{"human", "outfit"} {
		write(model+".scene.yaml", `version: 4
name: `+model+`
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.2
        posZ: 4
        camera: {fov: 40, current: true}
      - id: sun
        rotX: -0.7
        light: {kind: directional}
      - id: body
        model: `+model+`.glb
`)
	}
	for name, spec := range anims {
		// spec is "<scene> <joint> <property> <value>".
		f := strings.Fields(spec)
		write(name+".animation.yaml", "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: "+f[2]+"\n    keys: [{time: 0, value: 0}, {time: 1, value: "+f[3]+"}]\n")
		write(name+".cutscene.yaml", "version: 2\nkind: timeline\nscene: "+f[0]+".scene.yaml\nlength: 1s\ntracks:\n  - {id: a, kind: animation, target: body/"+f[1]+", clips: [{start: 0s, duration: 1s, animation: "+name+".animation.yaml}]}\n")
	}
	return dir
}

// TestCheckAnimContactsSkin holds skin-collapse to a forearm twisted 160° about its length but not 60°, and skin-self-intersect to an arm swung down through the body and a shirt the body pokes through when the spine bends, each with the joints involved and located on the track that turns them, while a small swing of the arm finds nothing.
func TestCheckAnimContactsSkin(t *testing.T) {
	dir := writeSkinCheckFixture(t, map[string]string{
		"twist":    "human forearm_l rotX 2.8",
		"twist60":  "human forearm_l rotX 1.05",
		"armin":    "human upperarm_l rotZ -1.9",
		"wave":     "human upperarm_l rotZ 0.5",
		"bendover": "outfit spine rotX 0.6",
	})
	check := func(name, sceneName string) cliassemble3.CheckResult {
		t.Helper()
		code, out, errOut := clitest3.RunCLIForTest(t, "check", filepath.Join(dir, sceneName+".scene.yaml"), "-anim", filepath.Join(dir, name+".cutscene.yaml"), "-anim-contacts", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("check %s: exit %d: %s %s", name, code, out, errOut)
		}
		var doc cliassemble3.CheckResult
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, out)
		}
		if doc.AnimContacts == nil {
			t.Fatalf("%s: no animContacts: %s", name, out)
		}
		return doc
	}
	skinDiags := func(doc cliassemble3.CheckResult) []diag.Diagnostic {
		var out []diag.Diagnostic
		for _, d := range doc.Diagnostics {
			if strings.HasPrefix(d.Code, "skin-") {
				out = append(out, d)
			}
		}
		return out
	}

	doc := check("twist", "human")
	ac := doc.AnimContacts
	if len(ac.SkinCollapses) != 1 || len(ac.SkinIntersections) != 0 {
		t.Fatalf("twist: want one collapse, got %+v", ac)
	}
	if c := ac.SkinCollapses[0]; c.Joint != "body/forearm_l" || c.Parent != "body/upperarm_l" || c.MinRatio >= clispatial.SkinCollapseRatio || c.MinFrame != 12 {
		t.Errorf("twist collapse: %+v", c)
	}
	if ds := skinDiags(doc); len(ds) != 1 || ds[0].Code != diag.CodeSkinCollapse || ds[0].Object != "body/forearm_l" || ds[0].Field != "tracks[0].clips[0].animation" {
		t.Errorf("twist diagnostics: %+v", ds)
	}

	if doc := check("twist60", "human"); len(doc.AnimContacts.SkinCollapses) != 0 || len(skinDiags(doc)) != 0 {
		t.Errorf("a 60° twist collapsed: %+v", doc.AnimContacts.SkinCollapses)
	}
	if doc := check("wave", "human"); len(skinDiags(doc)) != 0 {
		t.Errorf("a small swing found skin problems: %+v", skinDiags(doc))
	}

	doc = check("armin", "human")
	ac = doc.AnimContacts
	if len(ac.SkinIntersections) == 0 || len(ac.SkinCollapses) != 0 {
		t.Fatalf("armin: want skin intersections, got %+v", ac)
	}
	for _, si := range ac.SkinIntersections {
		pair := si.JointA + " " + si.JointB
		if si.SurfaceA != si.SurfaceB || !strings.Contains(pair, "body/forearm_l") || strings.Contains(pair, "upperarm_l") {
			t.Errorf("armin intersection between %s: %+v", pair, si)
		}
	}
	for _, d := range skinDiags(doc) {
		if d.Code != diag.CodeSkinSelfIntersect || d.Object != "body/upperarm_l" || d.Field != "tracks[0].clips[0].animation" || !strings.Contains(d.Message, `"body/forearm_l"`) {
			t.Errorf("armin diagnostic: %+v", d)
		}
	}

	doc = check("bendover", "outfit")
	ac = doc.AnimContacts
	if len(ac.SkinIntersections) != 1 {
		t.Fatalf("bendover: want one shirt-and-body intersection, got %+v", ac.SkinIntersections)
	}
	if si := ac.SkinIntersections[0]; si.SurfaceA == si.SurfaceB {
		t.Errorf("bendover intersection is within one part: %+v", si)
	}
	if ds := skinDiags(doc); len(ds) != 1 || !strings.Contains(ds[0].Fix, "conformOffset") {
		t.Errorf("bendover diagnostics: %+v", ds)
	}
}

func TestHullArea(t *testing.T) {
	sq := [][2]float64{{0, 0}, {2, 0}, {2, 2}, {0, 2}, {1, 1}, {1, 0}}
	if a := clispatial.HullArea(sq); a != 4 {
		t.Errorf("square hull area %v, want 4", a)
	}
	if a := clispatial.HullArea([][2]float64{{0, 0}, {1, 1}, {2, 2}}); a != 0 {
		t.Errorf("collinear hull area %v, want 0", a)
	}
}
