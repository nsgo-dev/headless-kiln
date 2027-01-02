package scenepagoda

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenehollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Pieces are the triangles of the baked meshes in sculpt space, each with the surface it lies on (BakeTexel.Tag).
func (at *AtlasBake) Pieces() []scenehollow.Tri {
	var out []scenehollow.Tri
	for mi := range at.Meshes {
		m := &at.Meshes[mi]
		pos := make([][3]float64, len(m.Positions))
		for i, p := range m.Positions {
			pos[i] = at.Point(scenecore3.V64(p))
		}
		for i := 0; i+2 < len(m.Indices); i += 3 {
			a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			t := scenehollow.Tri{V: [3][3]float64{pos[a], pos[b], pos[c]}}
			t.Piece = at.Tag(mi, int(a))
			out = append(out, t)
		}
	}
	return out
}

// Tag is the surface that vertex i of mesh mi lies on.
func (at *AtlasBake) Tag(mi, i int) int32 {
	if at.tags == nil {
		return 0
	}
	return at.tags[mi][i]
}

// TexelSize is the side in metres of what one texel covers, on average.
func (at *AtlasBake) TexelSize() float64 {
	at.texelOnce.Do(func() { at.texel = at.texelSize() })
	return at.texel
}

func (at *AtlasBake) texelSize() float64 {
	area, flat := 0.0, 0.0
	for mi := range at.Meshes {
		m := &at.Meshes[mi]
		for i := 0; i+2 < len(m.Indices); i += 3 {
			a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			p := at.Point(scenecore3.V64(m.Positions[a]))
			area += scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(at.Point(scenecore3.V64(m.Positions[b])), p), scenecore3.Sub3(at.Point(scenecore3.V64(m.Positions[c])), p)))
			u, v, w := m.UVs[a], m.UVs[b], m.UVs[c]
			flat += math.Abs(float64((v.X-u.X)*(w.Y-u.Y) - (v.Y-u.Y)*(w.X-u.X)))
		}
	}
	if flat <= 0 {
		return 0
	}
	return math.Sqrt(area/flat) / float64(at.Size)
}
