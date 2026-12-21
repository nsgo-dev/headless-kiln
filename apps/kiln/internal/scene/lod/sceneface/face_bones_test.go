package sceneface

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// faceFixture says what the test head has besides its sphere of skin.
type faceFixture struct {
	eyes, lids    bool
	slit, crease  bool
	pupilTiltDegs float64
}

// The test head: a 0.1 m sphere at 1.66 m, its eyes 12 mm eyeballs 32 mm either side of the middle and its mouth at 1.615 m.
var (
	fixHead    = [3]float64{0, 1.66, 0}
	fixHeadR   = 0.1
	fixEyes    = [2][3]float64{{-0.032, 1.69, 0.092}, {0.032, 1.69, 0.092}}
	fixEyeR    = 0.012
	fixMouthY  = 1.615
	fixGroove  = 0.005
	fixSlitHal = 0.03
)

// objWriter collects an OBJ's vertices and faces.
type objWriter struct {
	b strings.Builder
	n int
}

func (o *objWriter) v(p [3]float64) int {
	fmt.Fprintf(&o.b, "v %.6f %.6f %.6f\n", p[0], p[1], p[2])
	o.n++
	return o.n
}

func (o *objWriter) f(vs ...int) {
	o.b.WriteString("f")
	for _, v := range vs {
		fmt.Fprintf(&o.b, " %d", v)
	}
	o.b.WriteString("\n")
}

// sphere writes a closed latitude-longitude sphere, its poles shared, each vertex moved by at, and leaves out the quads skip names by band and sector.
func (o *objWriter) sphere(c [3]float64, r float64, lat, lon int, at func(p, n [3]float64) [3]float64, skip func(band, sector int, mid [3]float64) bool) {
	top := o.v(at(scenecore1.Add3(c, [3]float64{0, r, 0}), [3]float64{0, 1, 0}))
	rings := make([][]int, lat-1)
	for i := 1; i < lat; i++ {
		th := math.Pi * float64(i) / float64(lat)
		for j := range lon {
			ph := 2 * math.Pi * float64(j) / float64(lon)
			n := [3]float64{math.Sin(th) * math.Sin(ph), math.Cos(th), math.Sin(th) * math.Cos(ph)}
			rings[i-1] = append(rings[i-1], o.v(at(scenecore1.Add3(c, scenesculpt.Scale3(n, r)), n)))
		}
	}
	bottom := o.v(at(scenecore1.Add3(c, [3]float64{0, -r, 0}), [3]float64{0, -1, 0}))
	mid := func(band, sector int) [3]float64 {
		th := math.Pi * (float64(band) + 0.5) / float64(lat)
		ph := 2 * math.Pi * (float64(sector) + 0.5) / float64(lon)
		return scenecore1.Add3(c, scenesculpt.Scale3([3]float64{math.Sin(th) * math.Sin(ph), math.Cos(th), math.Sin(th) * math.Cos(ph)}, r))
	}
	for j := range lon {
		k := (j + 1) % lon
		o.f(top, rings[0][j], rings[0][k])
		for i := 0; i+1 < len(rings); i++ {
			if skip != nil && skip(i+1, j, mid(i+1, j)) {
				continue
			}
			o.f(rings[i][j], rings[i+1][j], rings[i+1][k], rings[i][k])
		}
		o.f(bottom, rings[len(rings)-1][k], rings[len(rings)-1][j])
	}
}

// patch writes a grid of the sphere about c of radius r between polar angles th0 and th1 from +Y and azimuths -ph..ph about +Y from +Z, in degrees.
func (o *objWriter) Patch(c [3]float64, r, th0, th1, ph float64) {
	const rows, cols = 5, 7
	var ids [rows][cols]int
	for i := range rows {
		th := (th0 + (th1-th0)*float64(i)/(rows-1)) * math.Pi / 180
		for j := range cols {
			p := (-ph + 2*ph*float64(j)/(cols-1)) * math.Pi / 180
			ids[i][j] = o.v(scenecore1.Add3(c, scenesculpt.Scale3([3]float64{math.Sin(th) * math.Sin(p), math.Cos(th), math.Sin(th) * math.Cos(p)}, r)))
		}
	}
	for i := 0; i+1 < rows; i++ {
		for j := 0; j+1 < cols; j++ {
			o.f(ids[i][j], ids[i+1][j], ids[i+1][j+1], ids[i][j+1])
		}
	}
}

// pupilDir is the test eye's pupil direction, tilted outward by degs.
func pupilDir(side int, degs float64) [3]float64 {
	s := math.Sin(degs * math.Pi / 180)
	if side == 0 {
		s = -s
	}
	return [3]float64{s, 0, math.Cos(degs * math.Pi / 180)}
}

// writeFaceFixture writes the test head as an OBJ.
func writeFaceFixture(t *testing.T, dir string, fx faceFixture) string {
	t.Helper()
	var o objWriter
	headLat, headLon := 96, 128
	slitBand := -1
	for i := 1; i < headLat; i++ {
		y0 := fixHead[1] + fixHeadR*math.Cos(math.Pi*float64(i)/float64(headLat))
		y1 := fixHead[1] + fixHeadR*math.Cos(math.Pi*float64(i+1)/float64(headLat))
		if y0 >= fixMouthY && y1 < fixMouthY {
			slitBand = i
		}
	}
	at := func(p, n [3]float64) [3]float64 {
		if fx.crease && p[2] > 0 {
			d := fixGroove * math.Exp(-math.Pow((p[1]-fixMouthY)/0.003, 2)) * (1 - sceneproctex.Smoothstep(0.03, 0.04, math.Abs(p[0])))
			return scenecore3.Sub3(p, scenesculpt.Scale3(n, d))
		}
		return p
	}
	var skip func(int, int, [3]float64) bool
	if fx.slit {
		skip = func(band, _ int, m [3]float64) bool {
			return band == slitBand && m[2] > 0.05 && math.Abs(m[0]) < fixSlitHal
		}
	}
	o.sphere(fixHead, fixHeadR, headLat, headLon, at, skip)
	if fx.eyes {
		for s, c := range fixEyes {
			o.sphere(c, fixEyeR, 12, 16, func(p, _ [3]float64) [3]float64 { return p }, nil)
			// An iris cap lying on the eyeball's front.
			d := pupilDir(s, fx.pupilTiltDegs)
			u := scenesculpt.Unit3(scenecore3.Cross3([3]float64{0, 1, 0}, d))
			w := scenecore3.Cross3(d, u)
			centre := o.v(scenecore1.Add3(c, scenesculpt.Scale3(d, 1.03*fixEyeR)))
			const n = 10
			var ring [n]int
			a := 25 * math.Pi / 180
			for k := range n {
				ph := 2 * math.Pi * float64(k) / n
				dir := scenecore1.Add3(scenesculpt.Scale3(d, math.Cos(a)), scenesculpt.Scale3(scenecore1.Add3(scenesculpt.Scale3(u, math.Cos(ph)), scenesculpt.Scale3(w, math.Sin(ph))), math.Sin(a)))
				ring[k] = o.v(scenecore1.Add3(c, scenesculpt.Scale3(dir, 1.02*fixEyeR)))
			}
			for k := range n {
				o.f(centre, ring[k], ring[(k+1)%n])
			}
			if fx.lids {
				o.Patch(c, 1.15*fixEyeR, 35, 75, 60)
				o.Patch(c, 1.15*fixEyeR, 105, 145, 60)
			}
		}
	}
	path := filepath.Join(dir, "head.obj")
	if err := os.WriteFile(path, []byte(o.b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// riggedFaceFixture loads the test head and skins every vertex wholly to a Head joint under Hips, as kiln rig leaves a head.
func riggedFaceFixture(t *testing.T, fx faceFixture) *scenemodel.Built {
	t.Helper()
	dir := t.TempDir()
	writeFaceFixture(t, dir, fx)
	sc, _, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "w.scene.yaml"), scenecore8.WrapModelYAML("head", "head", "head.obj"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load: %v", err)
	}
	b := sc.Built
	hips := scene3d.NewNode("Hips")
	hips.SetPosition(math3d.Vec3{Y: 1})
	head := scene3d.NewNode("Head")
	head.SetPosition(math3d.Vec3{Y: 0.56})
	if err := b.Objects["head"].AddChild(hips); err != nil {
		t.Fatal(err)
	}
	if err := hips.AddChild(head); err != nil {
		t.Fatal(err)
	}
	sk := &scenemodel.Skin{Name: "head", Joints: []*scene3d.Node{hips, head}}
	for _, j := range sk.Joints {
		inv, _ := j.WorldMatrix().Inverse()
		sk.InverseBind = append(sk.InverseBind, inv)
	}
	b.Skins = append(b.Skins, sk)
	for _, d := range b.Drawables {
		d.Skin = sk
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			p.Skin = &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: make([]math3d.Vec4, n)}
			for v := range n {
				p.Skin.Joints[v] = [4]uint16{1}
				p.Skin.Weights[v] = math3d.Vec4{X: 1}
			}
		}
	}
	return b
}

// skinnedVert is a skinned vertex of the test head, whose node and rest pose are the identity: its rest position, where the skin's current pose puts it, and its weights.
type skinnedVert struct {
	rest, posed [3]float64
	joints      [4]uint16
	weights     math3d.Vec4
}

func skinnedVerts(b *scenemodel.Built) []skinnedVert {
	var out []skinnedVert
	var jm []math3d.Mat4
	for _, d := range b.Drawables {
		if d.Skin == nil {
			continue
		}
		jm = d.Skin.JointMatrices(jm, nil)
		for _, p := range d.Parts {
			for v, pos := range p.Mesh.Positions {
				pp, _ := render3d.SkinVertex(pos, math3d.Vec3{}, p.Skin.Joints[v], p.Skin.Weights[v], jm)
				out = append(out, skinnedVert{scenelod.V3(pos), scenelod.V3(pp), p.Skin.Joints[v], p.Skin.Weights[v]})
			}
		}
	}
	return out
}

func jointNamed(t *testing.T, b *scenemodel.Built, name string) (int, *scene3d.Node) {
	t.Helper()
	sk := scenelod.HumanoidSkin(b)
	for i, j := range sk.Joints {
		if j.Name == name {
			return i, j
		}
	}
	t.Fatalf("no joint %s", name)
	return -1, nil
}

func weightOf(sv skinnedVert, j int) float64 {
	w := [4]float32{sv.weights.X, sv.weights.Y, sv.weights.Z, sv.weights.W}
	s := 0.0
	for k := range 4 {
		if int(sv.joints[k]) == j {
			s += float64(w[k])
		}
	}
	return s
}

// TestAddFaceBones fits jaw, eye and lid joints to a head with loose eyeballs, iris caps on them tilted 5 degrees outward, lid skin hugging them and a lip seam: each eye joint lies within 1 mm of its eyeball's centre and looks out through its iris, every eyeball and iris vertex is bound wholly to its eye, the lids take skin above and below, the mouth line is found at the seam, every vertex's weights sum to one over at most four joints, and turning the jaw 20 degrees moves vertices below the mouth line but none above it; a second fit is the same.
func TestAddFaceBones(t *testing.T) {
	fx := faceFixture{eyes: true, lids: true, slit: true, pupilTiltDegs: 5}
	b := riggedFaceFixture(t, fx)
	rep, err := AddFaceBones(b, FaceBonesOptions{Kinds: []string{FaceBoneJaw, FaceBoneEyes, FaceBoneLids}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Skipped) != 0 || rep.Jaw == nil || len(rep.Eyes) != 2 || len(rep.Lids) != 4 {
		t.Fatalf("report %+v", rep)
	}
	if rep.Jaw.Mouth != MouthSeam || math.Abs(rep.Jaw.MouthY-fixMouthY) > 0.004 {
		t.Errorf("mouth line %s at %g, want the seam at %g", rep.Jaw.Mouth, rep.Jaw.MouthY, fixMouthY)
	}
	if p := rep.Jaw.Pivot; p[1] <= rep.Jaw.MouthY || p[2] >= rep.Jaw.Corners[0][2] || scenesculpt.Dist3(p, fixHead) > fixHeadR {
		t.Errorf("jaw pivot %v is not behind and above the corners %v inside the head", p, rep.Jaw.Corners)
	}
	for s, e := range rep.Eyes {
		if want := [2]string{"RightEye", "LeftEye"}[s]; e.Joint != want {
			t.Errorf("eye %d is %s, want %s", s, e.Joint, want)
		}
		_, j := jointNamed(t, b, e.Joint)
		if d := scenesculpt.Dist3(scenelod.V3(j.WorldTransform().Pos), fixEyes[s]); d > 0.001 {
			t.Errorf("%s is %.2f mm from its eyeball's centre", e.Joint, d*1000)
		}
		fwd := scenelod.V3(j.WorldTransform().Rot.RotateVec3(math3d.Vec3{Z: 1}))
		if e.Pupil != PupilIris || scenecore3.Dot3(fwd, pupilDir(s, 5)) < math.Cos(math.Pi/180) {
			t.Errorf("%s looks along %v (%s), want %v", e.Joint, fwd, e.Pupil, pupilDir(s, 5))
		}
		if math.Abs(e.Radius-fixEyeR) > 0.0005 {
			t.Errorf("%s radius %g", e.Joint, e.Radius)
		}
	}
	for _, l := range rep.Lids {
		if l.Vertices == 0 {
			t.Errorf("%s weighs no vertex", l.Joint)
		}
	}
	jaw, jawNode := jointNamed(t, b, "Jaw")
	eyeIdx := [2]int{}
	for s, name := range []string{"RightEye", "LeftEye"} {
		eyeIdx[s], _ = jointNamed(t, b, name)
	}
	vs := skinnedVerts(b)
	for _, sv := range vs {
		w := [4]float32{sv.weights.X, sv.weights.Y, sv.weights.Z, sv.weights.W}
		if s := w[0] + w[1] + w[2] + w[3]; math.Abs(float64(s)-1) > 1e-5 {
			t.Fatalf("weights %v sum to %g", sv.weights, s)
		}
		// Every vertex on or within an eyeball (the eyeball and its iris cap) is bound to its eye alone.
		for s, c := range fixEyes {
			onHead := math.Abs(scenesculpt.Dist3(sv.rest, fixHead)-fixHeadR) < 1e-4
			if !onHead && scenesculpt.Dist3(sv.rest, c) < 1.05*fixEyeR && weightOf(sv, eyeIdx[s]) != 1 {
				t.Fatalf("vertex %v on the %d eyeball weighs %v on joints %v", sv.rest, s, sv.weights, sv.joints)
			}
		}
		if sv.rest[1] >= rep.Jaw.MouthY && weightOf(sv, jaw) != 0 {
			t.Fatalf("vertex %v above the mouth line weighs %g on the jaw", sv.rest, weightOf(sv, jaw))
		}
	}
	jawNode.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 20*math.Pi/180))
	moved, maxAbove := 0, 0.0
	for _, sv := range skinnedVerts(b) {
		d := scenesculpt.Dist3(sv.rest, sv.posed)
		if sv.rest[1] >= rep.Jaw.MouthY {
			maxAbove = max(maxAbove, d)
		} else if d > 0.002 {
			moved++
		}
	}
	if maxAbove > 1e-6 || moved < 50 {
		t.Errorf("a 20 degree jaw turn moves vertices above the mouth line by up to %g m and %d below it", maxAbove, moved)
	}

	again, err := AddFaceBones(riggedFaceFixture(t, fx), FaceBonesOptions{Kinds: []string{FaceBoneJaw, FaceBoneEyes, FaceBoneLids}})
	if err != nil || !reflect.DeepEqual(rep, again) {
		t.Errorf("a second fit differs: %+v, %v", again, err)
	}
}

// TestAddFaceBonesCrease finds the mouth line at the fold between closed lips, and takes a given one as given.
func TestAddFaceBonesCrease(t *testing.T) {
	rep, err := AddFaceBones(riggedFaceFixture(t, faceFixture{crease: true}), FaceBonesOptions{Kinds: []string{FaceBoneJaw}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Jaw == nil || rep.Jaw.Mouth != MouthCrease || math.Abs(rep.Jaw.MouthY-fixMouthY) > 0.004 {
		t.Fatalf("jaw %+v, want the crease at %g", rep.Jaw, fixMouthY)
	}
	y := 1.62
	rep, err = AddFaceBones(riggedFaceFixture(t, faceFixture{}), FaceBonesOptions{Kinds: []string{FaceBoneJaw}, MouthLine: &y})
	if err != nil || rep.Jaw == nil || rep.Jaw.Mouth != MouthGiven || rep.Jaw.MouthY != y {
		t.Fatalf("jaw %+v, %v; want the given line", rep.Jaw, err)
	}
}

// TestAddFaceBonesSkips reports the eyes, lids and jaw a plain head does not show and adds no joint for them, and refuses lids without eyes.
func TestAddFaceBonesSkips(t *testing.T) {
	b := riggedFaceFixture(t, faceFixture{})
	n := len(scenelod.HumanoidSkin(b).Joints)
	rep, err := AddFaceBones(b, FaceBonesOptions{Kinds: []string{FaceBoneJaw, FaceBoneEyes, FaceBoneLids}})
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, s := range rep.Skipped {
		kinds = append(kinds, s.Kind)
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []string{FaceBoneEyes, FaceBoneJaw, FaceBoneLids}) || rep.Jaw != nil || len(rep.Eyes) != 0 || len(scenelod.HumanoidSkin(b).Joints) != n {
		t.Errorf("report %+v, %d joints from %d", rep, len(scenelod.HumanoidSkin(b).Joints), n)
	}
	if _, err := AddFaceBones(b, FaceBonesOptions{Kinds: []string{FaceBoneLids}}); err == nil {
		t.Error("lids without eyes are accepted")
	}
	// Cheeks placed by proportion must not swallow a given mouth line findMouth rejects.
	y := 99.0
	rep, err = AddFaceBones(b, FaceBonesOptions{Kinds: []string{FaceBoneCheeks}, MouthLine: &y})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Skipped) != 1 || rep.Skipped[0].Kind != FaceBoneCheeks || !strings.Contains(rep.Skipped[0].Reason, "not between") || len(scenelod.HumanoidSkin(b).Joints) != n {
		t.Errorf("cheeks with a rejected mouth line: report %+v, %d joints from %d", rep, len(scenelod.HumanoidSkin(b).Joints), n)
	}
}
