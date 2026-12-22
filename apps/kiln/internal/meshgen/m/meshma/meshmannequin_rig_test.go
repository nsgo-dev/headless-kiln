package meshma

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
)

// TestMeshMannequinRigs rigs every preset in every standing pose without a stand and checks that the whole figure is the body, with no part taken for a prop or left to straight-line weights, and that the fitted joints land on the generator's own (nsgo-dev/headless-kiln#2828: the artist figure's segments stand apart, the crash-test dummy's head stands off its neck and a hand on the hip hid the arm from the fit).
func TestMeshMannequinRigs(t *testing.T) {
	for _, preset := range []string{"fashion", "tailor", "artist", "crashtest", "horror", "cyber"} {
		for _, pose := range []string{"neutral", "contrapposto", "action"} {
			t.Run(preset+"-"+pose, func(t *testing.T) {
				t.Parallel()
				m, want, height := mannequinForRig(t, preset, pose)
				r, err := autorig.Humanoid(m, autorig.Options{})
				if err != nil {
					t.Fatal(err)
				}
				if len(r.Props) != 0 || r.FallbackVertices != 0 {
					t.Fatalf("props %v and %d fallback vertices, want none", r.Props, r.FallbackVertices)
				}
				// The dressmaker's bust has no limbs to fit, and the horror figure's right arm lies severed on the floor.
				skip := map[string]bool{}
				switch preset {
				case "tailor":
					return
				case "horror":
					skip["elbow.R"], skip["wrist.R"] = true, true
				}
				// 6% of the height: 11 cm on a 1.8 m figure, a third of a forearm.
				tol := 0.06 * height
				for _, l := range r.Landmarks {
					p, ok := want[l.Name]
					if !ok || skip[l.Name] {
						continue
					}
					if d := math.Hypot(math.Hypot(l.Pos[0]-p[0], l.Pos[1]-p[1]), l.Pos[2]-p[2]); d > tol {
						t.Errorf("%s at %.3f (%s), %.3f from the figure's joint at %.3f; want within %.3f", l.Name, l.Pos, l.Source, d, p, tol)
					}
				}
			})
		}
	}
}

// mannequinForRig builds a preset's figure in a pose without its stand, standing on y=0, and returns it with its joints under autorig's names and its height.
func mannequinForRig(t *testing.T, preset, pose string) (autorig.Mesh, map[string][3]float64, float64) {
	cfg, err := mmnqNormalize(mmnqOptions{Preset: preset, Scale: 1, Pose: pose, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	bs := &mmnqBuilderSet{}
	switch preset {
	case "fashion":
		mmnqBuildFashion(cfg, mmnqNewRNG(cfg.seed), bs)
	case "tailor":
		mmnqBuildTailor(cfg, mmnqNewRNG(cfg.seed), bs)
	case "artist":
		mmnqBuildArtist(cfg, mmnqNewRNG(cfg.seed), bs)
	case "crashtest":
		mmnqBuildCrashTest(cfg, mmnqNewRNG(cfg.seed), bs)
	case "horror":
		mmnqBuildHorror(cfg, mmnqNewRNG(cfg.seed), bs)
	case "cyber":
		mmnqBuildCyber(cfg, mmnqNewRNG(cfg.seed), bs)
	}
	var m autorig.Mesh
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, sm := range bs.all() {
		base := int32(len(m.Positions))
		for _, p := range sm.positions {
			m.Positions = append(m.Positions, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
			minY, maxY = math.Min(minY, float64(p.Y)), math.Max(maxY, float64(p.Y))
		}
		for i := 0; i+2 < len(sm.indices); i += 3 {
			m.Triangles = append(m.Triangles, [3]int32{base + int32(sm.indices[i]), base + int32(sm.indices[i+1]), base + int32(sm.indices[i+2])})
		}
	}
	for i := range m.Positions {
		m.Positions[i][1] -= minY
	}
	// The artist's lay figure is built at 0.28 of the pose's scale.
	s := 1.0
	if preset == "artist" {
		s = 0.28
	}
	at := func(v mmnqVec) [3]float64 { return [3]float64{v.x * s, v.y*s - minY, v.z * s} }
	p := mmnqComputePose(cfg.pose, mmnqNewRNG(cfg.seed), 0)
	// The generator's l joints lie at -X, on the figure's right as it faces +Z.
	want := map[string][3]float64{
		"shoulder.R": at(p.lShoulder), "elbow.R": at(p.lElbow), "wrist.R": at(p.lWrist), "knee.R": at(p.lKnee), "ankle.R": at(p.lAnkle),
		"shoulder.L": at(p.rShoulder), "elbow.L": at(p.rElbow), "wrist.L": at(p.rWrist), "knee.L": at(p.rKnee), "ankle.L": at(p.rAnkle),
	}
	return m, want, maxY - minY
}
