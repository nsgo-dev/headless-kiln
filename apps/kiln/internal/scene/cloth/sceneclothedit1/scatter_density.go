package sceneclothedit1

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshformula"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// ScatterSurfaceWithDensity returns sc's visible world-space triangles without welding, so each vertex keeps its own attribute, and the density field attr reads from them. A part that lacks the attribute has density 0, as a missing attribute reads 0 in Blender; a surface where no part has it is an error.
func ScatterSurfaceWithDensity(sc *Scene, attr scenescatter.ScatterDensityAttr) ([][3]float64, [][3]int32, *scenescatter.ScatterDensityField, error) {
	if sc == nil || sc.Built == nil {
		return nil, nil, nil, errors.New("scene: nil built surface scene")
	}
	if attr.Kind == scenescatter.ScatterDensityTexture && attr.Texture == nil {
		return nil, nil, nil, errors.New("scene: texture density needs an image")
	}
	field := &scenescatter.ScatterDensityField{Threshold: attr.Threshold}
	if attr.Kind == scenescatter.ScatterDensityFormula {
		verts, tris, values, err := meshformula.Field(sc.Built, attr.Formula)
		field.Values = values
		return verts, tris, field, err
	}
	var verts [][3]float64
	var tris [][3]int32
	found := false
	for _, d := range sc.Built.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		joint := -1
		if attr.Kind == scenescatter.ScatterDensityWeight && d.Skin != nil {
			for i, j := range d.Skin.Joints {
				if j != nil && j.Name == attr.Joint {
					joint = i
					break
				}
			}
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			p := &d.Parts[pi]
			world := scenecore6.PartWorldPositions(d, pi, &jm)
			base := int32(len(verts))
			n := len(world)
			colors := p.VertexColors
			if len(colors) != n {
				colors = p.Mesh.LinearColors
			}
			for v, w := range world {
				verts = append(verts, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
				switch attr.Kind {
				case scenescatter.ScatterDensityColor:
					val := 0.0
					if len(colors) == n {
						c := colors[v]
						val = float64([4]float32{c.X, c.Y, c.Z, c.W}[attr.Channel])
						found = true
					}
					field.Values = append(field.Values, val)
				case scenescatter.ScatterDensityWeight:
					val := 0.0
					if joint >= 0 && scenecore5.SkinnedPart(d, pi) {
						found = true
						js, ws := p.Skin.Joints[v], p.Skin.Weights[v]
						for k, wk := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
							if int(js[k]) == joint {
								val += float64(wk)
							}
						}
					}
					field.Values = append(field.Values, val)
				case scenescatter.ScatterDensityTexture:
					var uv [2]float64
					if len(p.Mesh.UVs) == n {
						uv = [2]float64{float64(p.Mesh.UVs[v].X), float64(p.Mesh.UVs[v].Y)}
						found = true
					} else {
						// No UVs: NaN makes every face touching this vertex read density 0.
						uv = [2]float64{math.NaN(), math.NaN()}
					}
					field.UVs = append(field.UVs, uv)
				}
			}
			idx := p.Mesh.Indices
			if len(idx) >= 3 {
				for t := 0; t+2 < len(idx); t += 3 {
					tris = append(tris, [3]int32{base + int32(idx[t]), base + int32(idx[t+1]), base + int32(idx[t+2])})
				}
			} else {
				for t := 0; t+2 < n; t += 3 {
					tris = append(tris, [3]int32{base + int32(t), base + int32(t+1), base + int32(t+2)})
				}
			}
		}
	}
	if !found {
		switch attr.Kind {
		case scenescatter.ScatterDensityColor:
			return nil, nil, nil, errors.New("scene: surface has no COLOR_0 vertex colours for color density")
		case scenescatter.ScatterDensityWeight:
			return nil, nil, nil, fmt.Errorf("scene: no skinned surface part is weighted to a joint named %q", attr.Joint)
		default:
			return nil, nil, nil, errors.New("scene: surface has no TEXCOORD_0 for texture density")
		}
	}
	if attr.Kind == scenescatter.ScatterDensityTexture {
		field.Sample = scenescatter.ScatterTextureSampler(attr.Texture, attr.Channel)
	}
	return verts, tris, field, nil
}
