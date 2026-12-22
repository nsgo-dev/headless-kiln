package authormeshcolorbake

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// dirtyvcBlenderGolden is testdata/dirtyvc_blender.json, written by testdata/gen/dirtyvc.py from Blender's Dirty Vertex Colors operator.
type dirtyvcBlenderGolden struct {
	Meshes []struct {
		Name      string       `json:"name"`
		Positions [][3]float64 `json:"positions"`
		Triangles [][3]uint32  `json:"triangles"`
		Cases     []struct {
			Name    string `json:"name"`
			Options struct {
				BlurIterations *int     `json:"blur_iterations"`
				BlurStrength   *float64 `json:"blur_strength"`
				CleanAngle     *float64 `json:"clean_angle"`
				DirtAngle      *float64 `json:"dirt_angle"`
				DirtOnly       bool     `json:"dirt_only"`
				Normalize      *bool    `json:"normalize"`
			} `json:"options"`
			Tones []float64 `json:"tones"`
		} `json:"cases"`
	} `json:"meshes"`
}

// TestDirtyVCMatchesBlender runs dvcTones over each golden mesh, welded and with normals as DirtyVertexColorsGLB builds them, and compares every vertex tone with Blender's.
func TestDirtyVCMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/dirtyvc_blender.json")
	if err != nil {
		t.Fatal(err)
	}
	var g dirtyvcBlenderGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Meshes) == 0 {
		t.Fatal("golden has no meshes")
	}
	const tol = 1e-4
	for _, m := range g.Meshes {
		var mesh render3d.Mesh
		wPos := make([][3]float64, len(m.Positions))
		for i, p := range m.Positions {
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			wPos[i] = [3]float64{float64(mesh.Positions[i].X), float64(mesh.Positions[i].Y), float64(mesh.Positions[i].Z)}
		}
		for _, tri := range m.Triangles {
			mesh.Indices = append(mesh.Indices, tri[:]...)
		}
		part := &scenemodel.Part{Mesh: mesh}
		parts := []vbakPartData{{part: part, wPos: wPos, wNorm: make([][3]float64, len(wPos))}}
		pos, norm, nbrs, _, _, _ := vbakBuildTopology(parts)
		if len(pos) != len(m.Positions) {
			t.Fatalf("%s: welded %d of %d vertices", m.Name, len(pos), len(m.Positions))
		}
		norm = dvcCornerNormals(parts, pos, norm)
		for _, c := range m.Cases {
			opts := DefaultDirtyVCOptions()
			o := c.Options
			if o.BlurIterations != nil {
				opts.BlurIterations = *o.BlurIterations
			}
			if o.BlurStrength != nil {
				opts.BlurStrength = *o.BlurStrength
			}
			if o.CleanAngle != nil {
				opts.CleanAngle = *o.CleanAngle * 180 / math.Pi
			}
			if o.DirtAngle != nil {
				opts.DirtAngle = *o.DirtAngle * 180 / math.Pi
			}
			if o.Normalize != nil {
				opts.Normalize = *o.Normalize
			}
			opts.DirtOnly = o.DirtOnly
			if err := opts.Validate(); err != nil {
				t.Fatalf("%s/%s: %v", m.Name, c.Name, err)
			}
			_, tones := dvcTones(pos, norm, nbrs, opts)
			worst, at := 0.0, -1
			for i, want := range c.Tones {
				pi := parts[0].weldedIDs[i]
				if d := math.Abs(tones[pi] - want); d > worst {
					worst, at = d, i
				}
			}
			t.Logf("%s/%s: max tone error %.3g", m.Name, c.Name, worst)
			if worst > tol {
				t.Errorf("%s/%s: vertex %d tone %v, Blender %v (max error %.3g)", m.Name, c.Name, at, tones[parts[0].weldedIDs[at]], c.Tones[at], worst)
			}
		}
	}
}
