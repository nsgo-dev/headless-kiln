package clitests12

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type warpGoldenFrame struct {
	Loc   [3]float64 `json:"loc"`
	Rot   [3]float64 `json:"rot"`
	Scale [3]float64 `json:"scale"`
	Quat  [4]float64 `json:"quat"`
}

type warpGoldenCase struct {
	Name      string           `json:"name"`
	Nodes     bool             `json:"nodes"`
	From      warpGoldenFrame  `json:"from"`
	To        warpGoldenFrame  `json:"to"`
	Turn      *warpGoldenFrame `json:"turn"`
	Strength  float64          `json:"strength"`
	Mode      string           `json:"mode"`
	Falloff   string           `json:"falloff"`
	Radius    float64          `json:"radius"`
	Positions [][3]float64     `json:"positions"`
}

func warpGoldenNode(f warpGoldenFrame, name string) *scene3d.Node {
	n := scene3d.NewNode(name)
	n.SetPosition(math3d.Vec3{X: float32(f.Loc[0]), Y: float32(f.Loc[1]), Z: float32(f.Loc[2])})
	n.SetRotation(math3d.Quat{W: float32(f.Quat[0]), X: float32(f.Quat[1]), Y: float32(f.Quat[2]), Z: float32(f.Quat[3])})
	n.SetScale(math3d.Vec3{X: float32(f.Scale[0]), Y: float32(f.Scale[1]), Z: float32(f.Scale[2])})
	return n
}

// TestWarpMatchesBlender checks Warp against Blender 5.2's Warp modifier on the cases testdata/gen/warp_blender.py records: point and node frames, rotation and scale on top of the to frame, Preserve Volume, negative strengths and every falloff.
func TestWarpMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("clitests12", "testdata", "warp_blender.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Rest  [][3]float64     `json:"rest"`
		Cases []warpGoldenCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Cases) == 0 {
		t.Fatal("no golden cases")
	}
	worst := 0.0
	for _, c := range golden.Cases {
		root := scene3d.NewNode("main")
		b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
		body := scene3d.NewNode("body")
		_ = root.AddChild(body)
		b.Objects["body"] = body
		var mesh render3d.Mesh
		for _, p := range golden.Rest {
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: body, Object: "body", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1}}})
		spec := sceneclothproxy.WarpSpec{Falloff: sceneclothproxy.HookFalloff(c.Falloff), Radius: c.Radius, Strength: &c.Strength, Mode: sceneclothproxy.WarpMode(c.Mode)}
		if c.Falloff == "none" {
			spec.Radius = 0
		}
		if c.Nodes {
			for name, f := range map[string]warpGoldenFrame{"From": c.From, "To": c.To} {
				n := warpGoldenNode(f, name)
				_ = root.AddChild(n)
				b.Objects[name] = n
			}
			spec.FromNode, spec.ToNode = "From", "To"
			if c.Turn != nil {
				spec.Rotate, spec.Scale = &c.Turn.Rot, &c.Turn.Scale
			}
		} else {
			spec.From, spec.To = &c.From.Loc, &c.To.Loc
			spec.Rotate, spec.Scale = &c.To.Rot, &c.To.Scale
		}
		if _, err := sceneclothproxy.Warp(b, sceneclothproxy.WarpOptions{Warp: spec}); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		got := b.Drawables[0].Parts[0].Mesh.Positions
		caseWorst := 0.0
		for v, want := range c.Positions {
			for k, g := range [3]float32{got[v].X, got[v].Y, got[v].Z} {
				caseWorst = max(caseWorst, math.Abs(float64(g)-want[k]))
			}
		}
		if caseWorst > 2e-5 {
			t.Errorf("%s: max error %.3g against Blender", c.Name, caseWorst)
		}
		worst = max(worst, caseWorst)
	}
	t.Logf("max error against Blender over %d cases: %.3g", len(golden.Cases), worst)
}
