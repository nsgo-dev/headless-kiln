package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/autorig"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneautorig"
)

// The eyeballs faceHumanOBJ gives autorig's plain humanoid: 12 mm spheres either side of its head's middle, set into the face so their fronts stand out of it, right first.
var (
	faceEyes = [2][3]float64{{-0.032, 1.69, 0.092}, {0.032, 1.69, 0.092}}
	faceEyeR = 0.012
)

// faceEyeVerts is how many vertices each eye has once loaded, a corner of each triangle apiece as an OBJ without normals loads: a sphere of 12 bands of 16, and an iris cap of 10 triangles.
const faceEyeVerts = 3 * (2*16 + 2*16*10 + 10)

// faceHumanOBJ writes autorig's plain humanoid with an eyeball and an iris cap on it for each eye into dir.
func faceHumanOBJ(t *testing.T, dir string) string {
	t.Helper()
	base, err := os.ReadFile(rigHuman)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.Write(base)
	n := strings.Count(string(base), "\nv ")
	v := func(p [3]float64) int {
		fmt.Fprintf(&b, "v %.6f %.6f %.6f\n", p[0], p[1], p[2])
		n++
		return n
	}
	at := func(c [3]float64, r, th, ph float64) [3]float64 {
		return [3]float64{c[0] + r*math.Sin(th)*math.Sin(ph), c[1] + r*math.Cos(th), c[2] + r*math.Sin(th)*math.Cos(ph)}
	}
	const lat, lon = 12, 16
	for _, c := range faceEyes {
		top := v(at(c, faceEyeR, 0, 0))
		var rings [lat - 1][lon]int
		for i := 1; i < lat; i++ {
			for j := range lon {
				rings[i-1][j] = v(at(c, faceEyeR, math.Pi*float64(i)/lat, 2*math.Pi*float64(j)/lon))
			}
		}
		bottom := v(at(c, faceEyeR, math.Pi, 0))
		for j := range lon {
			k := (j + 1) % lon
			fmt.Fprintf(&b, "f %d %d %d\n", top, rings[0][j], rings[0][k])
			for i := 0; i+1 < lat-1; i++ {
				fmt.Fprintf(&b, "f %d %d %d %d\n", rings[i][j], rings[i+1][j], rings[i+1][k], rings[i][k])
			}
			fmt.Fprintf(&b, "f %d %d %d\n", bottom, rings[lat-2][k], rings[lat-2][j])
		}
		// The iris: a cap lying on the eyeball's front, about the +Z axis.
		centre := v([3]float64{c[0], c[1], c[2] + 1.03*faceEyeR})
		var ring [10]int
		for k := range ring {
			ring[k] = v([3]float64{c[0] + 1.02*faceEyeR*math.Sin(0.44)*math.Cos(2*math.Pi*float64(k)/10), c[1] + 1.02*faceEyeR*math.Sin(0.44)*math.Sin(2*math.Pi*float64(k)/10), c[2] + 1.02*faceEyeR*math.Cos(0.44)})
		}
		for k := range ring {
			fmt.Fprintf(&b, "f %d %d %d\n", centre, ring[(k+1)%10], ring[k])
		}
	}
	path := filepath.Join(dir, "eyes.obj")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRigFaceBones rigs the plain humanoid given loose eyeballs with -face-bones eyes,jaw,lids: each eye joint lies within 1 mm of its eyeball's centre under Head, every eyeball vertex is bound wholly to its eye, the jaw sits at the given mouth line, the lids are skipped with a warning since no lid skin hugs the eyeballs, and two rigs are the same. kiln vrm maps Jaw and the eyes to its humanoid and aims the eyes by bone, Unity's import settings map them to the avatar's optional slots, and kiln rigik -look-at turns the eyes. Rigging without the flag adds no face joint; adding eyes to that rig afterwards puts them where rigging with them does; and a head without eyeballs has its eyes skipped with a report.
func TestRigFaceBones(t *testing.T) {
	dir := t.TempDir()
	obj := faceHumanOBJ(t, dir)
	out, rr := rigModel(t, dir, obj, "-face-bones", "eyes,jaw,lids", "-mouth-line", "y=1.615")
	fb := rr.FaceBones
	if fb == nil || len(fb.Eyes) != 2 || fb.Jaw == nil || fb.Jaw.Mouth != sceneface.MouthGiven || fb.Jaw.MouthY != 1.615 || fb.Jaw.Vertices == 0 {
		t.Fatalf("face bones %+v", fb)
	}
	var skipped []string
	for _, d := range rr.Diagnostics {
		if d.Code == diag.CodeRigFaceBoneSkipped {
			skipped = append(skipped, d.Field)
		}
	}
	if !slices.Equal(skipped, []string{"face-bones.lids"}) || len(fb.Lids) != 0 {
		t.Errorf("skipped %v, lids %+v; want the lids skipped", skipped, fb.Lids)
	}
	for _, name := range []string{"Jaw", "RightEye", "LeftEye"} {
		if !slices.ContainsFunc(rr.Bones, func(b sceneautorig.AutoRigBone) bool { return b.Name == name && b.Parent == "Head" }) {
			t.Errorf("the bones %+v lack %s under Head", rr.Bones, name)
		}
	}
	sc := loadRestScene(t, out)
	pose, surf := onlySkin(t, sc)
	eyes := [2]int{jointIndex(t, pose, "RightEye"), jointIndex(t, pose, "LeftEye")}
	bound := [2]int{}
	for s, e := range fb.Eyes {
		if e.Vertices != faceEyeVerts || e.Pupil != sceneface.PupilIris {
			t.Errorf("%s binds %d vertices (%s), want %d", e.Joint, e.Vertices, e.Pupil, faceEyeVerts)
		}
		if d := math.Sqrt(sqDist3(jointPos(pose, eyes[s]), faceEyes[s])); d > 0.001 {
			t.Errorf("%s is %.2f mm from its eyeball's centre", e.Joint, d*1000)
		}
	}
	for v, p := range surf.Verts {
		for s, c := range faceEyes {
			if d := math.Sqrt(sqDist3(p, c)); d > 0.99*faceEyeR && d < 1.035*faceEyeR {
				if int(surf.Joints[v][0]) != eyes[s] || surf.Weights[v][0] != 1 {
					t.Errorf("eyeball vertex %v weighs %v on %v", p, surf.Weights[v], surf.Joints[v])
				}
				bound[s]++
			}
		}
	}
	if bound != [2]int{faceEyeVerts, faceEyeVerts} {
		t.Errorf("found %v eyeball vertices, want %d each", bound, faceEyeVerts)
	}
	again, _ := rigModel(t, t.TempDir(), obj, "-face-bones", "eyes,jaw,lids", "-mouth-line", "y=1.615")
	if a, b := readFile(t, out), readFile(t, again); !slices.Equal(a, b) {
		t.Error("two rigs with face bones differ")
	}

	// VRM: the humanoid's jaw and eyes, and gaze by bone.
	vrmPath := filepath.Join(dir, "eyes.vrm")
	if code, st, stderr := runCapture(t, "vrm", out, "-o", vrmPath, "-author", "kiln", "-json"); code != ExitOK {
		t.Fatalf("vrm: exit %d\n%s\n%s", code, st, stderr)
	}
	vd, err := gltf.Load(readFile(t, vrmPath), nil)
	if err != nil {
		t.Fatal(err)
	}
	var vrm struct {
		Humanoid struct {
			HumanBones map[string]struct{ Node int } `json:"humanBones"`
		} `json:"humanoid"`
		LookAt struct {
			Type  string `json:"type"`
			Outer struct {
				Scale float64 `json:"outputScale"`
			} `json:"rangeMapHorizontalOuter"`
		} `json:"lookAt"`
	}
	if err := json.Unmarshal(vd.Extensions["VRMC_vrm"], &vrm); err != nil {
		t.Fatal(err)
	}
	for bone, node := range map[string]string{"jaw": "Jaw", "leftEye": "LeftEye", "rightEye": "RightEye"} {
		hb, ok := vrm.Humanoid.HumanBones[bone]
		if !ok || vd.Nodes[hb.Node].Name != node {
			t.Errorf("VRM humanoid %s = %+v, want node %s", bone, hb, node)
		}
	}
	if vrm.LookAt.Type != "bone" || vrm.LookAt.Outer.Scale <= 8 {
		t.Errorf("VRM lookAt %+v, want bones turning wider than a face parts template's", vrm.LookAt)
	}

	// A clip to post-process and import: the plain walk.
	if code, r := clipOn(t, out, "walk", "-springs", "off"); code != ExitOK {
		t.Fatalf("clip walk: exit %d %s", code, r.Error)
	}
	r := imstRun(t, out, "-engine", "unity")
	if r.Import.HumanBones != len(autorig.HumanoidBones)+3 {
		t.Errorf("Unity maps %d humanoid bones, want the %d bones and the jaw and eyes", r.Import.HumanBones, len(autorig.HumanoidBones))
	}
	unity := string(readFile(t, strings.TrimSuffix(out, ".glb")+".import.unity.yaml"))
	for _, pair := range [][2]string{{"Jaw", "Jaw"}, {"LeftEye", "LeftEye"}, {"RightEye", "RightEye"}} {
		if !strings.Contains(unity, "boneName: "+pair[1]+"\n      humanName: "+pair[0]+"\n") {
			t.Errorf("the Unity avatar does not map %s to %s", pair[0], pair[1])
		}
	}

	looked := filepath.Join(dir, "look.glb")
	code, st, stderr := runCapture(t, "rigik", out, "-look-at", "1,1.7,1", "-lock-feet=false", "-o", looked, "-json")
	var ik rigikResult
	decodeOne(t, st, &ik)
	if code != ExitOK || ik.RigIKReport == nil || !slices.Equal(ik.EyesAimed, []string{"LeftEye", "RightEye"}) {
		t.Fatalf("rigik -look-at: exit %d %+v\n%s", code, ik.RigIKReport, stderr)
	}
	ld, err := gltf.Load(readFile(t, looked), nil)
	if err != nil {
		t.Fatal(err)
	}
	turned := false
	for _, a := range ld.Animations {
		for _, ch := range a.Channels {
			if ch.Path == gltf.PathRotation && ld.Nodes[ch.TargetNode].Name == "LeftEye" && len(ch.Values) >= 4 {
				// Looking to the character's left turns the eye about +Y.
				turned = turned || ch.Values[1] > 0.02
			}
		}
	}
	if !turned {
		t.Error("rigik -look-at leaves the left eye unturned")
	}

	plain, pr := rigModel(t, t.TempDir(), obj)
	if pr.FaceBones != nil || slices.ContainsFunc(pr.Bones, func(b sceneautorig.AutoRigBone) bool { return b.Name == "Jaw" || strings.HasSuffix(b.Name, "Eye") }) || len(pr.Bones) != len(autorig.HumanoidBones) {
		t.Errorf("rigging without -face-bones adds %+v, %+v", pr.FaceBones, pr.Bones)
	}
	later, lr := rigModel(t, t.TempDir(), plain, "-face-bones", "eyes")
	if lr.FaceBones == nil || len(lr.FaceBones.Eyes) != 2 {
		t.Fatalf("eyes on the rigged model: %+v", lr.FaceBones)
	}
	lp, _ := onlySkin(t, loadRestScene(t, later))
	for s, name := range []string{"RightEye", "LeftEye"} {
		if d := math.Sqrt(sqDist3(jointPos(lp, jointIndex(t, lp, name)), faceEyes[s])); d > 0.001 {
			t.Errorf("%s added to the rigged model is %.2f mm off", name, d*1000)
		}
	}

	_, nr := rigModel(t, t.TempDir(), rigHuman, "-face-bones", "eyes")
	if nr.FaceBones == nil || len(nr.FaceBones.Eyes) != 0 || len(nr.FaceBones.Skipped) != 1 || nr.FaceBones.Skipped[0].Kind != sceneface.FaceBoneEyes {
		t.Errorf("a head without eyeballs: %+v", nr.FaceBones)
	}
	if !slices.ContainsFunc(nr.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeRigFaceBoneSkipped && d.Severity == diag.Warning
	}) {
		t.Errorf("no rig-face-bone-skipped warning in %+v", nr.Diagnostics)
	}
}

// TestRigFaceBonesUsage refuses face bones a rig cannot take.
func TestRigFaceBonesUsage(t *testing.T) {
	for _, args := range [][]string{
		{"-face-bones", "nose"},
		{"-face-bones", "lids"},
		{"-face-bones", "eyes", "-template", "quadruped"},
		{"-mouth-line", "y=1.6"},
		{"-face-bones", "jaw", "-mouth-line", "1.6"},
	} {
		if code, _, _ := runCapture(t, append([]string{"rig", rigHuman}, args...)...); code != ExitUsage {
			t.Errorf("rig %v: exit %d, want usage", args, code)
		}
	}
}

// jointPos is joint i's world position in p.
func jointPos(p *scenetemple.SkinPose, i int) [3]float64 {
	j := p.JointPos[i]
	return [3]float64{float64(j.X), float64(j.Y), float64(j.Z)}
}
