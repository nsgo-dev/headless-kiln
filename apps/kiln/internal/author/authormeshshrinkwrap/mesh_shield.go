package authormeshshrinkwrap

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mshlDefaultStyle     = "heater"
	mshlDefaultCurvature = 0.12
	mshlDefaultThickness = 0.04
	mshlDefaultFaceColor = "#2b4a78"
	mshlDefaultRimColor  = "#b8bec6"
	mshlDefaultGripColor = "#4a301e"

	mshlMinCurvature = 0.0
	mshlMaxCurvature = 0.5
	mshlRoundSides   = 24
	mshlRadialRings  = 6
)

// MeshShieldOptions configures BuildMeshShield and WriteMeshShieldGLB.
type MeshShieldOptions struct {
	Style     string
	Width     float64
	Height    float64
	Curvature float64
	Thickness float64
	FaceColor string
	RimColor  string
	GripColor string
}

// DefaultMeshShieldOptions returns the default RPG shield generator options.
// Width and Height default to 0 so each style resolves its own canonical dimensions.
func DefaultMeshShieldOptions() MeshShieldOptions {
	return MeshShieldOptions{
		Style:     mshlDefaultStyle,
		Width:     0,
		Height:    0,
		Curvature: mshlDefaultCurvature,
		Thickness: mshlDefaultThickness,
		FaceColor: mshlDefaultFaceColor,
		RimColor:  mshlDefaultRimColor,
		GripColor: mshlDefaultGripColor,
	}
}

// MeshShieldReport summarizes a BuildMeshShield or WriteMeshShieldGLB run.
type MeshShieldReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Curvature float64    `json:"curvature"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mshlNormalizedOpts struct {
	style     string
	width     float64
	height    float64
	curvature float64
	thickness float64
	faceColor [3]float64
	rimColor  [3]float64
	gripColor [3]float64
}

func mshlDefaultDimensions(style string) (float64, float64) {
	switch style {
	case "round":
		return 0.7, 0.7
	case "tower":
		return 0.65, 1.2
	case "scifi":
		return 0.75, 0.9
	case "kite":
		return 0.6, 0.8
	default: // heater
		return 0.6, 0.8
	}
}

func mshlNormalizeOptions(opts MeshShieldOptions) (mshlNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mshlDefaultStyle
	}
	switch style {
	case "heater", "round", "kite", "tower", "scifi":
	default:
		return mshlNormalizedOpts{}, fmt.Errorf("gen mesh shield: unsupported style %q (want heater, round, kite, tower, or scifi)", opts.Style)
	}

	defW, defH := mshlDefaultDimensions(style)
	width := opts.Width
	if !mshlIsFinite(width) || width < 0 {
		return mshlNormalizedOpts{}, fmt.Errorf("gen mesh shield: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = defW
	}
	height := opts.Height
	if !mshlIsFinite(height) || height < 0 {
		return mshlNormalizedOpts{}, fmt.Errorf("gen mesh shield: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = defH
	}

	if !mshlIsFinite(opts.Curvature) || opts.Curvature < mshlMinCurvature || opts.Curvature > mshlMaxCurvature {
		return mshlNormalizedOpts{}, fmt.Errorf("gen mesh shield: curvature must be in [%g, %g], got %v", mshlMinCurvature, mshlMaxCurvature, opts.Curvature)
	}
	if !mshlIsFinite(opts.Thickness) || opts.Thickness <= 0 {
		return mshlNormalizedOpts{}, fmt.Errorf("gen mesh shield: thickness must be finite and > 0, got %v", opts.Thickness)
	}

	faceHex := strings.TrimSpace(opts.FaceColor)
	if faceHex == "" {
		faceHex = mshlDefaultFaceColor
	}
	faceColor, err := mshlParseHexRGBLinear(faceHex)
	if err != nil {
		return mshlNormalizedOpts{}, diag.Usagef("-face-color: %v", err)
	}

	rimHex := strings.TrimSpace(opts.RimColor)
	if rimHex == "" {
		rimHex = mshlDefaultRimColor
	}
	rimColor, err := mshlParseHexRGBLinear(rimHex)
	if err != nil {
		return mshlNormalizedOpts{}, diag.Usagef("-rim-color: %v", err)
	}

	gripHex := strings.TrimSpace(opts.GripColor)
	if gripHex == "" {
		gripHex = mshlDefaultGripColor
	}
	gripColor, err := mshlParseHexRGBLinear(gripHex)
	if err != nil {
		return mshlNormalizedOpts{}, diag.Usagef("-grip-color: %v", err)
	}

	return mshlNormalizedOpts{
		style:     style,
		width:     width,
		height:    height,
		curvature: opts.Curvature,
		thickness: opts.Thickness,
		faceColor: faceColor,
		rimColor:  rimColor,
		gripColor: gripColor,
	}, nil
}

type mshlVec2 struct {
	x, y float64
}

type mshlMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mshlMeshBuf) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mshlNormalize3(nx, ny, nz)
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mshlMeshBuf) AddTri(a, c, d uint32) {
	b.indices = append(b.indices, a, c, d)
}

func (b *mshlMeshBuf) AddQuad(a, c, d, e uint32) {
	b.indices = append(b.indices, a, c, d, a, d, e)
}

func (b *mshlMeshBuf) toRenderMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

// mshlBowZ returns the horizontal cylindrical bow offset along +Z for x in [-W/2, +W/2].
// The center (x=0) bows forward to +0.5*curvature and outer edges (x=+-W/2) sweep back to -0.5*curvature.
func mshlBowZ(x, width, curvature float64) float64 {
	if curvature == 0 || width <= 0 {
		return 0
	}
	nx := x / (width * 0.5)
	return curvature * (0.5 - nx*nx)
}

// mshlBowFrontNormal returns the unit outward front (+Z) normal of the bowed surface at x.
func mshlBowFrontNormal(x, width, curvature float64) (float64, float64, float64) {
	if curvature == 0 || width <= 0 {
		return 0, 0, 1
	}
	halfW := width * 0.5
	dbowDx := -2.0 * curvature * x / (halfW * halfW)
	return mshlNormalize3(-dbowDx, 0, 1)
}

// mshlContour returns a closed CCW 2D silhouette loop spanning [-W/2, +W/2] x [-H/2, +H/2].
func mshlContour(style string, w, h float64) []mshlVec2 {
	hw := w * 0.5
	hh := h * 0.5
	switch style {
	case "round":
		pts := make([]mshlVec2, mshlRoundSides)
		for i := 0; i < mshlRoundSides; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(mshlRoundSides)
			pts[i] = mshlVec2{x: hw * math.Cos(a), y: hh * math.Sin(a)}
		}
		return pts

	case "heater":
		// Flat top edge (right to left), then left tapering curve to bottom point, then right curve up.
		var pts []mshlVec2
		topSegs := 6
		for i := 0; i < topSegs; i++ {
			t := float64(i) / float64(topSegs)
			pts = append(pts, mshlVec2{x: hw * (1.0 - 2.0*t), y: hh})
		}
		sideSegs := 8
		for i := 0; i < sideSegs; i++ {
			t := float64(i) / float64(sideSegs)
			y := hh * (1.0 - 2.0*t)
			// Stay full width near top, then taper smoothly to 0 at bottom tip.
			xFrac := 1.0 - math.Pow(t, 2.2)
			pts = append(pts, mshlVec2{x: -hw * xFrac, y: y})
		}
		// Bottom tip at exact (0, -hh).
		pts = append(pts, mshlVec2{x: 0, y: -hh})
		for i := 1; i < sideSegs; i++ {
			t := float64(sideSegs-i) / float64(sideSegs)
			y := hh * (1.0 - 2.0*t)
			xFrac := 1.0 - math.Pow(t, 2.2)
			pts = append(pts, mshlVec2{x: hw * xFrac, y: y})
		}
		return pts

	case "kite":
		// Arched semicircular top from y=+0.22*h to +hh, then long teardrop taper to (0, -hh).
		var pts []mshlVec2
		shoulderY := hh * 0.44
		archH := hh - shoulderY
		archSegs := 12
		for i := 0; i <= archSegs; i++ {
			a := math.Pi * float64(i) / float64(archSegs)
			pts = append(pts, mshlVec2{
				x: hw * math.Cos(a),
				y: shoulderY + archH*math.Sin(a),
			})
		}
		taperSegs := 8
		for i := 1; i < taperSegs; i++ {
			t := float64(i) / float64(taperSegs)
			y := shoulderY + (-hh-shoulderY)*t
			xFrac := math.Pow(1.0-t, 0.85)
			pts = append(pts, mshlVec2{x: -hw * xFrac, y: y})
		}
		pts = append(pts, mshlVec2{x: 0, y: -hh})
		for i := 1; i < taperSegs; i++ {
			t := float64(taperSegs-i) / float64(taperSegs)
			y := shoulderY + (-hh-shoulderY)*t
			xFrac := math.Pow(1.0-t, 0.85)
			pts = append(pts, mshlVec2{x: hw * xFrac, y: y})
		}
		return pts

	case "tower":
		// Subdivided rectangle spanning exact [-hw, hw] x [-hh, hh].
		var pts []mshlVec2
		xSegs := 8
		ySegs := 6
		// Top edge: right -> left
		for i := 0; i < xSegs; i++ {
			t := float64(i) / float64(xSegs)
			pts = append(pts, mshlVec2{x: hw * (1.0 - 2.0*t), y: hh})
		}
		// Left edge: top -> bottom
		for i := 0; i < ySegs; i++ {
			t := float64(i) / float64(ySegs)
			pts = append(pts, mshlVec2{x: -hw, y: hh * (1.0 - 2.0*t)})
		}
		// Bottom edge: left -> right
		for i := 0; i < xSegs; i++ {
			t := float64(i) / float64(xSegs)
			pts = append(pts, mshlVec2{x: hw * (-1.0 + 2.0*t), y: -hh})
		}
		// Right edge: bottom -> top
		for i := 0; i < ySegs; i++ {
			t := float64(i) / float64(ySegs)
			pts = append(pts, mshlVec2{x: hw, y: hh * (-1.0 + 2.0*t)})
		}
		return pts

	case "scifi":
		// Tactical hexagonal riot shield with flat top/bottom and angled flanks.
		corners := []mshlVec2{
			{x: hw * 0.56, y: hh},
			{x: -hw * 0.56, y: hh},
			{x: -hw, y: hh * 0.22},
			{x: -hw, y: -hh * 0.22},
			{x: -hw * 0.56, y: -hh},
			{x: hw * 0.56, y: -hh},
			{x: hw, y: -hh * 0.22},
			{x: hw, y: hh * 0.22},
		}
		// Subdivide each edge for smooth horizontal bow curvature.
		const edgeSub = 3
		pts := make([]mshlVec2, 0, len(corners)*edgeSub)
		for i := range corners {
			a := corners[i]
			b := corners[(i+1)%len(corners)]
			for s := 0; s < edgeSub; s++ {
				t := float64(s) / float64(edgeSub)
				pts = append(pts, mshlVec2{
					x: a.x + (b.x-a.x)*t,
					y: a.y + (b.y-a.y)*t,
				})
			}
		}
		return pts

	default:
		return mshlContour("heater", w, h)
	}
}

func mshlBuildFace(buf *mshlMeshBuf, contour []mshlVec2, innerScale float64, cfg mshlNormalizedOpts, zHalf float64) {
	n := len(contour)
	rings := mshlRadialRings
	innerW := cfg.width * innerScale
	innerH := cfg.height * innerScale

	uvFor := func(x, y float64) (float64, float64) {
		u := mshlClamp01((x + innerW*0.5) / innerW)
		v := mshlClamp01((innerH*0.5 - y) / innerH)
		return u, v
	}

	// Front face (+Z) with clean [0, 1]^2 heraldry UVs.
	fnx0, fny0, fnz0 := mshlBowFrontNormal(0, cfg.width, cfg.curvature)
	u0, v0 := uvFor(0, 0)
	frontCenter := buf.AddVertex(0, 0, mshlBowZ(0, cfg.width, cfg.curvature)+zHalf, fnx0, fny0, fnz0, u0, v0)

	frontRings := make([][]uint32, rings)
	for r := 1; r <= rings; r++ {
		s := innerScale * float64(r) / float64(rings)
		ring := make([]uint32, n)
		for i, p := range contour {
			x := p.x * s
			y := p.y * s
			z := mshlBowZ(x, cfg.width, cfg.curvature) + zHalf
			nx, ny, nz := mshlBowFrontNormal(x, cfg.width, cfg.curvature)
			u, v := uvFor(x, y)
			ring[i] = buf.AddVertex(x, y, z, nx, ny, nz, u, v)
		}
		frontRings[r-1] = ring
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		buf.AddTri(frontCenter, frontRings[0][i], frontRings[0][j])
	}
	for r := 1; r < rings; r++ {
		prev := frontRings[r-1]
		curr := frontRings[r]
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			buf.AddQuad(prev[i], curr[i], curr[j], prev[j])
		}
	}

	// Back face (-Z) with reversed winding and outward -Z normals.
	backCenter := buf.AddVertex(0, 0, mshlBowZ(0, cfg.width, cfg.curvature)-zHalf, -fnx0, -fny0, -fnz0, 1.0-u0, v0)
	backRings := make([][]uint32, rings)
	for r := 1; r <= rings; r++ {
		s := innerScale * float64(r) / float64(rings)
		ring := make([]uint32, n)
		for i, p := range contour {
			x := p.x * s
			y := p.y * s
			z := mshlBowZ(x, cfg.width, cfg.curvature) - zHalf
			nx, ny, nz := mshlBowFrontNormal(x, cfg.width, cfg.curvature)
			u, v := uvFor(x, y)
			ring[i] = buf.AddVertex(x, y, z, -nx, -ny, -nz, 1.0-u, v)
		}
		backRings[r-1] = ring
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		buf.AddTri(backCenter, backRings[0][j], backRings[0][i])
	}
	for r := 1; r < rings; r++ {
		prev := backRings[r-1]
		curr := backRings[r]
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			buf.AddQuad(prev[i], prev[j], curr[j], curr[i])
		}
	}
}

func mshlBuildRim(buf *mshlMeshBuf, contour []mshlVec2, innerScale float64, cfg mshlNormalizedOpts, zFaceHalf, rimRaise float64) {
	n := len(contour)
	zFrontRim := zFaceHalf + rimRaise
	zBackRim := -zFaceHalf - rimRaise*0.4

	uvFor := func(x, y float64) (float64, float64) {
		u := mshlClamp01((x + cfg.width*0.5) / cfg.width)
		v := mshlClamp01((cfg.height*0.5 - y) / cfg.height)
		return u, v
	}

	// 1. Front rim face (between innerScale and 1.0 at zFrontRim).
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		pi, pj := contour[i], contour[j]
		ixi, iyi := pi.x*innerScale, pi.y*innerScale
		ixj, iyj := pj.x*innerScale, pj.y*innerScale

		nxi, nyi, nzi := mshlBowFrontNormal(ixi, cfg.width, cfg.curvature)
		nxj, nyj, nzj := mshlBowFrontNormal(ixj, cfg.width, cfg.curvature)
		oxni, oyni, ozni := mshlBowFrontNormal(pi.x, cfg.width, cfg.curvature)
		oxnj, oynj, oznj := mshlBowFrontNormal(pj.x, cfg.width, cfg.curvature)

		ui0, vi0 := uvFor(ixi, iyi)
		uj0, vj0 := uvFor(ixj, iyj)
		ui1, vi1 := uvFor(pi.x, pi.y)
		uj1, vj1 := uvFor(pj.x, pj.y)

		v0 := buf.AddVertex(ixi, iyi, mshlBowZ(ixi, cfg.width, cfg.curvature)+zFrontRim, nxi, nyi, nzi, ui0, vi0)
		v1 := buf.AddVertex(pi.x, pi.y, mshlBowZ(pi.x, cfg.width, cfg.curvature)+zFrontRim, oxni, oyni, ozni, ui1, vi1)
		v2 := buf.AddVertex(pj.x, pj.y, mshlBowZ(pj.x, cfg.width, cfg.curvature)+zFrontRim, oxnj, oynj, oznj, uj1, vj1)
		v3 := buf.AddVertex(ixj, iyj, mshlBowZ(ixj, cfg.width, cfg.curvature)+zFrontRim, nxj, nyj, nzj, uj0, vj0)
		buf.AddQuad(v0, v1, v2, v3)
	}

	// 2. Back rim face (between innerScale and 1.0 at zBackRim).
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		pi, pj := contour[i], contour[j]
		ixi, iyi := pi.x*innerScale, pi.y*innerScale
		ixj, iyj := pj.x*innerScale, pj.y*innerScale

		nxi, nyi, nzi := mshlBowFrontNormal(ixi, cfg.width, cfg.curvature)
		nxj, nyj, nzj := mshlBowFrontNormal(ixj, cfg.width, cfg.curvature)
		oxni, oyni, ozni := mshlBowFrontNormal(pi.x, cfg.width, cfg.curvature)
		oxnj, oynj, oznj := mshlBowFrontNormal(pj.x, cfg.width, cfg.curvature)

		ui0, vi0 := uvFor(ixi, iyi)
		uj0, vj0 := uvFor(ixj, iyj)
		ui1, vi1 := uvFor(pi.x, pi.y)
		uj1, vj1 := uvFor(pj.x, pj.y)

		v0 := buf.AddVertex(ixi, iyi, mshlBowZ(ixi, cfg.width, cfg.curvature)+zBackRim, -nxi, -nyi, -nzi, ui0, vi0)
		v1 := buf.AddVertex(ixj, iyj, mshlBowZ(ixj, cfg.width, cfg.curvature)+zBackRim, -nxj, -nyj, -nzj, uj0, vj0)
		v2 := buf.AddVertex(pj.x, pj.y, mshlBowZ(pj.x, cfg.width, cfg.curvature)+zBackRim, -oxnj, -oynj, -oznj, uj1, vj1)
		v3 := buf.AddVertex(pi.x, pi.y, mshlBowZ(pi.x, cfg.width, cfg.curvature)+zBackRim, -oxni, -oyni, -ozni, ui1, vi1)
		buf.AddQuad(v0, v1, v2, v3)
	}

	// 3. Outer perimeter wall (from zBackRim to zFrontRim along contour).
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		pi, pj := contour[i], contour[j]
		ex, ey := pj.x-pi.x, pj.y-pi.y
		// Outward normal for CCW loop is (ey, -ex, 0).
		nx, ny, nz := mshlNormalize3(ey, -ex, 0)
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)

		zi := mshlBowZ(pi.x, cfg.width, cfg.curvature)
		zj := mshlBowZ(pj.x, cfg.width, cfg.curvature)
		v0 := buf.AddVertex(pi.x, pi.y, zi+zBackRim, nx, ny, nz, u0, 0)
		v1 := buf.AddVertex(pj.x, pj.y, zj+zBackRim, nx, ny, nz, u1, 0)
		v2 := buf.AddVertex(pj.x, pj.y, zj+zFrontRim, nx, ny, nz, u1, 1)
		v3 := buf.AddVertex(pi.x, pi.y, zi+zFrontRim, nx, ny, nz, u0, 1)
		buf.AddQuad(v0, v1, v2, v3)
	}

	// 4. Inner front step wall (from zFaceHalf to zFrontRim facing inward).
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		pi, pj := contour[i], contour[j]
		ixi, iyi := pi.x*innerScale, pi.y*innerScale
		ixj, iyj := pj.x*innerScale, pj.y*innerScale
		ex, ey := ixj-ixi, iyj-iyi
		nx, ny, nz := mshlNormalize3(-ey, ex, 0)
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)

		zi := mshlBowZ(ixi, cfg.width, cfg.curvature)
		zj := mshlBowZ(ixj, cfg.width, cfg.curvature)
		v0 := buf.AddVertex(ixi, iyi, zi+zFaceHalf, nx, ny, nz, u0, 0)
		v1 := buf.AddVertex(ixi, iyi, zi+zFrontRim, nx, ny, nz, u0, 1)
		v2 := buf.AddVertex(ixj, iyj, zj+zFrontRim, nx, ny, nz, u1, 1)
		v3 := buf.AddVertex(ixj, iyj, zj+zFaceHalf, nx, ny, nz, u1, 0)
		buf.AddQuad(v0, v1, v2, v3)
	}

	// 5. Inner back step wall (from zBackRim to -zFaceHalf facing inward).
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		pi, pj := contour[i], contour[j]
		ixi, iyi := pi.x*innerScale, pi.y*innerScale
		ixj, iyj := pj.x*innerScale, pj.y*innerScale
		ex, ey := ixj-ixi, iyj-iyi
		nx, ny, nz := mshlNormalize3(-ey, ex, 0)
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)

		zi := mshlBowZ(ixi, cfg.width, cfg.curvature)
		zj := mshlBowZ(ixj, cfg.width, cfg.curvature)
		v0 := buf.AddVertex(ixi, iyi, zi+zBackRim, nx, ny, nz, u0, 0)
		v1 := buf.AddVertex(ixi, iyi, zi-zFaceHalf, nx, ny, nz, u0, 1)
		v2 := buf.AddVertex(ixj, iyj, zj-zFaceHalf, nx, ny, nz, u1, 1)
		v3 := buf.AddVertex(ixj, iyj, zj+zBackRim, nx, ny, nz, u1, 0)
		buf.AddQuad(v0, v1, v2, v3)
	}
}

// mshlAddBossDome adds a central hemispherical iron boss dome protruding along +Z.
func mshlAddBossDome(buf *mshlMeshBuf, radius, domeHeight, zBase float64, cfg mshlNormalizedOpts) {
	const segs = 16
	const rings = 6

	ringVerts := make([][]uint32, rings)
	for r := 0; r < rings; r++ {
		// phi from 0 (equator) to pi/2 (apex), excluding apex.
		phi := (math.Pi * 0.5) * float64(r) / float64(rings)
		rad := radius * math.Cos(phi)
		dz := domeHeight * math.Sin(phi)
		v := float64(r) / float64(rings)
		ring := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			x := rad * math.Cos(theta)
			y := rad * math.Sin(theta)
			z := mshlBowZ(x, cfg.width, cfg.curvature) + zBase + dz
			// Outward dome normal.
			nx := math.Cos(phi) * math.Cos(theta)
			ny := math.Cos(phi) * math.Sin(theta)
			nz := math.Sin(phi) * (radius / math.Max(domeHeight, 1e-6))
			u := float64(s) / float64(segs)
			ring[s] = buf.AddVertex(x, y, z, nx, ny, nz, u, v)
		}
		ringVerts[r] = ring
	}

	apexZ := mshlBowZ(0, cfg.width, cfg.curvature) + zBase + domeHeight
	apex := buf.AddVertex(0, 0, apexZ, 0, 0, 1, 0.5, 1.0)

	for r := 0; r < rings-1; r++ {
		curr := ringVerts[r]
		next := ringVerts[r+1]
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			buf.AddQuad(curr[s], curr[sn], next[sn], next[s])
		}
	}
	topRing := ringVerts[rings-1]
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		buf.AddTri(topRing[s], topRing[sn], apex)
	}
}

// mshlAddKiteRidge adds a raised central vertical metallic ridge along x=0 on the kite shield's front face.
func mshlAddKiteRidge(buf *mshlMeshBuf, cfg mshlNormalizedOpts, zFaceHalf, ridgeHeight float64) {
	halfW := cfg.width * 0.045
	yTop := cfg.height * 0.42
	yBot := -cfg.height * 0.44
	const segs = 8

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		y0 := yBot + (yTop-yBot)*t0
		y1 := yBot + (yTop-yBot)*t1
		// Taper ridge width cleanly at top and bottom ends.
		w0 := halfW * math.Sin(math.Pi*t0)
		w1 := halfW * math.Sin(math.Pi*t1)
		h0 := ridgeHeight * (0.25 + 0.75*math.Sin(math.Pi*t0))
		h1 := ridgeHeight * (0.25 + 0.75*math.Sin(math.Pi*t1))

		zC0 := mshlBowZ(0, cfg.width, cfg.curvature) + zFaceHalf + h0
		zC1 := mshlBowZ(0, cfg.width, cfg.curvature) + zFaceHalf + h1
		zL0 := mshlBowZ(-w0, cfg.width, cfg.curvature) + zFaceHalf
		zL1 := mshlBowZ(-w1, cfg.width, cfg.curvature) + zFaceHalf
		zR0 := mshlBowZ(w0, cfg.width, cfg.curvature) + zFaceHalf
		zR1 := mshlBowZ(w1, cfg.width, cfg.curvature) + zFaceHalf

		// Left slope (-X, +Z).
		lnx, lny, lnz := mshlNormalize3(-ridgeHeight, 0, halfW)
		vl0 := buf.AddVertex(-w0, y0, zL0, lnx, lny, lnz, 0, t0)
		vl1 := buf.AddVertex(0, y0, zC0, lnx, lny, lnz, 0.5, t0)
		vl2 := buf.AddVertex(0, y1, zC1, lnx, lny, lnz, 0.5, t1)
		vl3 := buf.AddVertex(-w1, y1, zL1, lnx, lny, lnz, 0, t1)
		buf.AddQuad(vl0, vl1, vl2, vl3)

		// Right slope (+X, +Z).
		rnx, rny, rnz := mshlNormalize3(ridgeHeight, 0, halfW)
		vr0 := buf.AddVertex(0, y0, zC0, rnx, rny, rnz, 0.5, t0)
		vr1 := buf.AddVertex(w0, y0, zR0, rnx, rny, rnz, 1, t0)
		vr2 := buf.AddVertex(w1, y1, zR1, rnx, rny, rnz, 1, t1)
		vr3 := buf.AddVertex(0, y1, zC1, rnx, rny, rnz, 0.5, t1)
		buf.AddQuad(vr0, vr1, vr2, vr3)
	}
}

// mshlAddBox appends an axis-aligned closed box spanning [x0,x1] x [y0,y1] x [z0,z1] with crisp outward normals.
func mshlAddBox(buf *mshlMeshBuf, x0, y0, z0, x1, y1, z1 float64) {
	// +Z face
	a := buf.AddVertex(x0, y0, z1, 0, 0, 1, 0, 0)
	b := buf.AddVertex(x1, y0, z1, 0, 0, 1, 1, 0)
	c := buf.AddVertex(x1, y1, z1, 0, 0, 1, 1, 1)
	d := buf.AddVertex(x0, y1, z1, 0, 0, 1, 0, 1)
	buf.AddQuad(a, b, c, d)

	// -Z face
	a = buf.AddVertex(x1, y0, z0, 0, 0, -1, 0, 0)
	b = buf.AddVertex(x0, y0, z0, 0, 0, -1, 1, 0)
	c = buf.AddVertex(x0, y1, z0, 0, 0, -1, 1, 1)
	d = buf.AddVertex(x1, y1, z0, 0, 0, -1, 0, 1)
	buf.AddQuad(a, b, c, d)

	// +X face
	a = buf.AddVertex(x1, y0, z1, 1, 0, 0, 0, 0)
	b = buf.AddVertex(x1, y0, z0, 1, 0, 0, 1, 0)
	c = buf.AddVertex(x1, y1, z0, 1, 0, 0, 1, 1)
	d = buf.AddVertex(x1, y1, z1, 1, 0, 0, 0, 1)
	buf.AddQuad(a, b, c, d)

	// -X face
	a = buf.AddVertex(x0, y0, z0, -1, 0, 0, 0, 0)
	b = buf.AddVertex(x0, y0, z1, -1, 0, 0, 1, 0)
	c = buf.AddVertex(x0, y1, z1, -1, 0, 0, 1, 1)
	d = buf.AddVertex(x0, y1, z0, -1, 0, 0, 0, 1)
	buf.AddQuad(a, b, c, d)

	// +Y face
	a = buf.AddVertex(x0, y1, z1, 0, 1, 0, 0, 0)
	b = buf.AddVertex(x1, y1, z1, 0, 1, 0, 1, 0)
	c = buf.AddVertex(x1, y1, z0, 0, 1, 0, 1, 1)
	d = buf.AddVertex(x0, y1, z0, 0, 1, 0, 0, 1)
	buf.AddQuad(a, b, c, d)

	// -Y face
	a = buf.AddVertex(x0, y0, z0, 0, -1, 0, 0, 0)
	b = buf.AddVertex(x1, y0, z0, 0, -1, 0, 1, 0)
	c = buf.AddVertex(x1, y0, z1, 0, -1, 0, 1, 1)
	d = buf.AddVertex(x0, y0, z1, 0, -1, 0, 0, 1)
	buf.AddQuad(a, b, c, d)
}

func mshlBuildGrip(buf *mshlMeshBuf, cfg mshlNormalizedOpts, zFaceHalf float64) {
	zBackCenter := mshlBowZ(0, cfg.width, cfg.curvature) - zFaceHalf
	gripDepth := math.Max(0.06, cfg.thickness*1.6)
	barThick := math.Min(0.028, math.Min(cfg.width, cfg.height)*0.055)
	if barThick < 0.012 {
		barThick = 0.012
	}

	if cfg.style == "kite" {
		// Dual horizontal rear leather forearm straps.
		strapHalfW := math.Min(cfg.width*0.18, 0.12)
		strapH := barThick * 1.15
		for _, yOff := range []float64{cfg.height * 0.12, -cfg.height * 0.08} {
			zBackEdge := mshlBowZ(strapHalfW, cfg.width, cfg.curvature) - zFaceHalf
			zRear := zBackCenter - gripDepth
			// Left & right strap mounting posts.
			mshlAddBox(buf, -strapHalfW-barThick*0.5, yOff-strapH*0.5, zRear, -strapHalfW+barThick*0.5, yOff+strapH*0.5, zBackEdge)
			mshlAddBox(buf, strapHalfW-barThick*0.5, yOff-strapH*0.5, zRear, strapHalfW+barThick*0.5, yOff+strapH*0.5, zBackEdge)
			// Horizontal strap loop bar.
			mshlAddBox(buf, -strapHalfW-barThick*0.5, yOff-strapH*0.5, zRear-barThick, strapHalfW+barThick*0.5, yOff+strapH*0.5, zRear)
		}
		return
	}

	// Vertical rear grip handle bar with top and bottom mounting posts.
	gripHalfLen := math.Min(cfg.height*0.18, 0.14)
	zRear := zBackCenter - gripDepth
	halfBar := barThick * 0.5

	// Top & bottom mounting posts extending along -Z from the back face.
	mshlAddBox(buf, -halfBar, gripHalfLen-barThick, zRear, halfBar, gripHalfLen, zBackCenter)
	mshlAddBox(buf, -halfBar, -gripHalfLen, zRear, halfBar, -gripHalfLen+barThick, zBackCenter)
	// Main rear grip bar along -Z.
	mshlAddBox(buf, -halfBar, -gripHalfLen, zRear-barThick, halfBar, gripHalfLen, zRear)
}

// BuildMeshShield constructs a deterministic forearm-socket-ready RPG shield scene model
// centered at (0, 0, 0) with the armored face pointing along +Z and rear grip along -Z.
func BuildMeshShield(opts MeshShieldOptions) (*scenemodel.Built, MeshShieldReport, error) {
	cfg, err := mshlNormalizeOptions(opts)
	if err != nil {
		return nil, MeshShieldReport{}, err
	}

	contour := mshlContour(cfg.style, cfg.width, cfg.height)
	innerScale := 0.88
	rimRaise := cfg.thickness * 0.35
	zFaceHalf := cfg.thickness * 0.5
	switch cfg.style {
	case "tower":
		innerScale = 0.86
		rimRaise = cfg.thickness * 0.42
	case "scifi":
		innerScale = 0.78
		zFaceHalf = cfg.thickness * 0.32
		rimRaise = cfg.thickness * 0.45
	}

	var faceBuf, rimBuf, gripBuf mshlMeshBuf
	mshlBuildFace(&faceBuf, contour, innerScale, cfg, zFaceHalf)
	mshlBuildRim(&rimBuf, contour, innerScale, cfg, zFaceHalf, rimRaise)

	// Style-specific metallic details on shield_rim.
	switch cfg.style {
	case "round":
		bossRad := math.Min(cfg.width, cfg.height) * 0.16
		bossHeight := cfg.thickness * 1.4
		mshlAddBossDome(&rimBuf, bossRad, bossHeight, zFaceHalf, cfg)
	case "tower":
		bossRad := math.Min(cfg.width, cfg.height) * 0.15
		bossHeight := cfg.thickness * 1.25
		mshlAddBossDome(&rimBuf, bossRad, bossHeight, zFaceHalf, cfg)
	case "kite":
		mshlAddKiteRidge(&rimBuf, cfg, zFaceHalf, cfg.thickness*0.45)
	}

	mshlBuildGrip(&gripBuf, cfg, zFaceHalf)

	faceMat := scenemodel.Material{
		Name: "shield_face",
		BaseColor: math3d.Vec4{
			X: float32(cfg.faceColor[0]),
			Y: float32(cfg.faceColor[1]),
			Z: float32(cfg.faceColor[2]),
			W: 1.0,
		},
		Roughness: 0.55,
		Metallic:  0.15,
	}
	switch cfg.style {
	case "round":
		faceMat.Roughness = 0.72
		faceMat.Metallic = 0.05
	case "scifi":
		faceMat.Roughness = 0.15
		faceMat.Metallic = 0.1
		faceMat.Emissive = math3d.Vec3{X: 0.08, Y: 0.78, Z: 0.98}
	}

	rimMat := scenemodel.Material{
		Name: "shield_rim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.rimColor[0]),
			Y: float32(cfg.rimColor[1]),
			Z: float32(cfg.rimColor[2]),
			W: 1.0,
		},
		Roughness: 0.32,
		Metallic:  0.85,
	}

	gripMat := scenemodel.Material{
		Name: "shield_grip",
		BaseColor: math3d.Vec4{
			X: float32(cfg.gripColor[0]),
			Y: float32(cfg.gripColor[1]),
			Z: float32(cfg.gripColor[2]),
			W: 1.0,
		},
		Roughness: 0.78,
		Metallic:  0.05,
	}

	parts := []scenemodel.Part{
		{
			Mesh:       faceBuf.toRenderMesh(),
			MeshID:     0,
			MaterialID: 0,
			Material:   faceMat,
		},
		{
			Mesh:       rimBuf.toRenderMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   rimMat,
		},
		{
			Mesh:       gripBuf.toRenderMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   gripMat,
		},
	}

	bMin, bMax, totalVerts, totalTris := mshlAggregateStats(parts)

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shield")
	if err := root.AddChild(node); err != nil {
		return nil, MeshShieldReport{}, fmt.Errorf("gen mesh shield: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shield": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shield",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshShieldReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Height:    cfg.height,
		Curvature: cfg.curvature,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mshlCleanVec3(bMin),
		BoundsMax: mshlCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshShieldGLB generates a procedural RPG shield mesh and writes it atomically to outPath.
func WriteMeshShieldGLB(outPath string, opts MeshShieldOptions) (MeshShieldReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshShieldReport{}, errors.New("gen mesh shield: output path is required")
	}

	built, rep, err := BuildMeshShield(opts)
	if err != nil {
		return MeshShieldReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshShieldReport{}, fmt.Errorf("gen mesh shield: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshShieldReport{}, fmt.Errorf("gen mesh shield: create output dir: %w", err)
	}
	if err := mshlWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshShieldReport{}, fmt.Errorf("gen mesh shield: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mshlAggregateStats(parts []scenemodel.Part) ([3]float64, [3]float64, int, int) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, p := range part.Mesh.Positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		return [3]float64{}, [3]float64{}, 0, 0
	}
	return bMin, bMax, totalVerts, totalTris
}

func mshlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 0, 1
	}
	return x / l, y / l, z / l
}

func mshlClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mshlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mshlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mshlCleanZero(v[0]), mshlCleanZero(v[1]), mshlCleanZero(v[2])}
}

func mshlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mshlParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mshlSRGBToLinear(float64(r) / 255.0),
		mshlSRGBToLinear(float64(g) / 255.0),
		mshlSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mshlSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mshlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshshield-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
