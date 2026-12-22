package scenemesh

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
)

// vertexExtras carries per-vertex attributes that live on scenemodel.Part rather than on render3d.Mesh, so a modifier that rebuilds vertices keeps them aligned with the positions. A slice whose length differs from the position count is treated as absent.
type VertexExtras struct {
	Colors []math3d.Vec4 // Part.VertexColors: linear RGBA, as loaded from glTF COLOR_0
}

// lerpColor interpolates each 8-bit channel of the packed 0xRRGGBBAA colours a and b by f, rounding to nearest, the byte-space convention upstream render3d uses when it interpolates Mesh.Colors.
func lerpColor(a, b core.Color, f float32) core.Color {
	var out core.Color
	for shift := 0; shift < 32; shift += 8 {
		ca, cb := float64((a>>shift)&0xFF), float64((b>>shift)&0xFF)
		v := math.Round(ca + (cb-ca)*float64(f))
		v = min(max(v, 0), 255)
		out |= core.Color(v) << shift
	}
	return out
}

// lerpVec4 interpolates a and b component-wise by f.
func LerpVec4(a, b math3d.Vec4, f float32) math3d.Vec4 {
	return math3d.Vec4{X: a.X + (b.X-a.X)*f, Y: a.Y + (b.Y-a.Y)*f, Z: a.Z + (b.Z-a.Z)*f, W: a.W + (b.W-a.W)*f}
}

// subdivideWithExtras returns m.Subdivide(levels) and ex carried onto it through Mesh.LinearColors, which upstream interpolates linearly within each input triangle in floating point and keeps apart at colour seams like any other attribute. The result's LinearColors are kept only when m had its own.
func SubdivideWithExtras(m render3d.Mesh, levels int, ex VertexExtras) (render3d.Mesh, VertexExtras, error) {
	in, carry := withLinearColors(m, ex)
	sm, err := in.Subdivide(levels)
	if err != nil {
		return render3d.Mesh{}, VertexExtras{}, err
	}
	return takeLinearColors(m, sm, carry)
}

// withLinearColors returns m with ex's colours as its Mesh.LinearColors, so an upstream mesh operation carries them, and whether it set them.
func withLinearColors(m render3d.Mesh, ex VertexExtras) (render3d.Mesh, bool) {
	if n := len(m.Positions); n == 0 || len(ex.Colors) != n {
		return m, false
	}
	m.LinearColors = ex.Colors
	return m, true
}

// takeLinearColors returns res, the result of an upstream operation on src, with the colours withLinearColors carried through it moved back out into vertexExtras; res keeps its LinearColors only when src had its own.
func takeLinearColors(src, res render3d.Mesh, carried bool) (render3d.Mesh, VertexExtras, error) {
	if !carried {
		return res, VertexExtras{}, nil
	}
	ex := VertexExtras{Colors: res.LinearColors}
	if len(src.LinearColors) == 0 {
		res.LinearColors = nil
	}
	return res, ex, nil
}

// SimplifyWithExtras returns render3d.SimplifyMesh(m, opts) and ex carried onto it through Mesh.LinearColors, which upstream interpolates along each collapsed edge and keeps apart at colour seams.
func SimplifyWithExtras(m render3d.Mesh, opts render3d.SimplifyOptions, ex VertexExtras) (render3d.Mesh, VertexExtras, error) {
	return SimplifyWithExtrasFunc(render3d.SimplifyMesh, m, opts, ex)
}

// SimplifyFunc decimates a mesh as render3d.SimplifyMesh does, interpolating Mesh.LinearColors along each collapsed edge.
type SimplifyFunc func(m render3d.Mesh, opts render3d.SimplifyOptions) (render3d.Mesh, error)

// SimplifyWithExtrasFunc is SimplifyWithExtras with simplify in place of render3d.SimplifyMesh.
func SimplifyWithExtrasFunc(simplify SimplifyFunc, m render3d.Mesh, opts render3d.SimplifyOptions, ex VertexExtras) (render3d.Mesh, VertexExtras, error) {
	in, carry := withLinearColors(m, ex)
	sm, err := simplify(in, opts)
	if err != nil {
		return render3d.Mesh{}, VertexExtras{}, err
	}
	return takeLinearColors(m, sm, carry)
}
