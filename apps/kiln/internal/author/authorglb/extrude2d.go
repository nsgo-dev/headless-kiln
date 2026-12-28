package authorglb

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultExtrude2DPreset is the default built-in 2D emblem preset.
	DefaultExtrude2DPreset = "star"
	// DefaultExtrude2DDepth is the default extrusion thickness in metres.
	DefaultExtrude2DDepth = 0.2
	// DefaultExtrude2DBevel is the default front and back bevel inset and height in metres.
	DefaultExtrude2DBevel = 0.02
	// DefaultExtrude2DBevelSteps is the default quarter-circle bevel profile segment count.
	DefaultExtrude2DBevelSteps = 2
	// MinExtrude2DBevelSteps is the minimum bevel profile segment count.
	MinExtrude2DBevelSteps = 1
	// MaxExtrude2DBevelSteps is the maximum bevel profile segment count.
	MaxExtrude2DBevelSteps = 8
	// DefaultExtrude2DScale is the default uniform 2D contour scale factor.
	DefaultExtrude2DScale = 1.0
	// DefaultExtrude2DTeeth is the default tooth count for the gear preset.
	DefaultExtrude2DTeeth = 12
	// MinExtrude2DTeeth is the minimum tooth count for the gear preset.
	MinExtrude2DTeeth = 4
	// MaxExtrude2DTeeth is the maximum tooth count for the gear preset.
	MaxExtrude2DTeeth = 48
	// DefaultExtrude2DAxis is the default extrusion axis ("z" for upright emblems, "y" for flat tiles/coins).
	DefaultExtrude2DAxis = "z"
	// DefaultExtrude2DColor is the default sRGB hex material colour (rich gold).
	DefaultExtrude2DColor = "#d9a441"
	// DefaultExtrude2DMetallic is the default PBR metallic factor.
	DefaultExtrude2DMetallic = 0.7
	// DefaultExtrude2DRoughness is the default PBR roughness factor.
	DefaultExtrude2DRoughness = 0.3

	ext2dMinArea     = 1e-12
	ext2dSmoothCos   = 0.8191520442889918 // cos(35 deg)
	ext2dMaxMiter    = 2.2
	ext2dMaxDepthFac = 0.48
)

// Extrude2DOptions configures GenerateExtrude2D and GenerateExtrude2DMesh.
type Extrude2DOptions struct {
	// Preset selects a built-in game-art emblem contour (default "star"; ignored when Points is non-empty).
	Preset string
	// Points is an optional semicolon-separated list of "x,y" float pairs defining a closed 2D polygon.
	Points string
	// Depth is the extrusion thickness in metres (> 0, default 0.2).
	Depth float64
	// Bevel is the front and back bevel inset and height in metres (>= 0, default 0.02 when unset).
	Bevel    float64
	BevelSet bool
	// BevelSteps is the number of quarter-circle bevel segments when Bevel > 0 (default 2, clamped 1..8).
	BevelSteps int
	// Scale is the uniform 2D contour scale factor (> 0, default 1.0).
	Scale float64
	// Teeth is the gear tooth count for the "gear" preset (default 12, clamped 4..48).
	Teeth int
	// Axis is the extrusion axis: "z" (default, upright emblem) or "y" (flat floor tile/coin).
	Axis string
	// Ground snaps the minimum Y coordinate to y = 0 (default true when unset).
	Ground    bool
	GroundSet bool
	// Color is an optional sRGB hex material colour (#RRGGBB, default "#d9a441").
	Color string
	// Metallic is an optional PBR metallic factor in [0, 1] (default 0.7 when unset).
	Metallic    float64
	MetallicSet bool
	// Roughness is an optional PBR roughness factor in [0, 1] (default 0.3 when unset).
	Roughness    float64
	RoughnessSet bool
	// Emissive is an optional sRGB hex emissive colour (#RRGGBB).
	Emissive string
}

// Extrude2DBounds records an axis-aligned bounding box in metres.
type Extrude2DBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// Extrude2DReport summarizes the generated extruded 2D emblem or polygon mesh.
type Extrude2DReport struct {
	Preset        string          `json:"preset"`
	ContourPoints int             `json:"contourPoints"`
	Depth         float64         `json:"depth"`
	Bevel         float64         `json:"bevel"`
	BevelSteps    int             `json:"bevelSteps"`
	Axis          string          `json:"axis"`
	Vertices      int             `json:"vertices"`
	Triangles     int             `json:"triangles"`
	Bounds        Extrude2DBounds `json:"bounds"`
}

type ext2dNormalizedOpts struct {
	preset      string
	contour     [][2]float64
	depth       float64
	bevel       float64
	bevelSteps  int
	scale       float64
	teeth       int
	axis        string
	ground      bool
	colorLin    [3]float32
	metallic    float64
	roughness   float64
	hasEmissive bool
	emissiveLin [3]float32
}

var ext2dPresetOrder = []string{
	"star",
	"shield",
	"gear",
	"heart",
	"bolt",
	"arrow",
	"crown",
	"key",
	"hex-tile",
	"cross",
}

// Extrude2DPresets returns the canonical list of built-in 2D emblem preset names.
func Extrude2DPresets() []string {
	out := make([]string, len(ext2dPresetOrder))
	copy(out, ext2dPresetOrder)
	return out
}

// ParseExtrude2DColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseExtrude2DColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("extrude: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("extrude: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

// ParseExtrude2DPoints parses a semicolon-separated list of "x,y" float pairs into a closed 2D polygon contour.
func ParseExtrude2DPoints(spec string) ([][2]float64, error) {
	trimmed := strings.Trim(strings.TrimSpace(spec), ";")
	if trimmed == "" {
		return nil, fmt.Errorf("extrude: points must contain at least 3 x,y coordinates")
	}
	rawPairs := strings.Split(trimmed, ";")
	pts := make([][2]float64, 0, len(rawPairs))
	for i, raw := range rawPairs {
		pair := strings.TrimSpace(raw)
		if pair == "" {
			return nil, fmt.Errorf("extrude: empty point at index %d", i)
		}
		parts := strings.Split(pair, ",")
		if len(parts) != 2 {
			return nil, fmt.Errorf("extrude: point %d (%q) must be x,y", i, pair)
		}
		x, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, fmt.Errorf("extrude: invalid x in point %d (%q)", i, pair)
		}
		y, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || math.IsNaN(y) || math.IsInf(y, 0) {
			return nil, fmt.Errorf("extrude: invalid y in point %d (%q)", i, pair)
		}
		p := [2]float64{x, y}
		if len(pts) > 0 && ext2dDist2(pts[len(pts)-1], p) < 1e-9 {
			continue
		}
		pts = append(pts, p)
	}
	if len(pts) > 1 && ext2dDist2(pts[0], pts[len(pts)-1]) < 1e-9 {
		pts = pts[:len(pts)-1]
	}
	if len(pts) < 3 {
		return nil, fmt.Errorf("extrude: polygon must contain at least 3 distinct points, got %d", len(pts))
	}
	if math.Abs(ext2dSignedArea2(pts)) <= ext2dMinArea {
		return nil, fmt.Errorf("extrude: polygon has zero area")
	}
	return pts, nil
}

// GenerateExtrude2D builds a complete single-mesh scenemodel.Built and Extrude2DReport from opts.
func GenerateExtrude2D(opts Extrude2DOptions) (*scenemodel.Built, Extrude2DReport, error) {
	cfg, err := ext2dNormalizeOptions(opts)
	if err != nil {
		return nil, Extrude2DReport{}, err
	}
	mesh, rep, err := ext2dBuildMesh(cfg)
	if err != nil {
		return nil, Extrude2DReport{}, err
	}

	safeName := strings.ReplaceAll(cfg.preset, "-", "_")
	matName := "extrude_" + safeName
	mat := scenemodel.Material{
		Name:      matName,
		BaseColor: math3d.Vec4{X: cfg.colorLin[0], Y: cfg.colorLin[1], Z: cfg.colorLin[2], W: 1},
		Metallic:  float32(cfg.metallic),
		Roughness: float32(cfg.roughness),
	}
	if cfg.hasEmissive {
		mat.Emissive = math3d.Vec3{X: cfg.emissiveLin[0], Y: cfg.emissiveLin[1], Z: cfg.emissiveLin[2]}
	}

	root := scene3d.NewNode("main")
	nodeName := "extrude_" + safeName
	n := scene3d.NewNode(nodeName)
	_ = root.AddChild(n)

	const (
		meshID uint32 = 1
		matID  uint32 = 1
	)
	d := &scenemodel.Drawable{
		Node: n,
		Parts: []scenemodel.Part{
			{
				Mesh:       mesh,
				MeshID:     meshID,
				Material:   mat,
				MaterialID: matID,
			},
		},
	}

	matNames := map[uint32]string{matID: matName}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{nodeName: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	scenelod.NameMaterials(b, matNames)
	return b, rep, nil
}

// GenerateExtrude2DMesh builds a standalone render3d.Mesh and Extrude2DReport from opts.
func GenerateExtrude2DMesh(opts Extrude2DOptions) (render3d.Mesh, Extrude2DReport, error) {
	cfg, err := ext2dNormalizeOptions(opts)
	if err != nil {
		return render3d.Mesh{}, Extrude2DReport{}, err
	}
	return ext2dBuildMesh(cfg)
}

func ext2dNormalizeOptions(o Extrude2DOptions) (ext2dNormalizedOpts, error) {
	var cfg ext2dNormalizedOpts

	teeth := o.Teeth
	if teeth == 0 {
		teeth = DefaultExtrude2DTeeth
	}
	if teeth < MinExtrude2DTeeth {
		teeth = MinExtrude2DTeeth
	}
	if teeth > MaxExtrude2DTeeth {
		teeth = MaxExtrude2DTeeth
	}
	cfg.teeth = teeth

	if strings.TrimSpace(o.Points) != "" {
		pts, err := ParseExtrude2DPoints(o.Points)
		if err != nil {
			return cfg, err
		}
		cfg.preset = "custom"
		cfg.contour = pts
	} else {
		preset := strings.ToLower(strings.TrimSpace(o.Preset))
		if preset == "" {
			preset = DefaultExtrude2DPreset
		}
		pts, ok := ext2dPresetContour(preset, cfg.teeth)
		if !ok {
			return cfg, fmt.Errorf("extrude: unknown preset %q (expected one of: %s)", o.Preset, strings.Join(ext2dPresetOrder, ", "))
		}
		cfg.preset = preset
		cfg.contour = pts
	}

	depth := o.Depth
	if depth == 0 {
		depth = DefaultExtrude2DDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return cfg, fmt.Errorf("extrude: depth must be > 0, got %v", o.Depth)
	}
	cfg.depth = depth

	bevel := DefaultExtrude2DBevel
	if o.BevelSet || o.Bevel != 0 {
		bevel = o.Bevel
	}
	if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < 0 {
		return cfg, fmt.Errorf("extrude: bevel must be >= 0, got %v", bevel)
	}
	cfg.bevel = bevel

	bevelSteps := o.BevelSteps
	if bevelSteps == 0 {
		bevelSteps = DefaultExtrude2DBevelSteps
	}
	if bevelSteps < MinExtrude2DBevelSteps {
		bevelSteps = MinExtrude2DBevelSteps
	}
	if bevelSteps > MaxExtrude2DBevelSteps {
		bevelSteps = MaxExtrude2DBevelSteps
	}
	cfg.bevelSteps = bevelSteps

	scale := o.Scale
	if scale == 0 {
		scale = DefaultExtrude2DScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return cfg, fmt.Errorf("extrude: scale must be > 0, got %v", o.Scale)
	}
	cfg.scale = scale

	axis := strings.ToLower(strings.TrimSpace(o.Axis))
	if axis == "" {
		axis = DefaultExtrude2DAxis
	}
	switch axis {
	case "z", "y":
		cfg.axis = axis
	default:
		return cfg, fmt.Errorf("extrude: axis must be z or y, got %q", o.Axis)
	}

	cfg.ground = true
	if o.GroundSet {
		cfg.ground = o.Ground
	}

	colorHex := DefaultExtrude2DColor
	if strings.TrimSpace(o.Color) != "" {
		colorHex = o.Color
	}
	lin, err := ParseExtrude2DColor(colorHex)
	if err != nil {
		return cfg, err
	}
	cfg.colorLin = lin

	metallic := DefaultExtrude2DMetallic
	if o.MetallicSet {
		metallic = o.Metallic
	}
	if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
		return cfg, fmt.Errorf("extrude: metallic must be in [0, 1], got %v", metallic)
	}
	cfg.metallic = metallic

	roughness := DefaultExtrude2DRoughness
	if o.RoughnessSet {
		roughness = o.Roughness
	}
	if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
		return cfg, fmt.Errorf("extrude: roughness must be in [0, 1], got %v", roughness)
	}
	cfg.roughness = roughness

	if strings.TrimSpace(o.Emissive) != "" {
		emLin, err := ParseExtrude2DColor(o.Emissive)
		if err != nil {
			return cfg, fmt.Errorf("extrude: emissive %v", err)
		}
		cfg.hasEmissive = true
		cfg.emissiveLin = emLin
	}

	// Apply uniform scale and ensure CCW winding.
	scaled := make([][2]float64, len(cfg.contour))
	for i, p := range cfg.contour {
		scaled[i] = [2]float64{p[0] * cfg.scale, p[1] * cfg.scale}
	}
	if ext2dSignedArea2(scaled) < 0 {
		slices.Reverse(scaled)
	}
	cfg.contour = scaled

	return cfg, nil
}

type ext2dMeshBuilder struct {
	positions [][3]float64
	normals   [][3]float64
	uvs       [][2]float64
	indices   []uint32
}

func (b *ext2dMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p)
	b.normals = append(b.normals, ext2dNormalize3(n))
	b.uvs = append(b.uvs, [2]float64{u, v})
	return idx
}

func (b *ext2dMeshBuilder) AddTri(i0, i1, i2 uint32) {
	p0, p1, p2 := b.positions[i0], b.positions[i1], b.positions[i2]
	if ext2dTriArea64(p0, p1, p2) <= ext2dMinArea {
		return
	}
	b.indices = append(b.indices, i0, i1, i2)
}

func ext2dBuildMesh(cfg ext2dNormalizedOpts) (render3d.Mesh, Extrude2DReport, error) {
	contour := cfg.contour
	n := len(contour)
	origArea := ext2dSignedArea2(contour)
	if origArea <= ext2dMinArea {
		return render3d.Mesh{}, Extrude2DReport{}, fmt.Errorf("extrude: degenerate contour area")
	}

	// Compute per-edge outward 2D normals and cumulative arc-length U coordinates.
	edgeN := make([][2]float64, n)
	arcU := make([]float64, n+1)
	totalPerim := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		dx := contour[j][0] - contour[i][0]
		dy := contour[j][1] - contour[i][1]
		l := math.Hypot(dx, dy)
		if l > 1e-12 {
			edgeN[i] = [2]float64{dy / l, -dx / l}
		} else {
			edgeN[i] = [2]float64{1, 0}
		}
		totalPerim += l
		arcU[i+1] = totalPerim
	}
	if totalPerim > 1e-12 {
		for i := range arcU {
			arcU[i] /= totalPerim
		}
	}

	// Compute per-vertex inward miter offset vectors (clamped for sharp concave/convex corners).
	inDir := make([][2]float64, n)
	for i := 0; i < n; i++ {
		prev := (i - 1 + n) % n
		inPrev := [2]float64{-edgeN[prev][0], -edgeN[prev][1]}
		inCurr := [2]float64{-edgeN[i][0], -edgeN[i][1]}
		bis := [2]float64{inPrev[0] + inCurr[0], inPrev[1] + inCurr[1]}
		bl := math.Hypot(bis[0], bis[1])
		if bl < 1e-9 {
			inDir[i] = inCurr
			continue
		}
		bis[0] /= bl
		bis[1] /= bl
		denom := bis[0]*inCurr[0] + bis[1]*inCurr[1]
		miter := 1.0
		if denom > 1e-6 {
			miter = 1.0 / denom
		}
		if miter > ext2dMaxMiter {
			miter = ext2dMaxMiter
		}
		inDir[i] = [2]float64{bis[0] * miter, bis[1] * miter}
	}

	// Determine effective bevel height and safe inward inset that keeps the cap polygon simple.
	bevelZ := 0.0
	bevelInset := 0.0
	bevelSteps := 0
	capContour := contour
	if cfg.bevel > 0 {
		bevelZ = math.Min(cfg.bevel, cfg.depth*ext2dMaxDepthFac)
		bevelInset = ext2dSafeBevelInset(contour, inDir, origArea, bevelZ)
		if bevelInset > 1e-7 && bevelZ > 1e-7 {
			bevelSteps = cfg.bevelSteps
			capContour = ext2dOffsetContour(contour, inDir, bevelInset)
		} else {
			bevelZ = 0
			bevelInset = 0
		}
	}

	// Triangulate cap contour with quality-ranked ear clipping.
	capArea := ext2dSignedArea2(capContour)
	capTris, ok := ext2dEarClip(capContour, capArea)
	if !ok || len(capTris) == 0 {
		// Fall back to un-beveled contour if inset triangulation somehow failed.
		bevelZ = 0
		bevelInset = 0
		bevelSteps = 0
		capContour = contour
		capTris, ok = ext2dEarClip(contour, origArea)
		if !ok || len(capTris) == 0 {
			return render3d.Mesh{}, Extrude2DReport{}, fmt.Errorf("extrude: failed to triangulate 2D contour (polygon may be self-intersecting)")
		}
	}

	// Compute 2D contour bounding box for planar cap UVs.
	minX, maxX := contour[0][0], contour[0][0]
	minY, maxY := contour[0][1], contour[0][1]
	for _, p := range contour[1:] {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	spanX := math.Max(maxX-minX, 1e-6)
	spanY := math.Max(maxY-minY, 1e-6)

	var b ext2dMeshBuilder
	halfZ := cfg.depth * 0.5
	halfWallZ := halfZ - bevelZ

	// Emit front cap (+Z) and back cap (-Z).
	frontNormal := [3]float64{0, 0, 1}
	backNormal := [3]float64{0, 0, -1}
	frontVerts := make([]uint32, n)
	backVerts := make([]uint32, n)
	for i, p := range capContour {
		u := (p[0] - minX) / spanX
		v := (p[1] - minY) / spanY
		frontVerts[i] = b.AddVertex([3]float64{p[0], p[1], halfZ}, frontNormal, u, v)
		backVerts[i] = b.AddVertex([3]float64{p[0], p[1], -halfZ}, backNormal, 1.0-u, v)
	}
	for _, t := range capTris {
		b.AddTri(frontVerts[t[0]], frontVerts[t[1]], frontVerts[t[2]])
		b.AddTri(backVerts[t[0]], backVerts[t[2]], backVerts[t[1]])
	}

	// Build cross-section rings from back cap to front cap:
	// [back bevel rings: bevelSteps..1], [back wall edge], [front wall edge], [front bevel rings: 1..bevelSteps].
	type ext2dRing struct {
		pts      [][2]float64
		z        float64
		cosPhi   float64 // radial weight of 3D normal
		sinPhi   float64 // axial (+Z/-Z) weight of 3D normal
		vTex     float64
		isSmooth bool // whether normal is smooth across ring boundary
	}

	var rings []ext2dRing
	if bevelSteps > 0 {
		for k := bevelSteps; k >= 1; k-- {
			phi := (0.5 * math.Pi) * float64(k) / float64(bevelSteps)
			inset := bevelInset * (1.0 - math.Cos(phi))
			z := -(halfWallZ + bevelZ*math.Sin(phi))
			cPhi, sPhi := math.Cos(phi), -math.Sin(phi)
			if bevelSteps == 1 {
				cPhi = math.Sqrt2 * 0.5
				sPhi = -math.Sqrt2 * 0.5
			}
			rings = append(rings, ext2dRing{
				pts:      ext2dOffsetContour(contour, inDir, inset),
				z:        z,
				cosPhi:   cPhi,
				sinPhi:   sPhi,
				isSmooth: bevelSteps > 1,
			})
		}
	}

	// Main side wall back and front rings.
	rings = append(rings, ext2dRing{
		pts:      contour,
		z:        -halfWallZ,
		cosPhi:   1,
		sinPhi:   0,
		isSmooth: bevelSteps > 1,
	})
	rings = append(rings, ext2dRing{
		pts:      contour,
		z:        halfWallZ,
		cosPhi:   1,
		sinPhi:   0,
		isSmooth: bevelSteps > 1,
	})

	if bevelSteps > 0 {
		for k := 1; k <= bevelSteps; k++ {
			phi := (0.5 * math.Pi) * float64(k) / float64(bevelSteps)
			inset := bevelInset * (1.0 - math.Cos(phi))
			z := halfWallZ + bevelZ*math.Sin(phi)
			cPhi, sPhi := math.Cos(phi), math.Sin(phi)
			if bevelSteps == 1 {
				cPhi = math.Sqrt2 * 0.5
				sPhi = math.Sqrt2 * 0.5
			}
			rings = append(rings, ext2dRing{
				pts:      ext2dOffsetContour(contour, inDir, inset),
				z:        z,
				cosPhi:   cPhi,
				sinPhi:   sPhi,
				isSmooth: bevelSteps > 1,
			})
		}
	}

	// Compute normalized V coordinates along the cross-section profile.
	if len(rings) > 1 {
		totalV := 0.0
		rings[0].vTex = 0
		for r := 1; r < len(rings); r++ {
			dz := rings[r].z - rings[r-1].z
			dr := ext2dDist2(rings[r].pts[0], rings[r-1].pts[0])
			totalV += math.Hypot(dz, dr)
			rings[r].vTex = totalV
		}
		if totalV > 1e-12 {
			for r := range rings {
				rings[r].vTex /= totalV
			}
		}
	}

	// Compute per-edge endpoint 2D normals (smooth across gentle curves <= 35 deg, crisp at sharp corners).
	edgeStartN := make([][2]float64, n)
	edgeEndN := make([][2]float64, n)
	for i := 0; i < n; i++ {
		prev := (i - 1 + n) % n
		next := (i + 1) % n
		if ext2dDot2(edgeN[prev], edgeN[i]) >= ext2dSmoothCos {
			edgeStartN[i] = ext2dNormalize2([2]float64{edgeN[prev][0] + edgeN[i][0], edgeN[prev][1] + edgeN[i][1]})
		} else {
			edgeStartN[i] = edgeN[i]
		}
		if ext2dDot2(edgeN[i], edgeN[next]) >= ext2dSmoothCos {
			edgeEndN[i] = ext2dNormalize2([2]float64{edgeN[i][0] + edgeN[next][0], edgeN[i][1] + edgeN[next][1]})
		} else {
			edgeEndN[i] = edgeN[i]
		}
	}

	// Emit side wall and bevel quad strips.
	for r := 0; r < len(rings)-1; r++ {
		r0 := rings[r]
		r1 := rings[r+1]
		// For a single-step 45-deg chamfer (bevelSteps == 1), keep chamfer strip normals crisp on the bevel itself.
		useAvgBandNormal := bevelSteps == 1 && (r == 0 || r == len(rings)-2)
		bandCos := 0.5 * (r0.cosPhi + r1.cosPhi)
		bandSin := 0.5 * (r0.sinPhi + r1.sinPhi)
		if useAvgBandNormal {
			bl := math.Hypot(bandCos, bandSin)
			if bl > 1e-12 {
				bandCos /= bl
				bandSin /= bl
			}
		}

		for i := 0; i < n; i++ {
			j := (i + 1) % n
			u0 := arcU[i]
			u1 := arcU[i+1]
			n2i := edgeStartN[i]
			n2j := edgeEndN[i]

			p00 := [3]float64{r0.pts[i][0], r0.pts[i][1], r0.z}
			p10 := [3]float64{r0.pts[j][0], r0.pts[j][1], r0.z}
			p01 := [3]float64{r1.pts[i][0], r1.pts[i][1], r1.z}
			p11 := [3]float64{r1.pts[j][0], r1.pts[j][1], r1.z}

			var n00, n10, n01, n11 [3]float64
			if useAvgBandNormal {
				n00 = [3]float64{n2i[0] * bandCos, n2i[1] * bandCos, bandSin}
				n10 = [3]float64{n2j[0] * bandCos, n2j[1] * bandCos, bandSin}
				n01 = n00
				n11 = n10
			} else {
				n00 = [3]float64{n2i[0] * r0.cosPhi, n2i[1] * r0.cosPhi, r0.sinPhi}
				n10 = [3]float64{n2j[0] * r0.cosPhi, n2j[1] * r0.cosPhi, r0.sinPhi}
				n01 = [3]float64{n2i[0] * r1.cosPhi, n2i[1] * r1.cosPhi, r1.sinPhi}
				n11 = [3]float64{n2j[0] * r1.cosPhi, n2j[1] * r1.cosPhi, r1.sinPhi}
			}

			v00 := b.AddVertex(p00, n00, u0, r0.vTex)
			v10 := b.AddVertex(p10, n10, u1, r0.vTex)
			v01 := b.AddVertex(p01, n01, u0, r1.vTex)
			v11 := b.AddVertex(p11, n11, u1, r1.vTex)

			b.AddTri(v00, v10, v11)
			b.AddTri(v00, v11, v01)
		}
	}

	// Apply axis rotation (right-handed, determinant +1) for -axis y.
	if cfg.axis == "y" {
		for i := range b.positions {
			b.positions[i] = ext2dRotateToY(b.positions[i])
			b.normals[i] = ext2dNormalize3(ext2dRotateToY(b.normals[i]))
		}
	}

	// Snap minY to y = 0 when grounding is enabled.
	if cfg.ground && len(b.positions) > 0 {
		minYPos := b.positions[0][1]
		for _, p := range b.positions[1:] {
			if p[1] < minYPos {
				minYPos = p[1]
			}
		}
		if math.Abs(minYPos) > 1e-12 {
			for i := range b.positions {
				b.positions[i][1] -= minYPos
			}
		}
	}

	// Convert to render3d.Mesh and measure bounds.
	nVerts := len(b.positions)
	pos := make([]math3d.Vec3, nVerts)
	nrm := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	var bounds Extrude2DBounds
	if nVerts > 0 {
		mn := b.positions[0]
		mx := b.positions[0]
		for i := 0; i < nVerts; i++ {
			p := b.positions[i]
			nm := b.normals[i]
			uv := b.uvs[i]
			pos[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
			nrm[i] = math3d.Vec3{X: float32(nm[0]), Y: float32(nm[1]), Z: float32(nm[2])}
			uvs[i] = math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])}
			for k := 0; k < 3; k++ {
				if p[k] < mn[k] {
					mn[k] = p[k]
				}
				if p[k] > mx[k] {
					mx[k] = p[k]
				}
			}
		}
		bounds = Extrude2DBounds{
			Min:  mn,
			Max:  mx,
			Size: [3]float64{mx[0] - mn[0], mx[1] - mn[1], mx[2] - mn[2]},
		}
	}

	mesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   b.indices,
	})
	ext2dEnsureTangents(&mesh)

	rep := Extrude2DReport{
		Preset:        cfg.preset,
		ContourPoints: len(cfg.contour),
		Depth:         cfg.depth,
		Bevel:         bevelZ,
		BevelSteps:    bevelSteps,
		Axis:          cfg.axis,
		Vertices:      len(mesh.Positions),
		Triangles:     len(mesh.Indices) / 3,
		Bounds:        bounds,
	}
	return mesh, rep, nil
}

func ext2dOffsetContour(pts, inDir [][2]float64, dist float64) [][2]float64 {
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		out[i] = [2]float64{
			p[0] + inDir[i][0]*dist,
			p[1] + inDir[i][1]*dist,
		}
	}
	return out
}

func ext2dSafeBevelInset(pts, inDir [][2]float64, origArea, target float64) float64 {
	inset := target
	for range 14 {
		cand := ext2dOffsetContour(pts, inDir, inset)
		if ext2dValidInsetContour(pts, cand, origArea) {
			return inset
		}
		inset *= 0.5
		if inset < 1e-6 {
			return 0
		}
	}
	return 0
}

func ext2dValidInsetContour(orig, cand [][2]float64, origArea float64) bool {
	n := len(orig)
	candArea := ext2dSignedArea2(cand)
	if candArea <= origArea*0.05 || candArea <= ext2dMinArea {
		return false
	}
	// Check that no edge reversed or collapsed.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		odx := orig[j][0] - orig[i][0]
		ody := orig[j][1] - orig[i][1]
		cdx := cand[j][0] - cand[i][0]
		cdy := cand[j][1] - cand[i][1]
		origLenSq := odx*odx + ody*ody
		if origLenSq <= 1e-18 {
			continue
		}
		if odx*cdx+ody*cdy <= 0.05*origLenSq {
			return false
		}
	}
	// Check that no non-adjacent edges intersect.
	for i := 0; i < n; i++ {
		iNext := (i + 1) % n
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			jNext := (j + 1) % n
			if ext2dSegmentsIntersect(cand[i], cand[iNext], cand[j], cand[jNext]) {
				return false
			}
		}
	}
	return true
}

func ext2dSegmentsIntersect(a, b, c, d [2]float64) bool {
	// Fast AABB rejection.
	if math.Max(a[0], b[0]) < math.Min(c[0], d[0])-1e-12 ||
		math.Max(c[0], d[0]) < math.Min(a[0], b[0])-1e-12 ||
		math.Max(a[1], b[1]) < math.Min(c[1], d[1])-1e-12 ||
		math.Max(c[1], d[1]) < math.Min(a[1], b[1])-1e-12 {
		return false
	}
	d1 := ext2dCross2(a, b, c)
	d2 := ext2dCross2(a, b, d)
	d3 := ext2dCross2(c, d, a)
	d4 := ext2dCross2(c, d, b)
	if ((d1 > 1e-12 && d2 < -1e-12) || (d1 < -1e-12 && d2 > 1e-12)) &&
		((d3 > 1e-12 && d4 < -1e-12) || (d3 < -1e-12 && d4 > 1e-12)) {
		return true
	}
	return false
}

// ext2dEarClip triangulates a simple CCW 2D polygon via deterministic quality-ranked ear clipping.
func ext2dEarClip(pts [][2]float64, totalArea float64) ([][3]int, bool) {
	n := len(pts)
	if n < 3 {
		return nil, false
	}
	if n == 3 {
		if ext2dCross2(pts[0], pts[1], pts[2]) <= 0 {
			return nil, false
		}
		return [][3]int{{0, 1, 2}}, true
	}

	rem := make([]int, n)
	for i := range n {
		rem[i] = i
	}
	tris := make([][3]int, 0, n-2)
	areaEps := math.Max(totalArea*1e-12, 1e-15)

	for len(rem) > 3 {
		m := len(rem)
		bestPos := -1
		bestScore := -1.0

		for i := range m {
			iPrev := rem[(i-1+m)%m]
			iCurr := rem[i]
			iNext := rem[(i+1)%m]
			a, b, c := pts[iPrev], pts[iCurr], pts[iNext]

			cross := ext2dCross2(a, b, c)
			if cross <= areaEps {
				continue
			}

			eps := math.Max(cross*1e-9, 1e-12)
			contains := false
			for j := range m {
				idx := rem[j]
				if idx == iPrev || idx == iCurr || idx == iNext {
					continue
				}
				if ext2dPointInTri2(pts[idx], a, b, c, eps) {
					contains = true
					break
				}
			}
			if contains {
				continue
			}

			score := ext2dTriQuality2(a, b, c, cross)
			if bestPos < 0 || score > bestScore {
				bestPos = i
				bestScore = score
			}
		}

		if bestPos < 0 {
			return nil, false
		}

		iPrev := rem[(bestPos-1+m)%m]
		iCurr := rem[bestPos]
		iNext := rem[(bestPos+1)%m]
		tris = append(tris, [3]int{iPrev, iCurr, iNext})
		rem = slices.Delete(rem, bestPos, bestPos+1)
	}

	if ext2dCross2(pts[rem[0]], pts[rem[1]], pts[rem[2]]) <= areaEps {
		return nil, false
	}
	tris = append(tris, [3]int{rem[0], rem[1], rem[2]})
	return tris, true
}

func ext2dRotateToY(v [3]float64) [3]float64 {
	// Rotate -90 deg around X so +Z maps to +Y and +Y maps to -Z (right-handed, det = +1).
	return [3]float64{v[0], v[2], -v[1]}
}

func ext2dEnsureTangents(m *render3d.Mesh) {
	if len(m.Positions) == 0 {
		return
	}
	if err := authorcore.GenerateGLTFAwareTangents(m); err != nil || len(m.Tangents) != len(m.Positions) {
		m.Tangents = make([]math3d.Vec4, len(m.Positions))
	}
	for i, tg := range m.Tangents {
		l := math.Sqrt(float64(tg.X)*float64(tg.X) + float64(tg.Y)*float64(tg.Y) + float64(tg.Z)*float64(tg.Z))
		if math.IsNaN(l) || math.IsInf(l, 0) || l < 1e-4 || math.IsNaN(float64(tg.W)) {
			n := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
			up := [3]float64{0, 1, 0}
			if math.Abs(n[1]) > 0.9 {
				up = [3]float64{1, 0, 0}
			}
			t := ext2dNormalize3(ext2dCross3(up, n))
			m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
		}
	}
}

func ext2dSignedArea2(pts [][2]float64) float64 {
	n := len(pts)
	if n < 3 {
		return 0
	}
	sum := 0.0
	for i := range n {
		j := (i + 1) % n
		sum += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	return 0.5 * sum
}

func ext2dCross2(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func ext2dPointInTri2(p, a, b, c [2]float64, eps float64) bool {
	c1 := ext2dCross2(a, b, p)
	c2 := ext2dCross2(b, c, p)
	c3 := ext2dCross2(c, a, p)
	return c1 >= -eps && c2 >= -eps && c3 >= -eps
}

func ext2dTriQuality2(a, b, c [2]float64, cross float64) float64 {
	d0x, d0y := b[0]-a[0], b[1]-a[1]
	d1x, d1y := c[0]-b[0], c[1]-b[1]
	d2x, d2y := a[0]-c[0], a[1]-c[1]
	sumSq := d0x*d0x + d0y*d0y + d1x*d1x + d1y*d1y + d2x*d2x + d2y*d2y
	if sumSq <= 1e-24 {
		return 0
	}
	return cross / sumSq
}

func ext2dDist2(a, b [2]float64) float64 {
	return math.Hypot(b[0]-a[0], b[1]-a[1])
}

func ext2dDot2(a, b [2]float64) float64 {
	return a[0]*b[0] + a[1]*b[1]
}

func ext2dNormalize2(v [2]float64) [2]float64 {
	l := math.Hypot(v[0], v[1])
	if l < 1e-12 {
		return [2]float64{1, 0}
	}
	return [2]float64{v[0] / l, v[1] / l}
}

func ext2dSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func ext2dCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func ext2dLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func ext2dNormalize3(v [3]float64) [3]float64 {
	l := ext2dLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 0, 1}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func ext2dTriArea64(p0, p1, p2 [3]float64) float64 {
	return 0.5 * ext2dLen3(ext2dCross3(ext2dSub3(p1, p0), ext2dSub3(p2, p0)))
}

func ext2dPresetContour(name string, teeth int) ([][2]float64, bool) {
	switch name {
	case "star":
		// 5-pointed star badge/collectible (~1.0 m diameter).
		const (
			points = 5
			outerR = 0.50
			innerR = 0.20
		)
		pts := make([][2]float64, 0, points*2)
		for i := 0; i < points*2; i++ {
			angle := 0.5*math.Pi + float64(i)*math.Pi/float64(points)
			r := outerR
			if i%2 == 1 {
				r = innerR
			}
			pts = append(pts, [2]float64{r * math.Cos(angle), r * math.Sin(angle)})
		}
		return pts, true

	case "shield":
		// Classic heraldic heater/kite faction shield emblem (~0.84 m wide x 1.00 m tall).
		return [][2]float64{
			{0.00, -0.50},
			{0.18, -0.40},
			{0.31, -0.24},
			{0.39, -0.04},
			{0.42, 0.18},
			{0.42, 0.44},
			{0.22, 0.48},
			{0.00, 0.50},
			{-0.22, 0.48},
			{-0.42, 0.44},
			{-0.42, 0.18},
			{-0.39, -0.04},
			{-0.31, -0.24},
			{-0.18, -0.40},
		}, true

	case "gear":
		// Mechanical toothed cogwheel with configurable tooth count (~1.0 m outer diameter).
		outerR := 0.50
		rootR := 0.38
		if teeth > 24 {
			rootR = 0.42
		}
		step := 2.0 * math.Pi / float64(teeth)
		pts := make([][2]float64, 0, teeth*4)
		for i := 0; i < teeth; i++ {
			base := float64(i) * step
			a0 := base
			a1 := base + step*0.40
			a2 := base + step*0.50
			a3 := base + step*0.90
			pts = append(pts,
				[2]float64{rootR * math.Cos(a0), rootR * math.Sin(a0)},
				[2]float64{rootR * math.Cos(a1), rootR * math.Sin(a1)},
				[2]float64{outerR * math.Cos(a2), outerR * math.Sin(a2)},
				[2]float64{outerR * math.Cos(a3), outerR * math.Sin(a3)},
			)
		}
		return pts, true

	case "heart":
		// Stylized game health-pickup heart icon (~1.0 m wide x 0.94 m tall).
		const samples = 32
		pts := make([][2]float64, 0, samples)
		for i := 0; i < samples; i++ {
			// Sweep t from 0 to 2*pi in reverse so the contour is CCW.
			t := -2.0 * math.Pi * float64(i) / float64(samples)
			st := math.Sin(t)
			x := 16.0 * st * st * st
			y := 13.0*math.Cos(t) - 5.0*math.Cos(2.0*t) - 2.0*math.Cos(3.0*t) - math.Cos(4.0*t)
			pts = append(pts, [2]float64{x / 32.0, (y + 2.5) / 32.0})
		}
		return pts, true

	case "bolt":
		// Stylized lightning bolt / energy pickup icon (~0.58 m wide x 1.00 m tall).
		return [][2]float64{
			{0.06, 0.50},
			{-0.28, 0.04},
			{-0.02, 0.04},
			{-0.18, -0.50},
			{0.30, 0.08},
			{0.04, 0.08},
			{0.22, 0.50},
		}, true

	case "arrow":
		// Chunky directional quest/waypoint arrow (~0.76 m wide x 0.95 m tall).
		return [][2]float64{
			{-0.14, -0.45},
			{0.14, -0.45},
			{0.14, 0.05},
			{0.38, 0.05},
			{0.00, 0.50},
			{-0.38, 0.05},
			{-0.14, 0.05},
		}, true

	case "crown":
		// 3-peaked royal crown emblem (~0.96 m wide x 0.77 m tall).
		return [][2]float64{
			{-0.38, -0.35},
			{0.38, -0.35},
			{0.48, 0.28},
			{0.22, -0.02},
			{0.00, 0.42},
			{-0.22, -0.02},
			{-0.48, 0.28},
		}, true

	case "key":
		// Classic fantasy bow-and-bit dungeon key silhouette (~0.56 m wide x 1.00 m tall).
		return [][2]float64{
			{-0.07, -0.50},
			{0.07, -0.50},
			{0.07, -0.44},
			{0.26, -0.44},
			{0.26, -0.34},
			{0.07, -0.34},
			{0.07, -0.26},
			{0.22, -0.26},
			{0.22, -0.17},
			{0.07, -0.17},
			{0.07, 0.04},
			{0.13, 0.04},
			{0.13, 0.11},
			{0.08, 0.11},
			{0.22, 0.19},
			{0.28, 0.31},
			{0.22, 0.43},
			{0.09, 0.50},
			{-0.09, 0.50},
			{-0.22, 0.43},
			{-0.28, 0.31},
			{-0.22, 0.19},
			{-0.08, 0.11},
			{-0.13, 0.11},
			{-0.13, 0.04},
			{-0.07, 0.04},
		}, true

	case "hex-tile":
		// Regular hexagonal strategy-game board tile (~1.0 m across corners).
		const radius = 0.50
		pts := make([][2]float64, 6)
		for i := range 6 {
			angle := float64(i) * math.Pi / 3.0
			pts[i] = [2]float64{radius * math.Cos(angle), radius * math.Sin(angle)}
		}
		return pts, true

	case "cross":
		// Symmetric RPG health/templar cross emblem (~0.96 m wide x 0.96 m tall).
		const (
			arm = 0.48
			w   = 0.16
		)
		return [][2]float64{
			{-w, -arm},
			{w, -arm},
			{w, -w},
			{arm, -w},
			{arm, w},
			{w, w},
			{w, arm},
			{-w, arm},
			{-w, w},
			{-arm, w},
			{-arm, -w},
			{-w, -w},
		}, true

	default:
		return nil, false
	}
}
