package scenemesh

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// TransferAttr identifies a per-vertex mesh attribute that TransferAttributes can transfer.
type TransferAttr string

const (
	TransferNormals TransferAttr = "normals"
	TransferUV      TransferAttr = "uv"
	TransferColors  TransferAttr = "colors"
	// TransferSkin is the skeleton binding and skin weights, which TransferSkinWeights transfers rather than TransferAttributes.
	TransferSkin TransferAttr = "skin"
)

// TransferOptions configures surface-to-surface or bounding-ellipsoid attribute transfer.
type TransferOptions struct {
	// Attrs are the attributes to transfer (at least one of normals, uv, colors).
	Attrs []TransferAttr
	// Mix is the blend factor in [0, 1] (0 keeps target, 1 replaces with source).
	Mix float64
	// MaxDist limits transfers to vertices within this world-space distance (in metres)
	// of the source surface. 0 means unlimited.
	MaxDist float64
}

// TransferReport summarizes what TransferAttributes modified.
type TransferReport struct {
	Attrs             []string `json:"attrs"`
	TotalVertices     int      `json:"totalVertices"`
	MatchedVertices   int      `json:"matchedVertices"`
	UnmatchedVertices int      `json:"unmatchedVertices"`
	PartsProcessed    int      `json:"partsProcessed"`
	MaxDistance       float64  `json:"maxDistance,omitempty"`
	// Left is the maps the target could not keep; see sceneuvsets.ToFirst.
	Left []sceneuvsets.Left `json:"-"`
}

// ParseTransferAttrs parses a comma-separated list of transfer attribute names
// (normals, uv, colors, skin), deduplicating while preserving order.
func ParseTransferAttrs(s string) ([]TransferAttr, error) {
	if strings.TrimSpace(s) == "" {
		return nil, errors.New("at least one attribute (normals, uv, colors, skin) is required")
	}
	seen := make(map[TransferAttr]bool, 4)
	var out []TransferAttr
	for raw := range strings.SplitSeq(s, ",") {
		name := TransferAttr(strings.ToLower(strings.TrimSpace(raw)))
		switch name {
		case TransferNormals, TransferUV, TransferColors, TransferSkin:
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		default:
			return nil, fmt.Errorf("unknown transfer attribute %q (want normals, uv, colors or skin)", strings.TrimSpace(raw))
		}
	}
	if len(out) == 0 {
		return nil, errors.New("at least one attribute (normals, uv, colors, skin) is required")
	}
	return out, nil
}

type transferSource struct {
	Bvh          *scenecore7.SurfaceBVH `json:"-" yaml:"-" xml:"-"`
	Tris         [][3][3]float64
	Normals      [][3][3]float64  `json:"-" yaml:"-" xml:"-"`
	Uvs          [][3]math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Colors       [][3]math3d.Vec4
	HasUV        []bool `json:"-" yaml:"-" xml:"-"`
	HasColor     []bool `json:"-" yaml:"-" xml:"-"`
	AllHaveUV    bool   `json:"-" yaml:"-" xml:"-"`
	AllHaveColor bool
}

func BuildTransferSource(source *scenemodel.Built, wantUV, wantColors bool) (*transferSource, error) {
	ts := &transferSource{
		AllHaveUV:    true,
		AllHaveColor: true,
	}
	anyUV := false
	anyColor := false

	for _, d := range source.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		flip := scenecore1.Mat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Mesh
			n := len(m.Positions)
			if n < 3 {
				continue
			}

			wPos := make([][3]float64, n)
			for i, pos := range m.Positions {
				w := wm.TransformPoint(pos)
				wPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}

			var wNorm [][3]float64
			if len(m.Normals) == n {
				wNorm = make([][3]float64, n)
				for i, nrm := range m.Normals {
					wn := normalMat.MulVec3(nrm)
					if wn.LenSq() > 1e-12 {
						wn = wn.Norm()
					} else {
						wn = math3d.Vec3{Y: 1}
					}
					wNorm[i] = [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}
				}
			}

			partHasUV := len(m.UVs) == n
			partColors, partHasColor := ReadPartLinearColors(p, &m)

			scenecore2.ForEachTriangle(m, func(i0, i1, i2 int) {
				if flip {
					i1, i2 = i2, i1
				}
				p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
				ts.Tris = append(ts.Tris, [3][3]float64{p0, p1, p2})

				if wNorm != nil {
					ts.Normals = append(ts.Normals, [3][3]float64{wNorm[i0], wNorm[i1], wNorm[i2]})
				} else {
					fn := scenecore2.UnitVec3(scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0)))
					ts.Normals = append(ts.Normals, [3][3]float64{fn, fn, fn})
				}

				if wantUV {
					ts.HasUV = append(ts.HasUV, partHasUV)
					if partHasUV {
						anyUV = true
						ts.Uvs = append(ts.Uvs, [3]math3d.Vec2{m.UVs[i0], m.UVs[i1], m.UVs[i2]})
					} else {
						ts.AllHaveUV = false
						ts.Uvs = append(ts.Uvs, [3]math3d.Vec2{})
					}
				}
				if wantColors {
					ts.HasColor = append(ts.HasColor, partHasColor)
					if partHasColor {
						anyColor = true
						ts.Colors = append(ts.Colors, [3]math3d.Vec4{partColors[i0], partColors[i1], partColors[i2]})
					} else {
						ts.AllHaveColor = false
						ts.Colors = append(ts.Colors, [3]math3d.Vec4{})
					}
				}
			})
		}
	}

	if len(ts.Tris) == 0 {
		return nil, errors.New("transfer: source mesh has no visible triangles")
	}
	if wantUV && !anyUV {
		return nil, errors.New("transfer: source mesh has no UVs")
	}
	if wantColors && !anyColor {
		return nil, errors.New("transfer: source mesh has no vertex colors")
	}
	ts.Bvh = scenecore8.NewSurfaceBVH(ts.Tris)
	return ts, nil
}

func BlendNormal(oldN, newN math3d.Vec3, mix float32, hadOld bool) math3d.Vec3 {
	if mix >= 1 || !hadOld || oldN.LenSq() <= 1e-12 {
		return newN
	}
	if mix <= 0 {
		return oldN
	}
	inv := 1 - mix
	b := math3d.Vec3{
		X: oldN.X*inv + newN.X*mix,
		Y: oldN.Y*inv + newN.Y*mix,
		Z: oldN.Z*inv + newN.Z*mix,
	}
	if b.LenSq() <= 1e-12 {
		return newN
	}
	return b.Norm()
}

func ReadPartLinearColors(p *scenemodel.Part, m *render3d.Mesh) ([]math3d.Vec4, bool) {
	n := len(m.Positions)
	if len(p.VertexColors) == n {
		return p.VertexColors, true
	}
	if len(m.LinearColors) == n {
		return m.LinearColors, true
	}
	if len(m.Colors) == n {
		out := make([]math3d.Vec4, n)
		for i, c := range m.Colors {
			out[i] = UnpackLinearColor(c)
		}
		return out, true
	}
	return nil, false
}

func ExtractOrInitLinearColors(p *scenemodel.Part, m *render3d.Mesh) []math3d.Vec4 {
	n := len(m.Positions)
	if existing, ok := ReadPartLinearColors(p, m); ok {
		out := make([]math3d.Vec4, n)
		copy(out, existing)
		return out
	}
	out := make([]math3d.Vec4, n)
	for i := range out {
		out[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	return out
}

func UnpackLinearColor(c core.Color) math3d.Vec4 {
	return math3d.Vec4{
		X: float32((c>>24)&0xFF) / 255.0,
		Y: float32((c>>16)&0xFF) / 255.0,
		Z: float32((c>>8)&0xFF) / 255.0,
		W: float32(c&0xFF) / 255.0,
	}
}

func PackLinearColor(v math3d.Vec4) core.Color {
	clampByte := func(x float32) core.Color {
		b := math.Round(float64(x) * 255.0)
		b = min(max(b, 0), 255)
		return core.Color(b)
	}
	return (clampByte(v.X) << 24) | (clampByte(v.Y) << 16) | (clampByte(v.Z) << 8) | clampByte(v.W)
}
