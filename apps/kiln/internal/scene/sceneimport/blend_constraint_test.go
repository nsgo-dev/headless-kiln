package sceneimport

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// TestConvertBlendConstraintsMatchBlender imports the constraint fixture posed at its saved frame and checks every object's node and every bone's joint against the world and pose matrices Blender 5.2 gave at that frame, those of the IK chains posed with uneven scales, which kiln approximates, within the tolerance formats/blendconstraint holds them to, then checks the clips bake each parentless constrained object at every frame where Blender placed it.
func TestConvertBlendConstraintsMatchBlender(t *testing.T) {
	convertMatchesBlender(t, "constraints_b52", 50)
}

// TestConvertBlendDeformedPathsMatchBlender does the same with owners that follow the paths of curves whose modifiers move their control points, and checks that a clip that moves only what a hook reads moves them.
func TestConvertBlendDeformedPathsMatchBlender(t *testing.T) {
	baked := convertMatchesBlender(t, "deformed_paths_b52", 60)
	for _, name := range []string{"path_hooks_follow_0", "path_hooks_clamp", "path_constrained_hook_follow_1", "path_lattice_clamp", "path_envelopes_follow_0", "path_order_0"} {
		if !baked[name] {
			t.Errorf("no clip bakes %s, whose path an animated object moves", name)
		}
	}
}

// convertMatchesBlender checks the import of fixture, which has at least least objects, as TestConvertBlendConstraintsMatchBlender says, and returns the names of the parentless constrained objects the clips bake.
func convertMatchesBlender(t *testing.T, fixture string, least int) map[string]bool {
	t.Helper()
	const dir = "../../formats/blendconstraint/testdata/"
	data, err := os.ReadFile(dir + fixture + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + fixture + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Frames map[string]map[string]struct {
			World []float64
			Pose  map[string][]float64
		}
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	_, _, _, bi, err := readBlend(data, fstest.MapFS{}, ".", BlendOptions{Pose: PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	world := map[*ixNode]polymesh.Mat4{}
	var walk func(n *ixNode, parent polymesh.Mat4)
	walk = func(n *ixNode, parent polymesh.Mat4) {
		world[n] = parent.Mul(n.m)
		for _, k := range n.kids {
			walk(k, world[n])
		}
	}
	for _, r := range bi.ix.roots {
		walk(r, polymesh.Identity())
	}
	diff := func(a polymesh.Mat4, b []float64) float64 {
		d := 0.0
		for i := range a {
			d = max(d, math.Abs(a[i]-b[i]))
		}
		return d
	}
	frame := strconv.Itoa(int(bi.sc.Frame))
	axesInv, _ := boneAxes.Inverse()
	checked := 0
	for o, n := range bi.nodes {
		g, ok := golden.Frames[frame][o.Name]
		if !ok {
			continue
		}
		tol := 1e-4
		if o.Armature != nil && strings.HasPrefix(o.Name, "bone_ik") {
			tol = 0.2
		}
		checked++
		if d := diff(world[n], g.World); d > 1e-4 {
			t.Errorf("%s at frame %s differs from Blender by %g", o.Name, frame, d)
		}
		// The import places only a Spline IK chain's last bone (#3314); formats/blendconstraint checks the others.
		if o.Armature == nil || o.Name == "path_hooks_ik" || o.Name == "path_own_rig" {
			continue
		}
		inv, _ := world[n].Inverse()
		for j, b := range o.Armature.Bones {
			if d := diff(inv.Mul(world[bi.joints[o][j]]).Mul(axesInv), g.Pose[b.Name]); d > tol {
				t.Errorf("%s:%s at frame %s differs from Blender by %g", o.Name, b.Name, frame, d)
			}
		}
	}
	if checked < least {
		t.Fatalf("only %d objects checked", checked)
	}
	baked := map[string]bool{}
	for _, c := range bi.ix.clips {
		for _, ch := range c.channels {
			var name string
			for o, n := range bi.nodes {
				if n == ch.node && o.Parent == nil && len(bi.cons.Objects[o]) > 0 {
					name = o.Name
				}
			}
			if name == "" {
				continue
			}
			baked[name] = true
			for k, m := range ch.matrices {
				f := strconv.Itoa(int(math.Round(c.times[k] * bi.sc.FPS)))
				if d := diff(m, golden.Frames[f][name].World); d > 1e-4 {
					t.Errorf("clip %s keys %s at frame %s %g from Blender", c.name, name, f, d)
				}
			}
		}
	}
	if len(baked) == 0 {
		t.Error("no clip bakes a constrained object")
	}
	return baked
}

// TestBlendBoneReportsNameTheArmature checks that the import's reports name a bone with its armature, armature:bone, since the constraint fixture's armatures repeat the same bone names.
func TestBlendBoneReportsNameTheArmature(t *testing.T) {
	data, err := os.ReadFile("../../formats/blendconstraint/testdata/constraints_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, fstest.MapFS{}, ".", BlendOptions{Pose: PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	objects, bones, qualifiedBones := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, o := range bi.sc.Objects {
		objects[o.Name] = true
		if o.Armature == nil {
			continue
		}
		for _, b := range o.Armature.Bones {
			bones[b.Name] = true
			qualifiedBones[o.Name+":"+b.Name] = true
		}
	}
	qualified := 0
	for _, d := range rep.Dropped {
		if bones[d.Target] && !objects[d.Target] {
			t.Errorf("%s report names bone %q without its armature: %s", d.Kind, d.Target, d.Detail)
		}
		if d.Kind == "shear" && qualifiedBones[d.Target] {
			qualified++
		}
	}
	if qualified == 0 {
		t.Error("no shear report names a bone as armature:bone")
	}
}
