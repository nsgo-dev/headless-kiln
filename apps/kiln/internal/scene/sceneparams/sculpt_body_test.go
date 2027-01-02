package sceneparams

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const bodyFile = "version: 1\nresolution: 64\nprimitives:\n"

// reach is the least and the greatest place along axis of the primitives of f named so, a tube's by its cross-sections and not by the box around it, which is too large for a wide one.
func reach(t *testing.T, f *sceneclothedit2.SculptField, axis int, name string) (lo, hi float64) {
	t.Helper()
	lo, hi = math.Inf(1), math.Inf(-1)
	for i := range f.Prims {
		if f.Names[f.Srcs[i]] != name {
			continue
		}
		p := &f.Prims[i]
		if p.Tube == nil {
			l, h := scenesculpt.PrimBounds(p)
			lo, hi = min(lo, l[axis]), max(hi, h[axis])
			continue
		}
		sts := p.Tube.Stations(0)
		for j, q := range sts {
			a, b := sts[max(j-1, 0)].Pos, sts[min(j+1, len(sts)-1)].Pos
			along := scenesculpt.Unit3([3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]})
			k, l := (axis+1)%3, (axis+2)%3
			down := along[k]*q.Side[l] - along[l]*q.Side[k]
			out := math.Hypot((q.R+q.W)*q.Side[axis], q.R*down)
			lo, hi = min(lo, q.Pos[axis]-out), max(hi, q.Pos[axis]+out)
		}
	}
	if hi < lo {
		t.Fatalf("no primitive is named %s", name)
	}
	return lo, hi
}

// TestSculptBody lays a person who stands on the ground, as tall as asked, with the humanoid bones of both sides and hands, and in the clothes it names alone.
func TestSculptBody(t *testing.T) {
	bare := compileSculptYAML(t, bodyFile+"- {shape: body}\n")
	if n := len(bare.Bones); n != 21 {
		t.Errorf("the body has %d bones, want 21", n)
	}
	for _, name := range []string{"Hips", "Spine", "Chest", "Neck", "Head", "LeftShoulder", "RightUpperArm", "LeftLowerArm", "RightHand", "LeftUpperLeg", "RightLowerLeg", "LeftFoot", "RightToes"} {
		if !slices.ContainsFunc(bare.Bones, func(b scenesculpt.InternalSculptBone) bool { return b.Name == name }) {
			t.Errorf("no bone is called %s", name)
		}
	}
	if lo, _ := reach(t, bare, 1, "body.heelFoot"); lo < -.002 || lo > .005 {
		t.Errorf("the heel's lowest point is at %g, want it on the ground", lo)
	}
	if g := bare.Prims[slices.Index(bare.Names, "body.hand")]; g.Group < 0 {
		t.Error("the hand is no surface of its own")
	}
	if slices.ContainsFunc(bare.Names, func(n string) bool { return strings.HasPrefix(n, "body.shirt") || strings.HasPrefix(n, "body.shoes") }) {
		t.Error("a body told nothing of clothes wears some")
	}

	dressed := compileSculptYAML(t, bodyFile+"- {name: ann, shape: body, body: {shirt: '#6f9a94', trousers: '#39404f', shoes: '#7a4b32'}}\n")
	_, skin := reach(t, bare, 0, "body.torso")
	if _, cloth := reach(t, dressed, 0, "ann.shirt.torso"); cloth <= skin {
		t.Errorf("the shirt is %g wide over a body of %g", cloth, skin)
	}
	for i := range dressed.Prims {
		p, name := &dressed.Prims[i], dressed.Names[dressed.Srcs[i]]
		if p.Op == "union" && p.Bone < 0 && (p.Tube == nil || p.Tube.Chain == nil) {
			t.Errorf("%s follows no bone", name)
		}
	}
	if lo, _ := reach(t, dressed, 1, "ann.shoes.sole"); lo < -.01 || lo > .01 {
		t.Errorf("the sole stands at %g", lo)
	}
	if lo, _ := reach(t, dressed, 1, "ann.leg"); lo > .12 {
		t.Errorf("no ankle shows between the trousers and the shoes: the leg ends at %g", lo)
	}
}

// TestSculptBodyKeys changes the height, the heads, the build and the length of the clothes.
func TestSculptBodyKeys(t *testing.T) {
	size := func(keys string, axis int, part string) (lo, hi float64) {
		return reach(t, compileSculptYAML(t, bodyFile+"- {shape: body, "+keys+"}\n"), axis, part)
	}
	_, whole := size("body: {height: 1.7}", 1, "body.neck")
	if _, half := size("body: {height: .85}", 1, "body.neck"); math.Abs(half-whole/2) > .01 {
		t.Errorf("the neck of half the height ends at %g, want half of %g", half, whole)
	}
	if _, low := size("body: {height: 1.7, heads: 5}", 1, "body.shoulderArm"); low > .97*whole {
		t.Errorf("the shoulders of five heads stand at %g", low)
	}
	_, slim := size("style: man, body: {build: slim}", 2, "body.torso")
	if _, stout := size("style: man, body: {build: stout}", 2, "body.torso"); stout < 1.25*slim {
		t.Errorf("the stout man's belly reaches %g and the slim one's %g", stout, slim)
	}
	_, tee := size("body: {shirt: '#ffffff', sleeves: .3}", 0, "body.shirt.sleeveArm")
	if _, long := size("body: {shirt: '#ffffff', sleeves: 1}", 0, "body.shirt.sleeveArm"); long < tee+.15 {
		t.Errorf("long sleeves reach %g and short ones %g", long, tee)
	}
	long, _ := size("body: {trousers: '#333333'}", 1, "body.trousers.leg")
	if short, _ := size("body: {trousers: '#333333', legs: .4}", 1, "body.trousers.leg"); short < long+.2 {
		t.Errorf("shorts end at %g and trousers at %g", short, long)
	}
}

// TestSculptBodyStyles builds each person in each build, dressed: the clothes lie outside the trunk, the crown is at the height asked and a heroic man is wider at the shoulders than at the hips.
func TestSculptBodyStyles(t *testing.T) {
	for _, style := range scenelay.BodyStyles {
		for _, build := range scenelay.BodyBuilds {
			f := compileSculptYAML(t, bodyFile+"- {shape: body, style: "+style+", body: {height: 1.5, build: "+build+", shirt: '#6f9a94', trousers: '#39404f', shoes: '#7a4b32'}}\n- {name: crown, shape: sphere, frame: head, pos: [0, .7, 0], radius: .01}\n")
			if c := primNamed(t, f, "crown").Pos[1]; math.Abs(c-1.5) > .002 {
				t.Errorf("%s %s: the crown is at %g, want 1.5", style, build, c)
			}
			if _, hem := reach(t, f, 1, "body.trousers.hips"); hem > .95 || hem < .45 {
				t.Errorf("%s %s: the trousers reach up to %g", style, build, hem)
			}
			_, arm := reach(t, f, 0, "body.shirt.shoulderArm")
			if _, hip := reach(t, f, 0, "body.trousers.hips"); build == "heroic" && style == "man" && arm < 1.25*hip {
				t.Errorf("the heroic man's shoulders reach %g and his hips %g", arm, hip)
			}
		}
	}
}

// TestSculptBodyGuests lets the rest of the file use what the body brings: its head's frame, its bones and its place among the others.
func TestSculptBodyGuests(t *testing.T) {
	f := compileSculptYAML(t, bodyFile+"- {shape: body}\n- {name: hat, shape: sphere, frame: head, pos: [0, 1, 0], radius: .5}\n")
	hat := primNamed(t, f, "hat")
	if b := hat.Bone; b < 0 || f.Bones[b].Name != "Head" {
		t.Error("what stands in the head's frame does not follow the head")
	}
	if hat.Pos[1] < 1.6 || hat.Pos[1] > 1.9 {
		t.Errorf("the hat is at %g", hat.Pos[1])
	}
	if last := f.Names[f.Srcs[len(f.Prims)-1]]; last != "hat" {
		t.Errorf("%s lies over the hat written after the body", last)
	}
	own := compileSculptYAML(t, bodyFile+"- {shape: body}\nbones:\n- {name: root, head: [0, 0, 0], tail: [0, 1, 0]}\n")
	if len(own.Bones) != 1 {
		t.Errorf("a file with a bone of its own has %d", len(own.Bones))
	}
}

func TestSculptBodyErrors(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"- {shape: body, style: ogre}", "ogre"},
		{"- {shape: body, body: {build: thin}}", "thin"},
		{"- {shape: body, body: {heads: 20}}", "heads"},
		{"- {shape: body, body: {shirt: silk}}", "silk"},
		{"- {shape: body, pos: [0, 1, 0]}", "pos"},
		{"- {shape: body, op: subtract}", "op"},
		{"- {shape: body}\n- {name: other, shape: body}", "one body"},
		{"- {shape: sphere, radius: .1, body: {heads: 7}}", "only a body"},
	} {
		if err := compileSculptErr(t, bodyFile+c.line+"\n"); !strings.Contains(err, c.want) {
			t.Errorf("%s: %q", c.line, err)
		}
	}
}

// TestSculptBodyBends has neighbouring places of the skin follow the bones nearly alike: on either side of the seam between the thighs, and all the way up the side of the waist.
func TestSculptBodyBends(t *testing.T) {
	f := compileSculptYAML(t, bodyFile+"- {shape: body, body: {height: 1.7, build: slim}}\n")
	s := scenesubway.NewSculptWeightScratch(f)
	at := func(x, y, z float64) []float64 {
		out := make([]float64, len(f.Bones))
		idx, w := f.BoneWeights(x, y, z, s)
		for i, v := range []float32{w.X, w.Y, w.Z, w.W} {
			out[idx[i]] += float64(v)
		}
		return out
	}
	near := func(a, b []float64, most float64, where string, y float64) {
		for i := range a {
			if d := math.Abs(a[i] - b[i]); d > most {
				t.Errorf("%s at %g: %s has %.2f and %.2f", where, y, f.Bones[i].Name, a[i], b[i])
			}
		}
	}
	for y := .78; y < .84; y += .01 {
		near(at(-.0002, y, .05), at(.0002, y, .05), .04, "the crotch", y)
	}
	// The side of the trunk, whose breadth changes by half a metre for each metre up.
	for y := .93; y < 1.06; y += .004 {
		x := func(y float64) float64 { return .170 - .50*max(y-.95, 0) }
		near(at(x(y), y, -.01), at(x(y+.004), y+.004, -.01), .08, "the waist", y)
	}
}
