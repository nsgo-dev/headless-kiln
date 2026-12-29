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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mgtrDefaultPreset   = "electric"
	mgtrDefaultStand    = true
	mgtrDefaultSegments = 24
	mgtrDefaultSeed     = int64(1)

	mgtrMinLength    = 0.35
	mgtrMaxLength    = 3.00
	mgtrMinBodyWidth = 0.12
	mgtrMaxBodyWidth = 1.20
	mgtrMinBodyDepth = 0.015
	mgtrMaxBodyDepth = 0.50
	mgtrMinStrings   = 4
	mgtrMaxStrings   = 12
	mgtrMinFrets     = 8
	mgtrMaxFrets     = 28
	mgtrMinSegments  = 8
	mgtrMaxSegments  = 64
)

// MeshGuitarOptions configures BuildMeshGuitar and WriteMeshGuitarGLB.
type MeshGuitarOptions struct {
	Preset      string
	Length      float64
	BodyWidth   float64
	BodyDepth   float64
	Strings     int
	Frets       int
	Stand       bool
	Segments    int
	Seed        int64
	BodyColor   string
	GuardColor  string
	NeckColor   string
	ChromeColor string
	StringColor string
}

// DefaultMeshGuitarOptions returns the default procedural guitar/lute generator options.
// Zero values for dimensions, strings, frets, and colors resolve to preset-specific defaults.
func DefaultMeshGuitarOptions() MeshGuitarOptions {
	return MeshGuitarOptions{
		Preset:   mgtrDefaultPreset,
		Stand:    mgtrDefaultStand,
		Segments: mgtrDefaultSegments,
		Seed:     mgtrDefaultSeed,
	}
}

// MeshGuitarReport summarizes a BuildMeshGuitar or WriteMeshGuitarGLB run.
type MeshGuitarReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	BodyWidth float64    `json:"bodyWidth"`
	BodyDepth float64    `json:"bodyDepth"`
	Strings   int        `json:"strings"`
	Frets     int        `json:"frets"`
	Stand     bool       `json:"stand"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgtrPresetSpec struct {
	length      float64
	bodyWidth   float64
	bodyDepth   float64
	strings     int
	frets       int
	bodyColor   string
	guardColor  string
	neckColor   string
	chromeColor string
	stringColor string
	bodyRough   float32
	bodyMetal   float32
	guardRough  float32
	guardMetal  float32
	neckRough   float32
	chromeRough float32
	chromeMetal float32
	stringRough float32
	stringMetal float32
}

func mgtrPresetDefaults(preset string) (mgtrPresetSpec, bool) {
	switch preset {
	case "electric":
		return mgtrPresetSpec{
			length: 1.00, bodyWidth: 0.33, bodyDepth: 0.045, strings: 6, frets: 22,
			bodyColor: "#c82820", guardColor: "#3b2016", neckColor: "#d8b47c",
			chromeColor: "#d8dde2", stringColor: "#c0c8d0",
			bodyRough: 0.18, bodyMetal: 0.10, guardRough: 0.36, guardMetal: 0.02,
			neckRough: 0.42, chromeRough: 0.16, chromeMetal: 0.92,
			stringRough: 0.24, stringMetal: 0.86,
		}, true
	case "acoustic":
		return mgtrPresetSpec{
			length: 1.02, bodyWidth: 0.40, bodyDepth: 0.112, strings: 6, frets: 20,
			bodyColor: "#dfb070", guardColor: "#3d2116", neckColor: "#7a4224",
			chromeColor: "#d4c49c", stringColor: "#c8a45c",
			bodyRough: 0.38, bodyMetal: 0.0, guardRough: 0.44, guardMetal: 0.0,
			neckRough: 0.48, chromeRough: 0.22, chromeMetal: 0.84,
			stringRough: 0.28, stringMetal: 0.82,
		}, true
	case "flyingv":
		return mgtrPresetSpec{
			length: 1.08, bodyWidth: 0.43, bodyDepth: 0.044, strings: 6, frets: 22,
			bodyColor: "#181a20", guardColor: "#dcd8d0", neckColor: "#2c2420",
			chromeColor: "#dce2e8", stringColor: "#c8cfd6",
			bodyRough: 0.16, bodyMetal: 0.18, guardRough: 0.28, guardMetal: 0.04,
			neckRough: 0.38, chromeRough: 0.14, chromeMetal: 0.94,
			stringRough: 0.22, stringMetal: 0.88,
		}, true
	case "bass":
		return mgtrPresetSpec{
			length: 1.16, bodyWidth: 0.35, bodyDepth: 0.046, strings: 4, frets: 20,
			bodyColor: "#1e4d8c", guardColor: "#402218", neckColor: "#d6b078",
			chromeColor: "#d8dde2", stringColor: "#b8c0c8",
			bodyRough: 0.20, bodyMetal: 0.14, guardRough: 0.36, guardMetal: 0.02,
			neckRough: 0.42, chromeRough: 0.16, chromeMetal: 0.92,
			stringRough: 0.26, stringMetal: 0.88,
		}, true
	case "lute":
		return mgtrPresetSpec{
			length: 0.78, bodyWidth: 0.32, bodyDepth: 0.145, strings: 8, frets: 12,
			bodyColor: "#cfa062", guardColor: "#4a2818", neckColor: "#724022",
			chromeColor: "#c8a24a", stringColor: "#e2d4b4",
			bodyRough: 0.48, bodyMetal: 0.0, guardRough: 0.56, guardMetal: 0.0,
			neckRough: 0.52, chromeRough: 0.34, chromeMetal: 0.72,
			stringRough: 0.58, stringMetal: 0.05,
		}, true
	default:
		return mgtrPresetSpec{}, false
	}
}

type mgtrNormalizedOpts struct {
	preset      string
	spec        mgtrPresetSpec
	length      float64
	bodyWidth   float64
	bodyDepth   float64
	strings     int
	frets       int
	stand       bool
	segments    int
	seed        int64
	bodyColor   [3]float64
	guardColor  [3]float64
	neckColor   [3]float64
	chromeColor [3]float64
	stringColor [3]float64
}

func mgtrNormalizeOptions(opts MeshGuitarOptions) (mgtrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgtrDefaultPreset
	}
	spec, ok := mgtrPresetDefaults(preset)
	if !ok {
		return mgtrNormalizedOpts{}, fmt.Errorf("gen mesh guitar: unsupported preset %q (want electric, acoustic, flyingv, bass, or lute)", opts.Preset)
	}

	length := opts.Length
	if length == 0 {
		length = spec.length
	}
	if !mgtrIsFinite(length) || length < mgtrMinLength || length > mgtrMaxLength {
		return mgtrNormalizedOpts{}, fmt.Errorf("gen mesh guitar: length must be finite and in [%.2f, %.2f], got %v", mgtrMinLength, mgtrMaxLength, opts.Length)
	}

	bodyWidth := opts.BodyWidth
	if bodyWidth == 0 {
		bodyWidth = spec.bodyWidth * (length / spec.length)
	}
	if !mgtrIsFinite(bodyWidth) || bodyWidth < mgtrMinBodyWidth || bodyWidth > mgtrMaxBodyWidth {
		return mgtrNormalizedOpts{}, fmt.Errorf("gen mesh guitar: body-width must be finite and in [%.2f, %.2f], got %v", mgtrMinBodyWidth, mgtrMaxBodyWidth, opts.BodyWidth)
	}

	bodyDepth := opts.BodyDepth
	if bodyDepth == 0 {
		bodyDepth = spec.bodyDepth * (length / spec.length)
	}
	if !mgtrIsFinite(bodyDepth) || bodyDepth < mgtrMinBodyDepth || bodyDepth > mgtrMaxBodyDepth {
		return mgtrNormalizedOpts{}, fmt.Errorf("gen mesh guitar: body-depth must be finite and in [%.3f, %.2f], got %v", mgtrMinBodyDepth, mgtrMaxBodyDepth, opts.BodyDepth)
	}

	strCount := opts.Strings
	if strCount == 0 {
		strCount = spec.strings
	}
	if strCount < mgtrMinStrings || strCount > mgtrMaxStrings {
		return mgtrNormalizedOpts{}, fmt.Errorf("gen mesh guitar: strings must be in [%d, %d], got %d", mgtrMinStrings, mgtrMaxStrings, opts.Strings)
	}

	fretCount := opts.Frets
	if fretCount == 0 {
		fretCount = spec.frets
	}
	if fretCount < mgtrMinFrets || fretCount > mgtrMaxFrets {
		return mgtrNormalizedOpts{}, fmt.Errorf("gen mesh guitar: frets must be in [%d, %d], got %d", mgtrMinFrets, mgtrMaxFrets, opts.Frets)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mgtrDefaultSegments
	}
	if segments < mgtrMinSegments || segments > mgtrMaxSegments {
		return mgtrNormalizedOpts{}, fmt.Errorf("gen mesh guitar: segments must be in [%d, %d], got %d", mgtrMinSegments, mgtrMaxSegments, opts.Segments)
	}

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		rgb, err := mgtrParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	bodyCol, err := parseColor(opts.BodyColor, spec.bodyColor, "body-color")
	if err != nil {
		return mgtrNormalizedOpts{}, err
	}
	guardCol, err := parseColor(opts.GuardColor, spec.guardColor, "guard-color")
	if err != nil {
		return mgtrNormalizedOpts{}, err
	}
	neckCol, err := parseColor(opts.NeckColor, spec.neckColor, "neck-color")
	if err != nil {
		return mgtrNormalizedOpts{}, err
	}
	chromeCol, err := parseColor(opts.ChromeColor, spec.chromeColor, "chrome-color")
	if err != nil {
		return mgtrNormalizedOpts{}, err
	}
	stringCol, err := parseColor(opts.StringColor, spec.stringColor, "string-color")
	if err != nil {
		return mgtrNormalizedOpts{}, err
	}

	return mgtrNormalizedOpts{
		preset:      preset,
		spec:        spec,
		length:      length,
		bodyWidth:   bodyWidth,
		bodyDepth:   bodyDepth,
		strings:     strCount,
		frets:       fretCount,
		stand:       opts.Stand,
		segments:    segments,
		seed:        opts.Seed,
		bodyColor:   bodyCol,
		guardColor:  guardCol,
		neckColor:   neckCol,
		chromeColor: chromeCol,
		stringColor: stringCol,
	}, nil
}

type mgtrBuffers struct {
	body    *mgtrSubmesh
	guard   *mgtrSubmesh
	neck    *mgtrSubmesh
	chrome  *mgtrSubmesh
	strings *mgtrSubmesh
}

// BuildMeshGuitar constructs a deterministic procedural guitar or medieval lute prop model.
func BuildMeshGuitar(opts MeshGuitarOptions) (*scenemodel.Built, MeshGuitarReport, error) {
	cfg, err := mgtrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGuitarReport{}, err
	}

	bufs := mgtrBuffers{
		body:    &mgtrSubmesh{},
		guard:   &mgtrSubmesh{},
		neck:    &mgtrSubmesh{},
		chrome:  &mgtrSubmesh{},
		strings: &mgtrSubmesh{},
	}
	rng := mgtrNewRNG(cfg.seed)

	switch cfg.preset {
	case "electric":
		mgtrBuildElectric(cfg, rng, bufs)
	case "acoustic":
		mgtrBuildAcoustic(cfg, rng, bufs)
	case "flyingv":
		mgtrBuildFlyingV(cfg, rng, bufs)
	case "bass":
		mgtrBuildBass(cfg, rng, bufs)
	case "lute":
		mgtrBuildLute(cfg, rng, bufs)
	}

	if cfg.stand {
		// Lift instrument slightly into the stand cradle, then add the display stand.
		lift := 0.055 * cfg.length
		for _, sm := range []*mgtrSubmesh{bufs.body, bufs.guard, bufs.neck, bufs.chrome, bufs.strings} {
			sm.TranslateY(lift)
		}
		if cfg.preset == "lute" {
			mgtrAddLuteStand(cfg, lift, bufs.neck, bufs.guard)
		} else {
			mgtrAddAFrameStand(cfg, lift, bufs.strings, bufs.guard)
		}
	}

	// Ground the complete prop cleanly so minY == 0.
	allMeshes := []*mgtrSubmesh{bufs.body, bufs.guard, bufs.neck, bufs.chrome, bufs.strings}
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		for _, sm := range allMeshes {
			sm.TranslateY(-minY)
		}
	}

	matSpecs := []struct {
		name  string
		sm    *mgtrSubmesh
		color [3]float64
		rough float32
		metal float32
	}{
		{"guitar_body", bufs.body, cfg.bodyColor, cfg.spec.bodyRough, cfg.spec.bodyMetal},
		{"guitar_guard", bufs.guard, cfg.guardColor, cfg.spec.guardRough, cfg.spec.guardMetal},
		{"guitar_neck", bufs.neck, cfg.neckColor, cfg.spec.neckRough, 0.0},
		{"guitar_chrome", bufs.chrome, cfg.chromeColor, cfg.spec.chromeRough, cfg.spec.chromeMetal},
		{"guitar_strings", bufs.strings, cfg.stringColor, cfg.spec.stringRough, cfg.spec.stringMetal},
	}

	parts := make([]scenemodel.Part, 0, len(matSpecs))
	matNames := make([]string, 0, len(matSpecs))
	for _, ms := range matSpecs {
		if len(ms.sm.positions) == 0 || len(ms.sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: ms.sm.positions,
				Normals:   ms.sm.normals,
				UVs:       ms.sm.uvs,
				Indices:   ms.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: ms.name,
				BaseColor: math3d.Vec4{
					X: float32(ms.color[0]),
					Y: float32(ms.color[1]),
					Z: float32(ms.color[2]),
					W: 1.0,
				},
				Roughness: ms.rough,
				Metallic:  ms.metal,
			},
		})
		matNames = append(matNames, ms.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("guitar")
	if err := root.AddChild(node); err != nil {
		return nil, MeshGuitarReport{}, fmt.Errorf("gen mesh guitar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"guitar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "guitar",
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

	rep := MeshGuitarReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		BodyWidth: cfg.bodyWidth,
		BodyDepth: cfg.bodyDepth,
		Strings:   cfg.strings,
		Frets:     cfg.frets,
		Stand:     cfg.stand,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgtrCleanVec3(bMin),
		BoundsMax: mgtrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGuitarGLB generates a procedural guitar or lute prop and writes it atomically to outPath.
func WriteMeshGuitarGLB(outPath string, opts MeshGuitarOptions) (MeshGuitarReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGuitarReport{}, errors.New("gen mesh guitar: output path is required")
	}

	built, rep, err := BuildMeshGuitar(opts)
	if err != nil {
		return MeshGuitarReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGuitarReport{}, fmt.Errorf("gen mesh guitar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGuitarReport{}, fmt.Errorf("gen mesh guitar: mkdir: %w", err)
	}
	if err := mgtrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGuitarReport{}, fmt.Errorf("gen mesh guitar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Geometry accumulator and primitives
// -----------------------------------------------------------------------------

type mgtrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgtrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgtrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgtrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgtrSubmesh) TranslateY(dy float64) {
	d := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += d
	}
}

type mgtrVec2 struct {
	x, y float64
}

type mgtrVec3 struct {
	x, y, z float64
}

func mgtrAdd3(a, b mgtrVec3) mgtrVec3 { return mgtrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mgtrSub3(a, b mgtrVec3) mgtrVec3 { return mgtrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mgtrScale3(a mgtrVec3, s float64) mgtrVec3 { return mgtrVec3{a.x * s, a.y * s, a.z * s} }

func mgtrCross3(a, b mgtrVec3) mgtrVec3 {
	return mgtrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mgtrUnit3(a mgtrVec3) mgtrVec3 {
	nx, ny, nz := mgtrNormalize3(a.x, a.y, a.z)
	return mgtrVec3{nx, ny, nz}
}

func mgtrOrthoBasis(axis mgtrVec3) (mgtrVec3, mgtrVec3, mgtrVec3) {
	w := mgtrUnit3(axis)
	ref := mgtrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mgtrVec3{1, 0, 0}
	}
	u := mgtrUnit3(mgtrCross3(ref, w))
	v := mgtrUnit3(mgtrCross3(w, u))
	return u, v, w
}

// mgtrPolygonSignedArea computes twice the signed area (> 0 for CCW in XY).
func mgtrPolygonSignedArea(pts []mgtrVec2) float64 {
	area := 0.0
	n := len(pts)
	for i := 0; i < n; i++ {
		p := pts[i]
		q := pts[(i+1)%n]
		area += p.x*q.y - q.x*p.y
	}
	return area
}

func mgtrEnsureCCW(pts []mgtrVec2) []mgtrVec2 {
	out := make([]mgtrVec2, len(pts))
	copy(out, pts)
	if mgtrPolygonSignedArea(out) < 0 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

func mgtrCross2(a, b, c mgtrVec2) float64 {
	return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
}

func mgtrPointInTri2(p, a, b, c mgtrVec2) bool {
	c1 := mgtrCross2(a, b, p)
	c2 := mgtrCross2(b, c, p)
	c3 := mgtrCross2(c, a, p)
	return c1 >= -1e-10 && c2 >= -1e-10 && c3 >= -1e-10
}

// mgtrTriangulateCCW ear-clips a simple CCW 2D polygon into index triples.
func mgtrTriangulateCCW(pts []mgtrVec2) [][3]int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := 0; i < n; i++ {
		idx[i] = i
	}
	tris := make([][3]int, 0, n-2)

	maxIters := n * n
	for iter := 0; len(idx) > 3 && iter < maxIters; iter++ {
		clipped := false
		m := len(idx)
		for i := 0; i < m; i++ {
			ia := idx[(i+m-1)%m]
			ib := idx[i]
			ic := idx[(i+1)%m]
			a, b, c := pts[ia], pts[ib], pts[ic]
			if mgtrCross2(a, b, c) <= 1e-12 {
				continue
			}
			containsOther := false
			for j := 0; j < m; j++ {
				ij := idx[j]
				if ij == ia || ij == ib || ij == ic {
					continue
				}
				if mgtrPointInTri2(pts[ij], a, b, c) {
					containsOther = true
					break
				}
			}
			if containsOther {
				continue
			}
			tris = append(tris, [3]int{ia, ib, ic})
			idx = append(idx[:i], idx[i+1:]...)
			clipped = true
			break
		}
		if !clipped {
			// Fallback clip for nearly collinear vertices.
			ia, ib, ic := idx[0], idx[1], idx[2]
			tris = append(tris, [3]int{ia, ib, ic})
			idx = append(idx[:1], idx[2:]...)
		}
	}
	if len(idx) == 3 {
		tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
	}
	return tris
}

// mgtrResampleClosed resamples a closed polyline to approximately targetCount vertices using Catmull-Rom smoothing.
func mgtrResampleClosed(ctrl []mgtrVec2, subdivisions int) []mgtrVec2 {
	n := len(ctrl)
	if n < 3 || subdivisions < 1 {
		return ctrl
	}
	out := make([]mgtrVec2, 0, n*subdivisions)
	for i := 0; i < n; i++ {
		p0 := ctrl[(i+n-1)%n]
		p1 := ctrl[i]
		p2 := ctrl[(i+1)%n]
		p3 := ctrl[(i+2)%n]
		for s := 0; s < subdivisions; s++ {
			t := float64(s) / float64(subdivisions)
			t2 := t * t
			t3 := t2 * t
			x := 0.5 * ((2 * p1.x) + (-p0.x+p2.x)*t + (2*p0.x-5*p1.x+4*p2.x-p3.x)*t2 + (-p0.x+3*p1.x-3*p2.x+p3.x)*t3)
			y := 0.5 * ((2 * p1.y) + (-p0.y+p2.y)*t + (2*p0.y-5*p1.y+4*p2.y-p3.y)*t2 + (-p0.y+3*p1.y-3*p2.y+p3.y)*t3)
			out = append(out, mgtrVec2{x, y})
		}
	}
	return out
}

// mgtrAddExtrudedContour extrudes a closed 2D XY contour from zBack to zFront with optional front/back bevels.
func mgtrAddExtrudedContour(m *mgtrSubmesh, contour []mgtrVec2, zBack, zFront, bevel float64, smoothSides bool) {
	pts := mgtrEnsureCCW(contour)
	n := len(pts)
	if n < 3 || zFront <= zBack+1e-8 {
		return
	}

	minX, maxX := pts[0].x, pts[0].x
	minY, maxY := pts[0].y, pts[0].y
	perim := 0.0
	arcU := make([]float64, n+1)
	for i := 0; i < n; i++ {
		p := pts[i]
		if p.x < minX {
			minX = p.x
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
		q := pts[(i+1)%n]
		perim += math.Hypot(q.x-p.x, q.y-p.y)
		arcU[i+1] = perim
	}
	spanX := math.Max(maxX-minX, 1e-6)
	spanY := math.Max(maxY-minY, 1e-6)
	if perim < 1e-6 {
		perim = 1.0
	}
	for i := range arcU {
		arcU[i] /= perim
	}

	// Compute outward 2D vertex normals for smooth bevel & sides.
	outNorm := make([]mgtrVec2, n)
	for i := 0; i < n; i++ {
		prev := pts[(i+n-1)%n]
		curr := pts[i]
		next := pts[(i+1)%n]
		e1x, e1y := curr.x-prev.x, curr.y-prev.y
		e2x, e2y := next.x-curr.x, next.y-curr.y
		l1 := math.Hypot(e1x, e1y)
		l2 := math.Hypot(e2x, e2y)
		nx, ny := 0.0, 0.0
		if l1 > 1e-9 {
			nx += e1y / l1
			ny += -e1x / l1
		}
		if l2 > 1e-9 {
			nx += e2y / l2
			ny += -e2x / l2
		}
		ln := math.Hypot(nx, ny)
		if ln > 1e-9 {
			outNorm[i] = mgtrVec2{nx / ln, ny / ln}
		} else {
			outNorm[i] = mgtrVec2{1, 0}
		}
	}

	maxBevel := 0.28 * (zFront - zBack)
	if bevel > maxBevel {
		bevel = maxBevel
	}
	if bevel < 0 {
		bevel = 0
	}

	// Build Z rings: back inset -> back edge -> front edge -> front inset.
	type mgtrRing struct {
		pts []mgtrVec2
		z   float64
		v   float64
	}
	var rings []mgtrRing
	insetPts := func(d float64) []mgtrVec2 {
		if d <= 1e-9 {
			return pts
		}
		res := make([]mgtrVec2, n)
		for i := 0; i < n; i++ {
			res[i] = mgtrVec2{pts[i].x - outNorm[i].x*d, pts[i].y - outNorm[i].y*d}
		}
		return res
	}

	if bevel > 1e-6 {
		in := insetPts(bevel)
		rings = []mgtrRing{
			{pts: in, z: zBack, v: 0.0},
			{pts: pts, z: zBack + bevel, v: 0.15},
			{pts: pts, z: zFront - bevel, v: 0.85},
			{pts: in, z: zFront, v: 1.0},
		}
	} else {
		rings = []mgtrRing{
			{pts: pts, z: zBack, v: 0.0},
			{pts: pts, z: zFront, v: 1.0},
		}
	}

	// Side walls between consecutive rings.
	for r := 0; r < len(rings)-1; r++ {
		r0 := rings[r]
		r1 := rings[r+1]
		dz := r1.z - r0.z
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			a := mgtrVec3{r0.pts[i].x, r0.pts[i].y, r0.z}
			b := mgtrVec3{r0.pts[j].x, r0.pts[j].y, r0.z}
			c := mgtrVec3{r1.pts[j].x, r1.pts[j].y, r1.z}
			d := mgtrVec3{r1.pts[i].x, r1.pts[i].y, r1.z}

			// Outward face normal from (b-a) x (c-a).
			fn := mgtrUnit3(mgtrCross3(mgtrSub3(b, a), mgtrSub3(c, a)))
			if smoothSides && math.Abs(dz) > 1e-9 {
				// Blend outward 2D vertex normal with bevel slope.
				dr0 := math.Hypot(r1.pts[i].x-r0.pts[i].x, r1.pts[i].y-r0.pts[i].y)
				dr1 := math.Hypot(r1.pts[j].x-r0.pts[j].x, r1.pts[j].y-r0.pts[j].y)
				nz0 := 0.0
				nz1 := 0.0
				if r == 0 && bevel > 1e-6 {
					nz0 = -dr0 / math.Hypot(dr0, dz)
					nz1 = -dr1 / math.Hypot(dr1, dz)
				} else if r == len(rings)-2 && bevel > 1e-6 {
					nz0 = dr0 / math.Hypot(dr0, dz)
					nz1 = dr1 / math.Hypot(dr1, dz)
				}
				nr0 := math.Sqrt(math.Max(0, 1.0-nz0*nz0))
				nr1 := math.Sqrt(math.Max(0, 1.0-nz1*nz1))
				n0 := mgtrUnit3(mgtrVec3{outNorm[i].x * nr0, outNorm[i].y * nr0, nz0})
				n1 := mgtrUnit3(mgtrVec3{outNorm[j].x * nr1, outNorm[j].y * nr1, nz1})

				va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, arcU[i], r0.v)
				vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, arcU[i+1], r0.v)
				vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, arcU[i+1], r1.v)
				vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, arcU[i], r1.v)
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			} else {
				va := m.AddVertex(a.x, a.y, a.z, fn.x, fn.y, fn.z, arcU[i], r0.v)
				vb := m.AddVertex(b.x, b.y, b.z, fn.x, fn.y, fn.z, arcU[i+1], r0.v)
				vc := m.AddVertex(c.x, c.y, c.z, fn.x, fn.y, fn.z, arcU[i+1], r1.v)
				vd := m.AddVertex(d.x, d.y, d.z, fn.x, fn.y, fn.z, arcU[i], r1.v)
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			}
		}
	}

	// Front cap (+Z) and back cap (-Z) using ear-clipping triangulation.
	frontPts := rings[len(rings)-1].pts
	backPts := rings[0].pts
	tris := mgtrTriangulateCCW(frontPts)

	frontIdx := make([]uint32, n)
	backIdx := make([]uint32, n)
	for i := 0; i < n; i++ {
		uf := (frontPts[i].x - minX) / spanX
		vf := (frontPts[i].y - minY) / spanY
		frontIdx[i] = m.AddVertex(frontPts[i].x, frontPts[i].y, zFront, 0, 0, 1, uf, vf)

		ub := (backPts[i].x - minX) / spanX
		vb := (backPts[i].y - minY) / spanY
		backIdx[i] = m.AddVertex(backPts[i].x, backPts[i].y, zBack, 0, 0, -1, 1.0-ub, vb)
	}
	for _, tri := range tris {
		m.AddTri(frontIdx[tri[0]], frontIdx[tri[1]], frontIdx[tri[2]])
		m.AddTri(backIdx[tri[0]], backIdx[tri[2]], backIdx[tri[1]])
	}
}

// mgtrAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mgtrAddBox(m *mgtrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	addFace := func(p0, p1, p2, p3 mgtrVec3, nx, ny, nz float64) {
		va := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		vb := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		vc := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
		vd := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// +Z front
	addFace(mgtrVec3{x0, y0, z1}, mgtrVec3{x1, y0, z1}, mgtrVec3{x1, y1, z1}, mgtrVec3{x0, y1, z1}, 0, 0, 1)
	// -Z back
	addFace(mgtrVec3{x1, y0, z0}, mgtrVec3{x0, y0, z0}, mgtrVec3{x0, y1, z0}, mgtrVec3{x1, y1, z0}, 0, 0, -1)
	// +X right
	addFace(mgtrVec3{x1, y0, z1}, mgtrVec3{x1, y0, z0}, mgtrVec3{x1, y1, z0}, mgtrVec3{x1, y1, z1}, 1, 0, 0)
	// -X left
	addFace(mgtrVec3{x0, y0, z0}, mgtrVec3{x0, y0, z1}, mgtrVec3{x0, y1, z1}, mgtrVec3{x0, y1, z0}, -1, 0, 0)
	// +Y top
	addFace(mgtrVec3{x0, y1, z1}, mgtrVec3{x1, y1, z1}, mgtrVec3{x1, y1, z0}, mgtrVec3{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	addFace(mgtrVec3{x0, y0, z0}, mgtrVec3{x1, y0, z0}, mgtrVec3{x1, y0, z1}, mgtrVec3{x0, y0, z1}, 0, -1, 0)
}

// mgtrAddOrientedBox builds a rectangular prism along p0 -> p1 with cross-section (width along side, thickness along up).
func mgtrAddOrientedBox(m *mgtrSubmesh, p0, p1 mgtrVec3, width, thickness float64, upHint mgtrVec3) {
	axis := mgtrSub3(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || width <= 1e-8 || thickness <= 1e-8 {
		return
	}
	w := mgtrUnit3(axis)
	side := mgtrCross3(upHint, w)
	if math.Sqrt(side.x*side.x+side.y*side.y+side.z*side.z) < 1e-6 {
		side = mgtrCross3(mgtrVec3{1, 0, 0}, w)
	}
	u := mgtrUnit3(side)
	v := mgtrUnit3(mgtrCross3(w, u))

	hw := width * 0.5
	ht := thickness * 0.5
	corner := func(base mgtrVec3, su, sv float64) mgtrVec3 {
		return mgtrAdd3(base, mgtrAdd3(mgtrScale3(u, su*hw), mgtrScale3(v, sv*ht)))
	}

	c000 := corner(p0, -1, -1)
	c100 := corner(p0, 1, -1)
	c110 := corner(p0, 1, 1)
	c010 := corner(p0, -1, 1)
	c001 := corner(p1, -1, -1)
	c101 := corner(p1, 1, -1)
	c111 := corner(p1, 1, 1)
	c011 := corner(p1, -1, 1)

	addFace := func(a, b, c, d mgtrVec3, n mgtrVec3) {
		va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// +u, -u, +v, -v, +w, -w
	addFace(c100, c110, c111, c101, u)
	addFace(c010, c000, c001, c011, mgtrScale3(u, -1))
	addFace(c010, c011, c111, c110, v)
	addFace(c000, c100, c101, c001, mgtrScale3(v, -1))
	addFace(c001, c101, c111, c011, w)
	addFace(c000, c010, c110, c100, mgtrScale3(w, -1))
}

// mgtrAddCylinder builds an oriented frustum/cylinder along p0 -> p1 with outward unit normals and UVs.
func mgtrAddCylinder(m *mgtrSubmesh, p0, p1 mgtrVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mgtrSub3(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 || (r0 <= 1e-8 && r1 <= 1e-8) {
		return
	}
	uAxis, vAxis, wAxis := mgtrOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mgtrVec3, rad, angle float64) mgtrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mgtrAdd3(base, mgtrAdd3(mgtrScale3(uAxis, rad*c), mgtrScale3(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mgtrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mgtrAdd3(mgtrScale3(uAxis, c), mgtrScale3(vAxis, s))
		return mgtrUnit3(mgtrAdd3(mgtrScale3(radDir, nr), mgtrScale3(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)
		n0 := ringNorm(t0)
		n1 := ringNorm(t1)

		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		if r0 > 1e-8 {
			m.AddTri(va, vb, vc)
		}
		if r1 > 1e-8 {
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mgtrScale3(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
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
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mgtrAddTorus builds a closed torus ring centered at center with symmetry normal along axis.
func mgtrAddTorus(m *mgtrSubmesh, center, axis mgtrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mgtrOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mgtrVec3, mgtrVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mgtrAdd3(mgtrScale3(uAxis, ca), mgtrScale3(vAxis, sa))
		n := mgtrUnit3(mgtrAdd3(mgtrScale3(radDir, cb), mgtrScale3(wAxis, sb)))
		p := mgtrAdd3(center, mgtrAdd3(mgtrScale3(radDir, majorR+minorR*cb), mgtrScale3(wAxis, minorR*sb)))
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

// mgtrAddRoundedNeck builds a C-profile sculpted guitar neck (flat front at zFlat, rounded back in -Z).
func mgtrAddRoundedNeck(m *mgtrSubmesh, yStart, yEnd, wStart, wEnd, zFlat, dStart, dEnd float64, lenSegs, arcSegs int) {
	if lenSegs < 1 || arcSegs < 4 || yEnd <= yStart+1e-8 {
		return
	}
	evalRing := func(ty float64) (y, hw, d float64) {
		y = yStart + (yEnd-yStart)*ty
		hw = 0.5 * (wStart + (wEnd-wStart)*ty)
		d = dStart + (dEnd-dStart)*ty
		return
	}

	// Curved back surface: phi in [0, pi], x = hw * cos(phi), z = zFlat - d * sin(phi).
	for i := 0; i < lenSegs; i++ {
		t0 := float64(i) / float64(lenSegs)
		t1 := float64(i+1) / float64(lenSegs)
		y0, hw0, d0 := evalRing(t0)
		y1, hw1, d1 := evalRing(t1)

		for s := 0; s < arcSegs; s++ {
			p0 := math.Pi * float64(s) / float64(arcSegs)
			p1 := math.Pi * float64(s+1) / float64(arcSegs)
			u0 := float64(s) / float64(arcSegs)
			u1 := float64(s+1) / float64(arcSegs)

			c0, s0 := math.Cos(p0), math.Sin(p0)
			c1, s1 := math.Cos(p1), math.Sin(p1)

			a := mgtrVec3{hw0 * c0, y0, zFlat - d0*s0}
			b := mgtrVec3{hw0 * c1, y0, zFlat - d0*s1}
			c := mgtrVec3{hw1 * c1, y1, zFlat - d1*s1}
			dd := mgtrVec3{hw1 * c0, y1, zFlat - d1*s0}

			// Outward normal on ellipse (hw*cos, -d*sin): proportional to (d*cos, -hw*sin).
			n0 := mgtrUnit3(mgtrVec3{d0 * c0, 0, -hw0 * s0})
			n1 := mgtrUnit3(mgtrVec3{d0 * c1, 0, -hw0 * s1})
			n2 := mgtrUnit3(mgtrVec3{d1 * c1, 0, -hw1 * s1})
			n3 := mgtrUnit3(mgtrVec3{d1 * c0, 0, -hw1 * s0})

			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, t0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, t0)
			vc := m.AddVertex(c.x, c.y, c.z, n2.x, n2.y, n2.z, u1, t1)
			vd := m.AddVertex(dd.x, dd.y, dd.z, n3.x, n3.y, n3.z, u0, t1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}

		// Flat front face (+Z) of neck under fretboard.
		va := m.AddVertex(-hw0, y0, zFlat, 0, 0, 1, 0, t0)
		vb := m.AddVertex(hw0, y0, zFlat, 0, 0, 1, 1, t0)
		vc := m.AddVertex(hw1, y1, zFlat, 0, 0, 1, 1, t1)
		vd := m.AddVertex(-hw1, y1, zFlat, 0, 0, 1, 0, t1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// Bottom heel cap (-Y) and top nut cap (+Y).
	capEnd := func(y, hw, d, ny float64) {
		center := m.AddVertex(0, y, zFlat-d*0.35, 0, ny, 0, 0.5, 0.5)
		ring := make([]uint32, arcSegs+1)
		for s := 0; s <= arcSegs; s++ {
			phi := math.Pi * float64(s) / float64(arcSegs)
			x := hw * math.Cos(phi)
			z := zFlat - d*math.Sin(phi)
			ring[s] = m.AddVertex(x, y, z, 0, ny, 0, 0.5+0.5*math.Cos(phi), 0.5+0.5*math.Sin(phi))
		}
		for s := 0; s < arcSegs; s++ {
			if ny < 0 {
				m.AddTri(center, ring[s+1], ring[s])
			} else {
				m.AddTri(center, ring[s], ring[s+1])
			}
		}
		if ny < 0 {
			m.AddTri(center, ring[0], ring[arcSegs])
		} else {
			m.AddTri(center, ring[arcSegs], ring[0])
		}
	}
	capEnd(yStart, wStart*0.5, dStart, -1)
	capEnd(yEnd, wEnd*0.5, dEnd, 1)
}

// mgtrAddFretboard adds a tapered fretboard, metallic fret wires, nut, and fret inlays.
func mgtrAddFretboard(guard, chrome *mgtrSubmesh, yStart, yNut, wStart, wNut, zBase, thickness float64, frets int, sharkfin bool) {
	zTop := zBase + thickness
	contour := []mgtrVec2{
		{-wStart * 0.5, yStart},
		{wStart * 0.5, yStart},
		{wNut * 0.5, yNut},
		{-wNut * 0.5, yNut},
	}
	mgtrAddExtrudedContour(guard, contour, zBase, zTop, thickness*0.18, false)

	// Nut at yNut.
	nutH := thickness * 0.95
	nutThick := (yNut - yStart) * 0.012
	mgtrAddBox(chrome, 0, yNut-nutThick*0.4, zTop+nutH*0.45, wNut*1.01, nutThick, nutH)

	// Compute realistic 12-TET fret spacing mapped onto [yStart, yNut].
	scaleSpan := yNut - yStart
	maxRatio := 1.0 - math.Pow(2.0, -float64(frets)/12.0)
	if maxRatio < 0.2 {
		maxRatio = 0.2
	}
	fretY := func(f int) float64 {
		r := (1.0 - math.Pow(2.0, -float64(f)/12.0)) / maxRatio
		return yNut - r*scaleSpan*0.96
	}
	widthAt := func(y float64) float64 {
		t := (y - yStart) / math.Max(scaleSpan, 1e-6)
		return wStart + (wNut-wStart)*t
	}

	fretR := math.Max(thickness*0.16, 0.0008)
	for f := 1; f <= frets; f++ {
		yf := fretY(f)
		wf := widthAt(yf) * 0.98
		mgtrAddCylinder(chrome,
			mgtrVec3{-wf * 0.5, yf, zTop + fretR*0.55},
			mgtrVec3{wf * 0.5, yf, zTop + fretR*0.55},
			fretR, fretR, 6, true, true)
	}

	// Fret inlays at standard marker positions.
	inlayFrets := []int{3, 5, 7, 9, 12, 15, 17, 19, 21, 24}
	for _, f := range inlayFrets {
		if f > frets {
			break
		}
		ym := 0.5 * (fretY(f) + fretY(f-1))
		wm := widthAt(ym)
		inlayR := wm * 0.075
		if sharkfin {
			// Angular diamond/sharkfin marker for metal guitars.
			h := math.Abs(fretY(f-1)-fretY(f)) * 0.36
			w := wm * 0.32
			mgtrAddOrientedBox(chrome,
				mgtrVec3{-w * 0.5, ym - h*0.35, zTop + 0.0005},
				mgtrVec3{w * 0.5, ym + h*0.35, zTop + 0.0005},
				h*0.42, 0.0009, mgtrVec3{0, 0, 1})
		} else if f == 12 || f == 24 {
			for _, sign := range []float64{-1, 1} {
				mgtrAddCylinder(chrome,
					mgtrVec3{sign * wm * 0.22, ym, zTop},
					mgtrVec3{sign * wm * 0.22, ym, zTop + 0.0008},
					inlayR, inlayR, 8, false, true)
			}
		} else {
			mgtrAddCylinder(chrome,
				mgtrVec3{0, ym, zTop},
				mgtrVec3{0, ym, zTop + 0.0008},
				inlayR, inlayR, 8, false, true)
		}
	}
}

// mgtrAddTuningPeg adds one chrome tuning machine (bushing, post, shaft, and button).
func mgtrAddTuningPeg(chrome *mgtrSubmesh, postXY mgtrVec2, zBack, zFront, sideDir, scale float64, cloverleaf bool, rng *mgtrRNG) {
	postR := 0.0038 * scale
	postTop := zFront + 0.017*scale
	// Bushing washer + post on front face.
	mgtrAddCylinder(chrome,
		mgtrVec3{postXY.x, postXY.y, zFront - 0.001*scale},
		mgtrVec3{postXY.x, postXY.y, zFront + 0.004*scale},
		postR*1.65, postR*1.5, 10, false, true)
	mgtrAddCylinder(chrome,
		mgtrVec3{postXY.x, postXY.y, zFront},
		mgtrVec3{postXY.x, postXY.y, postTop},
		postR, postR*0.92, 10, false, true)

	// Rear gear housing.
	zGear := zBack - 0.006*scale
	mgtrAddBox(chrome, postXY.x, postXY.y, zGear, 0.014*scale, 0.014*scale, 0.012*scale)

	// Lateral shaft + button pointing outward along sideDir (-1 or +1 in X).
	shaftLen := 0.022 * scale
	if cloverleaf {
		shaftLen = 0.028 * scale
	}
	p0 := mgtrVec3{postXY.x, postXY.y, zGear}
	p1 := mgtrVec3{postXY.x + sideDir*shaftLen, postXY.y, zGear}
	mgtrAddCylinder(chrome, p0, p1, 0.0028*scale, 0.0028*scale, 8, false, true)

	// Button with subtle deterministic rotation around X axis.
	rot := (rng.Float64() - 0.5) * 0.45
	btnW := 0.016 * scale
	btnH := 0.011 * scale
	btnT := 0.0045 * scale
	if cloverleaf {
		// Oversized 3-lobed bass cloverleaf key.
		lobeR := 0.011 * scale
		base := mgtrVec3{p1.x + sideDir*lobeR*0.8, p1.y, p1.z}
		offsets := [][2]float64{
			{0.0, 0.0},
			{0.65 * lobeR * sideDir, 0.55 * lobeR},
			{0.65 * lobeR * sideDir, -0.55 * lobeR},
			{1.05 * lobeR * sideDir, 0.0},
		}
		for _, off := range offsets {
			c := mgtrVec3{base.x + off[0], base.y + off[1]*math.Cos(rot), base.z + off[1]*math.Sin(rot)}
			mgtrAddCylinder(chrome,
				mgtrVec3{c.x, c.y, c.z - btnT*0.55},
				mgtrVec3{c.x, c.y, c.z + btnT*0.55},
				lobeR*0.62, lobeR*0.62, 10, true, true)
		}
	} else {
		pStart := mgtrVec3{p1.x, p1.y, p1.z}
		pEnd := mgtrVec3{p1.x + sideDir*btnW, p1.y, p1.z}
		up := mgtrVec3{0, math.Cos(rot), math.Sin(rot)}
		mgtrAddOrientedBox(chrome, pStart, pEnd, btnT, btnH, up)
	}
}

// mgtrAddStrings runs count taut strings from bridge across nut to tuning posts with graduated gauges.
func mgtrAddStrings(m *mgtrSubmesh, count int, bridgeY, bridgeSpan, zBridge, nutY, nutSpan, zNut float64, postTargets []mgtrVec3, baseRadius float64) {
	if count < 1 {
		return
	}
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		// Bass strings (-X, i=0) are thicker than treble strings (+X, i=count-1).
		gauge := baseRadius * (1.35 - 0.65*t)
		xb := (t - 0.5) * bridgeSpan
		xn := (t - 0.5) * nutSpan
		pBridge := mgtrVec3{xb, bridgeY, zBridge}
		pNut := mgtrVec3{xn, nutY, zNut}

		mgtrAddCylinder(m, pBridge, pNut, gauge, gauge, 6, true, true)
		if i < len(postTargets) {
			mgtrAddCylinder(m, pNut, postTargets[i], gauge*0.95, gauge*0.95, 6, true, true)
		}
	}
}

// mgtrAddPickup builds a single-coil or dual-coil humbucker pickup with chrome pole pieces.
func mgtrAddPickup(guard, chrome *mgtrSubmesh, cx, cy, zTop, width, height, tiltRad float64, humbucker bool, poles int) {
	if poles < 4 {
		poles = 6
	}
	ct, st := math.Cos(tiltRad), math.Sin(tiltRad)
	dir := mgtrVec3{ct, st, 0}
	perp := mgtrVec3{-st, ct, 0}
	p0 := mgtrVec3{cx - ct*width*0.5, cy - st*width*0.5, zTop + height*0.5}
	p1 := mgtrVec3{cx + ct*width*0.5, cy + st*width*0.5, zTop + height*0.5}

	if humbucker {
		// Outer chrome mounting bezel + twin coil bobbins.
		bezelDepth := width * 0.48
		mgtrAddOrientedBox(chrome,
			mgtrSub3(p0, mgtrScale3(dir, width*0.07)),
			mgtrAdd3(p1, mgtrScale3(dir, width*0.07)),
			bezelDepth*1.18, height*0.55, mgtrVec3{0, 0, 1})
		for _, sign := range []float64{-1, 1} {
			off := mgtrScale3(perp, sign*bezelDepth*0.26)
			mgtrAddOrientedBox(guard, mgtrAdd3(p0, off), mgtrAdd3(p1, off), bezelDepth*0.44, height*1.05, mgtrVec3{0, 0, 1})
			for i := 0; i < poles; i++ {
				u := (float64(i)/float64(poles-1) - 0.5) * width * 0.78
				px := cx + ct*u + off.x
				py := cy + st*u + off.y
				mgtrAddCylinder(chrome,
					mgtrVec3{px, py, zTop + height*0.85},
					mgtrVec3{px, py, zTop + height*1.25},
					width*0.028, width*0.028, 8, false, true)
			}
		}
	} else {
		// Single-coil pickup cover + 6 chrome pole slugs.
		coilDepth := width * 0.24
		mgtrAddOrientedBox(chrome, p0, p1, coilDepth, height, mgtrVec3{0, 0, 1})
		for i := 0; i < poles; i++ {
			u := (float64(i)/float64(poles-1) - 0.5) * width * 0.78
			px := cx + ct*u
			py := cy + st*u
			mgtrAddCylinder(guard,
				mgtrVec3{px, py, zTop + height*0.8},
				mgtrVec3{px, py, zTop + height*1.18},
				width*0.025, width*0.025, 8, false, true)
		}
	}
}

// mgtrAddKnob builds a volume/tone control knob at (cx, cy) on zTop.
func mgtrAddKnob(chrome *mgtrSubmesh, cx, cy, zTop, radius, height float64, segs int) {
	if segs > 16 {
		segs = 16
	}
	if segs < 8 {
		segs = 8
	}
	mgtrAddCylinder(chrome,
		mgtrVec3{cx, cy, zTop},
		mgtrVec3{cx, cy, zTop + height*0.25},
		radius*1.12, radius*1.05, segs, false, true)
	mgtrAddCylinder(chrome,
		mgtrVec3{cx, cy, zTop + height*0.22},
		mgtrVec3{cx, cy, zTop + height},
		radius, radius*0.92, segs, false, true)
}

// -----------------------------------------------------------------------------
// Preset Builders
// -----------------------------------------------------------------------------

// mgtrBuildElectric constructs a Stratocaster-style double-cutaway solid-body electric guitar.
func mgtrBuildElectric(cfg mgtrNormalizedOpts, rng *mgtrRNG, bufs mgtrBuffers) {
	L := cfg.length
	W := cfg.bodyWidth
	D := cfg.bodyDepth
	zBack := -D * 0.5
	zFront := D * 0.5
	bodyH := 0.46 * L

	// Asymmetric double-cutaway Stratocaster body contour (CCW in XY, bottom at Y = 0).
	ctrl := []mgtrVec2{
		{0.00 * W, 0.00 * bodyH},
		{0.26 * W, 0.02 * bodyH},
		{0.44 * W, 0.12 * bodyH},
		{0.50 * W, 0.28 * bodyH},
		{0.44 * W, 0.45 * bodyH},
		{0.34 * W, 0.57 * bodyH},  // treble waist
		{0.40 * W, 0.72 * bodyH},  // lower (treble) horn outer
		{0.34 * W, 0.85 * bodyH},  // lower horn tip
		{0.24 * W, 0.80 * bodyH},  // treble cutaway inner
		{0.15 * W, 0.73 * bodyH},  // neck pocket treble
		{0.09 * W, 0.80 * bodyH},  // neck pocket top right
		{-0.09 * W, 0.80 * bodyH}, // neck pocket top left
		{-0.16 * W, 0.82 * bodyH}, // bass cutaway inner
		{-0.26 * W, 0.96 * bodyH}, // upper (bass) horn inner
		{-0.36 * W, 1.00 * bodyH}, // upper horn tip
		{-0.44 * W, 0.88 * bodyH}, // upper horn outer
		{-0.41 * W, 0.68 * bodyH}, // bass upper bout
		{-0.38 * W, 0.52 * bodyH}, // bass waist
		{-0.49 * W, 0.32 * bodyH}, // bass lower bout
		{-0.45 * W, 0.13 * bodyH},
		{-0.27 * W, 0.02 * bodyH},
	}
	sub := mgtrMaxInt(1, cfg.segments/10)
	bodyPoly := mgtrResampleClosed(ctrl, sub)
	mgtrAddExtrudedContour(bufs.body, bodyPoly, zBack, zFront, D*0.18, true)

	// Contrasting Stratocaster pickguard on front face.
	guardCtrl := []mgtrVec2{
		{0.00 * W, 0.20 * bodyH},
		{0.26 * W, 0.18 * bodyH},
		{0.39 * W, 0.32 * bodyH},
		{0.31 * W, 0.52 * bodyH},
		{0.29 * W, 0.74 * bodyH},
		{0.14 * W, 0.72 * bodyH},
		{-0.14 * W, 0.78 * bodyH},
		{-0.28 * W, 0.86 * bodyH},
		{-0.30 * W, 0.66 * bodyH},
		{-0.22 * W, 0.42 * bodyH},
		{-0.18 * W, 0.24 * bodyH},
	}
	guardPoly := mgtrResampleClosed(guardCtrl, sub)
	guardZ := zFront + 0.0032*L
	mgtrAddExtrudedContour(bufs.guard, guardPoly, zFront-0.0005, guardZ, 0.0008*L, false)

	// Chrome tremolo bridge plate + 6 saddles + curved whammy bar.
	bridgeY := 0.28 * bodyH
	bridgeW := 0.24 * W
	bridgeH := 0.10 * bodyH
	mgtrAddBox(bufs.chrome, 0, bridgeY, zFront+0.0045*L, bridgeW, bridgeH, 0.006*L)
	strSpan := bridgeW * 0.76
	for i := 0; i < cfg.strings; i++ {
		t := float64(i) / float64(mgtrMaxInt(1, cfg.strings-1))
		sx := (t - 0.5) * strSpan
		mgtrAddBox(bufs.chrome, sx, bridgeY+bridgeH*0.06, zFront+0.009*L, strSpan/float64(cfg.strings)*0.72, bridgeH*0.42, 0.005*L)
	}
	// Curved whammy bar (tremolo arm).
	whammyAngle := 0.15 + (rng.Float64()-0.5)*0.12
	w0 := mgtrVec3{bridgeW * 0.42, bridgeY - bridgeH*0.25, zFront + 0.007*L}
	w1 := mgtrVec3{bridgeW * 0.45, bridgeY - bridgeH*0.35, zFront + 0.036*L}
	w2 := mgtrVec3{bridgeW*0.32 + math.Sin(whammyAngle)*0.03*L, bridgeY - 0.14*bodyH, zFront + 0.044*L}
	mgtrAddCylinder(bufs.chrome, w0, w1, 0.0026*L, 0.0026*L, 8, true, true)
	mgtrAddCylinder(bufs.chrome, w1, w2, 0.0026*L, 0.0024*L, 8, true, true)
	mgtrAddCylinder(bufs.guard, w2, mgtrAdd3(w2, mgtrVec3{-0.006 * L, -0.022 * L, 0.002 * L}), 0.0042*L, 0.0038*L, 8, true, true)

	// Three single-coil pickups (bridge angled, middle, neck).
	pickupW := 0.24 * W
	pickupH := 0.0095 * L
	mgtrAddPickup(bufs.guard, bufs.chrome, 0, 0.41*bodyH, guardZ, pickupW, pickupH, 0.16, false, cfg.strings)
	mgtrAddPickup(bufs.guard, bufs.chrome, 0, 0.54*bodyH, guardZ, pickupW, pickupH, 0.0, false, cfg.strings)
	mgtrAddPickup(bufs.guard, bufs.chrome, 0, 0.67*bodyH, guardZ, pickupW, pickupH, 0.0, false, cfg.strings)

	// Volume + 2 tone knobs & 5-way selector switch & output jack plate.
	knobR := 0.0125 * L
	knobH := 0.013 * L
	mgtrAddKnob(bufs.chrome, 0.22*W, 0.36*bodyH, guardZ, knobR, knobH, cfg.segments)
	mgtrAddKnob(bufs.chrome, 0.27*W, 0.27*bodyH, guardZ, knobR, knobH, cfg.segments)
	mgtrAddKnob(bufs.chrome, 0.30*W, 0.18*bodyH, guardZ, knobR, knobH, cfg.segments)
	// 5-way switch blade.
	mgtrAddOrientedBox(bufs.chrome,
		mgtrVec3{0.18 * W, 0.25 * bodyH, guardZ},
		mgtrVec3{0.21 * W, 0.29 * bodyH, guardZ + 0.015*L},
		0.005*L, 0.010*L, mgtrVec3{0, 0, 1})
	// Output jack boat.
	mgtrAddOrientedBox(bufs.chrome,
		mgtrVec3{0.22 * W, 0.08 * bodyH, zFront + 0.002*L},
		mgtrVec3{0.31 * W, 0.14 * bodyH, zFront + 0.002*L},
		0.018*L, 0.005*L, mgtrVec3{0, 0, 1})
	// Strap buttons.
	mgtrAddCylinder(bufs.chrome, mgtrVec3{0, 0, 0}, mgtrVec3{0, -0.012 * L, 0}, 0.006*L, 0.008*L, 10, true, true)
	mgtrAddCylinder(bufs.chrome, mgtrVec3{-0.36 * W, 1.00 * bodyH, 0}, mgtrVec3{-0.38 * W, 1.02 * bodyH, 0}, 0.006*L, 0.008*L, 10, true, true)

	// Sculpted maple neck & rosewood fretboard.
	neckStartY := 0.72 * bodyH
	nutY := 0.845 * L
	wStart := 0.056 * L
	wNut := 0.043 * L
	neckFlatZ := zFront + 0.004*L
	mgtrAddRoundedNeck(bufs.neck, neckStartY, nutY, wStart, wNut, neckFlatZ, D*0.48, D*0.38, 12, mgtrMaxInt(8, cfg.segments/2))
	fbThick := 0.0055 * L
	mgtrAddFretboard(bufs.guard, bufs.chrome, neckStartY, nutY, wStart, wNut, neckFlatZ, fbThick, cfg.frets, false)

	// Asymmetric contoured Fender-style headstock (reaches exact Y = L).
	headH := L - nutY
	headCtrl := []mgtrVec2{
		{-wNut * 0.50, nutY - 0.004*L},
		{wNut * 0.50, nutY - 0.004*L},
		{wNut * 0.56, nutY + 0.18*headH},
		{wNut * 0.72, nutY + 0.42*headH},
		{wNut * 0.52, nutY + 0.68*headH},
		{wNut * 0.42, nutY + 0.88*headH},
		{wNut * 0.10, nutY + 1.00*headH},
		{-wNut * 0.46, nutY + 0.97*headH},
		{-wNut * 0.85, nutY + 0.82*headH},
		{-wNut * 0.78, nutY + 0.48*headH},
		{-wNut * 0.64, nutY + 0.18*headH},
	}
	headPoly := mgtrResampleClosed(headCtrl, sub)
	headFrontZ := neckFlatZ - 0.004*L
	headBackZ := headFrontZ - 0.015*L
	mgtrAddExtrudedContour(bufs.neck, headPoly, headBackZ, headFrontZ, 0.002*L, true)

	// 6-in-line (or N-in-line) chrome tuning pegs along bass (-X) side.
	postTargets := make([]mgtrVec3, cfg.strings)
	for i := 0; i < cfg.strings; i++ {
		t := float64(i) / float64(mgtrMaxInt(1, cfg.strings-1))
		px := -wNut*0.42 - t*wNut*0.18
		py := nutY + (0.16+0.68*t)*headH
		mgtrAddTuningPeg(bufs.chrome, mgtrVec2{px, py}, headBackZ, headFrontZ, -1.0, L, false, rng)
		postTargets[i] = mgtrVec3{px, py, headFrontZ + 0.011*L}
	}

	// Taut steel strings.
	mgtrAddStrings(bufs.strings, cfg.strings,
		bridgeY, strSpan, zFront+0.012*L,
		nutY, wNut*0.82, neckFlatZ+fbThick+0.0045*L,
		postTargets, 0.00075*L)
}

// mgtrBuildAcoustic constructs a warm spruce-and-mahogany figure-8 dreadnought acoustic guitar.
func mgtrBuildAcoustic(cfg mgtrNormalizedOpts, rng *mgtrRNG, bufs mgtrBuffers) {
	L := cfg.length
	W := cfg.bodyWidth
	D := cfg.bodyDepth
	zBack := -D * 0.5
	zFront := D * 0.5
	bodyH := 0.49 * L

	// Figure-8 dreadnought contour (wide lower bout, gentle waist, broad upper bout).
	ctrl := []mgtrVec2{
		{0.00 * W, 0.00 * bodyH},
		{0.28 * W, 0.02 * bodyH},
		{0.46 * W, 0.14 * bodyH},
		{0.50 * W, 0.30 * bodyH},
		{0.44 * W, 0.46 * bodyH},
		{0.35 * W, 0.58 * bodyH}, // treble waist
		{0.38 * W, 0.72 * bodyH}, // upper bout
		{0.36 * W, 0.87 * bodyH},
		{0.22 * W, 0.97 * bodyH},
		{0.08 * W, 1.00 * bodyH},
		{-0.08 * W, 1.00 * bodyH},
		{-0.22 * W, 0.97 * bodyH},
		{-0.36 * W, 0.87 * bodyH},
		{-0.38 * W, 0.72 * bodyH},
		{-0.35 * W, 0.58 * bodyH}, // bass waist
		{-0.44 * W, 0.46 * bodyH},
		{-0.50 * W, 0.30 * bodyH},
		{-0.46 * W, 0.14 * bodyH},
		{-0.28 * W, 0.02 * bodyH},
	}
	sub := mgtrMaxInt(1, cfg.segments/10)
	bodyPoly := mgtrResampleClosed(ctrl, sub)

	// Mahogany back and sides (88% of depth) + warm spruce soundboard top (front 12%).
	zSplit := zFront - D*0.14
	mgtrAddExtrudedContour(bufs.neck, bodyPoly, zBack, zSplit, D*0.05, true)
	mgtrAddExtrudedContour(bufs.body, bodyPoly, zSplit-0.001, zFront, D*0.04, true)

	// Soundhole (dark recessed disc/cavity) + decorative multi-ring rosette.
	holeY := 0.68 * bodyH
	holeR := 0.125 * W
	holeSegs := mgtrMaxInt(16, cfg.segments)
	// Dark interior backing & recessed wall.
	mgtrAddCylinder(bufs.guard,
		mgtrVec3{0, holeY, zFront - 0.006*L},
		mgtrVec3{0, holeY, zFront + 0.0008*L},
		holeR, holeR, holeSegs, false, true)
	// Concentric rosette rings around soundhole.
	mgtrAddTorus(bufs.guard, mgtrVec3{0, holeY, zFront + 0.0012*L}, mgtrVec3{0, 0, 1}, holeR*1.12, 0.0032*L, holeSegs, 6)
	mgtrAddTorus(bufs.chrome, mgtrVec3{0, holeY, zFront + 0.0016*L}, mgtrVec3{0, 0, 1}, holeR*1.23, 0.0022*L, holeSegs, 6)
	mgtrAddTorus(bufs.guard, mgtrVec3{0, holeY, zFront + 0.0012*L}, mgtrVec3{0, 0, 1}, holeR*1.32, 0.0024*L, holeSegs, 6)

	// Classic teardrop pickguard on treble (+X) side of soundhole.
	pgCtrl := []mgtrVec2{
		{holeR * 0.65, holeY - holeR*1.15},
		{holeR * 1.45, holeY - holeR*1.85},
		{holeR * 2.35, holeY - holeR*1.65},
		{holeR * 2.45, holeY - holeR*0.65},
		{holeR * 1.85, holeY + holeR*0.55},
		{holeR * 1.28, holeY + holeR*0.85},
		{holeR * 1.38, holeY + holeR*0.15},
		{holeR * 1.25, holeY - holeR*0.55},
	}
	pgPoly := mgtrResampleClosed(pgCtrl, sub)
	mgtrAddExtrudedContour(bufs.guard, pgPoly, zFront, zFront+0.0022*L, 0.0005*L, false)

	// Winged rosewood acoustic bridge + angled bone/chrome saddle + bridge pins.
	bridgeY := 0.30 * bodyH
	bridgeW := 0.38 * W
	bridgeH := 0.068 * bodyH
	bridgePoly := []mgtrVec2{
		{-bridgeW * 0.50, bridgeY - bridgeH*0.35},
		{-bridgeW * 0.25, bridgeY - bridgeH*0.52},
		{bridgeW * 0.25, bridgeY - bridgeH*0.52},
		{bridgeW * 0.50, bridgeY - bridgeH*0.35},
		{bridgeW * 0.50, bridgeY + bridgeH*0.42},
		{-bridgeW * 0.50, bridgeY + bridgeH*0.42},
	}
	mgtrAddExtrudedContour(bufs.guard, bridgePoly, zFront, zFront+0.011*L, 0.0018*L, false)
	// Angled saddle.
	strSpan := bridgeW * 0.42
	mgtrAddOrientedBox(bufs.chrome,
		mgtrVec3{-strSpan * 0.58, bridgeY + bridgeH*0.05, zFront + 0.013*L},
		mgtrVec3{strSpan * 0.58, bridgeY + bridgeH*0.14, zFront + 0.013*L},
		0.0035*L, 0.0075*L, mgtrVec3{0, 0, 1})
	// Bridge pins.
	for i := 0; i < cfg.strings; i++ {
		t := float64(i) / float64(mgtrMaxInt(1, cfg.strings-1))
		px := (t - 0.5) * strSpan
		mgtrAddCylinder(bufs.chrome,
			mgtrVec3{px, bridgeY - bridgeH*0.20, zFront + 0.010*L},
			mgtrVec3{px, bridgeY - bridgeH*0.20, zFront + 0.0155*L},
			0.0032*L, 0.0026*L, 8, false, true)
	}
	// Endpin strap button.
	mgtrAddCylinder(bufs.chrome, mgtrVec3{0, 0, 0}, mgtrVec3{0, -0.010 * L, 0}, 0.0055*L, 0.007*L, 10, true, true)

	// Mahogany neck (joins body at upper bout) + rosewood fretboard extending over soundboard.
	neckHeelY := 0.96 * bodyH
	fbStartY := 0.81 * bodyH
	nutY := 0.855 * L
	wStart := 0.056 * L
	wNut := 0.044 * L
	neckFlatZ := zFront + 0.001*L
	mgtrAddRoundedNeck(bufs.neck, neckHeelY, nutY, wStart, wNut, neckFlatZ, D*0.24, D*0.17, 10, mgtrMaxInt(8, cfg.segments/2))
	// Neck heel block blending into acoustic body.
	mgtrAddBox(bufs.neck, 0, neckHeelY, zFront-D*0.26, wStart*0.92, 0.045*L, D*0.48)
	fbThick := 0.0058 * L
	mgtrAddFretboard(bufs.guard, bufs.chrome, fbStartY, nutY, wStart*1.04, wNut, neckFlatZ, fbThick, cfg.frets, false)

	// Symmetrical acoustic paddle headstock (3+3 tuning pegs) reaching Y = L.
	headH := L - nutY
	headPoly := []mgtrVec2{
		{-wNut * 0.52, nutY - 0.003*L},
		{wNut * 0.52, nutY - 0.003*L},
		{wNut * 0.82, nutY + 0.14*headH},
		{wNut * 0.88, nutY + 0.94*headH},
		{wNut * 0.62, nutY + 1.00*headH},
		{0.00, nutY + 0.97*headH},
		{-wNut * 0.62, nutY + 1.00*headH},
		{-wNut * 0.88, nutY + 0.94*headH},
		{-wNut * 0.82, nutY + 0.14*headH},
	}
	headFrontZ := neckFlatZ - 0.005*L
	headBackZ := headFrontZ - 0.015*L
	mgtrAddExtrudedContour(bufs.neck, headPoly, headBackZ, headFrontZ, 0.002*L, false)

	// 3+3 (split left/right) chrome tuning pegs.
	postTargets := mgtrAddSplitTuners(bufs.chrome, cfg.strings, nutY, headH, wNut*0.58, headBackZ, headFrontZ, L, false, rng)

	// Phosphor-bronze acoustic strings.
	mgtrAddStrings(bufs.strings, cfg.strings,
		bridgeY+bridgeH*0.09, strSpan, zFront+0.017*L,
		nutY, wNut*0.82, neckFlatZ+fbThick+0.0045*L,
		postTargets, 0.0008*L)
}

// mgtrBuildFlyingV constructs an aggressive angular V-shaped heavy-metal electric guitar.
func mgtrBuildFlyingV(cfg mgtrNormalizedOpts, rng *mgtrRNG, bufs mgtrBuffers) {
	L := cfg.length
	W := cfg.bodyWidth
	D := cfg.bodyDepth
	zBack := -D * 0.5
	zFront := D * 0.5
	bodyH := 0.50 * L

	// Sharp angular chevron V-body (CCW, twin lower pointed wings at Y = 0).
	bodyPoly := []mgtrVec2{
		{0.00 * W, 0.30 * bodyH},  // deep inner V-notch apex
		{0.29 * W, 0.00 * bodyH},  // treble wing inner tip
		{0.48 * W, 0.03 * bodyH},  // treble wing outer point
		{0.50 * W, 0.14 * bodyH},  // treble wing outer corner
		{0.18 * W, 0.86 * bodyH},  // treble shoulder
		{0.09 * W, 0.92 * bodyH},  // neck heel right
		{-0.09 * W, 0.92 * bodyH}, // neck heel left
		{-0.18 * W, 0.86 * bodyH}, // bass shoulder
		{-0.50 * W, 0.14 * bodyH}, // bass wing outer corner
		{-0.48 * W, 0.03 * bodyH}, // bass wing outer point
		{-0.29 * W, 0.00 * bodyH}, // bass wing inner tip
	}
	mgtrAddExtrudedContour(bufs.body, bodyPoly, zBack, zFront, D*0.14, false)

	// Metallic trim stripes along the outer V-wings.
	for _, sign := range []float64{-1, 1} {
		mgtrAddOrientedBox(bufs.chrome,
			mgtrVec3{sign * 0.44 * W, 0.09 * bodyH, zFront + 0.0012*L},
			mgtrVec3{sign * 0.16 * W, 0.81 * bodyH, zFront + 0.0012*L},
			0.010*W, 0.0025*L, mgtrVec3{0, 0, 1})
	}

	// Contrasting angular chevron pickguard.
	guardPoly := []mgtrVec2{
		{0.00 * W, 0.37 * bodyH},
		{0.25 * W, 0.16 * bodyH},
		{0.31 * W, 0.24 * bodyH},
		{0.15 * W, 0.72 * bodyH},
		{0.08 * W, 0.77 * bodyH},
		{-0.08 * W, 0.77 * bodyH},
		{-0.15 * W, 0.72 * bodyH},
		{-0.24 * W, 0.42 * bodyH},
		{-0.12 * W, 0.36 * bodyH},
	}
	guardZ := zFront + 0.0030*L
	mgtrAddExtrudedContour(bufs.guard, guardPoly, zFront-0.0005, guardZ, 0.0008*L, false)

	// Angular V-shaped chrome string-through tailpiece plate + Tune-o-matic bridge.
	tailY := 0.38 * bodyH
	tailPoly := []mgtrVec2{
		{0.00 * W, tailY - 0.045*bodyH},
		{0.12 * W, tailY - 0.095*bodyH},
		{0.15 * W, tailY - 0.065*bodyH},
		{0.04 * W, tailY + 0.015*bodyH},
		{-0.04 * W, tailY + 0.015*bodyH},
		{-0.15 * W, tailY - 0.065*bodyH},
		{-0.12 * W, tailY - 0.095*bodyH},
	}
	mgtrAddExtrudedContour(bufs.chrome, tailPoly, zFront, zFront+0.005*L, 0.001*L, false)

	bridgeY := 0.46 * bodyH
	bridgeW := 0.21 * W
	mgtrAddBox(bufs.chrome, 0, bridgeY, zFront+0.0075*L, bridgeW, 0.022*L, 0.009*L)
	strSpan := bridgeW * 0.76

	// Twin dual-coil humbuckers (bridge & neck).
	hbW := 0.21 * W
	hbH := 0.011 * L
	mgtrAddPickup(bufs.guard, bufs.chrome, 0, 0.56*bodyH, guardZ, hbW, hbH, 0.0, true, cfg.strings)
	mgtrAddPickup(bufs.guard, bufs.chrome, 0, 0.72*bodyH, guardZ, hbW, hbH, 0.0, true, cfg.strings)

	// 3 speed knobs arranged along the lower treble wing + 3-way toggle switch.
	knobR := 0.012 * L
	knobH := 0.013 * L
	mgtrAddKnob(bufs.chrome, 0.14*W, 0.33*bodyH, guardZ, knobR, knobH, cfg.segments)
	mgtrAddKnob(bufs.chrome, 0.20*W, 0.26*bodyH, guardZ, knobR, knobH, cfg.segments)
	mgtrAddKnob(bufs.chrome, 0.26*W, 0.19*bodyH, guardZ, knobR, knobH, cfg.segments)
	mgtrAddCylinder(bufs.chrome,
		mgtrVec3{0.17 * W, 0.41 * bodyH, guardZ},
		mgtrVec3{0.17 * W, 0.41 * bodyH, guardZ + 0.016*L},
		0.004*L, 0.0025*L, 8, false, true)

	// Fast-profile neck & sharkfin-inlaid fretboard.
	neckStartY := 0.78 * bodyH
	nutY := 0.845 * L
	wStart := 0.054 * L
	wNut := 0.042 * L
	neckFlatZ := zFront + 0.004*L
	mgtrAddRoundedNeck(bufs.neck, neckStartY, nutY, wStart, wNut, neckFlatZ, D*0.44, D*0.36, 12, mgtrMaxInt(8, cfg.segments/2))
	fbThick := 0.0052 * L
	mgtrAddFretboard(bufs.neck, bufs.chrome, neckStartY, nutY, wStart, wNut, neckFlatZ, fbThick, cfg.frets, true)

	// Sharp pointed arrowhead/V headstock reaching exact Y = L.
	headH := L - nutY
	headPoly := []mgtrVec2{
		{-wNut * 0.50, nutY - 0.004*L},
		{wNut * 0.50, nutY - 0.004*L},
		{wNut * 0.96, nutY + 0.22*headH},
		{wNut * 0.76, nutY + 0.62*headH},
		{0.00, nutY + 1.00*headH},
		{-wNut * 0.76, nutY + 0.62*headH},
		{-wNut * 0.96, nutY + 0.22*headH},
	}
	headFrontZ := neckFlatZ - 0.005*L
	headBackZ := headFrontZ - 0.015*L
	mgtrAddExtrudedContour(bufs.body, headPoly, headBackZ, headFrontZ, 0.002*L, false)

	// Chrome truss-rod cover triangle on headstock.
	trussPoly := []mgtrVec2{
		{-wNut * 0.26, nutY + 0.06*headH},
		{wNut * 0.26, nutY + 0.06*headH},
		{0.0, nutY + 0.34*headH},
	}
	mgtrAddExtrudedContour(bufs.chrome, trussPoly, headFrontZ, headFrontZ+0.002*L, 0.0004*L, false)

	postTargets := mgtrAddSplitTuners(bufs.chrome, cfg.strings, nutY, headH*0.82, wNut*0.52, headBackZ, headFrontZ, L, false, rng)

	// Steel strings.
	mgtrAddStrings(bufs.strings, cfg.strings,
		bridgeY, strSpan, zFront+0.0135*L,
		nutY, wNut*0.82, neckFlatZ+fbThick+0.0045*L,
		postTargets, 0.00075*L)
}

// mgtrBuildBass constructs a long-scale 4-string solid-body electric bass guitar with split pickup and cloverleaf tuners.
func mgtrBuildBass(cfg mgtrNormalizedOpts, rng *mgtrRNG, bufs mgtrBuffers) {
	L := cfg.length
	W := cfg.bodyWidth
	D := cfg.bodyDepth
	zBack := -D * 0.5
	zFront := D * 0.5
	bodyH := 0.42 * L // Shorter body-to-length ratio emphasizes long bass scale

	// Offset Precision/Jazz-bass double-cutaway contour with elongated upper horn.
	ctrl := []mgtrVec2{
		{0.00 * W, 0.00 * bodyH},
		{0.28 * W, 0.02 * bodyH},
		{0.46 * W, 0.13 * bodyH},
		{0.50 * W, 0.29 * bodyH},
		{0.42 * W, 0.46 * bodyH},
		{0.34 * W, 0.58 * bodyH}, // treble waist
		{0.39 * W, 0.72 * bodyH}, // treble horn outer
		{0.32 * W, 0.83 * bodyH}, // treble horn tip
		{0.21 * W, 0.77 * bodyH},
		{0.13 * W, 0.73 * bodyH},
		{0.08 * W, 0.79 * bodyH},
		{-0.08 * W, 0.79 * bodyH},
		{-0.15 * W, 0.84 * bodyH},
		{-0.25 * W, 0.98 * bodyH}, // long upper bass horn
		{-0.35 * W, 1.00 * bodyH},
		{-0.43 * W, 0.87 * bodyH},
		{-0.39 * W, 0.67 * bodyH},
		{-0.37 * W, 0.50 * bodyH},
		{-0.49 * W, 0.28 * bodyH},
		{-0.45 * W, 0.11 * bodyH},
		{-0.26 * W, 0.01 * bodyH},
	}
	sub := mgtrMaxInt(1, cfg.segments/10)
	bodyPoly := mgtrResampleClosed(ctrl, sub)
	mgtrAddExtrudedContour(bufs.body, bodyPoly, zBack, zFront, D*0.18, true)

	// Large Precision-style tortoise pickguard.
	guardCtrl := []mgtrVec2{
		{0.02 * W, 0.20 * bodyH},
		{0.28 * W, 0.20 * bodyH},
		{0.37 * W, 0.36 * bodyH},
		{0.30 * W, 0.55 * bodyH},
		{0.27 * W, 0.73 * bodyH},
		{0.12 * W, 0.72 * bodyH},
		{-0.13 * W, 0.78 * bodyH},
		{-0.27 * W, 0.88 * bodyH},
		{-0.29 * W, 0.65 * bodyH},
		{-0.20 * W, 0.42 * bodyH},
		{-0.16 * W, 0.26 * bodyH},
	}
	guardPoly := mgtrResampleClosed(guardCtrl, sub)
	guardZ := zFront + 0.0032*L
	mgtrAddExtrudedContour(bufs.guard, guardPoly, zFront-0.0005, guardZ, 0.0008*L, false)

	// Chrome Jazz-style curved control plate + 3 knurled chrome dome knobs.
	ctrlPlate := []mgtrVec2{
		{0.15 * W, 0.14 * bodyH},
		{0.31 * W, 0.18 * bodyH},
		{0.35 * W, 0.34 * bodyH},
		{0.22 * W, 0.36 * bodyH},
	}
	mgtrAddExtrudedContour(bufs.chrome, ctrlPlate, guardZ, guardZ+0.0022*L, 0.0006*L, false)
	knobR := 0.0115 * L
	knobH := 0.013 * L
	mgtrAddKnob(bufs.chrome, 0.28*W, 0.31*bodyH, guardZ+0.002*L, knobR, knobH, cfg.segments)
	mgtrAddKnob(bufs.chrome, 0.25*W, 0.24*bodyH, guardZ+0.002*L, knobR, knobH, cfg.segments)
	mgtrAddKnob(bufs.chrome, 0.21*W, 0.18*bodyH, guardZ+0.002*L, knobR*0.85, knobH*0.9, cfg.segments)

	// Heavy-duty high-mass 4-saddle chrome bass bridge.
	bridgeY := 0.25 * bodyH
	bridgeW := 0.25 * W
	bridgeH := 0.11 * bodyH
	mgtrAddBox(bufs.chrome, 0, bridgeY, zFront+0.0055*L, bridgeW, bridgeH, 0.008*L)
	strSpan := bridgeW * 0.72
	for i := 0; i < cfg.strings; i++ {
		t := float64(i) / float64(mgtrMaxInt(1, cfg.strings-1))
		sx := (t - 0.5) * strSpan
		mgtrAddCylinder(bufs.chrome,
			mgtrVec3{sx - strSpan*0.09, bridgeY + bridgeH*0.08, zFront + 0.011*L},
			mgtrVec3{sx + strSpan*0.09, bridgeY + bridgeH*0.08, zFront + 0.011*L},
			0.0042*L, 0.0042*L, 8, true, true)
	}

	// Signature staggered split-coil P-bass pickup + bridge J-bass single coil.
	halfW := 0.115 * W
	pH := 0.010 * L
	halfPoles := mgtrMaxInt(2, cfg.strings/2)
	mgtrAddPickup(bufs.guard, bufs.chrome, -halfW*0.52, 0.57*bodyH, guardZ, halfW, pH, 0.0, false, halfPoles)
	mgtrAddPickup(bufs.guard, bufs.chrome, halfW*0.52, 0.51*bodyH, guardZ, halfW, pH, 0.0, false, cfg.strings-halfPoles)
	mgtrAddPickup(bufs.guard, bufs.chrome, 0, 0.37*bodyH, guardZ, 0.23*W, pH, 0.0, false, cfg.strings)

	// Strap buttons.
	mgtrAddCylinder(bufs.chrome, mgtrVec3{0, 0, 0}, mgtrVec3{0, -0.012 * L, 0}, 0.006*L, 0.008*L, 10, true, true)
	mgtrAddCylinder(bufs.chrome, mgtrVec3{-0.35 * W, 1.00 * bodyH, 0}, mgtrVec3{-0.37 * W, 1.02 * bodyH, 0}, 0.006*L, 0.008*L, 10, true, true)

	// Long-scale bass neck & rosewood fretboard.
	neckStartY := 0.72 * bodyH
	nutY := 0.835 * L
	wStart := 0.056 * L
	wNut := 0.038 * L
	neckFlatZ := zFront + 0.004*L
	mgtrAddRoundedNeck(bufs.neck, neckStartY, nutY, wStart, wNut, neckFlatZ, D*0.48, D*0.38, 14, mgtrMaxInt(8, cfg.segments/2))
	fbThick := 0.0055 * L
	mgtrAddFretboard(bufs.guard, bufs.chrome, neckStartY, nutY, wStart, wNut, neckFlatZ, fbThick, cfg.frets, false)

	// Oversized contoured bass headstock reaching exact Y = L.
	headH := L - nutY
	headCtrl := []mgtrVec2{
		{-wNut * 0.52, nutY - 0.004*L},
		{wNut * 0.52, nutY - 0.004*L},
		{wNut * 0.62, nutY + 0.16*headH},
		{wNut * 0.82, nutY + 0.42*headH},
		{wNut * 0.58, nutY + 0.68*headH},
		{wNut * 0.48, nutY + 0.90*headH},
		{wNut * 0.08, nutY + 1.00*headH},
		{-wNut * 0.55, nutY + 0.98*headH},
		{-wNut * 0.98, nutY + 0.80*headH},
		{-wNut * 0.88, nutY + 0.44*headH},
		{-wNut * 0.72, nutY + 0.16*headH},
	}
	headPoly := mgtrResampleClosed(headCtrl, sub)
	headFrontZ := neckFlatZ - 0.004*L
	headBackZ := headFrontZ - 0.015*L
	mgtrAddExtrudedContour(bufs.neck, headPoly, headBackZ, headFrontZ, 0.002*L, true)

	// Oversized 4-in-line (or N-in-line) cloverleaf tuning pegs.
	postTargets := make([]mgtrVec3, cfg.strings)
	for i := 0; i < cfg.strings; i++ {
		t := float64(i) / float64(mgtrMaxInt(1, cfg.strings-1))
		px := -wNut*0.46 - t*wNut*0.20
		py := nutY + (0.18+0.64*t)*headH
		mgtrAddTuningPeg(bufs.chrome, mgtrVec2{px, py}, headBackZ, headFrontZ, -1.0, L*1.12, true, rng)
		postTargets[i] = mgtrVec3{px, py, headFrontZ + 0.013*L}
	}

	// Thick wound steel bass strings.
	mgtrAddStrings(bufs.strings, cfg.strings,
		bridgeY+bridgeH*0.08, strSpan, zFront+0.0155*L,
		nutY, wNut*0.78, neckFlatZ+fbThick+0.005*L,
		postTargets, 0.00145*L)
}

// mgtrBuildLute constructs a medieval fantasy bard's ribbed pear-shaped lute with carved rosette and angled pegbox.
func mgtrBuildLute(cfg mgtrNormalizedOpts, rng *mgtrRNG, bufs mgtrBuffers) {
	L := cfg.length
	W := cfg.bodyWidth
	D := cfg.bodyDepth
	bodyH := 0.58 * L
	zSound := D * 0.25 // flat spruce soundboard Z
	bowlDepth := D * 0.92

	// Pear-shaped profile half-width function for t in [0, 1] (0 = rounded bottom, 1 = neck joint).
	pearHalfW := func(t float64) float64 {
		if t <= 0 || t >= 1 {
			return 0
		}
		// Classic teardrop/pear lute silhouette: widest near t = 0.34, tapering smoothly into neck.
		return 0.5 * W * math.Pow(math.Sin(math.Pi*math.Pow(t, 0.78)), 0.82)
	}
	pearDepth := func(t float64) float64 {
		if t <= 0 || t >= 1 {
			return 0
		}
		return bowlDepth * math.Sin(math.Pi*math.Pow(t, 0.80))
	}

	// Build ribbed vaulted wooden lute bowl (9 curved staves along the back in -Z).
	ribs := 9
	lenSegs := mgtrMaxInt(12, cfg.segments)
	for r := 0; r < ribs; r++ {
		phi0 := math.Pi * float64(r) / float64(ribs)
		phi1 := math.Pi * float64(r+1) / float64(ribs)
		phiMid := 0.5 * (phi0 + phi1)
		// Subtle scallop ridge on each rib so staves catch light distinctly.
		ribTarget := bufs.neck
		if r%2 == 1 {
			ribTarget = bufs.guard
		}
		ridgeScale := 1.025 + (rng.Float64()-0.5)*0.015

		for i := 0; i < lenSegs; i++ {
			t0 := float64(i) / float64(lenSegs)
			t1 := float64(i+1) / float64(lenSegs)
			y0, y1 := t0*bodyH, t1*bodyH
			w0, d0 := pearHalfW(t0), pearDepth(t0)
			w1, d1 := pearHalfW(t1), pearDepth(t1)

			// Split each stave into 2 facets across the rib crest for a sculpted stave highlight.
			phis := [3]float64{phi0, phiMid, phi1}
			scales := [3]float64{1.0, ridgeScale, 1.0}
			for s := 0; s < 2; s++ {
				pa, pb := phis[s], phis[s+1]
				sa, sb := scales[s], scales[s+1]
				ca, sna := math.Cos(pa), math.Sin(pa)
				cb, snb := math.Cos(pb), math.Sin(pb)

				p00 := mgtrVec3{w0 * ca * sa, y0, zSound - d0*sna*sa}
				p10 := mgtrVec3{w0 * cb * sb, y0, zSound - d0*snb*sb}
				p11 := mgtrVec3{w1 * cb * sb, y1, zSound - d1*snb*sb}
				p01 := mgtrVec3{w1 * ca * sa, y1, zSound - d1*sna*sa}

				// Outward normal from cross product of quad diagonals.
				n := mgtrUnit3(mgtrCross3(mgtrSub3(p10, p00), mgtrSub3(p11, p00)))
				u0 := (float64(r) + float64(s)*0.5) / float64(ribs)
				u1 := (float64(r) + float64(s+1)*0.5) / float64(ribs)

				va := ribTarget.AddVertex(p00.x, p00.y, p00.z, n.x, n.y, n.z, u0, t0)
				vb := ribTarget.AddVertex(p10.x, p10.y, p10.z, n.x, n.y, n.z, u1, t0)
				vc := ribTarget.AddVertex(p11.x, p11.y, p11.z, n.x, n.y, n.z, u1, t1)
				vd := ribTarget.AddVertex(p01.x, p01.y, p01.z, n.x, n.y, n.z, u0, t1)
				if i > 0 {
					ribTarget.AddTri(va, vb, vc)
				}
				if i < lenSegs-1 {
					ribTarget.AddTri(va, vc, vd)
				}
			}
		}
	}

	// Flat pear-shaped spruce soundboard on +Z.
	boardN := mgtrMaxInt(20, cfg.segments)
	boardPoly := make([]mgtrVec2, 0, boardN*2)
	for i := 1; i < boardN; i++ {
		t := float64(i) / float64(boardN)
		boardPoly = append(boardPoly, mgtrVec2{pearHalfW(t), t * bodyH})
	}
	for i := boardN - 1; i >= 1; i-- {
		t := float64(i) / float64(boardN)
		boardPoly = append(boardPoly, mgtrVec2{-pearHalfW(t), t * bodyH})
	}
	mgtrAddExtrudedContour(bufs.body, boardPoly, zSound-0.004*L, zSound+0.004*L, 0.0012*L, true)
	zTop := zSound + 0.004*L

	// Carved gothic rosette soundhole in the center-upper soundboard.
	roseY := 0.54 * bodyH
	roseR := 0.165 * W
	roseSegs := mgtrMaxInt(16, cfg.segments)
	// Dark soundbox recessed floor.
	mgtrAddCylinder(bufs.guard,
		mgtrVec3{0, roseY, zTop - 0.003*L},
		mgtrVec3{0, roseY, zTop + 0.0005*L},
		roseR*0.96, roseR*0.96, roseSegs, false, true)
	// Concentric carved rings + radial gothic filigree spokes.
	mgtrAddTorus(bufs.body, mgtrVec3{0, roseY, zTop + 0.0014*L}, mgtrVec3{0, 0, 1}, roseR, 0.0032*L, roseSegs, 6)
	mgtrAddTorus(bufs.chrome, mgtrVec3{0, roseY, zTop + 0.0016*L}, mgtrVec3{0, 0, 1}, roseR*0.64, 0.0022*L, roseSegs, 6)
	mgtrAddTorus(bufs.body, mgtrVec3{0, roseY, zTop + 0.0016*L}, mgtrVec3{0, 0, 1}, roseR*0.30, 0.0020*L, roseSegs, 6)
	spokes := 8
	for s := 0; s < spokes; s++ {
		a := 2.0 * math.Pi * float64(s) / float64(spokes)
		p0 := mgtrVec3{roseR * 0.26 * math.Cos(a), roseY + roseR*0.26*math.Sin(a), zTop + 0.0016*L}
		p1 := mgtrVec3{roseR * 0.98 * math.Cos(a), roseY + roseR*0.98*math.Sin(a), zTop + 0.0016*L}
		mgtrAddOrientedBox(bufs.body, p0, p1, 0.0030*L, 0.0024*L, mgtrVec3{0, 0, 1})
	}

	// Low-profile wooden tie-bridge on lower soundboard.
	bridgeY := 0.24 * bodyH
	bridgeW := 0.42 * W
	mgtrAddBox(bufs.guard, 0, bridgeY, zTop+0.005*L, bridgeW, 0.018*L, 0.010*L)
	strSpan := bridgeW * 0.72

	// Wide lute neck + tied frets.
	neckStartY := 0.92 * bodyH
	nutY := 0.87 * L
	wStart := 0.082 * L
	wNut := 0.064 * L
	mgtrAddRoundedNeck(bufs.neck, neckStartY, nutY, wStart, wNut, zTop, 0.028*L, 0.022*L, 8, mgtrMaxInt(8, cfg.segments/2))
	fbThick := 0.0038 * L
	mgtrAddFretboard(bufs.guard, bufs.chrome, neckStartY, nutY, wStart, wNut, zTop, fbThick, cfg.frets, false)

	// Signature sharply angled-back medieval lute pegbox (~65 deg backward in -Z, rising to Y = L).
	pegLen := (L - nutY) / math.Cos(1.12) // angled backward, tip reaches Y = L
	angle := 1.12                         // ~64 degrees back toward -Z
	pStart := mgtrVec3{0, nutY, zTop - 0.004*L}
	dir := mgtrVec3{0, math.Cos(angle), -math.Sin(angle)}
	pEnd := mgtrAdd3(pStart, mgtrScale3(dir, pegLen))

	// Open-channel pegbox: left wall, right wall, and top end-cap.
	halfPegW := wNut * 0.46
	wallT := 0.008 * L
	boxH := 0.024 * L
	for _, sign := range []float64{-1, 1} {
		w0 := mgtrVec3{sign * halfPegW, pStart.y, pStart.z}
		w1 := mgtrVec3{sign * (halfPegW * 0.78), pEnd.y, pEnd.z}
		mgtrAddOrientedBox(bufs.neck, w0, w1, wallT, boxH, mgtrVec3{0, math.Sin(angle), math.Cos(angle)})
	}
	mgtrAddOrientedBox(bufs.neck,
		mgtrVec3{-halfPegW * 0.82, pEnd.y, pEnd.z},
		mgtrVec3{halfPegW * 0.82, pEnd.y, pEnd.z},
		wallT*1.4, boxH, mgtrVec3{0, math.Sin(angle), math.Cos(angle)})

	// Lateral wooden/brass friction tuning pegs protruding from both sides of the angled pegbox.
	postTargets := make([]mgtrVec3, cfg.strings)
	leftCount := (cfg.strings + 1) / 2
	for i := 0; i < cfg.strings; i++ {
		var side float64
		var frac float64
		if i < leftCount {
			side = -1.0
			frac = (float64(i) + 0.5) / float64(leftCount)
		} else {
			side = 1.0
			rightCount := cfg.strings - leftCount
			frac = (float64(i-leftCount) + 0.5) / float64(mgtrMaxInt(1, rightCount))
		}
		pt := mgtrAdd3(pStart, mgtrScale3(dir, pegLen*(0.16+0.72*frac)))
		wAt := halfPegW * (1.0 - 0.20*frac)
		pegOuter := mgtrVec3{side * (wAt + 0.036*L), pt.y, pt.z}
		pegInner := mgtrVec3{-side * (wAt * 0.92), pt.y, pt.z}
		mgtrAddCylinder(bufs.guard, pegInner, pegOuter, 0.0028*L, 0.0044*L, 8, true, true)
		// Decorative brass/bone finial knob on each friction peg.
		finialEnd := mgtrVec3{pegOuter.x + side*0.010*L, pegOuter.y, pegOuter.z}
		mgtrAddCylinder(bufs.chrome, pegOuter, finialEnd, 0.0068*L, 0.0048*L, 8, true, true)
		postTargets[i] = mgtrVec3{side * wAt * 0.35, pt.y, pt.z}
	}

	// Gut/nylon paired lute strings.
	mgtrAddStrings(bufs.strings, cfg.strings,
		bridgeY, strSpan, zTop+0.0105*L,
		nutY, wNut*0.84, zTop+fbThick+0.004*L,
		postTargets, 0.00072*L)
}

// mgtrAddSplitTuners places symmetric left/right tuning pegs (3+3 style) on a headstock.
func mgtrAddSplitTuners(chrome *mgtrSubmesh, count int, nutY, headH, halfX, zBack, zFront, scale float64, cloverleaf bool, rng *mgtrRNG) []mgtrVec3 {
	postTargets := make([]mgtrVec3, count)
	leftCount := (count + 1) / 2
	rightCount := count - leftCount

	for i := 0; i < count; i++ {
		if i < leftCount {
			t := (float64(i) + 0.5) / float64(mgtrMaxInt(1, leftCount))
			px := -halfX
			py := nutY + (0.16+0.68*t)*headH
			mgtrAddTuningPeg(chrome, mgtrVec2{px, py}, zBack, zFront, -1.0, scale, cloverleaf, rng)
			postTargets[i] = mgtrVec3{px, py, zFront + 0.011*scale}
		} else {
			idx := count - 1 - i
			t := (float64(idx) + 0.5) / float64(mgtrMaxInt(1, rightCount))
			px := halfX
			py := nutY + (0.16+0.68*t)*headH
			mgtrAddTuningPeg(chrome, mgtrVec2{px, py}, zBack, zFront, 1.0, scale, cloverleaf, rng)
			postTargets[i] = mgtrVec3{px, py, zFront + 0.011*scale}
		}
	}
	return postTargets
}

// mgtrAddAFrameStand builds a tubular A-frame guitar display stand grounded at Y = 0.
func mgtrAddAFrameStand(cfg mgtrNormalizedOpts, lift float64, frame, pads *mgtrSubmesh) {
	L := cfg.length
	W := cfg.bodyWidth
	D := cfg.bodyDepth

	tubeR := 0.009 * L
	legSpanX := W * 0.52
	frontZ := D*0.5 + 0.065*L
	backZ := -D*0.5 - 0.145*L
	apexY := lift + 0.34*L
	apexZ := -D*0.5 - 0.025*L
	cradleY := lift - 0.004*L

	for _, sign := range []float64{-1, 1} {
		// Front upright A-frame leg.
		fFoot := mgtrVec3{sign * legSpanX, tubeR, frontZ * 0.55}
		fApex := mgtrVec3{sign * legSpanX * 0.36, apexY, apexZ}
		mgtrAddCylinder(frame, fFoot, fApex, tubeR, tubeR, 10, true, true)
		// Rear support A-frame leg.
		bFoot := mgtrVec3{sign * legSpanX * 0.94, tubeR, backZ}
		mgtrAddCylinder(frame, bFoot, fApex, tubeR, tubeR, 10, true, true)

		// Lower forward cradle arm supporting guitar bottom.
		armBase := mgtrVec3{sign * legSpanX * 0.68, cradleY, apexZ * 0.65}
		armTip := mgtrVec3{sign * legSpanX * 0.58, cradleY, frontZ}
		armHook := mgtrVec3{sign * legSpanX * 0.58, cradleY + 0.032*L, frontZ}
		mgtrAddCylinder(frame, armBase, armTip, tubeR*0.95, tubeR*0.95, 10, true, true)
		mgtrAddCylinder(frame, armTip, armHook, tubeR*0.95, tubeR*0.85, 10, true, true)
		// Foam/rubber cushion sleeve on cradle arm.
		mgtrAddCylinder(pads,
			mgtrVec3{sign * legSpanX * 0.62, cradleY, -D * 0.45},
			mgtrVec3{sign * legSpanX * 0.59, cradleY, D*0.5 + 0.035*L},
			tubeR*1.45, tubeR*1.45, 10, true, true)

		// Rubber feet caps touching Y = 0.
		mgtrAddCylinder(pads, mgtrVec3{fFoot.x, 0, fFoot.z}, mgtrVec3{fFoot.x, tubeR * 2.2, fFoot.z}, tubeR*1.35, tubeR*1.25, 10, true, true)
		mgtrAddCylinder(pads, mgtrVec3{bFoot.x, 0, bFoot.z}, mgtrVec3{bFoot.x, tubeR * 2.2, bFoot.z}, tubeR*1.35, tubeR*1.25, 10, true, true)
	}

	// Top hinge crossbar + backrest cushion.
	mgtrAddCylinder(frame,
		mgtrVec3{-legSpanX * 0.36, apexY, apexZ},
		mgtrVec3{legSpanX * 0.36, apexY, apexZ},
		tubeR, tubeR, 10, true, true)
	mgtrAddCylinder(pads,
		mgtrVec3{-legSpanX * 0.28, apexY, apexZ},
		mgtrVec3{legSpanX * 0.28, apexY, apexZ},
		tubeR*1.55, tubeR*1.55, 10, true, true)

	// Lower horizontal stabilizer bar.
	mgtrAddCylinder(frame,
		mgtrVec3{-legSpanX * 0.80, lift * 0.55, backZ * 0.65},
		mgtrVec3{legSpanX * 0.80, lift * 0.55, backZ * 0.65},
		tubeR*0.85, tubeR*0.85, 10, true, true)
}

// mgtrAddLuteStand builds a medieval carved wooden X-cradle display stand grounded at Y = 0.
func mgtrAddLuteStand(cfg mgtrNormalizedOpts, lift float64, wood, trim *mgtrSubmesh) {
	L := cfg.length
	W := cfg.bodyWidth
	D := cfg.bodyDepth

	spanX := W * 0.56
	beamT := 0.022 * L
	frontZ := D*0.25 + 0.055*L
	backZ := -D*0.75 - 0.085*L
	topY := lift + 0.28*L

	for _, sign := range []float64{-1, 1} {
		x := sign * spanX * 0.68
		// Sloped wooden side frames forming a medieval display cradle.
		mgtrAddOrientedBox(wood,
			mgtrVec3{x, 0.012 * L, backZ},
			mgtrVec3{x, topY, backZ * 0.25},
			beamT, beamT*1.35, mgtrVec3{0, 0, 1})
		mgtrAddOrientedBox(wood,
			mgtrVec3{x, 0.012 * L, frontZ},
			mgtrVec3{x, lift + 0.09*L, backZ * 0.35},
			beamT, beamT*1.25, mgtrVec3{0, 0, 1})
		// Base runner foot flat on Y = 0.
		mgtrAddBox(wood, x, 0.011*L, 0.5*(frontZ+backZ), beamT*1.2, 0.022*L, frontZ-backZ+0.02*L)
		// Carved front cradle lip.
		mgtrAddBox(trim, x, lift+0.018*L, frontZ-0.015*L, beamT*1.35, 0.032*L, 0.022*L)
	}

	// Horizontal wooden crossbars joining the two side frames.
	mgtrAddBox(wood, 0, lift*0.65, backZ*0.55, spanX*1.42, beamT*1.2, beamT)
	mgtrAddBox(trim, 0, lift+0.006*L, 0.0, spanX*1.38, beamT*0.95, beamT*1.2)
	mgtrAddBox(trim, 0, topY-0.02*L, backZ*0.30, spanX*1.38, beamT*1.1, beamT)
}

// -----------------------------------------------------------------------------
// Math, PRNG, Color, and Atomic File Utilities
// -----------------------------------------------------------------------------

func mgtrMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mgtrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mgtrRNG struct {
	state uint64
}

func mgtrNewRNG(seed int64) *mgtrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgtrRNG{state: s}
}

func (r *mgtrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgtrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mgtrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgtrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgtrCleanZero(v[0]), mgtrCleanZero(v[1]), mgtrCleanZero(v[2])}
}

func mgtrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgtrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mgtrSRGBToLinear(float64(r) / 255.0),
		mgtrSRGBToLinear(float64(g) / 255.0),
		mgtrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgtrSRGBToLinear(c float64) float64 {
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

func mgtrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshguitar-*.tmp")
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
