package sceneboids

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// boidQuadScene is a one-quad world with corners a, b, c, d.
func boidQuadScene(name string, corners [4][3]float64) *sceneclothedit1.Scene {
	verts := make([]math3d.Vec3, 4)
	for i, c := range corners {
		verts[i] = math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])}
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{
		Mesh:   render3d.Mesh{Positions: verts, Indices: []uint32{0, 1, 2, 0, 2, 3}},
		MeshID: 1, MaterialID: 1,
		Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}},
	}}}
	return &sceneclothedit1.Scene{Path: name + ".glb", Built: &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{d}, Meshes: 1, Materials: 1,
	}}
}

func boidTestOptions(rules ...BoidRuleWeight) BoidOptions {
	return BoidOptions{
		Count: 16, Frames: 96, FPS: 24, Substeps: 2, Seed: 7,
		Rules: rules, Eval: BoidEvalFuzzy, Fuzziness: DefaultBoidFuzziness,
		MaxSpeed: 6, MinSpeed: 0.2, MaxAcc: 1, MaxAngVel: 1, Banking: 1, Pitch: 1,
		Separation: 1.5, FlockRadius: 6, LookAhead: 1, AvoidRadius: 6,
		AverageSpeed: 0.5, Wander: 0.1, LeaderDistance: 1.5,
		SpawnCenter: [3]float64{0, 5, 0}, SpawnSize: [3]float64{3, 1, 3},
		BodyRadius: 0.25,
	}
}

func boidRule(name string) BoidRuleWeight { return BoidRuleWeight{Rule: name, Weight: 1} }

// headingSpread is 1 - |mean unit velocity|: 0 when every boid flies the same way.
func headingSpread(res *BoidResult, f int) float64 {
	var m [3]float64
	for i := range res.Vel {
		d, _ := boidDir(res.Vel[i][f])
		m = scenecore1.Add3(m, d)
	}
	return 1 - scenesculpt.Norm3(m)/float64(len(res.Vel))
}

func centroid(res *BoidResult, f int) [3]float64 {
	var c [3]float64
	for i := range res.Pos {
		c = scenecore1.Add3(c, res.Pos[i][f])
	}
	return scenesculpt.Scale3(c, 1/float64(len(res.Pos)))
}

func TestBoidsSeparationKeepsBoidsApart(t *testing.T) {
	o := boidTestOptions(boidRule(BoidRuleSeparate), boidRule(BoidRuleFlock))
	o.SpawnSize = [3]float64{1.5, 0.5, 1.5}
	res, err := SimulateBoids(nil, o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.MinSeparation >= 0.75 {
		t.Fatalf("spawn should start crowded, min separation %v", res.Stats.MinSeparation)
	}
	if res.Stats.MinSeparationSettled < 0.5*o.Separation {
		t.Fatalf("separation after warm-up %v, want >= %v (stats %+v)", res.Stats.MinSeparationSettled, 0.5*o.Separation, res.Stats)
	}
	if res.Stats.RuleDecisions[BoidRuleSeparate] == 0 {
		t.Fatalf("separate never decided: %+v", res.Stats.RuleDecisions)
	}
}

func TestBoidsFlockAlignsVelocities(t *testing.T) {
	o := boidTestOptions(boidRule(BoidRuleSeparate), boidRule(BoidRuleFlock))
	o.FlockRadius = 30
	res, err := SimulateBoids(nil, o)
	if err != nil {
		t.Fatal(err)
	}
	start, end := headingSpread(res, 0), headingSpread(res, o.Frames-1)
	if start < 0.3 || end > 0.1 || end > 0.25*start {
		t.Fatalf("heading spread %v -> %v, want the flock to align", start, end)
	}
}

func TestBoidsGoalMovesCentroid(t *testing.T) {
	goal := [3]float64{25, 5, 0}
	for _, eval := range BoidEvals {
		o := boidTestOptions(boidRule(BoidRuleSeparate), boidRule(BoidRuleGoal), boidRule(BoidRuleFlock))
		o.Eval, o.Goal = eval, [][3]float64{goal}
		res, err := SimulateBoids(nil, o)
		if err != nil {
			t.Fatal(err)
		}
		before, after := scenesculpt.Norm3(scenecore3.Sub3(goal, centroid(res, 0))), scenesculpt.Norm3(scenecore3.Sub3(goal, centroid(res, o.Frames-1)))
		// Random mode follows the goal only on the steps it draws it.
		want := 0.5
		if eval == BoidEvalRandom {
			want = 0.75
		}
		if after > want*before {
			t.Fatalf("%s: centroid distance to goal %v -> %v, want at most %v of it", eval, before, after, want)
		}
	}
}

func TestBoidsGoalPathLeadsFlock(t *testing.T) {
	o := boidTestOptions(boidRule(BoidRuleGoal), boidRule(BoidRuleSeparate))
	o.Goal, o.MaxSpeed = [][3]float64{{0, 5, 0}, {0, 5, 12}, {12, 5, 12}}, 10
	res, err := SimulateBoids(nil, o)
	if err != nil {
		t.Fatal(err)
	}
	if c := centroid(res, o.Frames-1); c[0] < 6 || c[2] < 8 {
		t.Fatalf("flock ended at %v, want it near the path's end %v", c, o.Goal[2])
	}
}

func TestBoidsSpeedsStayWithinLimits(t *testing.T) {
	o := boidTestOptions(boidRule(BoidRuleAvoidCollision), boidRule(BoidRuleSeparate), boidRule(BoidRuleGoal), boidRule(BoidRuleAvoid), boidRule(BoidRuleFlock), boidRule(BoidRuleFollowLeader), boidRule(BoidRuleAverageSpeed))
	o.Goal, o.Predators = [][3]float64{{10, 5, 10}}, [][3]float64{{2, 5, 2}}
	for _, eval := range BoidEvals {
		o.Eval = eval
		res, err := SimulateBoids(nil, o)
		if err != nil {
			t.Fatal(err)
		}
		lo := o.MinSpeed * o.MaxSpeed
		for i := range res.Vel {
			for f, v := range res.Vel[i] {
				if s := scenesculpt.Norm3(v); s > o.MaxSpeed+1e-9 || f > 0 && s < lo-1e-9 {
					t.Fatalf("%s: boid %d frame %d speed %v outside [%v, %v]", eval, i, f, s, lo, o.MaxSpeed)
				}
			}
		}
		if res.Stats.MaxSpeed > o.MaxSpeed {
			t.Fatalf("%s: max speed %v", eval, res.Stats.MaxSpeed)
		}
	}
}

func TestBoidsTurnRateIsLimited(t *testing.T) {
	o := boidTestOptions(boidRule(BoidRuleGoal))
	o.Count, o.Substeps = 1, 1
	o.SpawnSize = [3]float64{}
	o.Goal = [][3]float64{{0, 5, -50}}
	res, err := SimulateBoids(nil, o)
	if err != nil {
		t.Fatal(err)
	}
	limit := o.MaxAngVel * math.Pi / o.FPS
	for f := 1; f < o.Frames; f++ {
		a, _ := boidDir(res.Vel[0][f-1])
		b, _ := boidDir(res.Vel[0][f])
		if ang := math.Acos(math.Max(-1, math.Min(1, scenecore3.Dot3(a, b)))); ang > limit+1e-6 {
			t.Fatalf("frame %d turned %v rad, limit %v", f, ang, limit)
		}
	}
}

func TestBoidsAvoidWall(t *testing.T) {
	wall := boidQuadScene("wall", [4][3]float64{{5, -100, -100}, {5, 100, -100}, {5, 100, 100}, {5, -100, 100}})
	o := boidTestOptions(boidRule(BoidRuleAvoidCollision), boidRule(BoidRuleSeparate), boidRule(BoidRuleGoal))
	o.Goal = [][3]float64{{20, 5, 0}}
	o.Frames = 120
	res, err := SimulateBoids(wall, o)
	if err != nil {
		t.Fatal(err)
	}
	for i := range res.Pos {
		for f, p := range res.Pos[i] {
			if p[0] >= 5 {
				t.Fatalf("boid %d passed through the wall at frame %d: %v", i, f, p)
			}
		}
	}
	if res.Stats.RuleDecisions[BoidRuleAvoidCollision] == 0 {
		t.Fatalf("avoid_collision never decided: %+v", res.Stats)
	}
	if c := centroid(res, o.Frames-1); c[0] < 2 {
		t.Fatalf("flock should press toward the wall, centroid %v", c)
	}
}

func TestBoidsKeepHeightAboveGround(t *testing.T) {
	ground := boidQuadScene("ground", [4][3]float64{{-50, 0, -50}, {-50, 0, 50}, {50, 0, 50}, {50, 0, -50}})
	o := boidTestOptions(boidRule(BoidRuleGoal), boidRule(BoidRuleSeparate))
	o.Height = 2
	o.Goal = [][3]float64{{10, -20, 0}}
	res, err := SimulateBoids(ground, o)
	if err != nil {
		t.Fatal(err)
	}
	for i := range res.Pos {
		for f, p := range res.Pos[i] {
			if p[1] < o.Height-1e-6 {
				t.Fatalf("boid %d at frame %d flew below the height: %v", i, f, p)
			}
		}
	}
}

func TestBoidsDeterministic(t *testing.T) {
	o := boidTestOptions(boidRule(BoidRuleSeparate), boidRule(BoidRuleFlock), boidRule(BoidRuleAverageSpeed))
	o.Eval = BoidEvalRandom
	a, err := SimulateBoids(nil, o)
	if err != nil {
		t.Fatal(err)
	}
	b, err := SimulateBoids(nil, o)
	if err != nil {
		t.Fatal(err)
	}
	for i := range a.Pos {
		for f := range a.Pos[i] {
			if a.Pos[i][f] != b.Pos[i][f] || a.Rot[i][f] != b.Rot[i][f] {
				t.Fatalf("boid %d frame %d differs", i, f)
			}
		}
	}
}

func TestBoidsBankIntoTurns(t *testing.T) {
	o := boidTestOptions(boidRule(BoidRuleGoal))
	o.Count, o.SpawnSize = 1, [3]float64{}
	o.Goal = [][3]float64{{0, 5, -50}}
	res, err := SimulateBoids(nil, o)
	if err != nil {
		t.Fatal(err)
	}
	maxRoll := 0.0
	for f := range res.Rot[0] {
		up := scenescatter.QuatRotateVec(res.Rot[0][f], [3]float64{0, 1, 0})
		maxRoll = math.Max(maxRoll, math.Acos(math.Min(1, up[1])))
	}
	if maxRoll < 5*math.Pi/180 {
		t.Fatalf("turning boid never banked (max tilt %v rad)", maxRoll)
	}
	o.Banking, o.Pitch = 0, 0
	flat, err := SimulateBoids(nil, o)
	if err != nil {
		t.Fatal(err)
	}
	for f := range flat.Rot[0] {
		if up := scenescatter.QuatRotateVec(flat.Rot[0][f], [3]float64{0, 1, 0}); up[1] < 1-1e-9 {
			t.Fatalf("banking 0 and pitch 0 should stay level, frame %d up %v", f, up)
		}
	}
}

func TestValidateBoidOptions(t *testing.T) {
	for name, mut := range map[string]func(*BoidOptions){
		"no rules":       func(o *BoidOptions) { o.Rules = nil },
		"unknown rule":   func(o *BoidOptions) { o.Rules = []BoidRuleWeight{{Rule: "fight", Weight: 1}} },
		"duplicate rule": func(o *BoidOptions) { o.Rules = []BoidRuleWeight{boidRule("flock"), boidRule("flock")} },
		"zero weights":   func(o *BoidOptions) { o.Rules = []BoidRuleWeight{{Rule: "flock"}} },
		"goal no target": func(o *BoidOptions) { o.Rules = []BoidRuleWeight{boidRule("goal")} },
		"avoid no prey":  func(o *BoidOptions) { o.Rules = []BoidRuleWeight{boidRule("avoid")} },
		"bad eval":       func(o *BoidOptions) { o.Eval = "vote" },
		"bad forward":    func(o *BoidOptions) { o.Forward = "+y" },
		"pitch":          func(o *BoidOptions) { o.Pitch = 2 },
		"min speed":      func(o *BoidOptions) { o.MinSpeed = 1.5 },
		"max speed":      func(o *BoidOptions) { o.MaxSpeed = 0 },
		"nan":            func(o *BoidOptions) { o.Banking = math.NaN() },
	} {
		o := boidTestOptions(boidRule(BoidRuleFlock))
		mut(&o)
		if err := ValidateBoidOptions(&o); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
