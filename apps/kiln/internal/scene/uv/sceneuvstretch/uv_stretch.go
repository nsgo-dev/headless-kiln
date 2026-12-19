package sceneuvstretch

import (
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// UVTriangleStretch holds Blender-style UV distortion metrics for one triangle.
type UVTriangleStretch struct {
	// AreaStretch is the normalized UV/3D area ratio deviation relative to the object mean, in [0, 1] (0 = uniform, 1 = collapsed/extreme).
	AreaStretch float64
	// AngleDistortion is the normalized interior corner angle deviation between 3D and UV space, in [0, 1] (0 = conformal, 1 = extreme shear/collapsed).
	AngleDistortion float64
	// Combined is max(AreaStretch, AngleDistortion) in [0, 1], used for stretch heatmap coloring.
	Combined float64
	Area3D   float64
	AreaUV   float64
}

// UVMeshStretch holds object- or mesh-level Blender-style UV stretch metrics and per-triangle values.
type UVMeshStretch struct {
	AreaStretch     float64
	AngleDistortion float64
	TotalArea3D     float64
	TotalAreaUV     float64
	Triangles       []UVTriangleStretch
}

type UvStretchTri struct {
	P0, P1, P2 [3]float64 `json:"-" yaml:"-" xml:"-"`
	U0, U1, U2 [2]float64 `json:"-" yaml:"-" xml:"-"`
	HasUV      bool
}

// ComputeMeshUVStretch computes Blender-style area stretch and angle distortion for m positioned by world.
func ComputeMeshUVStretch(m render3d.Mesh, world math3d.Mat4) UVMeshStretch {
	if world == (math3d.Mat4{}) {
		world = math3d.Mat4Identity()
	}
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	hasUV := len(m.UVs) == len(m.Positions)
	tris := make([]UvStretchTri, 0, triCount)
	for ti := range triCount {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
		} else {
			i0, i1, i2 = ti*3, ti*3+1, ti*3+2
		}
		if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
			continue
		}
		w0 := world.TransformPoint(m.Positions[i0])
		w1 := world.TransformPoint(m.Positions[i1])
		w2 := world.TransformPoint(m.Positions[i2])
		t := UvStretchTri{
			P0:    [3]float64{float64(w0.X), float64(w0.Y), float64(w0.Z)},
			P1:    [3]float64{float64(w1.X), float64(w1.Y), float64(w1.Z)},
			P2:    [3]float64{float64(w2.X), float64(w2.Y), float64(w2.Z)},
			HasUV: hasUV,
		}
		if hasUV {
			t.U0 = [2]float64{float64(m.UVs[i0].X), float64(m.UVs[i0].Y)}
			t.U1 = [2]float64{float64(m.UVs[i1].X), float64(m.UVs[i1].Y)}
			t.U2 = [2]float64{float64(m.UVs[i2].X), float64(m.UVs[i2].Y)}
		}
		tris = append(tris, t)
	}
	return ComputeUVStretch(tris)
}

func ComputeUVStretch(tris []UvStretchTri) UVMeshStretch {
	out := UVMeshStretch{
		Triangles: make([]UVTriangleStretch, len(tris)),
	}
	var total3D, totalUV float64
	for i, t := range tris {
		e01 := scenecore3.Sub3(t.P1, t.P0)
		e02 := scenecore3.Sub3(t.P2, t.P0)
		a3d := 0.5 * scenesculpt.Norm3(scenecore3.Cross3(e01, e02))
		var auv float64
		if t.HasUV {
			auv = 0.5 * math.Abs((t.U1[0]-t.U0[0])*(t.U2[1]-t.U0[1])-(t.U1[1]-t.U0[1])*(t.U2[0]-t.U0[0]))
		}
		out.Triangles[i].Area3D = a3d
		out.Triangles[i].AreaUV = auv
		if a3d > 1e-18 {
			total3D += a3d
			if t.HasUV {
				totalUV += auv
			}
		}
	}
	out.TotalArea3D = total3D
	out.TotalAreaUV = totalUV
	if total3D <= 1e-18 {
		return out
	}

	var sumArea, sumAngle, weight3D float64
	for i, t := range tris {
		st := &out.Triangles[i]
		if st.Area3D <= 1e-18 || !t.HasUV {
			continue
		}
		// Blender-style Area Stretch: 1 - min(ratio, 1/ratio) where ratio = (areaUV/totalUV) / (area3D/total3D).
		if totalUV <= 1e-18 || st.AreaUV <= 1e-18 {
			st.AreaStretch = 1.0
		} else {
			ratio := (st.AreaUV / totalUV) / (st.Area3D / total3D)
			if ratio > 1.0 {
				ratio = 1.0 / ratio
			}
			st.AreaStretch = UvClamp01(1.0 - ratio)
		}

		// Blender-style Angle Distortion: sum of |angle3D - angleUV| across the 3 corners, normalized by pi.
		if st.AreaUV <= 1e-18 {
			st.AngleDistortion = 1.0
		} else {
			a3 := TriAngles3D(t.P0, t.P1, t.P2)
			a2 := triAngles2D(t.U0, t.U1, t.U2)
			diff := math.Abs(a3[0]-a2[0]) + math.Abs(a3[1]-a2[1]) + math.Abs(a3[2]-a2[2])
			st.AngleDistortion = UvClamp01(diff / math.Pi)
		}
		st.Combined = max(st.AreaStretch, st.AngleDistortion)

		sumArea += st.AreaStretch * st.Area3D
		sumAngle += st.AngleDistortion * st.Area3D
		weight3D += st.Area3D
	}
	if weight3D > 1e-18 {
		out.AreaStretch = sumArea / weight3D
		out.AngleDistortion = sumAngle / weight3D
	}
	return out
}

func TriAngles3D(p0, p1, p2 [3]float64) [3]float64 {
	return [3]float64{
		cornerAngle3D(p1, p0, p2),
		cornerAngle3D(p0, p1, p2),
		cornerAngle3D(p0, p2, p1),
	}
}

func cornerAngle3D(a, v, b [3]float64) float64 {
	u := scenecore3.Sub3(a, v)
	w := scenecore3.Sub3(b, v)
	lu, lw := scenesculpt.Norm3(u), scenesculpt.Norm3(w)
	if lu <= 1e-18 || lw <= 1e-18 {
		return 0
	}
	c := (u[0]*w[0] + u[1]*w[1] + u[2]*w[2]) / (lu * lw)
	return math.Acos(max(-1.0, min(1.0, c)))
}

func triAngles2D(p0, p1, p2 [2]float64) [3]float64 {
	return [3]float64{
		cornerAngle2D(p1, p0, p2),
		cornerAngle2D(p0, p1, p2),
		cornerAngle2D(p0, p2, p1),
	}
}

func cornerAngle2D(a, v, b [2]float64) float64 {
	ux, uy := a[0]-v[0], a[1]-v[1]
	wx, wy := b[0]-v[0], b[1]-v[1]
	lu, lw := math.Hypot(ux, uy), math.Hypot(wx, wy)
	if lu <= 1e-18 || lw <= 1e-18 {
		return 0
	}
	c := (ux*wx + uy*wy) / (lu * lw)
	return math.Acos(max(-1.0, min(1.0, c)))
}

func UvClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// StretchHeatmapColor maps a normalized stretch value t in [0, 1] onto Blender's UV stretch ramp:
// blue (low stretch) -> cyan -> green -> yellow -> red (high stretch).
func StretchHeatmapColor(t float64) color.RGBA {
	t = UvClamp01(t)
	stops := [5][3]float64{
		{24, 72, 224},  // 0.00 blue
		{24, 200, 224}, // 0.25 cyan
		{40, 210, 88},  // 0.50 green
		{240, 210, 32}, // 0.75 yellow
		{232, 42, 42},  // 1.00 red
	}
	scaled := t * 4.0
	idx := int(math.Floor(scaled))
	if idx >= 4 {
		return color.RGBA{R: uint8(stops[4][0]), G: uint8(stops[4][1]), B: uint8(stops[4][2]), A: 255}
	}
	f := scaled - float64(idx)
	r := stops[idx][0] + (stops[idx+1][0]-stops[idx][0])*f
	g := stops[idx][1] + (stops[idx+1][1]-stops[idx][1])*f
	b := stops[idx][2] + (stops[idx+1][2]-stops[idx][2])*f
	return color.RGBA{
		R: uint8(math.Round(r)),
		G: uint8(math.Round(g)),
		B: uint8(math.Round(b)),
		A: 255,
	}
}
