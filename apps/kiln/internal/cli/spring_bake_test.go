package cli

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// TestBakeGLBSprings plays a walk and a jump on the clothed figure rigged with hair and skirt chains through its springs: each clip comes back with every spring joint keyed and swinging, the humanoid's own channels and the jump's events kept, and the walk's swing ending where it starts, so it loops; a kiln mesh LOD chain of the result keeps the springs.
func TestBakeGLBSprings(t *testing.T) {
	dir := t.TempDir()
	rigged, rr := rigModel(t, dir, filepath.Join("..", "autorig", "testdata", "clothed.obj"), "-chains", "hair,skirt")
	if len(rr.Chains) == 0 {
		t.Fatal("the clothed figure got no chains")
	}
	clips := filepath.Join(dir, "clips.glb")
	src := rigged
	for _, c := range []string{"walk", "jump"} {
		if code, st, stderr := runCapture(t, "clip", c, src, "-o", clips, "-json"); code != ExitOK {
			t.Fatalf("clip %s: exit %d\n%s\n%s", c, code, st, stderr)
		}
		src = clips
	}
	data, err := os.ReadFile(clips)
	if err != nil {
		t.Fatal(err)
	}
	before, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	baked, rep, err := scene.BakeGLBSprings(data, func(c string) bool { return c == "walk" })
	if err != nil {
		t.Fatal(err)
	}
	if rep.Joints == 0 || len(rep.Clips) != 2 {
		t.Fatalf("report %+v", rep)
	}
	doc, err := gltf.Load(baked, nil)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := doc.SpringBone()
	if err != nil || sb == nil {
		t.Fatalf("springs: %v", err)
	}
	for _, name := range []string{"walk", "jump"} {
		var a, b *gltf.Animation
		for i := range doc.Animations {
			if doc.Animations[i].Name == name {
				a = &doc.Animations[i]
			}
		}
		for i := range before.Animations {
			if before.Animations[i].Name == name {
				b = &before.Animations[i]
			}
		}
		if a == nil || b == nil {
			t.Fatalf("no %s clip", name)
		}
		keyed := map[int]*gltf.AnimationChannel{}
		for i := range a.Channels {
			if a.Channels[i].Path == gltf.PathRotation {
				keyed[a.Channels[i].TargetNode] = &a.Channels[i]
			}
		}
		for _, ch := range b.Channels {
			if ch.Path == gltf.PathRotation && keyed[ch.TargetNode] == nil {
				t.Errorf("%s: node %s lost its rotation channel", name, doc.Nodes[ch.TargetNode].Name)
			}
		}
		swing := 0.0
		for _, s := range sb.Springs {
			for _, j := range s.Joints[:len(s.Joints)-1] {
				ch := keyed[j.Node]
				if ch == nil {
					t.Errorf("%s: spring joint %s is not keyed", name, doc.Nodes[j.Node].Name)
					continue
				}
				first := ch.Values[:4]
				for k := 4; k+4 <= len(ch.Values); k += 4 {
					swing = max(swing, quatAngle(first, ch.Values[k:k+4]))
				}
				if name == "walk" {
					if d := quatAngle(first, ch.Values[len(ch.Values)-4:]); d > 3 {
						t.Errorf("walk: %s ends %.1f° from where it starts", doc.Nodes[j.Node].Name, d)
					}
				}
			}
		}
		if swing < 1 {
			t.Errorf("%s: the springs swing at most %.2f°", name, swing)
		}
		if name == "jump" {
			c, err := anim3d.ClipFromGLTF(doc, indexOf(doc, name))
			if err != nil || len(c.Events) == 0 {
				t.Errorf("jump: events %v (%v)", c, err)
			}
		}
	}

	path := filepath.Join(dir, "baked.glb")
	if err := os.WriteFile(path, baked, 0o644); err != nil {
		t.Fatal(err)
	}
	lods := filepath.Join(dir, "lods.glb")
	if code, st, stderr := runCapture(t, "mesh", path, "-lods", "1,0.5", "-o", lods, "-json"); code != ExitOK {
		t.Fatalf("mesh -lods: exit %d\n%s\n%s", code, st, stderr)
	}
	if loadSprings(t, lods) == nil || glbDocJSON(t, lods)["extensions"] == nil {
		t.Error("kiln mesh -lods drops the springs")
	}
}

// quatAngle is the angle in degrees between two rotations given as x, y, z, w.
func quatAngle(a, b []float32) float64 {
	d := math.Abs(float64(a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]))
	return 2 * math.Acos(min(d, 1)) * 180 / math.Pi
}

func indexOf(doc *gltf.Document, name string) int {
	for i := range doc.Animations {
		if doc.Animations[i].Name == name {
			return i
		}
	}
	return -1
}
