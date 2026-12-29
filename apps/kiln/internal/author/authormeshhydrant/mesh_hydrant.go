package authormeshhydrant

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mhydDefaultStyle     = "american"
	mhydDefaultHeight    = 0.82
	mhydDefaultSegments  = 20
	mhydDefaultBolts     = true
	mhydDefaultBodyColor = "#c42820"
	mhydDefaultCapColor  = "#c8cdd2"
	mhydDefaultSeed      = int64(1)

	mhydMinSegments = 8
	mhydMaxSegments = 64
)

// MeshHydrantOptions configures BuildMeshHydrant and WriteMeshHydrantGLB.
type MeshHydrantOptions struct {
	Style     string
	Height    float64
	Segments  int
	Bolts     bool
	BodyColor string
	CapColor  string
	Seed      int64
}

// DefaultMeshHydrantOptions returns the default urban street-furniture hydrant generator options.
func DefaultMeshHydrantOptions() MeshHydrantOptions {
	return MeshHydrantOptions{
		Style:     mhydDefaultStyle,
		Height:    mhydDefaultHeight,
		Segments:  mhydDefaultSegments,
		Bolts:     mhydDefaultBolts,
		BodyColor: mhydDefaultBodyColor,
		CapColor:  mhydDefaultCapColor,
		Seed:      mhydDefaultSeed,
	}
}

// MeshHydrantReport summarizes a BuildMeshHydrant or WriteMeshHydrantGLB run.
type MeshHydrantReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Segments  int        `json:"segments"`
	Bolts     bool       `json:"bolts"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhydNormalizedOpts struct {
	style     string
	height    float64
	segments  int
	bolts     bool
	bodyColor [3]float64
	capColor  [3]float64
	seed      int64
}

func mhydNormalizeOptions(opts MeshHydrantOptions) (mhydNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhydDefaultStyle
	}
	switch style {
	case "american", "european", "industrial", "bollard", "vintage":
	default:
		return mhydNormalizedOpts{}, fmt.Errorf("gen mesh hydrant: unsupported style %q (want american, european, industrial, bollard, or vintage)", opts.Style)
	}

	if !mhydIsFinite(opts.Height) || opts.Height <= 0 {
		return mhydNormalizedOpts{}, fmt.Errorf("gen mesh hydrant: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Segments < mhydMinSegments || opts.Segments > mhydMaxSegments {
		return mhydNormalizedOpts{}, fmt.Errorf("gen mesh hydrant: segments must be in [%d, %d], got %d", mhydMinSegments, mhydMaxSegments, opts.Segments)
	}

	rawBody := strings.TrimSpace(opts.BodyColor)
	if rawBody == "" {
		rawBody = mhydDefaultBodyColor
	}
	bodyColor, err := mhydParseHexRGBLinear(rawBody)
	if err != nil {
		return mhydNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	rawCap := strings.TrimSpace(opts.CapColor)
	if rawCap == "" {
		rawCap = mhydDefaultCapColor
	}
	capColor, err := mhydParseHexRGBLinear(rawCap)
	if err != nil {
		return mhydNormalizedOpts{}, diag.Usagef("-cap-color: %v", err)
	}

	return mhydNormalizedOpts{
		style:     style,
		height:    opts.Height,
		segments:  opts.Segments,
		bolts:     opts.Bolts,
		bodyColor: bodyColor,
		capColor:  capColor,
		seed:      opts.Seed,
	}, nil
}

// BuildMeshHydrant constructs a deterministic procedural urban hydrant or street-furniture prop model.
func BuildMeshHydrant(opts MeshHydrantOptions) (*scenemodel.Built, MeshHydrantReport, error) {
	cfg, err := mhydNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHydrantReport{}, err
	}

	body := &mhydSubmesh{}
	caps := &mhydSubmesh{}
	rng := mhydNewRNG(cfg.seed)

	switch cfg.style {
	case "american":
		mhydBuildAmerican(cfg, rng, body, caps)
	case "european":
		mhydBuildEuropean(cfg, rng, body, caps)
	case "industrial":
		mhydBuildIndustrial(cfg, rng, body, caps)
	case "bollard":
		mhydBuildBollard(cfg, rng, body, caps)
	case "vintage":
		mhydBuildVintage(cfg, rng, body, caps)
	}

	bodyRough := float32(0.46)
	bodyMetal := float32(0.28)
	capRough := float32(0.28)
	capMetal := float32(0.84)
	switch cfg.style {
	case "bollard":
		bodyRough = 0.42
		bodyMetal = 0.45
		capRough = 0.22
		capMetal = 0.65
	case "vintage":
		bodyRough = 0.52
		bodyMetal = 0.35
		capRough = 0.32
		capMetal = 0.82
	case "industrial":
		bodyRough = 0.44
		bodyMetal = 0.35
		capRough = 0.34
		capMetal = 0.72
	}

	bodyMat := scenemodel.Material{
		Name:        "hydrant_body",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyColor[0]),
			Y: float32(cfg.bodyColor[1]),
			Z: float32(cfg.bodyColor[2]),
			W: 1.0,
		},
		Roughness: bodyRough,
		Metallic:  bodyMetal,
	}
	capMat := scenemodel.Material{
		Name: "hydrant_caps",
		BaseColor: math3d.Vec4{
			X: float32(cfg.capColor[0]),
			Y: float32(cfg.capColor[1]),
			Z: float32(cfg.capColor[2]),
			W: 1.0,
		},
		Roughness: capRough,
		Metallic:  capMetal,
	}

	parts := make([]scenemodel.Part, 0, 2)
	if len(body.positions) > 0 {
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: body.positions,
				Normals:   body.normals,
				UVs:       body.uvs,
				Indices:   authorwinding.FaceOutward(body.positions, body.normals, body.indices),
			}),
			MeshID:     0,
			MaterialID: 0,
			Material:   bodyMat,
		})
	}
	if len(caps.positions) > 0 {
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: caps.positions,
				Normals:   caps.normals,
				UVs:       caps.uvs,
				Indices:   authorwinding.FaceOutward(caps.positions, caps.normals, caps.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   capMat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hydrant")
	if err := root.AddChild(node); err != nil {
		return nil, MeshHydrantReport{}, fmt.Errorf("gen mesh hydrant: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hydrant": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hydrant",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := MeshHydrantReport{
		Style:     cfg.style,
		Height:    cfg.height,
		Segments:  cfg.segments,
		Bolts:     cfg.bolts,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mhydCleanVec3(bMin),
		BoundsMax: mhydCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHydrantGLB generates a procedural hydrant/street-furniture prop and writes it atomically to outPath.
func WriteMeshHydrantGLB(outPath string, opts MeshHydrantOptions) (MeshHydrantReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHydrantReport{}, errors.New("gen mesh hydrant: output path is required")
	}

	built, rep, err := BuildMeshHydrant(opts)
	if err != nil {
		return MeshHydrantReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHydrantReport{}, fmt.Errorf("gen mesh hydrant: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHydrantReport{}, fmt.Errorf("gen mesh hydrant: mkdir: %w", err)
	}
	if err := mhydWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHydrantReport{}, fmt.Errorf("gen mesh hydrant: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mhydSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mhydSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhydSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mhydNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhydSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhydSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mhydTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

type mhydVec3 struct {
	x, y, z float64
}

func mhydAdd(a, b mhydVec3) mhydVec3 { return mhydVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mhydSub(a, b mhydVec3) mhydVec3 { return mhydVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mhydScale(a mhydVec3, s float64) mhydVec3 { return mhydVec3{a.x * s, a.y * s, a.z * s} }

func mhydCross(a, b mhydVec3) mhydVec3 {
	return mhydVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mhydUnit(a mhydVec3) mhydVec3 {
	nx, ny, nz := mhydNormalize3(a.x, a.y, a.z)
	return mhydVec3{nx, ny, nz}
}

func mhydOrthoBasis(axis mhydVec3) (mhydVec3, mhydVec3, mhydVec3) {
	w := mhydUnit(axis)
	ref := mhydVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mhydVec3{1, 0, 0}
	}
	u := mhydUnit(mhydCross(ref, w))
	v := mhydUnit(mhydCross(w, u))
	return u, v, w
}

type mhydProfilePt struct {
	y      float64
	r      float64
	fluted bool
}

// mhydAddLathe revolves a vertical profile around the Y axis with outward normals, UVs, and optional barrel fluting.
func mhydAddLathe(m *mhydSubmesh, pts []mhydProfilePt, segments int, fluteCount int, fluteAmp float64, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

	// Cumulative arc length for V texture coordinates.
	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		dy := pts[i].y - pts[i-1].y
		dr := pts[i].r - pts[i-1].r
		totalArc += math.Hypot(dy, dr)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	evalRadius := func(pt mhydProfilePt, theta float64) float64 {
		r := pt.r
		if pt.fluted && fluteCount > 0 && fluteAmp != 0 {
			r += fluteAmp * math.Cos(float64(fluteCount)*theta)
		}
		if r < 0 {
			r = 0
		}
		return r
	}

	for i := 0; i < len(pts)-1; i++ {
		p0 := pts[i]
		p1 := pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		if math.Hypot(dy, dr) < 1e-9 {
			continue
		}

		// Outward meridian normal in (r, y) plane: (dy, -dr) normalized.
		lenM := math.Hypot(dy, dr)
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			r00 := evalRadius(p0, t0)
			r01 := evalRadius(p0, t1)
			r10 := evalRadius(p1, t0)
			r11 := evalRadius(p1, t1)

			// Adjust radial normal slightly when fluted.
			n0x, n0y, n0z := nr*c0, ny, nr*s0
			n1x, n1y, n1z := nr*c1, ny, nr*s1
			if (p0.fluted || p1.fluted) && fluteCount > 0 && fluteAmp != 0 {
				d0 := -float64(fluteCount) * fluteAmp * math.Sin(float64(fluteCount)*t0)
				d1 := -float64(fluteCount) * fluteAmp * math.Sin(float64(fluteCount)*t1)
				if r00 > 1e-6 {
					tang := d0 / r00
					n0x, n0y, n0z = mhydNormalize3(nr*c0+tang*s0, ny, nr*s0-tang*c0)
				}
				if r01 > 1e-6 {
					tang := d1 / r01
					n1x, n1y, n1z = mhydNormalize3(nr*c1+tang*s1, ny, nr*s1-tang*c1)
				}
			}

			va := m.AddVertex(r00*c0, p0.y, r00*s0, n0x, n0y, n0z, u0, vCoords[i])
			vb := m.AddVertex(r01*c1, p0.y, r01*s1, n1x, n1y, n1z, u1, vCoords[i])
			vc := m.AddVertex(r11*c1, p1.y, r11*s1, n1x, n1y, n1z, u1, vCoords[i+1])
			vd := m.AddVertex(r10*c0, p1.y, r10*s0, n0x, n0y, n0z, u0, vCoords[i+1])

			if r00 > 1e-8 || r01 > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if r10 > 1e-8 || r11 > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		center := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			r := evalRadius(pts[0], t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r*c, y0, r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			r := evalRadius(last, t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r*c, y1, r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mhydAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mhydAddCylinderOriented(m *mhydSubmesh, p0, p1 mhydVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mhydSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mhydOrthoBasis(axis)

	// Slope for outward normal along frustum side.
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mhydVec3, rad, angle float64) mhydVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mhydAdd(base, mhydAdd(mhydScale(uAxis, rad*c), mhydScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mhydVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mhydAdd(mhydScale(uAxis, c), mhydScale(vAxis, s))
		return mhydUnit(mhydAdd(mhydScale(radDir, nr), mhydScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mhydScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mhydAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mhydAddTorusOriented(m *mhydSubmesh, center, axis mhydVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mhydOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mhydVec3, mhydVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mhydAdd(mhydScale(uAxis, ca), mhydScale(vAxis, sa))
		n := mhydUnit(mhydAdd(mhydScale(radDir, cb), mhydScale(wAxis, sb)))
		p := mhydAdd(center, mhydAdd(mhydScale(radDir, majorR+minorR*cb), mhydScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mhydAddBoltRing places hex bolt heads evenly around a horizontal flange circle at height y.
func mhydAddBoltRing(m *mhydSubmesh, y, ringR, boltR, boltH float64, count int, angleOffset float64, rng *mhydRNG) {
	if count <= 0 || boltR <= 0 || boltH <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		a := angleOffset + 2.0*math.Pi*float64(i)/float64(count)
		bx := ringR * math.Cos(a)
		bz := ringR * math.Sin(a)
		rot := rng.Float64() * math.Pi / 3.0
		p0 := mhydVec3{bx, y, bz}
		p1 := mhydVec3{bx, y + boltH, bz}
		// Washer + hex bolt head.
		mhydAddCylinderOriented(m, p0, mhydVec3{bx, y + boltH*0.25, bz}, boltR*1.22, boltR*1.22, 8, rot, false, false, true)
		mhydAddCylinderOriented(m, mhydVec3{bx, y + boltH*0.22, bz}, p1, boltR, boltR, 6, rot, true, false, true)
	}
}

// mhydAddBeadRing places decorative cast-iron beads around a horizontal molding ring.
func mhydAddBeadRing(m *mhydSubmesh, y, ringR, beadR float64, count int) {
	for i := 0; i < count; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(count)
		cx := ringR * math.Cos(a)
		cz := ringR * math.Sin(a)
		// Octahedral/lathed bead.
		mhydAddCylinderOriented(m, mhydVec3{cx, y - beadR, cz}, mhydVec3{cx, y, cz}, beadR*0.25, beadR, 6, a, false, true, false)
		mhydAddCylinderOriented(m, mhydVec3{cx, y, cz}, mhydVec3{cx, y + beadR, cz}, beadR, beadR*0.25, 6, a, false, false, true)
	}
}

// mhydAddChainArc builds a drooping catenary chain of links between start and end points.
func mhydAddChainArc(m *mhydSubmesh, start, end mhydVec3, sag, linkR float64, links int) {
	if links < 3 || linkR <= 0 {
		return
	}
	pts := make([]mhydVec3, links+1)
	for i := 0; i <= links; i++ {
		t := float64(i) / float64(links)
		p := mhydVec3{
			x: start.x + (end.x-start.x)*t,
			y: start.y + (end.y-start.y)*t - sag*4.0*t*(1.0-t),
			z: start.z + (end.z-start.z)*t,
		}
		if p.y < linkR*1.5 {
			p.y = linkR * 1.5
		}
		pts[i] = p
	}
	for i := 0; i < links; i++ {
		mhydAddCylinderOriented(m, pts[i], pts[i+1], linkR, linkR, 6, float64(i)*0.5, false, true, true)
	}
}

// mhydAddNozzle builds a side/front hydrant nozzle (cast-iron boss + flange collar + metallic hex cap).
func mhydAddNozzle(body, caps *mhydSubmesh, origin, dir mhydVec3, boreR, length float64, segs int, capRot float64) mhydVec3 {
	d := mhydUnit(dir)
	p0 := origin
	p1 := mhydAdd(p0, mhydScale(d, length*0.42))
	p2 := mhydAdd(p0, mhydScale(d, length*0.62))
	p3 := mhydAdd(p0, mhydScale(d, length*0.86))
	p4 := mhydAdd(p0, mhydScale(d, length))

	nozzleSegs := segs
	if nozzleSegs > 16 {
		nozzleSegs = 16
	}
	if nozzleSegs < 8 {
		nozzleSegs = 8
	}

	// Cast-iron nozzle boss and collar ring.
	mhydAddCylinderOriented(body, p0, p1, boreR*1.12, boreR*1.04, nozzleSegs, 0, false, false, true)
	mhydAddCylinderOriented(body, p1, p2, boreR*1.18, boreR*1.18, nozzleSegs, 0, false, true, true)
	// Metallic cap body and hex lug nut.
	mhydAddCylinderOriented(caps, p2, p3, boreR*1.08, boreR*1.04, nozzleSegs, 0, false, true, true)
	mhydAddCylinderOriented(caps, p3, p4, boreR*0.56, boreR*0.54, 6, capRot, true, false, true)
	return p3
}

// mhydBuildAmerican constructs the classic red US cast-iron fire hydrant with bolted flanges,
// fluted barrel, twin side hose nozzles + larger front pumper nozzle with chained hex caps,
// domed bonnet, and pentagonal top operating nut.
func mhydBuildAmerican(cfg mhydNormalizedOpts, rng *mhydRNG, body, caps *mhydSubmesh) {
	H := cfg.height
	segs := cfg.segments

	// Subtle deterministic variation from seed.
	barrelJitter := 1.0 + (rng.Float64()-0.5)*0.025
	baseR := 0.245 * H
	barrelR := 0.148 * H * barrelJitter
	bonnetFlangeR := 0.195 * H

	profile := []mhydProfilePt{
		// Base mounting flange (grounded at Y = 0).
		{y: 0.000 * H, r: baseR},
		{y: 0.055 * H, r: baseR},
		{y: 0.062 * H, r: baseR * 0.94},
		{y: 0.066 * H, r: barrelR * 1.24},
		// Lower tapered collar.
		{y: 0.130 * H, r: barrelR * 1.12},
		{y: 0.145 * H, r: barrelR * 1.18},
		{y: 0.175 * H, r: barrelR * 1.18},
		{y: 0.190 * H, r: barrelR, fluted: true},
		// Fluted cast-iron barrel.
		{y: 0.360 * H, r: barrelR * 0.99, fluted: true},
		{y: 0.560 * H, r: barrelR * 0.98, fluted: true},
		{y: 0.630 * H, r: barrelR * 0.99, fluted: true},
		// Upper barrel neck into bonnet flange.
		{y: 0.648 * H, r: barrelR * 1.08},
		{y: 0.660 * H, r: bonnetFlangeR},
		{y: 0.700 * H, r: bonnetFlangeR},
		{y: 0.710 * H, r: bonnetFlangeR * 0.93},
		{y: 0.718 * H, r: barrelR * 1.06},
		// Domed bonnet.
		{y: 0.760 * H, r: barrelR * 1.01},
		{y: 0.805 * H, r: barrelR * 0.89},
		{y: 0.845 * H, r: barrelR * 0.71},
		{y: 0.878 * H, r: barrelR * 0.48},
		{y: 0.900 * H, r: barrelR * 0.30},
		// Top nut collar.
		{y: 0.905 * H, r: barrelR * 0.34},
		{y: 0.928 * H, r: barrelR * 0.32},
	}
	mhydAddLathe(body, profile, segs, 10, 0.008*H, true, true)

	// Pentagonal top operating nut reaching exact Y = H.
	nutRot := rng.Float64() * math.Pi * 2.0 / 5.0
	mhydAddCylinderOriented(caps,
		mhydVec3{0, 0.924 * H, 0},
		mhydVec3{0, 1.000 * H, 0},
		0.044*H, 0.040*H, 5, nutRot, true, false, true)

	// Twin side hose nozzles (+X and -X) with chained hex caps.
	sideY := 0.545 * H
	sideR := 0.060 * H
	sideLen := 0.115 * H
	chainSag := (0.095 + rng.Float64()*0.025) * H
	for _, sign := range []float64{-1, 1} {
		orig := mhydVec3{sign * barrelR * 0.82, sideY, 0}
		capEnd := mhydAddNozzle(body, caps, orig, mhydVec3{sign, 0, 0}, sideR, sideLen, segs, rng.Float64()*math.Pi/3.0)
		chainStart := mhydVec3{capEnd.x, capEnd.y - sideR*0.65, capEnd.z}
		chainAnchor := mhydVec3{sign * barrelR * 1.02, 0.655 * H, 0}
		mhydAddChainArc(caps, chainStart, chainAnchor, chainSag, 0.0085*H, 7)
	}

	// Larger front pumper nozzle (+Z) with chained hex cap.
	frontY := 0.455 * H
	frontR := 0.082 * H
	frontLen := 0.130 * H
	frontOrig := mhydVec3{0, frontY, barrelR * 0.80}
	frontCap := mhydAddNozzle(body, caps, frontOrig, mhydVec3{0, 0, 1}, frontR, frontLen, segs, rng.Float64()*math.Pi/3.0)
	mhydAddChainArc(caps,
		mhydVec3{frontCap.x, frontCap.y - frontR*0.65, frontCap.z},
		mhydVec3{0, 0.655 * H, barrelR * 1.02},
		chainSag*1.15, 0.0095*H, 8)

	// Bolted base & bonnet flanges.
	if cfg.bolts {
		mhydAddBoltRing(caps, 0.055*H, baseR*0.82, 0.015*H, 0.022*H, 8, math.Pi/8.0, rng)
		mhydAddBoltRing(caps, 0.700*H, bonnetFlangeR*0.84, 0.012*H, 0.018*H, 8, 0, rng)
	}
}

// mhydBuildEuropean constructs a tall slender cylindrical European/Japanese cast-iron pillar hydrant
// with rounded cap dome and twin angled side discharge caps.
func mhydBuildEuropean(cfg mhydNormalizedOpts, rng *mhydRNG, body, caps *mhydSubmesh) {
	H := cfg.height
	segs := cfg.segments

	jitter := 1.0 + (rng.Float64()-0.5)*0.02
	baseR := 0.195 * H
	shaftR := 0.105 * H * jitter

	profile := []mhydProfilePt{
		// Stepped circular base flange.
		{y: 0.000 * H, r: baseR},
		{y: 0.048 * H, r: baseR},
		{y: 0.056 * H, r: baseR * 0.88},
		{y: 0.078 * H, r: shaftR * 1.24},
		{y: 0.095 * H, r: shaftR * 1.04},
		// Tall slender cylindrical barrel with mid reinforcing ring.
		{y: 0.400 * H, r: shaftR * 1.02},
		{y: 0.415 * H, r: shaftR * 1.14},
		{y: 0.445 * H, r: shaftR * 1.14},
		{y: 0.460 * H, r: shaftR},
		{y: 0.765 * H, r: shaftR * 0.99},
		// Upper bonnet collar.
		{y: 0.775 * H, r: shaftR * 1.26},
		{y: 0.808 * H, r: shaftR * 1.26},
		{y: 0.818 * H, r: shaftR * 1.04},
		// Smooth rounded hemispherical dome cap reaching exact Y = H.
		{y: 0.855 * H, r: shaftR * 1.00},
		{y: 0.895 * H, r: shaftR * 0.91},
		{y: 0.935 * H, r: shaftR * 0.75},
		{y: 0.968 * H, r: shaftR * 0.52},
		{y: 0.990 * H, r: shaftR * 0.26},
		{y: 1.000 * H, r: 0.000},
	}
	mhydAddLathe(body, profile, segs, 0, 0, true, false)

	// Twin angled side discharge nozzles (+X and -X, angled downward ~28 deg).
	nozzleY := 0.675 * H
	nozzleR := 0.050 * H
	nozzleLen := 0.115 * H
	angleDown := 28.0 * math.Pi / 180.0
	dx := math.Cos(angleDown)
	dy := -math.Sin(angleDown)
	for _, sign := range []float64{-1, 1} {
		orig := mhydVec3{sign * shaftR * 0.80, nozzleY, 0}
		capEnd := mhydAddNozzle(body, caps, orig, mhydVec3{sign * dx, dy, 0}, nozzleR, nozzleLen, segs, rng.Float64()*math.Pi/3.0)
		// Metallic Storz locking ears on the discharge cap.
		mhydAddCylinderOriented(caps,
			mhydVec3{capEnd.x, capEnd.y, -nozzleR * 1.25},
			mhydVec3{capEnd.x, capEnd.y, nozzleR * 1.25},
			0.010*H, 0.010*H, 6, 0, true, true, true)
		// Short retention chain.
		mhydAddChainArc(caps,
			mhydVec3{capEnd.x, capEnd.y - nozzleR*0.6, 0},
			mhydVec3{sign * shaftR * 1.02, 0.52 * H, 0},
			0.055*H, 0.0075*H, 6)
	}

	// Front small inspection plate.
	mhydAddCylinderOriented(caps,
		mhydVec3{0, 0.56 * H, shaftR * 0.92},
		mhydVec3{0, 0.56 * H, shaftR * 1.08},
		0.032*H, 0.028*H, 8, math.Pi/8.0, false, false, true)

	if cfg.bolts {
		mhydAddBoltRing(caps, 0.048*H, baseR*0.80, 0.013*H, 0.018*H, 6, math.Pi/6.0, rng)
		mhydAddBoltRing(caps, 0.808*H, shaftR*1.12, 0.010*H, 0.015*H, 6, 0, rng)
	}
}

// mhydBuildIndustrial constructs a heavy factory/refinery standpipe manifold hydrant
// with bolted pipe elbow flanges and spoked gate-valve handwheel.
func mhydBuildIndustrial(cfg mhydNormalizedOpts, rng *mhydRNG, body, caps *mhydSubmesh) {
	H := cfg.height
	segs := cfg.segments

	baseR := 0.245 * H
	pipeR := 0.118 * H
	flangeR := 0.175 * H

	// Main vertical riser standpipe with bolted mid and upper flanges.
	profile := []mhydProfilePt{
		{y: 0.000 * H, r: baseR},
		{y: 0.052 * H, r: baseR},
		{y: 0.060 * H, r: pipeR * 1.15},
		{y: 0.085 * H, r: pipeR},
		// Mid manifold flange.
		{y: 0.340 * H, r: pipeR},
		{y: 0.348 * H, r: flangeR},
		{y: 0.382 * H, r: flangeR},
		{y: 0.390 * H, r: pipeR},
		// Upper manifold barrel.
		{y: 0.675 * H, r: pipeR},
		{y: 0.685 * H, r: flangeR * 1.04},
		{y: 0.722 * H, r: flangeR * 1.04},
		{y: 0.732 * H, r: pipeR * 0.88},
		// Valve bonnet housing.
		{y: 0.815 * H, r: pipeR * 0.72},
		{y: 0.845 * H, r: pipeR * 0.44},
	}
	mhydAddLathe(body, profile, segs, 0, 0, true, true)

	// Curved 90-degree side discharge elbow extending toward +Z.
	elbowY := 0.535 * H
	elbowR := 0.076 * H
	elbowBendR := 0.095 * H
	elbowSteps := 5
	prev := mhydVec3{0, elbowY, pipeR * 0.75}
	for i := 1; i <= elbowSteps; i++ {
		ang := (float64(i) / float64(elbowSteps)) * (math.Pi * 0.42)
		next := mhydVec3{
			x: 0,
			y: elbowY - elbowBendR*(1.0-math.Cos(ang)),
			z: pipeR*0.75 + 0.045*H + elbowBendR*math.Sin(ang),
		}
		mhydAddCylinderOriented(body, prev, next, elbowR, elbowR, segs/2+4, 0, false, i == 1, i == elbowSteps)
		prev = next
	}
	// Bolted outlet flange + hex blind cap on elbow tip.
	outDir := mhydUnit(mhydVec3{0, -math.Sin(math.Pi * 0.42), math.Cos(math.Pi * 0.42)})
	flangeEnd := mhydAdd(prev, mhydScale(outDir, 0.032*H))
	mhydAddCylinderOriented(body, prev, flangeEnd, elbowR*1.42, elbowR*1.42, segs/2+4, 0, false, true, true)
	capEnd := mhydAdd(flangeEnd, mhydScale(outDir, 0.028*H))
	mhydAddCylinderOriented(caps, flangeEnd, capEnd, elbowR*1.12, elbowR*1.08, segs/2+4, 0, false, true, true)
	mhydAddCylinderOriented(caps, capEnd, mhydAdd(capEnd, mhydScale(outDir, 0.022*H)), elbowR*0.52, elbowR*0.48, 6, rng.Float64()*math.Pi/3.0, true, false, true)

	// Secondary pressure gauge / auxiliary side valve on -X.
	mhydAddNozzle(body, caps, mhydVec3{-pipeR * 0.80, 0.54 * H, 0}, mhydVec3{-1, 0, 0}, 0.052*H, 0.11*H, segs, rng.Float64()*math.Pi/3.0)

	// Vertical threaded valve stem and spoked gate-valve handwheel reaching exact Y = H.
	wheelR := 0.165 * H
	tubeR := 0.020 * H
	wheelY := H - tubeR
	stemTop := wheelY + tubeR*0.5
	mhydAddCylinderOriented(caps, mhydVec3{0, 0.840 * H, 0}, mhydVec3{0, stemTop, 0}, 0.024*H, 0.022*H, 10, 0, false, false, true)
	// Center hub nut.
	mhydAddCylinderOriented(caps, mhydVec3{0, wheelY - tubeR*0.9, 0}, mhydVec3{0, H, 0}, 0.036*H, 0.030*H, 6, rng.Float64()*math.Pi/3.0, true, true, true)
	// Handwheel rim (torus, top reaches exact Y = H).
	mhydAddTorusOriented(caps, mhydVec3{0, wheelY, 0}, mhydVec3{0, 1, 0}, wheelR, tubeR, segs, 10)
	// 5 radial spokes.
	wheelRot := rng.Float64() * math.Pi * 2.0 / 5.0
	for i := 0; i < 5; i++ {
		a := wheelRot + 2.0*math.Pi*float64(i)/5.0
		pIn := mhydVec3{0.028 * H * math.Cos(a), wheelY, 0.028 * H * math.Sin(a)}
		pOut := mhydVec3{wheelR * math.Cos(a), wheelY, wheelR * math.Sin(a)}
		mhydAddCylinderOriented(caps, pIn, pOut, 0.013*H, 0.011*H, 6, 0, false, false, false)
	}

	if cfg.bolts {
		mhydAddBoltRing(caps, 0.052*H, baseR*0.82, 0.015*H, 0.022*H, 8, math.Pi/8.0, rng)
		mhydAddBoltRing(caps, 0.382*H, flangeR*0.84, 0.011*H, 0.016*H, 8, 0, rng)
		mhydAddBoltRing(caps, 0.722*H, flangeR*0.86, 0.012*H, 0.017*H, 8, math.Pi/8.0, rng)
	}
}

// mhydBuildBollard constructs an urban cast-iron/steel protective sidewalk bollard
// with stepped collar rings, domed top, and reflective safety stripe band.
func mhydBuildBollard(cfg mhydNormalizedOpts, rng *mhydRNG, body, caps *mhydSubmesh) {
	H := cfg.height
	segs := cfg.segments

	jitter := 1.0 + (rng.Float64()-0.5)*0.02
	baseR := 0.205 * H
	shaftR := 0.128 * H * jitter
	topR := 0.114 * H * jitter

	// Main bollard body (split around the reflective stripe band so the stripe is cleanly separated).
	lowerProfile := []mhydProfilePt{
		{y: 0.000 * H, r: baseR},
		{y: 0.042 * H, r: baseR},
		{y: 0.052 * H, r: baseR * 0.86},
		{y: 0.068 * H, r: shaftR * 1.16},
		{y: 0.095 * H, r: shaftR * 1.16},
		{y: 0.108 * H, r: shaftR * 1.03},
		// Lower stepped collar ring.
		{y: 0.165 * H, r: shaftR * 1.02},
		{y: 0.175 * H, r: shaftR * 1.11},
		{y: 0.205 * H, r: shaftR * 1.11},
		{y: 0.215 * H, r: shaftR},
		// Mid shaft + stepped collar ring.
		{y: 0.455 * H, r: shaftR * 0.96},
		{y: 0.465 * H, r: shaftR * 1.06},
		{y: 0.495 * H, r: shaftR * 1.06},
		{y: 0.505 * H, r: shaftR * 0.95},
		// Up to bottom of reflective stripe groove.
		{y: 0.650 * H, r: topR * 1.02},
	}
	mhydAddLathe(body, lowerProfile, segs, 0, 0, true, true)

	// Reflective safety stripe band in metallic/reflective cap material.
	stripeProfile := []mhydProfilePt{
		{y: 0.648 * H, r: topR * 1.045},
		{y: 0.742 * H, r: topR * 1.040},
	}
	mhydAddLathe(caps, stripeProfile, segs, 0, 0, true, true)

	// Upper neck collar and domed cap reaching exact Y = H.
	upperProfile := []mhydProfilePt{
		{y: 0.740 * H, r: topR * 1.01},
		{y: 0.775 * H, r: topR * 1.01},
		{y: 0.785 * H, r: topR * 1.10},
		{y: 0.815 * H, r: topR * 1.10},
		{y: 0.825 * H, r: topR},
		{y: 0.875 * H, r: topR * 0.99},
		// Domed top.
		{y: 0.910 * H, r: topR * 0.92},
		{y: 0.945 * H, r: topR * 0.77},
		{y: 0.975 * H, r: topR * 0.52},
		{y: 0.992 * H, r: topR * 0.25},
		{y: 1.000 * H, r: 0.000},
	}
	mhydAddLathe(body, upperProfile, segs, 0, 0, true, false)

	// Secondary narrow reflective accent ring near collar.
	mhydAddLathe(caps, []mhydProfilePt{
		{y: 0.828 * H, r: topR * 1.03},
		{y: 0.852 * H, r: topR * 1.03},
	}, segs, 0, 0, false, false)

	if cfg.bolts {
		mhydAddBoltRing(caps, 0.042*H, baseR*0.80, 0.014*H, 0.020*H, 6, math.Pi/6.0, rng)
	}
}

// mhydBuildVintage constructs an ornate 1920s fluted Victorian iron street hydrant
// with decorative beaded collar moldings and turned finial cap.
func mhydBuildVintage(cfg mhydNormalizedOpts, rng *mhydRNG, body, caps *mhydSubmesh) {
	H := cfg.height
	segs := cfg.segments

	jitter := 1.0 + (rng.Float64()-0.5)*0.02
	baseR := 0.240 * H
	barrelR := 0.136 * H * jitter
	crownR := 0.182 * H

	profile := []mhydProfilePt{
		// Stepped Victorian ogee plinth base.
		{y: 0.000 * H, r: baseR},
		{y: 0.048 * H, r: baseR},
		{y: 0.058 * H, r: baseR * 0.88},
		{y: 0.088 * H, r: baseR * 0.82},
		{y: 0.112 * H, r: barrelR * 1.32},
		{y: 0.138 * H, r: barrelR * 1.18},
		{y: 0.158 * H, r: barrelR * 1.24},
		{y: 0.175 * H, r: barrelR, fluted: true},
		// Deeply fluted Victorian barrel.
		{y: 0.380 * H, r: barrelR * 0.98, fluted: true},
		{y: 0.585 * H, r: barrelR * 0.96, fluted: true},
		{y: 0.610 * H, r: barrelR * 1.12},
		// Decorative upper collar molding & tiered bonnet.
		{y: 0.628 * H, r: crownR},
		{y: 0.662 * H, r: crownR},
		{y: 0.676 * H, r: barrelR * 1.12},
		{y: 0.725 * H, r: barrelR * 1.04},
		{y: 0.770 * H, r: barrelR * 0.86},
		{y: 0.810 * H, r: barrelR * 0.62},
		{y: 0.835 * H, r: barrelR * 0.36},
		// Finial neck.
		{y: 0.855 * H, r: barrelR * 0.24},
	}
	mhydAddLathe(body, profile, segs, 12, 0.010*H, true, true)

	// Turned brass/iron finial spire cap reaching exact Y = H.
	finialProfile := []mhydProfilePt{
		{y: 0.850 * H, r: barrelR * 0.30},
		{y: 0.875 * H, r: barrelR * 0.44},
		{y: 0.905 * H, r: barrelR * 0.46},
		{y: 0.935 * H, r: barrelR * 0.32},
		{y: 0.965 * H, r: barrelR * 0.16},
		{y: 0.988 * H, r: barrelR * 0.08},
		{y: 1.000 * H, r: 0.000},
	}
	mhydAddLathe(caps, finialProfile, segs, 0, 0, true, false)

	// Decorative beaded collar moldings (lower and upper collars).
	beadCount := 16
	if segs < 12 {
		beadCount = 12
	}
	mhydAddBeadRing(caps, 0.150*H, barrelR*1.25, 0.011*H, beadCount)
	mhydAddBeadRing(caps, 0.645*H, crownR*1.02, 0.012*H, beadCount)

	// Twin ornate side nozzles (+X and -X) with brass hex caps.
	nozzleY := 0.505 * H
	for _, sign := range []float64{-1, 1} {
		orig := mhydVec3{sign * barrelR * 0.82, nozzleY, 0}
		mhydAddNozzle(body, caps, orig, mhydVec3{sign, 0, 0}, 0.056*H, 0.115*H, segs, rng.Float64()*math.Pi/3.0)
	}

	if cfg.bolts {
		mhydAddBoltRing(caps, 0.048*H, baseR*0.84, 0.013*H, 0.019*H, 8, math.Pi/8.0, rng)
		mhydAddBoltRing(caps, 0.662*H, crownR*0.84, 0.011*H, 0.016*H, 8, 0, rng)
	}
}

func mhydTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mhydNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mhydNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mhydRNG struct {
	state uint64
}

func mhydNewRNG(seed int64) *mhydRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhydRNG{state: s}
}

func (r *mhydRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhydRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mhydCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhydCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhydCleanZero(v[0]), mhydCleanZero(v[1]), mhydCleanZero(v[2])}
}

func mhydIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhydParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mhydSRGBToLinear(float64(r) / 255.0),
		mhydSRGBToLinear(float64(g) / 255.0),
		mhydSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mhydSRGBToLinear(c float64) float64 {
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

func mhydWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhydrant-*.tmp")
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
