package clitests3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// boxSpiderOBJ writes TestRigSpiderBoneMap's box spider, eight L-shaped legs off a box body, to dir.
func boxSpiderOBJ(t *testing.T, dir string) string {
	t.Helper()
	boxes := [][2][3]float64{{{-0.06, 0.06, -0.15}, {0.06, 0.16, 0.12}}}
	for _, z := range []float64{0.09, 0.03, -0.03, -0.09} {
		for _, s := range []float64{1, -1} {
			arm := [2][3]float64{{0.05, 0.1, z - 0.012}, {0.2, 0.124, z + 0.012}}
			post := [2][3]float64{{0.176, 0, z - 0.012}, {0.2, 0.124, z + 0.012}}
			for _, bx := range []*[2][3]float64{&arm, &post} {
				if s < 0 {
					bx[0][0], bx[1][0] = -bx[1][0], -bx[0][0]
				}
			}
			boxes = append(boxes, arm, post)
		}
	}
	obj := filepath.Join(dir, "spider.obj")
	clitest2.WriteBoxesOBJ(t, obj, boxes)
	return obj
}

// boxSnakeOBJ writes a snake 1.2 m long lying straight along Z with its head toward +Z, as square sections stepping through autorig's test snake radii: a tapering tail, a body, a narrower neck and a thicker head.
func boxSnakeOBJ(t *testing.T, dir string) string {
	t.Helper()
	knots := [][2]float64{{0, 0.006}, {0.3, 0.035}, {0.84, 0.035}, {0.88, 0.026}, {0.94, 0.042}, {1, 0.02}}
	radius := func(u float64) float64 {
		for i := 1; i < len(knots); i++ {
			if u <= knots[i][0] {
				f := (u - knots[i-1][0]) / (knots[i][0] - knots[i-1][0])
				return knots[i-1][1] + f*(knots[i][1]-knots[i-1][1])
			}
		}
		return knots[len(knots)-1][1]
	}
	var boxes [][2][3]float64
	const n = 60
	for i := range n {
		u0, u1 := float64(i)/n, float64(i+1)/n
		r := radius((u0 + u1) / 2)
		// Sections overlap a little so the solid is one piece.
		boxes = append(boxes, [2][3]float64{{-r, 0, -0.6 + 1.2*u0 - 0.002}, {r, 2 * r, -0.6 + 1.2*u1 + 0.002}})
	}
	obj := filepath.Join(dir, "snake.obj")
	clitest2.WriteBoxesOBJ(t, obj, boxes)
	return obj
}

// boxBirdOBJ writes a bird of boxes standing on +Y and facing +Z, after autorig's test bird: a body, neck, head and beak, a flat tail, wings spread level to each side and legs of a shank, tarsus and toe.
func boxBirdOBJ(t *testing.T, dir string) string {
	t.Helper()
	boxes := [][2][3]float64{
		{{-0.12, 0.35, -0.2}, {0.12, 0.55, 0.2}},
		{{-0.035, 0.5, 0.15}, {0.035, 0.68, 0.23}},
		{{-0.06, 0.64, 0.22}, {0.06, 0.76, 0.34}},
		{{-0.015, 0.68, 0.33}, {0.015, 0.71, 0.43}},
		{{-0.08, 0.42, -0.42}, {0.08, 0.45, -0.15}},
		{{0.08, 0.47, -0.1}, {0.55, 0.5, 0.1}},
		{{-0.55, 0.47, -0.1}, {-0.08, 0.5, 0.1}},
	}
	for _, x := range []float64{0.06, -0.06} {
		boxes = append(boxes,
			[2][3]float64{{x - 0.02, 0.2, -0.06}, {x + 0.02, 0.38, -0.02}},
			[2][3]float64{{x - 0.02, 0.03, -0.06}, {x + 0.02, 0.22, -0.02}},
			[2][3]float64{{x - 0.02, 0, -0.06}, {x + 0.02, 0.03, 0.12}},
		)
	}
	obj := filepath.Join(dir, "bird.obj")
	clitest2.WriteBoxesOBJ(t, obj, boxes)
	return obj
}

// TestClipCreature rigs a box spider, snake and bird with kiln rig -template spider, serpent and bird and generates their gaits with kiln clip creature: the spider's tetrapod through the bone map kiln rig -map-out wrote, with its feet planted and a footstep per foot per cycle, and its wave in place by bone name; the snake's undulation following its head's path and its idle; the bird's flap with a wingbeat a cycle and its hop on planted feet; and the usage errors.
func TestClipCreature(t *testing.T) {
	dir := t.TempDir()
	mapFile := filepath.Join(dir, "spider.bonemap.yaml")
	spider, _ := clitest4.RigModel(t, dir, boxSpiderOBJ(t, dir), "-template", "spider", "-voxels", "64", "-map-out", mapFile)
	run := func(rig string, args ...string) clispatial.ClipResult {
		t.Helper()
		code, st, stderr := clitest1.RunCapture(t, append(append([]string{"clip", "creature"}, args...), "-o", rig, "-json", rig)...)
		var r clispatial.ClipResult
		clitest1.DecodeOne(t, st, &r)
		if code != clicore.ExitOK {
			t.Fatalf("clip creature %v: exit %d %s\n%s", args, code, r.Error, stderr)
		}
		return r
	}
	r := run(spider, "-map", mapFile, "-gait", "tetrapod", "-cycles", "2")
	c := r.Creature
	if c == nil || r.Clip != "tetrapod" || c.Body != "spider" || c.PlantError > 1e-4 || c.Clearance <= 0 || len(c.Events) != 16 {
		t.Fatalf("tetrapod report = %+v, want a planted, clearing two-cycle spider tetrapod with 16 footsteps", c)
	}
	r = run(spider, "-gait", "wave", "-in-place")
	if c := r.Creature; c == nil || r.Clip != "wave" || c.Body != "spider" || !c.InPlace || len(c.Events) != 8 {
		t.Fatalf("wave report = %+v", c)
	}

	snake, _ := clitest4.RigModel(t, dir, boxSnakeOBJ(t, dir), "-template", "serpent", "-voxels", "96")
	r = run(snake)
	if c := r.Creature; c == nil || r.Clip != "undulate" || c.Body != "serpent" || c.Amplitude <= 0 || c.Slip > 0.35*c.Amplitude {
		t.Fatalf("undulate report = %+v, want a serpent following its head's path", c)
	}
	r = run(snake, "-gait", "idle", "-duration", "2")
	if c := r.Creature; c == nil || r.Clip != "idle" || c.Duration != 2 {
		t.Fatalf("idle report = %+v", c)
	}
	bird, _ := clitest4.RigModel(t, dir, boxBirdOBJ(t, dir), "-template", "bird", "-voxels", "96")
	r = run(bird, "-cycles", "3", "-in-place")
	if c := r.Creature; c == nil || r.Clip != "flap" || c.Body != "bird" || c.Frequency <= 0 || len(c.Events) != 3 {
		t.Fatalf("flap report = %+v, want three wingbeats", c)
	}
	r = run(bird, "-gait", "hop")
	if c := r.Creature; c == nil || r.Clip != "hop" || c.PlantError > 1e-4 || len(c.Events) != 2 {
		t.Fatalf("hop report = %+v, want both feet planted, landing once", c)
	}
	data, err := os.ReadFile(snake)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for ai, a := range doc.Animations {
		names = append(names, a.Name)
		if _, err := anim3d.ClipFromGLTF(doc, ai); err != nil {
			t.Errorf("clip %s: %v", a.Name, err)
		}
	}
	if strings.Join(names, " ") != "undulate idle" {
		t.Errorf("snake clips = %v, want undulate and idle", names)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-gait", "slither"}, "-gait must be"},
		{[]string{"-gait", "tripod"}, "gaits are undulate, idle"},
		{[]string{"-side", "left"}, "does not take -side"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append(append([]string{"clip", "creature"}, c.args...), snake)...)
		if code == clicore.ExitOK || !strings.Contains(stderr+st, c.want) {
			t.Errorf("clip creature %v: exit %d, output %q %q, want %q", c.args, code, st, stderr, c.want)
		}
	}
}
