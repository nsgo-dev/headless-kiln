package authornormal

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// nedGolden holds normals Blender 5.2's Normal Edit modifier produced; testdata/gen/normal_edit.py writes it.
type nedGolden struct {
	Mix []struct {
		Old, New, Got [3]float64
		Mix           NormalEditMix
		Factor        float64
		LimitDeg      float64
	}
	Radial []struct {
		Target    *[3]float64
		Positions [][3]float64
		Faces     [][]int
		Normals   [][3]float64
	}
}

func nedLoadGolden(t *testing.T) nedGolden {
	t.Helper()
	raw, err := os.ReadFile("testdata/normal_edit.json")
	if err != nil {
		t.Fatal(err)
	}
	var g nedGolden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// Blender stores custom normals in a compressed form, so its output is good to about 1e-4.
const nedGoldenTol = 2e-4

func TestNormalEditMixMatchesBlender(t *testing.T) {
	g := nedLoadGolden(t)
	if len(g.Mix) < 300 {
		t.Fatalf("golden holds %d mix cases", len(g.Mix))
	}
	mixes := map[NormalEditMix]NormalEditMix{"copy": NormalEditCopy, "add": NormalEditAdd, "sub": NormalEditSubtract, "mul": NormalEditMultiply}
	var worst float64
	for _, c := range g.Mix {
		got := NormalEditMixNormal(mixes[c.Mix], c.Old, c.New, c.Factor, c.LimitDeg*math.Pi/180)
		for a := range 3 {
			worst = max(worst, math.Abs(got[a]-c.Got[a]))
		}
		nedNear(t, string(c.Mix), got, c.Got, nedGoldenTol)
	}
	t.Logf("max error vs Blender %.3g over %d cases", worst, len(g.Mix))
}

func TestNormalEditRadialMatchesBlender(t *testing.T) {
	g := nedLoadGolden(t)
	if len(g.Radial) != 2 {
		t.Fatalf("golden holds %d radial cases", len(g.Radial))
	}
	for _, c := range g.Radial {
		var m render3d.Mesh
		for _, p := range c.Positions {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
		for _, f := range c.Faces {
			for k := 1; k+1 < len(f); k++ {
				m.Indices = append(m.Indices, uint32(f[0]), uint32(f[k]), uint32(f[k+1]))
			}
		}
		b := nedBuilt(m, math3d.Vec3{})
		o := NormalEditOptions{Mode: NormalEditRadial, MixFactor: 1, LockPolygons: true}
		if c.Target != nil {
			tn := scene3d.NewNode("target")
			tn.SetPosition(math3d.Vec3{X: float32(c.Target[0]), Y: float32(c.Target[1]), Z: float32(c.Target[2])})
			o.TargetNode = tn
		}
		nedRun(t, b, o)
		var worst float64
		for i, n := range b.Drawables[0].Parts[0].Mesh.Normals {
			got := nedVec(n)
			for a := range 3 {
				worst = max(worst, math.Abs(got[a]-c.Normals[i][a]))
			}
			nedNear(t, "radial", got, c.Normals[i], nedGoldenTol)
		}
		t.Logf("target %v: max error vs Blender %.3g", c.Target, worst)
	}
}
