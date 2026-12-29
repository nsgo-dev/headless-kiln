package authormeshglobe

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
	mgzbDefaultStyle  = "victorian"
	mgzbDefaultRadius = 2.4
	mgzbDefaultHeight = 4.2

	mgzbMinRadius = 0.8
	mgzbMaxRadius = 12.0
	mgzbMinHeight = 1.8
	mgzbMaxHeight = 15.0
	mgzbMinSides  = 4
	mgzbMaxSides  = 12
)

// MeshGazeboOptions configures BuildMeshGazebo and WriteMeshGazeboGLB for
// procedural Victorian park gazebos, East-Asian tea pavilions, classical stone
// rotundas, wooden garden pergolas, and park concert bandstands.
type MeshGazeboOptions struct {
	// Style selects the architectural archetype:
	// victorian, pavilion, rotunda, pergola, or bandstand (default "victorian").
	Style string
	// Radius is the outer pavilion footprint radius in meters (default 2.4, range [0.8, 12.0]).
	Radius float64
	// Height is the total structure height to roof peak/finial in meters (default 4.2, range [1.8, 15.0]).
	Height float64
	// Sides is the polygonal column count in [4, 12]. Zero selects the style default
	// (8 for victorian/rotunda/bandstand, 6 for pavilion, 4 for pergola).
	Sides int
	// Railings controls perimeter balustrade/railing generation with an open front entry (default true).
	Railings bool
	// BodyColor overrides the main structure base color in #RRGGBB hex (empty uses style default).
	BodyColor string
	// RoofColor overrides the roof/canopy base color in #RRGGBB hex (empty uses style default).
	RoofColor string
	// FloorColor overrides the deck/platform base color in #RRGGBB hex (empty uses style default).
	FloorColor string
}

// DefaultMeshGazeboOptions returns the default options for BuildMeshGazebo and WriteMeshGazeboGLB.
func DefaultMeshGazeboOptions() MeshGazeboOptions {
	return MeshGazeboOptions{
		Style:    mgzbDefaultStyle,
		Radius:   mgzbDefaultRadius,
		Height:   mgzbDefaultHeight,
		Sides:    0,
		Railings: true,
	}
}

// MeshGazeboStyleDefaultSides returns the default polygonal column count for a gazebo style.
func MeshGazeboStyleDefaultSides(style string) int {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "pavilion":
		return 6
	case "pergola":
		return 4
	default:
		return 8
	}
}

// MeshGazeboReport summarizes a BuildMeshGazebo or WriteMeshGazeboGLB run.
type MeshGazeboReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Height    float64    `json:"height"`
	Sides     int        `json:"sides"`
	Railings  bool       `json:"railings"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgzbNormalizedOpts struct {
	style      string
	radius     float64
	height     float64
	sides      int
	railings   bool
	bodyColor  [3]float64
	roofColor  [3]float64
	floorColor [3]float64
	trimColor  [3]float64
	metalColor [3]float64
}

func mgzbStyleDefaultColors(style string) (bodyHex, roofHex, floorHex, trimHex, metalHex string) {
	switch style {
	case "pavilion":
		return "#9e2b20", "#38424a", "#b59a72", "#5c3e26", "#c29b48"
	case "rotunda":
		return "#ddd6c7", "#c8c0b0", "#bdb5a5", "#e8e2d5", "#8a795d"
	case "pergola":
		return "#8c623d", "#755030", "#a69b8d", "#634227", "#30343a"
	case "bandstand":
		return "#2f4a3c", "#5d6d63", "#997754", "#e8e3d5", "#222529"
	default: // victorian
		return "#f2efe9", "#4b5860", "#9c7651", "#e3dfd6", "#2a2e33"
	}
}

func mgzbNormalizeOptions(opts MeshGazeboOptions) (mgzbNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgzbDefaultStyle
	}
	switch style {
	case "victorian", "pavilion", "rotunda", "pergola", "bandstand":
	default:
		return mgzbNormalizedOpts{}, fmt.Errorf("gen mesh gazebo: style must be victorian, pavilion, rotunda, pergola, or bandstand, got %q", opts.Style)
	}

	if !mgzbIsFinite(opts.Radius) || opts.Radius < mgzbMinRadius || opts.Radius > mgzbMaxRadius {
		return mgzbNormalizedOpts{}, fmt.Errorf("gen mesh gazebo: radius must be finite and in [%v, %v], got %v", mgzbMinRadius, mgzbMaxRadius, opts.Radius)
	}
	if !mgzbIsFinite(opts.Height) || opts.Height < mgzbMinHeight || opts.Height > mgzbMaxHeight {
		return mgzbNormalizedOpts{}, fmt.Errorf("gen mesh gazebo: height must be finite and in [%v, %v], got %v", mgzbMinHeight, mgzbMaxHeight, opts.Height)
	}

	sides := opts.Sides
	if sides == 0 {
		sides = MeshGazeboStyleDefaultSides(style)
	}
	if sides < mgzbMinSides || sides > mgzbMaxSides {
		return mgzbNormalizedOpts{}, fmt.Errorf("gen mesh gazebo: sides must be in [%d, %d], got %d", mgzbMinSides, mgzbMaxSides, opts.Sides)
	}

	defBody, defRoof, defFloor, defTrim, defMetal := mgzbStyleDefaultColors(style)
	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = defBody
	}
	roofHex := strings.TrimSpace(opts.RoofColor)
	if roofHex == "" {
		roofHex = defRoof
	}
	floorHex := strings.TrimSpace(opts.FloorColor)
	if floorHex == "" {
		floorHex = defFloor
	}

	bodyCol, err := mgzbParseHexRGBLinear(bodyHex)
	if err != nil {
		return mgzbNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}
	roofCol, err := mgzbParseHexRGBLinear(roofHex)
	if err != nil {
		return mgzbNormalizedOpts{}, diag.Usagef("-roof-color: %v", err)
	}
	floorCol, err := mgzbParseHexRGBLinear(floorHex)
	if err != nil {
		return mgzbNormalizedOpts{}, diag.Usagef("-floor-color: %v", err)
	}
	trimCol, _ := mgzbParseHexRGBLinear(defTrim)
	metalCol, _ := mgzbParseHexRGBLinear(defMetal)

	return mgzbNormalizedOpts{
		style:      style,
		radius:     opts.Radius,
		height:     opts.Height,
		sides:      sides,
		railings:   opts.Railings,
		bodyColor:  bodyCol,
		roofColor:  roofCol,
		floorColor: floorCol,
		trimColor:  trimCol,
		metalColor: metalCol,
	}, nil
}

// BuildMeshGazebo procedurally constructs a multi-material gazebo/pavilion architecture
// asset as a scenemodel.Built grounded at Y = 0.
func BuildMeshGazebo(opts MeshGazeboOptions) (*scenemodel.Built, MeshGazeboReport, error) {
	cfg, err := mgzbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGazeboReport{}, err
	}

	b := mgzbNewBuilder(cfg)

	switch cfg.style {
	case "victorian":
		mgzbBuildVictorian(b, cfg)
	case "pavilion":
		mgzbBuildPavilion(b, cfg)
	case "rotunda":
		mgzbBuildRotunda(b, cfg)
	case "pergola":
		mgzbBuildPergola(b, cfg)
	case "bandstand":
		mgzbBuildBandstand(b, cfg)
	}

	return b.Finalize(cfg)
}

// WriteMeshGazeboGLB generates a procedural gazebo/pavilion asset and writes it atomically to outPath.
func WriteMeshGazeboGLB(outPath string, opts MeshGazeboOptions) (MeshGazeboReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGazeboReport{}, errors.New("gen mesh gazebo: output path is required")
	}

	built, rep, err := BuildMeshGazebo(opts)
	if err != nil {
		return MeshGazeboReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGazeboReport{}, fmt.Errorf("gen mesh gazebo: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGazeboReport{}, fmt.Errorf("gen mesh gazebo: mkdir: %w", err)
	}
	if err := mgzbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGazeboReport{}, fmt.Errorf("gen mesh gazebo: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mgzbMatSlot int

const (
	mgzbMatBody mgzbMatSlot = iota
	mgzbMatRoof
	mgzbMatFloor
	mgzbMatTrim
	mgzbMatMetal
	mgzbMatCount
)

type mgzbBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgzbBuilder struct {
	buckets [mgzbMatCount]*mgzbBucket
}

func mgzbNewBuilder(cfg mgzbNormalizedOpts) *mgzbBuilder {
	bodyRough := float32(0.72)
	bodyMetal := float32(0.0)
	roofRough := float32(0.80)
	roofMetal := float32(0.0)
	floorRough := float32(0.82)
	trimRough := float32(0.75)

	switch cfg.style {
	case "pavilion":
		bodyRough = 0.42
		roofRough = 0.55
		floorRough = 0.78
	case "rotunda":
		bodyRough = 0.84
		roofRough = 0.86
		floorRough = 0.82
		trimRough = 0.80
	case "pergola":
		bodyRough = 0.80
		roofRough = 0.82
		floorRough = 0.88
	case "bandstand":
		bodyRough = 0.52
		bodyMetal = 0.35
		roofRough = 0.48
		roofMetal = 0.45
		floorRough = 0.78
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32) *mgzbBucket {
		return &mgzbBucket{
			name: name,
			material: scenemodel.Material{
				Name: name,
				BaseColor: math3d.Vec4{
					X: float32(col[0]),
					Y: float32(col[1]),
					Z: float32(col[2]),
					W: 1.0,
				},
				Roughness: rough,
				Metallic:  metal,
			},
		}
	}

	b := &mgzbBuilder{}
	b.buckets[mgzbMatBody] = makeBucket("gazebo_body", cfg.bodyColor, bodyRough, bodyMetal)
	b.buckets[mgzbMatRoof] = makeBucket("gazebo_roof", cfg.roofColor, roofRough, roofMetal)
	b.buckets[mgzbMatFloor] = makeBucket("gazebo_floor", cfg.floorColor, floorRough, 0.0)
	b.buckets[mgzbMatTrim] = makeBucket("gazebo_trim", cfg.trimColor, trimRough, 0.0)
	b.buckets[mgzbMatMetal] = makeBucket("gazebo_metal", cfg.metalColor, 0.40, 0.84)
	return b
}

func (b *mgzbBuilder) Finalize(cfg mgzbNormalizedOpts) (*scenemodel.Built, MeshGazeboReport, error) {
	// Ground all geometry so the minimum Y across all buckets is exactly 0.
	hasVerts := false
	minY := math.Inf(1)
	for _, bk := range b.buckets {
		for _, p := range bk.positions {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, MeshGazeboReport{}, errors.New("gen mesh gazebo: generated empty geometry")
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, bk := range b.buckets {
			for i := range bk.positions {
				bk.positions[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	var parts []scenemodel.Part
	var matNames []string

	for _, bk := range b.buckets {
		if len(bk.indices) == 0 {
			continue
		}
		for _, p := range bk.positions {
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   authorwinding.FaceOutward(bk.positions, bk.normals, bk.indices),
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gazebo")
	if err := root.AddChild(node); err != nil {
		return nil, MeshGazeboReport{}, fmt.Errorf("gen mesh gazebo: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gazebo": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gazebo",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshGazeboReport{
		Style:     cfg.style,
		Radius:    cfg.radius,
		Height:    cfg.height,
		Sides:     cfg.sides,
		Railings:  cfg.railings,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mgzbCleanVec3(bMin),
		BoundsMax: mgzbCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Polygon corner helpers (edge 0->1 is always centered facing +Z)
// ---------------------------------------------------------------------------

func mgzbPolyAngle(i, sides int) float64 {
	return math.Pi/2 - math.Pi/float64(sides) + 2*math.Pi*float64(i)/float64(sides)
}

func mgzbPolyPoint(r float64, i, sides int) (float64, float64) {
	a := mgzbPolyAngle(i, sides)
	return r * math.Cos(a), r * math.Sin(a)
}

// ---------------------------------------------------------------------------
// Style 1: Victorian (Octagonal painted wood park gazebo with 2-tier cupola)
// ---------------------------------------------------------------------------

func mgzbBuildVictorian(b *mgzbBuilder, cfg mgzbNormalizedOpts) {
	r := cfg.radius
	h := cfg.height
	n := cfg.sides
	body := b.buckets[mgzbMatBody]
	roof := b.buckets[mgzbMatRoof]
	floor := b.buckets[mgzbMatFloor]
	trim := b.buckets[mgzbMatTrim]
	metal := b.buckets[mgzbMatMetal]

	// Vertical layout proportions.
	deckY := math.Min(0.45, h*0.11)
	plinthH := deckY * 0.62
	eaveY := deckY + (h-deckY)*0.54
	lowerRoofTopY := eaveY + (h-eaveY)*0.50
	cupolaTopY := lowerRoofTopY + (h-eaveY)*0.22
	upperRoofPeakY := cupolaTopY + (h-eaveY)*0.18
	finialTopY := h

	// 1. Stepped octagonal foundation & raised wood deck.
	mgzbAddPolygonPrism(body, 0, plinthH, r*0.97, r*0.97, n)
	mgzbAddPolygonPrism(body, plinthH, deckY-0.05, r*1.01, r*1.01, n)
	mgzbAddPolygonPrism(floor, deckY-0.05, deckY, r*1.03, r*1.03, n)
	// Decorative perimeter fascia collar beneath deck rim.
	mgzbAddPolygonPrism(trim, deckY-0.11, deckY-0.05, r*1.02, r*1.02, n)

	// Front entry stairs at +Z (edge 0 -> 1).
	x0, z0 := mgzbPolyPoint(r*0.98, 0, n)
	x1, _ := mgzbPolyPoint(r*0.98, 1, n)
	stairW := math.Min(math.Abs(x0-x1)*0.78, r*0.72)
	mgzbAddFrontStairs(body, floor, z0, deckY, stairW, 3, 0.28)

	// 2. Turned perimeter posts at each corner.
	postR := r * 0.90
	postRad := math.Max(0.055, math.Min(0.11, r*0.036))
	for i := 0; i < n; i++ {
		px, pz := mgzbPolyPoint(postR, i, n)
		// Square plinth base.
		mgzbAddBox(body, px, deckY+0.11, pz, postRad*2.6, 0.22, postRad*2.6)
		mgzbAddBox(trim, px, deckY+0.24, pz, postRad*2.2, 0.05, postRad*2.2)
		// Turned cylindrical shaft.
		mgzbAddCylinder(body, px, deckY+0.26, pz, eaveY-0.18, postRad, postRad*0.92, 12)
		// Decorative lathe rings.
		midPostY := deckY + (eaveY-deckY)*0.48
		mgzbAddCylinder(trim, px, midPostY-0.04, pz, midPostY+0.04, postRad*1.32, postRad*1.32, 12)
		mgzbAddCylinder(trim, px, eaveY-0.22, pz, eaveY-0.16, postRad*1.38, postRad*1.25, 12)
		// Square capital block.
		mgzbAddBox(body, px, eaveY-0.08, pz, postRad*2.7, 0.16, postRad*2.7)
	}

	// 3. Perimeter frieze beams, cornice, and decorative spandrel brackets.
	friezeH := math.Max(0.14, (eaveY-deckY)*0.09)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		ax, az := mgzbPolyPoint(postR, i, n)
		bx, bz := mgzbPolyPoint(postR, j, n)
		mgzbAddBeam(body, [3]float64{ax, eaveY - friezeH*0.5, az}, [3]float64{bx, eaveY - friezeH*0.5, bz}, postRad*1.8, friezeH)
		// Decorative lower valance trim.
		mgzbAddBeam(trim, [3]float64{ax, eaveY - friezeH - 0.03, az}, [3]float64{bx, eaveY - friezeH - 0.03, bz}, postRad*1.2, 0.05)

		// Angled knee braces from both posts into the frieze beam.
		dx, dz := bx-ax, bz-az
		edgeLen := math.Hypot(dx, dz)
		if edgeLen > 0.4 {
			ux, uz := dx/edgeLen, dz/edgeLen
			braceOff := math.Min(0.36, edgeLen*0.24)
			braceDrop := math.Min(0.42, (eaveY-deckY)*0.22)
			mgzbAddBeam(trim,
				[3]float64{ax + ux*postRad, eaveY - friezeH - braceDrop, az + uz*postRad},
				[3]float64{ax + ux*braceOff, eaveY - friezeH, az + uz*braceOff},
				postRad*0.9, postRad*0.9)
			mgzbAddBeam(trim,
				[3]float64{bx - ux*postRad, eaveY - friezeH - braceDrop, bz - uz*postRad},
				[3]float64{bx - ux*braceOff, eaveY - friezeH, bz - uz*braceOff},
				postRad*0.9, postRad*0.9)
		}
	}

	// 4. Decorative balustrade railings (skipping front entry edge 0).
	if cfg.railings {
		railH := math.Min(0.92, (eaveY-deckY)*0.40)
		botRailY := deckY + 0.12
		topRailY := deckY + railH
		for i := 1; i < n; i++ {
			j := (i + 1) % n
			ax, az := mgzbPolyPoint(postR, i, n)
			bx, bz := mgzbPolyPoint(postR, j, n)
			mgzbAddBeam(body, [3]float64{ax, botRailY, az}, [3]float64{bx, botRailY, bz}, postRad*1.3, 0.06)
			mgzbAddBeam(trim, [3]float64{ax, topRailY, az}, [3]float64{bx, topRailY, bz}, postRad*1.6, 0.07)
			// Vertical turned balusters.
			edgeLen := math.Hypot(bx-ax, bz-az)
			count := int(math.Max(3, math.Round(edgeLen/0.18)-1))
			for k := 1; k <= count; k++ {
				t := float64(k) / float64(count+1)
				sx := ax + (bx-ax)*t
				sz := az + (bz-az)*t
				mgzbAddCylinder(body, sx, botRailY+0.02, sz, topRailY-0.03, postRad*0.36, postRad*0.36, 8)
			}
		}
	}

	// 5. Overhanging octagonal cornice & 2-tier cupola roof.
	eaveR := r * 1.18
	cupolaR := r * 0.36
	mgzbAddPolygonPrism(trim, eaveY-0.06, eaveY+0.04, eaveR*0.98, eaveR*1.01, n)

	// Lower main shingled roof tier (multi-ring subtle bell flare).
	lowerRings := [][2]float64{
		{eaveR, eaveY + 0.02},
		{eaveR * 0.84, eaveY + (lowerRoofTopY-eaveY)*0.24},
		{eaveR * 0.62, eaveY + (lowerRoofTopY-eaveY)*0.58},
		{cupolaR * 1.06, lowerRoofTopY},
	}
	mgzbAddPolyRoofLathe(roof, lowerRings, n, true)

	// Hip ridge strips along lower roof corners.
	for i := 0; i < n; i++ {
		ax, az := mgzbPolyPoint(eaveR*1.01, i, n)
		bx, bz := mgzbPolyPoint(cupolaR*1.06, i, n)
		mgzbAddBeam(trim, [3]float64{ax, eaveY + 0.04, az}, [3]float64{bx, lowerRoofTopY + 0.02, bz}, 0.04, 0.04)
	}

	// Cupola lantern drum + corner mini-posts.
	mgzbAddPolygonPrism(body, lowerRoofTopY-0.04, cupolaTopY, cupolaR*0.90, cupolaR*0.90, n)
	for i := 0; i < n; i++ {
		cx, cz := mgzbPolyPoint(cupolaR*0.96, i, n)
		mgzbAddCylinder(trim, cx, lowerRoofTopY, cz, cupolaTopY, postRad*0.55, postRad*0.55, 8)
	}
	mgzbAddPolygonPrism(trim, cupolaTopY-0.05, cupolaTopY+0.02, cupolaR*1.12, cupolaR*1.14, n)

	// Upper cupola pyramidal cap.
	upperRings := [][2]float64{
		{cupolaR * 1.16, cupolaTopY + 0.01},
		{cupolaR * 0.65, cupolaTopY + (upperRoofPeakY-cupolaTopY)*0.48},
		{0.03, upperRoofPeakY},
	}
	mgzbAddPolyRoofLathe(roof, upperRings, n, true)

	// Turned metal finial spire reaching cfg.height.
	finialBase := upperRoofPeakY - 0.02
	finialH := finialTopY - finialBase
	if finialH > 0.05 {
		mgzbAddCylinder(metal, 0, finialBase, 0, finialBase+finialH*0.25, 0.06, 0.04, 10)
		mgzbAddSphere(metal, 0, finialBase+finialH*0.38, 0, math.Min(0.08, finialH*0.22), 10, 8)
		mgzbAddCylinder(metal, 0, finialBase+finialH*0.45, 0, finialTopY, 0.03, 0.006, 10)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Pavilion (East-Asian timber tea-house pavilion / azumaya)
// ---------------------------------------------------------------------------

func mgzbBuildPavilion(b *mgzbBuilder, cfg mgzbNormalizedOpts) {
	r := cfg.radius
	h := cfg.height
	n := cfg.sides
	body := b.buckets[mgzbMatBody]
	roof := b.buckets[mgzbMatRoof]
	floor := b.buckets[mgzbMatFloor]
	trim := b.buckets[mgzbMatTrim]
	metal := b.buckets[mgzbMatMetal]

	deckY := math.Min(0.36, h*0.09)
	stepH := deckY * 0.48
	eaveY := deckY + (h-deckY)*0.56
	roofPeakY := h - math.Min(0.38, h*0.09)

	// 1. Stepped stone/timber platform + front stone entry step.
	mgzbAddPolygonPrism(trim, 0, stepH, r*1.08, r*1.06, n)
	mgzbAddPolygonPrism(floor, stepH, deckY, r*1.00, r*1.00, n)
	x0, z0 := mgzbPolyPoint(r*1.02, 0, n)
	x1, _ := mgzbPolyPoint(r*1.02, 1, n)
	stairW := math.Min(math.Abs(x0-x1)*0.75, r*0.65)
	mgzbAddFrontStairs(trim, floor, z0, deckY, stairW, 2, 0.32)

	// 2. Red lacquered columns on stone pads (soseki) with bracket capitals.
	postR := r * 0.86
	colRad := math.Max(0.065, math.Min(0.13, r*0.042))
	for i := 0; i < n; i++ {
		px, pz := mgzbPolyPoint(postR, i, n)
		// Stone pad.
		mgzbAddCylinder(trim, px, deckY, pz, deckY+0.08, colRad*1.45, colRad*1.25, 10)
		// Lacquered column shaft.
		mgzbAddCylinder(body, px, deckY+0.08, pz, eaveY-0.14, colRad, colRad*0.92, 14)
		// Layered dougong bracket capital.
		mgzbAddBox(trim, px, eaveY-0.11, pz, colRad*2.6, 0.08, colRad*2.6)
		mgzbAddBox(body, px, eaveY-0.03, pz, colRad*3.4, 0.09, colRad*3.4)
	}

	// 3. Perimeter timber tie beams & eaves purlin ring.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		ax, az := mgzbPolyPoint(postR, i, n)
		bx, bz := mgzbPolyPoint(postR, j, n)
		mgzbAddBeam(body, [3]float64{ax, eaveY - 0.14, az}, [3]float64{bx, eaveY - 0.14, bz}, colRad*1.5, 0.14)
		mgzbAddBeam(trim, [3]float64{ax, eaveY - 0.34, az}, [3]float64{bx, eaveY - 0.34, bz}, colRad*1.0, 0.08)
	}

	// 4. Perimeter wooden bench seating & optional East-Asian railings (skip front edge 0).
	benchY := deckY + 0.44
	for i := 1; i < n; i++ {
		j := (i + 1) % n
		ax, az := mgzbPolyPoint(postR*0.92, i, n)
		bx, bz := mgzbPolyPoint(postR*0.92, j, n)
		// Bench seat plank.
		mgzbAddBeam(trim, [3]float64{ax, benchY, az}, [3]float64{bx, benchY, bz}, 0.34, 0.06)
		// Bench support legs (two per span).
		for _, t := range []float64{0.25, 0.75} {
			lx := ax + (bx-ax)*t
			lz := az + (bz-az)*t
			mgzbAddBox(trim, lx, deckY+(benchY-deckY)*0.5, lz, 0.08, benchY-deckY, 0.24)
		}

		if cfg.railings {
			ox0, oz0 := mgzbPolyPoint(postR, i, n)
			ox1, oz1 := mgzbPolyPoint(postR, j, n)
			railMidY := benchY + 0.24
			railTopY := benchY + 0.46
			mgzbAddBeam(body, [3]float64{ox0, railMidY, oz0}, [3]float64{ox1, railMidY, oz1}, colRad*0.9, 0.06)
			mgzbAddBeam(body, [3]float64{ox0, railTopY, oz0}, [3]float64{ox1, railTopY, oz1}, colRad*1.2, 0.07)
			// Vertical rail struts.
			for _, t := range []float64{0.25, 0.5, 0.75} {
				sx := ox0 + (ox1-ox0)*t
				sz := oz0 + (oz1-oz0)*t
				mgzbAddBox(trim, sx, benchY+0.23, sz, 0.05, 0.46, 0.05)
			}
		}
	}

	// 5. Swept upturned pagoda roof eaves.
	eaveR := r * 1.32
	roofH := roofPeakY - eaveY
	// Concave swept profile with slight upward kick at the outer eaves lip.
	rings := [][2]float64{
		{eaveR, eaveY + roofH*0.04},
		{eaveR * 0.90, eaveY - roofH*0.01},
		{eaveR * 0.72, eaveY + roofH*0.16},
		{eaveR * 0.50, eaveY + roofH*0.42},
		{eaveR * 0.26, eaveY + roofH*0.72},
		{0.04, roofPeakY},
	}
	mgzbAddPolyRoofLathe(roof, rings, n, true)

	// Exposed underside radial rafters & raised corner hip ridges.
	for i := 0; i < n; i++ {
		rx, rz := mgzbPolyPoint(eaveR*0.96, i, n)
		ix, iz := mgzbPolyPoint(postR*0.85, i, n)
		mgzbAddBeam(trim, [3]float64{ix, eaveY - 0.04, iz}, [3]float64{rx, eaveY - 0.01, rz}, 0.06, 0.07)
		// Upturned corner ridge cap.
		px, pz := mgzbPolyPoint(eaveR*1.02, i, n)
		mgzbAddBeam(metal, [3]float64{px, eaveY + roofH*0.05, pz}, [3]float64{0, roofPeakY + 0.02, 0}, 0.05, 0.05)
	}

	// Bronze pagoda apex finial (roban base + lotus jewel) reaching cfg.height.
	finialH := h - roofPeakY
	if finialH > 0.05 {
		mgzbAddPolygonPrism(metal, roofPeakY-0.02, roofPeakY+finialH*0.24, 0.16, 0.12, n)
		mgzbAddSphere(metal, 0, roofPeakY+finialH*0.52, 0, math.Min(0.11, finialH*0.28), 12, 8)
		mgzbAddCylinder(metal, 0, roofPeakY+finialH*0.64, 0, h, 0.035, 0.008, 10)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Rotunda (Classical circular stone temple with fluted columns & dome)
// ---------------------------------------------------------------------------

func mgzbBuildRotunda(b *mgzbBuilder, cfg mgzbNormalizedOpts) {
	r := cfg.radius
	h := cfg.height
	n := cfg.sides
	body := b.buckets[mgzbMatBody]
	roof := b.buckets[mgzbMatRoof]
	floor := b.buckets[mgzbMatFloor]
	trim := b.buckets[mgzbMatTrim]
	metal := b.buckets[mgzbMatMetal]

	circSegs := n * 4
	if circSegs < 32 {
		circSegs = 32
	}

	deckY := math.Min(0.48, h*0.12)
	entabBotY := deckY + (h-deckY)*0.52
	entabTopY := entabBotY + math.Max(0.28, (h-deckY)*0.11)
	drumTopY := entabTopY + math.Max(0.14, (h-entabTopY)*0.12)
	finialH := math.Min(0.26, h*0.06)
	domeTopY := h - finialH

	// 1. Three-step circular stone stylobate (crepidoma).
	s1 := deckY / 3.0
	mgzbAddCylinder(floor, 0, 0, 0, s1, r*1.12, r*1.12, circSegs)
	mgzbAddCylinder(floor, 0, s1, 0, s1*2, r*1.06, r*1.06, circSegs)
	mgzbAddCylinder(floor, 0, s1*2, 0, deckY, r*1.00, r*1.00, circSegs)
	// Decorative inlaid center floor medallion.
	mgzbAddCylinder(trim, 0, deckY, 0, deckY+0.015, r*0.42, r*0.40, circSegs)

	// 2. Fluted classical columns arranged around perimeter.
	colR := r * 0.85
	colRad := math.Max(0.08, math.Min(0.18, r*0.055))
	baseH := colRad * 1.15
	capH := colRad * 1.25
	shaftBot := deckY + baseH
	shaftTop := entabBotY - capH

	for i := 0; i < n; i++ {
		cx, cz := mgzbPolyPoint(colR, i, n)
		// Attic base: square plinth + torus rings.
		mgzbAddBox(trim, cx, deckY+baseH*0.25, cz, colRad*2.8, baseH*0.5, colRad*2.8)
		mgzbAddCylinder(trim, cx, deckY+baseH*0.5, cz, shaftBot, colRad*1.32, colRad*1.12, 16)
		// Fluted shaft with subtle classical entasis.
		mgzbAddFlutedColumn(body, cx, shaftBot, cz, shaftTop, colRad, colRad*0.86, 16, 4)
		// Capital: echinus + square abacus.
		mgzbAddCylinder(trim, cx, shaftTop, cz, shaftTop+capH*0.55, colRad*0.92, colRad*1.38, 16)
		mgzbAddBox(trim, cx, entabBotY-capH*0.22, cz, colRad*2.9, capH*0.45, colRad*2.9)
	}

	// 3. Optional classical stone balustrade railings (skip front entry edge 0).
	if cfg.railings {
		railH := math.Min(0.86, (entabBotY-deckY)*0.36)
		curbY := deckY + 0.10
		topRailY := deckY + railH
		for i := 1; i < n; i++ {
			j := (i + 1) % n
			ax, az := mgzbPolyPoint(colR, i, n)
			bx, bz := mgzbPolyPoint(colR, j, n)
			mgzbAddBeam(trim, [3]float64{ax, deckY + 0.05, az}, [3]float64{bx, deckY + 0.05, bz}, colRad*1.3, 0.10)
			mgzbAddBeam(trim, [3]float64{ax, topRailY, az}, [3]float64{bx, topRailY, bz}, colRad*1.5, 0.09)
			edgeLen := math.Hypot(bx-ax, bz-az)
			count := int(math.Max(3, math.Round(edgeLen/0.22)-1))
			for k := 1; k <= count; k++ {
				t := float64(k) / float64(count+1)
				sx := ax + (bx-ax)*t
				sz := az + (bz-az)*t
				// Vase-shaped classical stone baluster.
				midY := curbY + (topRailY-curbY)*0.45
				mgzbAddCylinder(body, sx, curbY, sz, midY, colRad*0.32, colRad*0.48, 8)
				mgzbAddCylinder(body, sx, midY, sz, topRailY-0.04, colRad*0.48, colRad*0.28, 8)
			}
		}
	}

	// 4. Circular entablature ring (architrave + frieze + overhanging cornice).
	innerEntabR := colR - colRad*1.05
	outerEntabR := colR + colRad*1.15
	entabH := entabTopY - entabBotY
	mgzbAddAnnularRing(body, entabBotY, entabBotY+entabH*0.35, innerEntabR, outerEntabR, circSegs)
	mgzbAddAnnularRing(body, entabBotY+entabH*0.35, entabBotY+entabH*0.74, innerEntabR, outerEntabR*0.98, circSegs)
	mgzbAddAnnularRing(trim, entabBotY+entabH*0.74, entabTopY, innerEntabR*0.98, outerEntabR*1.12, circSegs)

	// Projecting classical dentil blocks around cornice frieze.
	dentilCount := n * 4
	dentilY := entabBotY + entabH*0.70
	for i := 0; i < dentilCount; i++ {
		a := 2 * math.Pi * float64(i) / float64(dentilCount)
		dx := outerEntabR * 1.03 * math.Cos(a)
		dz := outerEntabR * 1.03 * math.Sin(a)
		mgzbAddOrientedBox(trim, dx, dentilY, dz, 0.08, 0.08, 0.09, -a)
	}

	// 5. Stepped drum & hemispherical stone dome.
	domeR := colR + colRad*0.65
	mgzbAddCylinder(trim, 0, entabTopY, 0, drumTopY, domeR*1.03, domeR*1.00, circSegs)
	mgzbAddDome(roof, 0, drumTopY, 0, domeR, domeTopY-drumTopY, circSegs, 10)

	// Decorative bronze oculus cap & apex finial reaching cfg.height.
	mgzbAddCylinder(metal, 0, domeTopY-0.05, 0, domeTopY+finialH*0.30, domeR*0.16, domeR*0.12, 16)
	mgzbAddSphere(metal, 0, domeTopY+finialH*0.58, 0, math.Min(0.10, finialH*0.32), 10, 8)
	mgzbAddCylinder(metal, 0, domeTopY+finialH*0.70, 0, h, 0.03, 0.008, 10)
}

// ---------------------------------------------------------------------------
// Style 4: Pergola (Open-air rectangular wooden garden arbor/pergola)
// ---------------------------------------------------------------------------

func mgzbBuildPergola(b *mgzbBuilder, cfg mgzbNormalizedOpts) {
	r := cfg.radius
	h := cfg.height
	body := b.buckets[mgzbMatBody]
	roof := b.buckets[mgzbMatRoof]
	floor := b.buckets[mgzbMatFloor]
	trim := b.buckets[mgzbMatTrim]
	metal := b.buckets[mgzbMatMetal]

	halfX := r * 0.96
	halfZ := r * 0.72
	deckY := math.Min(0.12, h*0.035)
	purlinH := math.Max(0.07, h*0.022)
	rafterH := math.Max(0.14, h*0.045)
	carrierH := math.Max(0.18, h*0.055)

	purlinTopY := h
	rafterTopY := purlinTopY - purlinH
	carrierTopY := rafterTopY - rafterH
	postTopY := carrierTopY - carrierH*0.15

	// 1. Flagstone patio base.
	mgzbAddBox(floor, 0, deckY*0.5, 0, halfX*2.12, deckY, halfZ*2.12)

	// 2. Sturdy timber posts along -Z and +Z sides.
	postsPerSide := cfg.sides / 2
	if postsPerSide < 2 {
		postsPerSide = 2
	}
	postW := math.Max(0.12, math.Min(0.22, r*0.062))
	postSpanX := halfX * 0.88
	postZ := halfZ * 0.84

	postXs := make([]float64, postsPerSide)
	for i := 0; i < postsPerSide; i++ {
		t := float64(i) / float64(postsPerSide-1)
		postXs[i] = -postSpanX + 2*postSpanX*t
	}

	for _, sideZ := range []float64{-postZ, postZ} {
		for _, px := range postXs {
			// Steel anchor shoe.
			mgzbAddBox(metal, px, deckY+0.06, sideZ, postW*1.26, 0.12, postW*1.26)
			// Square timber post.
			mgzbAddBox(body, px, deckY+(postTopY-deckY)*0.5, sideZ, postW, postTopY-deckY, postW)

			// Knee braces along X and Z.
			braceLen := math.Min(0.45, postSpanX*0.32)
			braceY0 := carrierTopY - carrierH - braceLen
			braceY1 := carrierTopY - carrierH*0.85
			if px+braceLen < postSpanX+0.05 {
				mgzbAddBeam(trim, [3]float64{px, braceY0, sideZ}, [3]float64{px + braceLen, braceY1, sideZ}, postW*0.55, postW*0.55)
			}
			if px-braceLen > -postSpanX-0.05 {
				mgzbAddBeam(trim, [3]float64{px, braceY0, sideZ}, [3]float64{px - braceLen, braceY1, sideZ}, postW*0.55, postW*0.55)
			}
			inward := -1.0
			if sideZ < 0 {
				inward = 1.0
			}
			mgzbAddBeam(trim, [3]float64{px, braceY0, sideZ}, [3]float64{px, braceY1, sideZ + inward*braceLen*0.85}, postW*0.55, postW*0.55)
		}
	}

	// 3. Optional low wooden railings on back (-Z), left (-X), and right (+X); front (+Z) open.
	if cfg.railings {
		railH := math.Min(0.88, (postTopY-deckY)*0.34)
		botY := deckY + 0.12
		topY := deckY + railH
		addRailingSpan := func(ax, az, bx, bz float64) {
			mgzbAddBeam(trim, [3]float64{ax, botY, az}, [3]float64{bx, botY, bz}, postW*0.55, 0.06)
			mgzbAddBeam(body, [3]float64{ax, topY, az}, [3]float64{bx, topY, bz}, postW*0.75, 0.07)
			span := math.Hypot(bx-ax, bz-az)
			count := int(math.Max(3, math.Round(span/0.22)-1))
			for k := 1; k <= count; k++ {
				t := float64(k) / float64(count+1)
				sx := ax + (bx-ax)*t
				sz := az + (bz-az)*t
				mgzbAddBox(trim, sx, (botY+topY)*0.5, sz, 0.045, topY-botY, 0.045)
			}
		}
		// Back (-Z) segments between posts.
		for i := 0; i < postsPerSide-1; i++ {
			addRailingSpan(postXs[i], -postZ, postXs[i+1], -postZ)
		}
		// Left (-X) and Right (+X) sides.
		addRailingSpan(-postSpanX, -postZ, -postSpanX, postZ)
		addRailingSpan(postSpanX, -postZ, postSpanX, postZ)
	}

	// 4. Doubled longitudinal carrier beams with overhanging tails.
	carrierLen := halfX * 2.24
	carrierMidY := carrierTopY - carrierH*0.5
	for _, sideZ := range []float64{-postZ, postZ} {
		mgzbAddBox(body, 0, carrierMidY, sideZ-postW*0.65, carrierLen, carrierH, postW*0.42)
		mgzbAddBox(body, 0, carrierMidY, sideZ+postW*0.65, carrierLen, carrierH, postW*0.42)
	}

	// 5. Transverse shade rafters spanning Z with overhanging tails.
	rafterCount := int(math.Max(6, math.Round(carrierLen/0.46)))
	rafterSpanZ := halfZ * 2.26
	rafterMidY := rafterTopY - rafterH*0.5
	rafterThick := math.Max(0.05, postW*0.36)
	for i := 0; i < rafterCount; i++ {
		t := float64(i) / float64(rafterCount-1)
		rx := -halfX*1.04 + (halfX*2.08)*t
		mgzbAddBox(roof, rx, rafterMidY, 0, rafterThick, rafterH, rafterSpanZ)
	}

	// 6. Top slatted shade purlins running longitudinally.
	purlinCount := int(math.Max(5, math.Round(rafterSpanZ/0.38)))
	purlinSpanX := halfX * 2.18
	purlinMidY := purlinTopY - purlinH*0.5
	purlinThick := math.Max(0.04, postW*0.26)
	for i := 0; i < purlinCount; i++ {
		t := float64(i) / float64(purlinCount-1)
		pz := -halfZ*1.02 + (halfZ*2.04)*t
		mgzbAddBox(roof, 0, purlinMidY, pz, purlinSpanX, purlinH, purlinThick)
	}
}

// ---------------------------------------------------------------------------
// Style 5: Bandstand (Elevated circular park concert bandstand)
// ---------------------------------------------------------------------------

func mgzbBuildBandstand(b *mgzbBuilder, cfg mgzbNormalizedOpts) {
	r := cfg.radius
	h := cfg.height
	n := cfg.sides
	body := b.buckets[mgzbMatBody]
	roof := b.buckets[mgzbMatRoof]
	floor := b.buckets[mgzbMatFloor]
	trim := b.buckets[mgzbMatTrim]
	metal := b.buckets[mgzbMatMetal]

	circSegs := n * 4
	if circSegs < 32 {
		circSegs = 32
	}

	// Elevated concert stage platform.
	deckY := math.Min(0.95, math.Max(0.55, h*0.18))
	eaveY := deckY + (h-deckY)*0.52
	lanternBotY := eaveY + (h-eaveY)*0.66
	finialBaseY := lanternBotY + (h-eaveY)*0.16

	// 1. Circular elevated stage base drum with pilasters + wood stage floor.
	mgzbAddCylinder(body, 0, 0, 0, 0.12, r*1.04, r*1.03, circSegs)
	mgzbAddCylinder(body, 0, 0.12, 0, deckY-0.06, r*0.99, r*0.99, circSegs)
	mgzbAddCylinder(floor, 0, deckY-0.06, 0, deckY, r*1.04, r*1.04, circSegs)
	mgzbAddCylinder(trim, 0, deckY-0.12, 0, deckY-0.06, r*1.03, r*1.03, circSegs)
	// Decorative vertical pilaster ribs around the stage skirt.
	for i := 0; i < n; i++ {
		px, pz := mgzbPolyPoint(r*1.00, i, n)
		a := mgzbPolyAngle(i, n)
		mgzbAddOrientedBox(trim, px, deckY*0.48, pz, 0.08, deckY*0.82, 0.14, -a)
	}

	// Wide front concert stairs at +Z with wrought-iron handrails.
	x0, z0 := mgzbPolyPoint(r*0.99, 0, n)
	x1, _ := mgzbPolyPoint(r*0.99, 1, n)
	stairW := math.Min(math.Abs(x0-x1)*0.82, r*0.78)
	steps := 4
	stepDepth := 0.28
	mgzbAddFrontStairs(body, floor, z0, deckY, stairW, steps, stepDepth)
	// Stair side iron handrails.
	for _, side := range []float64{-1, 1} {
		hx := side * (stairW*0.5 + 0.04)
		zTop := z0 + 0.04
		zBot := z0 + float64(steps)*stepDepth
		mgzbAddCylinder(metal, hx, deckY, zTop, deckY+0.86, 0.028, 0.028, 8)
		mgzbAddCylinder(metal, hx, 0, zBot, 0.86, 0.028, 0.028, 8)
		mgzbAddBeam(metal, [3]float64{hx, deckY + 0.84, zTop}, [3]float64{hx, 0.84, zBot}, 0.045, 0.045)
	}

	// 2. Slender cast-iron perimeter columns + lacy spandrel brackets.
	colR := r * 0.91
	colRad := math.Max(0.05, math.Min(0.10, r*0.032))
	for i := 0; i < n; i++ {
		cx, cz := mgzbPolyPoint(colR, i, n)
		mgzbAddCylinder(body, cx, deckY, cz, deckY+0.24, colRad*1.7, colRad*1.3, 12)
		mgzbAddCylinder(body, cx, deckY+0.24, cz, eaveY-0.14, colRad, colRad*0.92, 12)
		mgzbAddCylinder(trim, cx, eaveY-0.16, cz, eaveY-0.06, colRad*1.65, colRad*1.85, 12)
	}

	// 3. Wrought-iron railings (skipping front entry edge 0).
	if cfg.railings {
		railH := math.Min(0.95, (eaveY-deckY)*0.42)
		botY := deckY + 0.10
		topY := deckY + railH
		midY := deckY + railH*0.80
		for i := 1; i < n; i++ {
			j := (i + 1) % n
			ax, az := mgzbPolyPoint(colR, i, n)
			bx, bz := mgzbPolyPoint(colR, j, n)
			mgzbAddBeam(metal, [3]float64{ax, botY, az}, [3]float64{bx, botY, bz}, 0.04, 0.04)
			mgzbAddBeam(metal, [3]float64{ax, midY, az}, [3]float64{bx, midY, bz}, 0.035, 0.035)
			mgzbAddBeam(metal, [3]float64{ax, topY, az}, [3]float64{bx, topY, bz}, 0.055, 0.05)

			edgeLen := math.Hypot(bx-ax, bz-az)
			count := int(math.Max(4, math.Round(edgeLen/0.14)-1))
			for k := 1; k <= count; k++ {
				t := float64(k) / float64(count+1)
				sx := ax + (bx-ax)*t
				sz := az + (bz-az)*t
				mgzbAddCylinder(metal, sx, botY, sz, topY, 0.015, 0.015, 6)
			}
		}
	}

	// 4. Acoustic frieze valance & decorative iron spandrel braces.
	friezeH := math.Max(0.18, (eaveY-deckY)*0.11)
	mgzbAddAnnularRing(body, eaveY-friezeH, eaveY, colR-0.08, colR+0.12, circSegs)
	mgzbAddAnnularRing(trim, eaveY-friezeH-0.05, eaveY-friezeH, colR-0.04, colR+0.14, circSegs)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		ax, az := mgzbPolyPoint(colR, i, n)
		bx, bz := mgzbPolyPoint(colR, j, n)
		dx, dz := bx-ax, bz-az
		edgeLen := math.Hypot(dx, dz)
		if edgeLen > 0.4 {
			ux, uz := dx/edgeLen, dz/edgeLen
			off := math.Min(0.42, edgeLen*0.26)
			drop := math.Min(0.45, (eaveY-deckY)*0.22)
			mgzbAddBeam(metal,
				[3]float64{ax + ux*colRad, eaveY - friezeH - drop, az + uz*colRad},
				[3]float64{ax + ux*off, eaveY - friezeH, az + uz*off},
				0.035, 0.035)
			mgzbAddBeam(metal,
				[3]float64{bx - ux*colRad, eaveY - friezeH - drop, bz - uz*colRad},
				[3]float64{bx - ux*off, eaveY - friezeH, bz - uz*off},
				0.035, 0.035)
		}
	}

	// 5. Flared umbrella roof canopy with standing-seam ribs & tall finial.
	eaveR := r * 1.24
	roofH := lanternBotY - eaveY
	rings := [][2]float64{
		{eaveR, eaveY - 0.02},
		{eaveR * 0.88, eaveY + roofH*0.14},
		{eaveR * 0.68, eaveY + roofH*0.38},
		{eaveR * 0.44, eaveY + roofH*0.66},
		{eaveR * 0.22, eaveY + roofH*0.88},
		{eaveR * 0.12, lanternBotY},
	}
	mgzbAddPolyRoofLathe(roof, rings, circSegs, true)

	// Standing-seam ribs along radial divisions.
	for i := 0; i < n; i++ {
		ax, az := mgzbPolyPoint(eaveR*0.99, i, n)
		bx, bz := mgzbPolyPoint(eaveR*0.13, i, n)
		mgzbAddBeam(trim, [3]float64{ax, eaveY + 0.01, az}, [3]float64{bx, lanternBotY + 0.02, bz}, 0.035, 0.035)
	}

	// Vented lantern cap & tall wrought-iron spire finial reaching cfg.height.
	lanternR := eaveR * 0.14
	mgzbAddCylinder(trim, 0, lanternBotY-0.02, 0, finialBaseY, lanternR, lanternR*0.88, 16)
	mgzbAddPolyRoofLathe(roof, [][2]float64{
		{lanternR * 1.15, finialBaseY},
		{0.03, finialBaseY + (h-finialBaseY)*0.32},
	}, 16, true)

	spireBot := finialBaseY + (h-finialBaseY)*0.28
	mgzbAddSphere(metal, 0, spireBot+(h-spireBot)*0.22, 0, math.Min(0.08, (h-spireBot)*0.20), 10, 8)
	mgzbAddCylinder(metal, 0, spireBot, 0, h, 0.026, 0.006, 10)
}

// ---------------------------------------------------------------------------
// Geometry primitives (all right-handed CCW outward normals, clean UVs)
// ---------------------------------------------------------------------------

func mgzbAddTri(bk *mgzbBucket, a, b, c, n [3]float64, uva, uvb, uvc [2]float64) {
	nx, ny, nz := mgzbNormalize3(n[0], n[1], n[2])
	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	bk.normals = append(bk.normals, nv, nv, nv)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func mgzbAddQuad(bk *mgzbBucket, a, b, c, d, n [3]float64, uva, uvb, uvc, uvd [2]float64) {
	nx, ny, nz := mgzbNormalize3(n[0], n[1], n[2])
	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
		math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])},
	)
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	bk.normals = append(bk.normals, nv, nv, nv, nv)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
		math3d.Vec2{X: float32(uvd[0]), Y: float32(uvd[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2, base, base+2, base+3)
}

func mgzbQuadNormal(a, b, c [3]float64) [3]float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	nx, ny, nz := mgzbNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	return [3]float64{nx, ny, nz}
}

func mgzbAddBox(bk *mgzbBucket, cx, cy, cz, sx, sy, sz float64) {
	mgzbAddOrientedBox(bk, cx, cy, cz, sx, sy, sz, 0)
}

func mgzbAddOrientedBox(bk *mgzbBucket, cx, cy, cz, sx, sy, sz, rotY float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosR, sinR := math.Cos(rotY), math.Sin(rotY)
	xf := func(lx, ly, lz float64) [3]float64 {
		rx := lx*cosR + lz*sinR
		rz := -lx*sinR + lz*cosR
		return [3]float64{cx + rx, cy + ly, cz + rz}
	}
	nf := func(nx, ny, nz float64) [3]float64 {
		rx := nx*cosR + nz*sinR
		rz := -nx*sinR + nz*cosR
		return [3]float64{rx, ny, rz}
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z
	mgzbAddQuad(bk, p001, p101, p111, p011, nf(0, 0, 1), u00, u10, u11, u01)
	// -Z
	mgzbAddQuad(bk, p100, p000, p010, p110, nf(0, 0, -1), u00, u10, u11, u01)
	// +X
	mgzbAddQuad(bk, p101, p100, p110, p111, nf(1, 0, 0), u00, u10, u11, u01)
	// -X
	mgzbAddQuad(bk, p000, p001, p011, p010, nf(-1, 0, 0), u00, u10, u11, u01)
	// +Y
	mgzbAddQuad(bk, p011, p111, p110, p010, nf(0, 1, 0), u00, u10, u11, u01)
	// -Y
	mgzbAddQuad(bk, p000, p100, p101, p001, nf(0, -1, 0), u00, u10, u11, u01)
}

func mgzbAddBeam(bk *mgzbBucket, a, b [3]float64, width, height float64) {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Choose an up-like reference perpendicular to axis.
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.96 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	// right = normalize(axis x up)
	rx, ry, rz := mgzbNormalize3(ay*upZ-az*upY, az*upX-ax*upZ, ax*upY-ay*upX)
	// trueUp = right x axis
	ux, uy, uz := mgzbNormalize3(ry*az-rz*ay, rz*ax-rx*az, rx*ay-ry*ax)

	hw, hh := width*0.5, height*0.5
	pt := func(o [3]float64, sr, su float64) [3]float64 {
		return [3]float64{
			o[0] + rx*sr + ux*su,
			o[1] + ry*sr + uy*su,
			o[2] + rz*sr + uz*su,
		}
	}

	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)

	b0 := pt(b, -hw, -hh)
	b1 := pt(b, hw, -hh)
	b2 := pt(b, hw, hh)
	b3 := pt(b, -hw, hh)

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{length, 0}, [2]float64{length, 1}, [2]float64{0, 1}
	c00, c10, c11, c01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}

	// Side faces (CCW outward).
	mgzbAddQuad(bk, a1, b1, b2, a2, [3]float64{rx, ry, rz}, u00, u10, u11, u01)
	mgzbAddQuad(bk, b0, a0, a3, b3, [3]float64{-rx, -ry, -rz}, u00, u10, u11, u01)
	mgzbAddQuad(bk, a3, a2, b2, b3, [3]float64{ux, uy, uz}, u00, u10, u11, u01)
	mgzbAddQuad(bk, b0, b1, a1, a0, [3]float64{-ux, -uy, -uz}, u00, u10, u11, u01)
	// End caps.
	mgzbAddQuad(bk, a0, a1, a2, a3, [3]float64{-ax, -ay, -az}, c00, c10, c11, c01)
	mgzbAddQuad(bk, b1, b0, b3, b2, [3]float64{ax, ay, az}, c00, c10, c11, c01)
}

func mgzbAddPolygonPrism(bk *mgzbBucket, y0, y1, r0, r1 float64, sides int) {
	if y1 <= y0 || sides < 3 {
		return
	}
	cBot := [3]float64{0, y0, 0}
	cTop := [3]float64{0, y1, 0}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		ax0, az0 := mgzbPolyPoint(r0, i, sides)
		bx0, bz0 := mgzbPolyPoint(r0, j, sides)
		ax1, az1 := mgzbPolyPoint(r1, i, sides)
		bx1, bz1 := mgzbPolyPoint(r1, j, sides)

		p00 := [3]float64{ax0, y0, az0}
		p10 := [3]float64{bx0, y0, bz0}
		p11 := [3]float64{bx1, y1, bz1}
		p01 := [3]float64{ax1, y1, az1}

		// Outward side quad: (p00, p01, p11, p10) is CCW when viewed from outside.
		n := mgzbQuadNormal(p00, p01, p11)
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		mgzbAddQuad(bk, p00, p01, p11, p10, n,
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})

		// Top cap (+Y): (cTop, p11, p01).
		mgzbAddTri(bk, cTop, p11, p01, [3]float64{0, 1, 0},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*bx1/math.Max(r1, 1e-6), 0.5 + 0.5*bz1/math.Max(r1, 1e-6)},
			[2]float64{0.5 + 0.5*ax1/math.Max(r1, 1e-6), 0.5 + 0.5*az1/math.Max(r1, 1e-6)})

		// Bottom cap (-Y): (cBot, p00, p10).
		mgzbAddTri(bk, cBot, p00, p10, [3]float64{0, -1, 0},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*ax0/math.Max(r0, 1e-6), 0.5 + 0.5*az0/math.Max(r0, 1e-6)},
			[2]float64{0.5 + 0.5*bx0/math.Max(r0, 1e-6), 0.5 + 0.5*bz0/math.Max(r0, 1e-6)})
	}
}

func mgzbAddCylinder(bk *mgzbBucket, cx, y0, cz, y1, r0, r1 float64, segs int) {
	if y1 <= y0 || segs < 3 {
		return
	}
	cBot := [3]float64{cx, y0, cz}
	cTop := [3]float64{cx, y1, cz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n := mgzbQuadNormal(p00, p01, p11)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mgzbAddQuad(bk, p00, p01, p11, p10, n,
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})

		if r1 > 1e-6 {
			mgzbAddTri(bk, cTop, p11, p01, [3]float64{0, 1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		if r0 > 1e-6 {
			mgzbAddTri(bk, cBot, p00, p10, [3]float64{0, -1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

func mgzbAddFlutedColumn(bk *mgzbBucket, cx, y0, cz, y1, rBot, rTop float64, flutes, vRings int) {
	segs := flutes * 2
	if segs < 12 {
		segs = 12
	}
	if vRings < 2 {
		vRings = 2
	}
	fluteAmp := rBot * 0.075
	for v := 0; v < vRings; v++ {
		t0 := float64(v) / float64(vRings)
		t1 := float64(v+1) / float64(vRings)
		yy0 := y0 + (y1-y0)*t0
		yy1 := y0 + (y1-y0)*t1
		// Subtle classical entasis bulge peaking near lower-middle shaft.
		ent0 := 1.0 + 0.03*math.Sin(t0*math.Pi)
		ent1 := 1.0 + 0.03*math.Sin(t1*math.Pi)
		rb0 := (rBot + (rTop-rBot)*t0) * ent0
		rb1 := (rBot + (rTop-rBot)*t1) * ent1

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			f0 := math.Cos(float64(flutes) * a0)
			f1 := math.Cos(float64(flutes) * a1)
			rad00 := rb0 + fluteAmp*f0
			rad10 := rb0 + fluteAmp*f1
			rad01 := rb1 + fluteAmp*f0
			rad11 := rb1 + fluteAmp*f1

			p00 := [3]float64{cx + rad00*math.Cos(a0), yy0, cz + rad00*math.Sin(a0)}
			p10 := [3]float64{cx + rad10*math.Cos(a1), yy0, cz + rad10*math.Sin(a1)}
			p11 := [3]float64{cx + rad11*math.Cos(a1), yy1, cz + rad11*math.Sin(a1)}
			p01 := [3]float64{cx + rad01*math.Cos(a0), yy1, cz + rad01*math.Sin(a0)}

			n := mgzbQuadNormal(p00, p01, p11)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			mgzbAddQuad(bk, p00, p01, p11, p10, n,
				[2]float64{u0, t0}, [2]float64{u0, t1}, [2]float64{u1, t1}, [2]float64{u1, t0})
		}
	}
}

func mgzbAddAnnularRing(bk *mgzbBucket, y0, y1, innerR, outerR float64, segs int) {
	if y1 <= y0 || outerR <= innerR || segs < 3 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := [3]float64{outerR * c0, y0, outerR * s0}
		o10 := [3]float64{outerR * c1, y0, outerR * s1}
		o11 := [3]float64{outerR * c1, y1, outerR * s1}
		o01 := [3]float64{outerR * c0, y1, outerR * s0}

		i00 := [3]float64{innerR * c0, y0, innerR * s0}
		i10 := [3]float64{innerR * c1, y0, innerR * s1}
		i11 := [3]float64{innerR * c1, y1, innerR * s1}
		i01 := [3]float64{innerR * c0, y1, innerR * s0}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer face.
		mgzbAddQuad(bk, o00, o01, o11, o10, mgzbQuadNormal(o00, o01, o11),
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Inner face (inward).
		mgzbAddQuad(bk, i10, i11, i01, i00, mgzbQuadNormal(i10, i11, i01),
			[2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1}, [2]float64{u0, 0})
		// Top face (+Y).
		mgzbAddQuad(bk, i01, i11, o11, o01, [3]float64{0, 1, 0},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Bottom face (-Y).
		mgzbAddQuad(bk, o00, o10, i10, i00, [3]float64{0, -1, 0},
			[2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0}, [2]float64{u0, 0})
	}
}

// mgzbAddPolyRoofLathe builds a solid roof shell from outer-to-inner [radius, y] profile rings,
// including a flat underside soffit disk at the base ring when capBottom is true.
func mgzbAddPolyRoofLathe(bk *mgzbBucket, rings [][2]float64, sides int, capBottom bool) {
	if len(rings) < 2 || sides < 3 {
		return
	}
	for rIdx := 0; rIdx < len(rings)-1; rIdx++ {
		r0, y0 := rings[rIdx][0], rings[rIdx][1]
		r1, y1 := rings[rIdx+1][0], rings[rIdx+1][1]
		v0 := float64(rIdx) / float64(len(rings)-1)
		v1 := float64(rIdx+1) / float64(len(rings)-1)

		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			ax0, az0 := mgzbPolyPoint(r0, i, sides)
			bx0, bz0 := mgzbPolyPoint(r0, j, sides)
			ax1, az1 := mgzbPolyPoint(r1, i, sides)
			bx1, bz1 := mgzbPolyPoint(r1, j, sides)

			p00 := [3]float64{ax0, y0, az0}
			p10 := [3]float64{bx0, y0, bz0}
			p11 := [3]float64{bx1, y1, bz1}
			p01 := [3]float64{ax1, y1, az1}

			u0 := float64(i) / float64(sides)
			u1 := float64(i+1) / float64(sides)
			n := mgzbQuadNormal(p00, p01, p11)
			mgzbAddQuad(bk, p00, p01, p11, p10, n,
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Cap top if final ring has non-zero radius.
	topR, topY := rings[len(rings)-1][0], rings[len(rings)-1][1]
	if topR > 1e-4 {
		cTop := [3]float64{0, topY, 0}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			ax, az := mgzbPolyPoint(topR, i, sides)
			bx, bz := mgzbPolyPoint(topR, j, sides)
			mgzbAddTri(bk, cTop, [3]float64{bx, topY, bz}, [3]float64{ax, topY, az},
				[3]float64{0, 1, 0}, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0, 0.5})
		}
	}

	// Underside soffit closing the roof base.
	if capBottom {
		botR, botY := rings[0][0], rings[0][1]
		if rings[1][1] < botY {
			// Upturned eaves dip below their lip: the soffit follows them.
			lipR, lipY := botR, botY
			botR, botY = rings[1][0], rings[1][1]-0.02
			for i := 0; i < sides; i++ {
				j := (i + 1) % sides
				ax0, az0 := mgzbPolyPoint(lipR, i, sides)
				bx0, bz0 := mgzbPolyPoint(lipR, j, sides)
				ax1, az1 := mgzbPolyPoint(botR, i, sides)
				bx1, bz1 := mgzbPolyPoint(botR, j, sides)
				p00, p10 := [3]float64{ax0, lipY, az0}, [3]float64{bx0, lipY, bz0}
				p01, p11 := [3]float64{ax1, botY, az1}, [3]float64{bx1, botY, bz1}
				mgzbAddQuad(bk, p00, p10, p11, p01, mgzbQuadNormal(p00, p10, p11),
					[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 0.1}, [2]float64{0, 0.1})
			}
		}
		cBot := [3]float64{0, botY, 0}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			ax, az := mgzbPolyPoint(botR, i, sides)
			bx, bz := mgzbPolyPoint(botR, j, sides)
			mgzbAddTri(bk, cBot, [3]float64{ax, botY, az}, [3]float64{bx, botY, bz},
				[3]float64{0, -1, 0}, [2]float64{0.5, 0.5}, [2]float64{0, 0.5}, [2]float64{1, 0.5})
		}
	}
}

func mgzbAddDome(bk *mgzbBucket, cx, baseY, cz, radius, height float64, segs, latRings int) {
	if radius <= 0 || height <= 0 || segs < 6 || latRings < 2 {
		return
	}
	for v := 0; v < latRings; v++ {
		phi0 := (math.Pi / 2) * float64(v) / float64(latRings)
		phi1 := (math.Pi / 2) * float64(v+1) / float64(latRings)
		r0 := radius * math.Cos(phi0)
		y0 := baseY + height*math.Sin(phi0)
		r1 := radius * math.Cos(phi1)
		y1 := baseY + height*math.Sin(phi1)
		v0 := float64(v) / float64(latRings)
		v1 := float64(v+1) / float64(latRings)

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			if v == latRings-1 {
				apex := [3]float64{cx, baseY + height, cz}
				n := mgzbQuadNormal(p00, apex, p10)
				mgzbAddTri(bk, p00, apex, p10, n,
					[2]float64{u0, v0}, [2]float64{0.5 * (u0 + u1), 1}, [2]float64{u1, v0})
			} else {
				p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
				p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}
				n := mgzbQuadNormal(p00, p01, p11)
				mgzbAddQuad(bk, p00, p01, p11, p10, n,
					[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
		}
	}
	// Underside dome ceiling disk.
	cBot := [3]float64{cx, baseY, cz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{cx + radius*math.Cos(a0), baseY, cz + radius*math.Sin(a0)}
		p1 := [3]float64{cx + radius*math.Cos(a1), baseY, cz + radius*math.Sin(a1)}
		mgzbAddTri(bk, cBot, p0, p1, [3]float64{0, -1, 0}, [2]float64{0.5, 0.5}, [2]float64{0, 0.5}, [2]float64{1, 0.5})
	}
}

func mgzbAddSphere(bk *mgzbBucket, cx, cy, cz, radius float64, segs, rings int) {
	if radius <= 0 || segs < 4 || rings < 3 {
		return
	}
	for v := 0; v < rings; v++ {
		phi0 := -math.Pi/2 + math.Pi*float64(v)/float64(rings)
		phi1 := -math.Pi/2 + math.Pi*float64(v+1)/float64(rings)
		r0, y0 := radius*math.Cos(phi0), cy+radius*math.Sin(phi0)
		r1, y1 := radius*math.Cos(phi1), cy+radius*math.Sin(phi1)
		v0 := float64(v) / float64(rings)
		v1 := float64(v+1) / float64(rings)

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			if v == 0 {
				south := [3]float64{cx, cy - radius, cz}
				p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
				p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}
				n := mgzbQuadNormal(south, p01, p11)
				mgzbAddTri(bk, south, p01, p11, n,
					[2]float64{0.5 * (u0 + u1), 0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			} else if v == rings-1 {
				north := [3]float64{cx, cy + radius, cz}
				p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
				p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
				n := mgzbQuadNormal(p00, north, p10)
				mgzbAddTri(bk, p00, north, p10, n,
					[2]float64{u0, v0}, [2]float64{0.5 * (u0 + u1), 1}, [2]float64{u1, v0})
			} else {
				p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
				p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
				p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
				p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}
				n := mgzbQuadNormal(p00, p01, p11)
				mgzbAddQuad(bk, p00, p01, p11, p10, n,
					[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
		}
	}
}

func mgzbAddFrontStairs(body, tread *mgzbBucket, startZ, deckY, width float64, steps int, stepDepth float64) {
	if steps < 1 || deckY <= 0.02 {
		return
	}
	stepH := deckY / float64(steps)
	for s := 0; s < steps; s++ {
		topY := deckY - float64(s)*stepH
		riserH := topY
		zCenter := startZ + (float64(s)+0.5)*stepDepth
		// Solid riser block grounded at Y = 0.
		mgzbAddBox(body, 0, riserH*0.5, zCenter, width, riserH, stepDepth)
		// Slightly overhanging tread plank.
		mgzbAddBox(tread, 0, topY-0.02, zCenter+0.01, width*1.03, 0.04, stepDepth*1.06)
	}
}

// ---------------------------------------------------------------------------
// Math, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mgzbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgzbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgzbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgzbCleanZero(v[0]), mgzbCleanZero(v[1]), mgzbCleanZero(v[2])}
}

func mgzbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgzbParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mgzbSRGBToLinear(float64(r) / 255.0),
		mgzbSRGBToLinear(float64(g) / 255.0),
		mgzbSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgzbSRGBToLinear(c float64) float64 {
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

func mgzbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgazebo-*.tmp")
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
