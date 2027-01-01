package clitest4

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// writePlantedWalkGLB writes the test rig walking forward at 0.6 m/s, each foot planted at one spot through its half of the cycle, with the leg angles solved so the planted foot does not move.
func WritePlantedWalkGLB(t *testing.T, path string) {
	t.Helper()
	rig := filepath.Join(t.TempDir(), "rig.glb")
	clitest2.WriteTestRigGLB(t, rig, "unity", 1.0, 1.0, nil)
	base, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := modelfile.Load(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	node := func(name string) int {
		for i, n := range doc.Nodes {
			if n.Name == name {
				return i
			}
		}
		t.Fatalf("no node %q", name)
		return -1
	}
	const (
		keys    = 31
		speed   = 0.6
		hipY    = 0.97
		segment = 0.45
	)
	rotX := func(rad float64) []float32 {
		q := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(rad)).Norm()
		return []float32{q.X, q.Y, q.Z, q.W}
	}
	// footAt is where a foot stands at time u: planted at plant through [from, from+0.5], else swinging between the plants around it.
	footAt := func(u, from, plant float64) (y, z float64) {
		switch {
		case u >= from && u <= from+0.5:
			return 0.05, plant
		case u > from+0.5:
			s := (u - from - 0.5) / 0.5
			return 0.05 + 0.1*math.Sin(math.Pi*s), plant + speed*(3*s*s-2*s*s*s)
		default:
			s := (u - from + 0.5) / 0.5
			return 0.05 + 0.1*math.Sin(math.Pi*s), plant - speed + speed*(3*s*s-2*s*s*s)
		}
	}
	an := scenecore4.GLBNodeAnimation{Name: "walk"}
	hips := scenecore2.GLBNodeChannel{Node: node("Hips"), Path: "translation"}
	legs := map[string]*scenecore2.GLBNodeChannel{}
	for _, n := range []string{"LeftUpperLeg", "LeftLowerLeg", "RightUpperLeg", "RightLowerLeg"} {
		legs[n] = &scenecore2.GLBNodeChannel{Node: node(n), Path: "rotation"}
	}
	for k := range keys {
		u := float64(k) / (keys - 1)
		an.Times = append(an.Times, float32(u))
		hz := speed * u
		hips.Values = append(hips.Values, 0, hipY, float32(hz))
		for _, side := range []struct {
			prefix      string
			from, plant float64
		}{{"Left", 0, 0.15}, {"Right", 0.5, 0.45}} {
			fy, fz := footAt(u, side.from, side.plant)
			dy, dz := hipY-0.05-fy, fz-hz
			l := math.Min(math.Hypot(dy, dz), 2*segment-1e-6)
			phi := math.Atan2(dz, dy)
			alpha := math.Acos(l / (2 * segment))
			legs[side.prefix+"UpperLeg"].Values = append(legs[side.prefix+"UpperLeg"].Values, rotX(-(phi + alpha))...)
			legs[side.prefix+"LowerLeg"].Values = append(legs[side.prefix+"LowerLeg"].Values, rotX(2*alpha)...)
		}
	}
	an.Channels = append(an.Channels, hips)
	for _, n := range []string{"LeftUpperLeg", "LeftLowerLeg", "RightUpperLeg", "RightLowerLeg"} {
		an.Channels = append(an.Channels, *legs[n])
	}
	out, _, err := scenecore6.AppendGLBAnimations(base, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}
