package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// bonesGolden is a bone fixture's record of where Blender 5.2 puts every vertex of each deformed mesh in the world at each frame of the scene, and the frame the file is saved on.
type bonesGolden struct {
	Saved  int                                `json:"saved"`
	Frames map[string]map[string][][3]float64 `json:"frames"`
}

func readBonesGolden(t *testing.T, name string) bonesGolden {
	t.Helper()
	raw, err := os.ReadFile(blendTestdata + "deform/bones/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var g bonesGolden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// vertexGap is how far the vertices of got and want, Blender's in its Z-up frame, are from the nearest of the other's, both ways, and the tolerance 1e-4 of want's bounding-box diagonal; glTF splits and reorders a mesh's vertices, so they are matched by position.
func vertexGap(got []math3d.Vec3, want [][3]float64) (float64, float64) {
	var w []math3d.Vec3
	for _, p := range want {
		// Blender's Z up is glTF's Y up.
		w = append(w, math3d.Vec3{X: float32(p[0]), Y: float32(p[2]), Z: float32(-p[1])})
	}
	if len(w) == 0 || len(got) == 0 {
		return math.Inf(1), 0
	}
	lo, hi := w[0], w[0]
	for _, p := range w {
		lo, hi = lo.Min(p), hi.Max(p)
	}
	worst := 0.0
	for _, ps := range [2][2][]math3d.Vec3{{got, w}, {w, got}} {
		for _, p := range ps[0] {
			best := math.Inf(1)
			for _, q := range ps[1] {
				best = min(best, float64(p.Sub(q).Len()))
			}
			worst = max(worst, best)
		}
	}
	return worst, 1e-4 * float64(hi.Sub(lo).Len())
}

// TestConvertBlendBoneInheritanceMatchesBlender converts the bone inheritance fixture, one armature per Inherit Rotation, Inherit Scale and Local Location setting of its bone C, posed at its saved frame and in rest pose with its clips, and skins each mesh by its joints as the pose or each clip frame places them, comparing every vertex with where Blender 5.2 puts it. InhShearFixShear, whose bone C Blender shears in the armature's space, must be reported as sheared instead, and the joints that cannot hang from their parent bone's must be reported as hanging from the armature.
func TestConvertBlendBoneInheritanceMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/bones/bones_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	golden := readBonesGolden(t, "bones_b52")
	const sheared = "InhMeshShearFixShear"
	check := func(doc *gltf.Document, frame string, what string) {
		t.Helper()
		if len(golden.Frames[frame]) < 15 {
			t.Fatalf("frame %s has %d meshes", frame, len(golden.Frames[frame]))
		}
		for name, want := range golden.Frames[frame] {
			if name == sheared {
				continue
			}
			if gap, tol := vertexGap(skinnedPositions(doc, name), want); gap > tol {
				t.Errorf("%s %s: a vertex is %g from Blender's, more than %g", what, name, gap, tol)
			}
		}
	}

	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(doc, strconv.Itoa(golden.Saved), "posed")
	shear, hung := false, 0
	for _, d := range rep.Dropped {
		switch {
		case d.Kind == "shear" && d.Target == "InhShearFixShear:C":
			shear = true
		case d.Kind == "shear" && strings.HasPrefix(d.Target, "Inh"):
			t.Errorf("%s is reported sheared: %s", d.Target, d.Detail)
		case d.Kind == "skin" && strings.Contains(d.Detail, "hangs from the armature"):
			hung++
		}
	}
	if !shear {
		t.Error("InhShearFixShear:C is not reported sheared")
	}
	if hung < 8 {
		t.Errorf("%d joints are reported hanging from their armature, want at least 8", hung)
	}

	glb, _, err = sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) < 15 {
		t.Fatalf("%d clips, want one per armature", len(doc.Animations))
	}
	for f := range golden.Frames {
		n, _ := strconv.Atoi(f)
		for i := range doc.Animations {
			doc.Animations[i].Apply(doc, float32(n)/24)
		}
		if err := doc.ComputeWorldMatrices(); err != nil {
			t.Fatal(err)
		}
		check(doc, f, "clip frame "+f)
	}
}
