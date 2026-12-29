package authormeshsplit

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
	mslrDefaultStyle  = "array"
	mslrDefaultPanels = 3
	mslrDefaultTilt   = 30.0
	mslrDefaultYaw    = 0.0

	mslrMinPanels = 1
	mslrMaxPanels = 6
	mslrMinTilt   = 0.0
	mslrMaxTilt   = 75.0
	mslrMinYaw    = -180.0
	mslrMaxYaw    = 180.0
)

// MeshSolarOptions configures BuildMeshSolar and WriteMeshSolarGLB for procedural
// base-building solar panel arrays, sun-tracking pedestals, rooftop racks, folding
// portable camp chargers, and spacecraft deployable solar wing arrays.
type MeshSolarOptions struct {
	// Style selects the solar generator archetype:
	// array, tracker, rooftop, portable, or wing (default "array").
	Style string
	// Panels is the number of side-by-side photovoltaic panel modules (default 3, range [1, 6]).
	Panels int
	// Tilt is the panel pitch tilt angle in degrees (default 30, range [0, 75]).
	Tilt float64
	// Yaw is the azimuth rotation in degrees for the tracker style (default 0, range [-180, 180]).
	Yaw float64
	// CellColor overrides the photovoltaic silicon cell color in #RRGGBB hex (empty uses style default).
	CellColor string
	// FrameColor overrides the aluminum/frame rail color in #RRGGBB hex (empty uses style default).
	FrameColor string
	// BaseColor overrides the concrete/steel/hull base color in #RRGGBB hex (empty uses style default).
	BaseColor string
}

// DefaultMeshSolarOptions returns the default options for BuildMeshSolar and WriteMeshSolarGLB.
func DefaultMeshSolarOptions() MeshSolarOptions {
	return MeshSolarOptions{
		Style:  mslrDefaultStyle,
		Panels: mslrDefaultPanels,
		Tilt:   mslrDefaultTilt,
		Yaw:    mslrDefaultYaw,
	}
}

// MeshSolarReport summarizes a BuildMeshSolar or WriteMeshSolarGLB run.
type MeshSolarReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Panels    int        `json:"panels"`
	Tilt      float64    `json:"tilt"`
	Yaw       float64    `json:"yaw"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mslrNormalizedOpts struct {
	style      string
	panels     int
	tiltDeg    float64
	tiltRad    float64
	yawDeg     float64
	yawRad     float64
	cellColor  [3]float64
	frameColor [3]float64
	baseColor  [3]float64
}

func mslrStyleDefaultColors(style string) (cellHex, frameHex, baseHex string) {
	switch style {
	case "tracker":
		return "#122952", "#9aa3ac", "#72777d"
	case "rooftop":
		return "#142c58", "#c8ced4", "#989690"
	case "portable":
		return "#162d54", "#343a42", "#262a30"
	case "wing":
		return "#163468", "#bcc4cc", "#d2d7dc"
	default: // array
		return "#122a54", "#c4cad0", "#8e9194"
	}
}

func mslrNormalizeOptions(opts MeshSolarOptions) (mslrNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mslrDefaultStyle
	}
	switch style {
	case "array", "tracker", "rooftop", "portable", "wing":
	default:
		return mslrNormalizedOpts{}, fmt.Errorf("gen mesh solar: style must be array, tracker, rooftop, portable, or wing, got %q", opts.Style)
	}

	if opts.Panels < mslrMinPanels || opts.Panels > mslrMaxPanels {
		return mslrNormalizedOpts{}, fmt.Errorf("gen mesh solar: panels must be in [%d, %d], got %d", mslrMinPanels, mslrMaxPanels, opts.Panels)
	}
	if !mslrIsFinite(opts.Tilt) || opts.Tilt < mslrMinTilt || opts.Tilt > mslrMaxTilt {
		return mslrNormalizedOpts{}, fmt.Errorf("gen mesh solar: tilt must be finite and in [%v, %v], got %v", mslrMinTilt, mslrMaxTilt, opts.Tilt)
	}
	if !mslrIsFinite(opts.Yaw) || opts.Yaw < mslrMinYaw || opts.Yaw > mslrMaxYaw {
		return mslrNormalizedOpts{}, fmt.Errorf("gen mesh solar: yaw must be finite and in [%v, %v], got %v", mslrMinYaw, mslrMaxYaw, opts.Yaw)
	}

	defCell, defFrame, defBase := mslrStyleDefaultColors(style)
	cellHex := strings.TrimSpace(opts.CellColor)
	if cellHex == "" {
		cellHex = defCell
	}
	frameHex := strings.TrimSpace(opts.FrameColor)
	if frameHex == "" {
		frameHex = defFrame
	}
	baseHex := strings.TrimSpace(opts.BaseColor)
	if baseHex == "" {
		baseHex = defBase
	}

	cellCol, err := mslrParseHexRGBLinear(cellHex)
	if err != nil {
		return mslrNormalizedOpts{}, diag.Usagef("-cell-color: %v", err)
	}
	frameCol, err := mslrParseHexRGBLinear(frameHex)
	if err != nil {
		return mslrNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}
	baseCol, err := mslrParseHexRGBLinear(baseHex)
	if err != nil {
		return mslrNormalizedOpts{}, diag.Usagef("-base-color: %v", err)
	}

	return mslrNormalizedOpts{
		style:      style,
		panels:     opts.Panels,
		tiltDeg:    opts.Tilt,
		tiltRad:    opts.Tilt * math.Pi / 180.0,
		yawDeg:     opts.Yaw,
		yawRad:     opts.Yaw * math.Pi / 180.0,
		cellColor:  cellCol,
		frameColor: frameCol,
		baseColor:  baseCol,
	}, nil
}

// BuildMeshSolar procedurally constructs a multi-material solar power prop as a scenemodel.Built.
func BuildMeshSolar(opts MeshSolarOptions) (*scenemodel.Built, MeshSolarReport, error) {
	cfg, err := mslrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSolarReport{}, err
	}

	b := mslrNewBuilder(cfg)

	switch cfg.style {
	case "array":
		mslrBuildArray(b, cfg)
	case "tracker":
		mslrBuildTracker(b, cfg)
	case "rooftop":
		mslrBuildRooftop(b, cfg)
	case "portable":
		mslrBuildPortable(b, cfg)
	case "wing":
		mslrBuildWing(b, cfg)
	}

	return b.Finalize(cfg)
}

// WriteMeshSolarGLB generates a procedural solar power prop and writes it atomically to outPath.
func WriteMeshSolarGLB(outPath string, opts MeshSolarOptions) (MeshSolarReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSolarReport{}, errors.New("gen mesh solar: output path is required")
	}

	built, rep, err := BuildMeshSolar(opts)
	if err != nil {
		return MeshSolarReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSolarReport{}, fmt.Errorf("gen mesh solar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSolarReport{}, fmt.Errorf("gen mesh solar: mkdir: %w", err)
	}
	if err := mslrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSolarReport{}, fmt.Errorf("gen mesh solar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mslrMatSlot int

const (
	mslrMatCell mslrMatSlot = iota
	mslrMatGrid
	mslrMatFrame
	mslrMatSteel
	mslrMatBase
	mslrMatDark
	mslrMatCount
)

type mslrBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mslrBuilder struct {
	buckets [mslrMatCount]*mslrBucket
}

func mslrNewBuilder(cfg mslrNormalizedOpts) *mslrBuilder {
	gridCol := [3]float64{
		mslrSRGBToLinear(0.76),
		mslrSRGBToLinear(0.80),
		mslrSRGBToLinear(0.86),
	}
	gridName := "solar_grid"
	gridRough := float32(0.24)
	gridMetal := float32(0.84)
	if cfg.style == "wing" {
		// Gold Kapton foil & busbar trim for spacecraft solar wing arrays.
		gridCol = [3]float64{
			mslrSRGBToLinear(0.84),
			mslrSRGBToLinear(0.64),
			mslrSRGBToLinear(0.20),
		}
		gridName = "solar_kapton"
		gridRough = 0.26
		gridMetal = 0.88
	}

	steelCol := [3]float64{
		mslrSRGBToLinear(0.62),
		mslrSRGBToLinear(0.65),
		mslrSRGBToLinear(0.68),
	}
	darkCol := [3]float64{
		mslrSRGBToLinear(0.14),
		mslrSRGBToLinear(0.15),
		mslrSRGBToLinear(0.17),
	}

	frameRough := float32(0.32)
	frameMetal := float32(0.84)
	if cfg.style == "portable" {
		frameRough = 0.56
		frameMetal = 0.22
	}

	baseRough := float32(0.84)
	baseMetal := float32(0.06)
	if cfg.style == "wing" {
		baseRough = 0.40
		baseMetal = 0.58
	} else if cfg.style == "portable" {
		baseRough = 0.72
		baseMetal = 0.10
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32) *mslrBucket {
		return &mslrBucket{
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

	b := &mslrBuilder{}
	b.buckets[mslrMatCell] = makeBucket("solar_cell", cfg.cellColor, 0.14, 0.18)
	b.buckets[mslrMatGrid] = makeBucket(gridName, gridCol, gridRough, gridMetal)
	b.buckets[mslrMatFrame] = makeBucket("solar_frame", cfg.frameColor, frameRough, frameMetal)
	b.buckets[mslrMatSteel] = makeBucket("solar_steel", steelCol, 0.36, 0.86)
	b.buckets[mslrMatBase] = makeBucket("solar_base", cfg.baseColor, baseRough, baseMetal)
	b.buckets[mslrMatDark] = makeBucket("solar_hardware", darkCol, 0.62, 0.24)
	return b
}

func (b *mslrBuilder) Finalize(cfg mslrNormalizedOpts) (*scenemodel.Built, MeshSolarReport, error) {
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
		return nil, MeshSolarReport{}, errors.New("gen mesh solar: generated empty geometry")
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
				Indices:   bk.indices,
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(bk.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("solar")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSolarReport{}, fmt.Errorf("gen mesh solar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"solar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "solar",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshSolarReport{
		Style:     cfg.style,
		Panels:    cfg.panels,
		Tilt:      cfg.tiltDeg,
		Yaw:       cfg.yawDeg,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mslrCleanVec3(bMin),
		BoundsMax: mslrCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Transform helpers & shared photovoltaic panel module
// ---------------------------------------------------------------------------

// mslrFrame maps local points and normals into world space by applying a pitch
// rotation around X (tiltRad), then an azimuth rotation around Y (yawRad),
// followed by translation to origin.
type mslrFrame struct {
	origin  [3]float64
	tiltRad float64
	yawRad  float64
}

func (f mslrFrame) Point(lx, ly, lz float64) [3]float64 {
	p := mslrRotateTiltYaw([3]float64{lx, ly, lz}, f.tiltRad, f.yawRad)
	return [3]float64{p[0] + f.origin[0], p[1] + f.origin[1], p[2] + f.origin[2]}
}

func (f mslrFrame) Normal(nx, ny, nz float64) [3]float64 {
	return mslrRotateTiltYaw([3]float64{nx, ny, nz}, f.tiltRad, f.yawRad)
}

func mslrRotateTiltYaw(p [3]float64, tiltRad, yawRad float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if tiltRad != 0 {
		c, s := math.Cos(tiltRad), math.Sin(tiltRad)
		y, z = y*c-z*s, y*s+z*c
	}
	if yawRad != 0 {
		c, s := math.Cos(yawRad), math.Sin(yawRad)
		x, z = x*c+z*s, -x*s+z*c
	}
	return [3]float64{x, y, z}
}

// mslrAddPanelModule emits one framed photovoltaic panel centered at (lx, ly, lz)
// in local frame f, with width w (X), depth d (Z), thickness t (Y), frame border bw,
// and cell subdivision grid (cols x rows).
func mslrAddPanelModule(b *mslrBuilder, f mslrFrame, lx, ly, lz, w, d, t, bw float64, cols, rows int, withJunction bool) {
	halfW := w * 0.5
	halfD := d * 0.5
	innerW := w - 2*bw
	innerD := d - 2*bw
	if innerW < 0.05 {
		innerW = 0.05
	}
	if innerD < 0.05 {
		innerD = 0.05
	}

	// Perimeter anodized aluminum frame (4 rails).
	mslrAddBoxInFrame(b.buckets[mslrMatFrame], f, lx-halfW+bw*0.5, ly, lz, bw, t, d)
	mslrAddBoxInFrame(b.buckets[mslrMatFrame], f, lx+halfW-bw*0.5, ly, lz, bw, t, d)
	mslrAddBoxInFrame(b.buckets[mslrMatFrame], f, lx, ly, lz-halfD+bw*0.5, innerW, t, bw)
	mslrAddBoxInFrame(b.buckets[mslrMatFrame], f, lx, ly, lz+halfD-bw*0.5, innerW, t, bw)

	// Dark rear backsheet recessed into bottom of frame.
	backT := t * 0.28
	mslrAddBoxInFrame(b.buckets[mslrMatDark], f, lx, ly-t*0.5+backT*0.5+0.002, lz, innerW, backT, innerD)

	// Glossy photovoltaic silicon glass layer recessed slightly below top lip.
	cellT := t * 0.34
	cellTopY := ly + t*0.5 - 0.004
	cellCenterY := cellTopY - cellT*0.5
	mslrAddBoxInFrame(b.buckets[mslrMatCell], f, lx, cellCenterY, lz, innerW, cellT, innerD)

	// Cell busbars and wafer divider grid on top of silicon face.
	gridH := 0.003
	gridW := math.Max(0.006, math.Min(0.012, w*0.011))
	gridY := cellTopY + gridH*0.5
	for c := 1; c < cols; c++ {
		gx := lx - innerW*0.5 + innerW*float64(c)/float64(cols)
		mslrAddBoxInFrame(b.buckets[mslrMatGrid], f, gx, gridY, lz, gridW, gridH, innerD*0.99)
	}
	for r := 1; r < rows; r++ {
		gz := lz - innerD*0.5 + innerD*float64(r)/float64(rows)
		mslrAddBoxInFrame(b.buckets[mslrMatGrid], f, lx, gridY, gz, innerW*0.99, gridH, gridW)
	}

	// Optional compact module rear junction block.
	if withJunction {
		jbW := math.Min(0.14, w*0.22)
		jbD := math.Min(0.12, d*0.14)
		jbH := 0.032
		mslrAddBoxInFrame(b.buckets[mslrMatDark], f, lx, ly-t*0.5-jbH*0.5, lz-innerD*0.28, jbW, jbH, jbD)
	}
}

// ---------------------------------------------------------------------------
// Style 1: Array (Ground-mounted multi-panel solar farm rack on A-frames)
// ---------------------------------------------------------------------------

func mslrBuildArray(b *mslrBuilder, cfg mslrNormalizedOpts) {
	panelW := 1.04
	panelD := 1.66
	panelT := 0.045
	gap := 0.03
	n := cfg.panels
	totalW := float64(n)*panelW + float64(n-1)*gap

	// Compute pivot height so front edge clears the ground comfortably at any tilt.
	sinT := math.Sin(cfg.tiltRad)
	cosT := math.Cos(cfg.tiltRad)
	frontClearY := 0.62
	pivotY := frontClearY + (panelD*0.5)*sinT + 0.08
	panelFrame := mslrFrame{
		origin:  [3]float64{0, pivotY, 0},
		tiltRad: cfg.tiltRad,
		yawRad:  0,
	}

	// Emit side-by-side photovoltaic panel modules.
	startX := -totalW*0.5 + panelW*0.5
	for i := 0; i < n; i++ {
		px := startX + float64(i)*(panelW+gap)
		mslrAddPanelModule(b, panelFrame, px, 0, 0, panelW, panelD, panelT, 0.032, 4, 6, true)
	}

	// Two full-width aluminum purlin rails underneath the panel modules.
	railOffZ := panelD * 0.30
	railY := -panelT*0.5 - 0.035
	railW := totalW + 0.14
	for _, sz := range []float64{-1, 1} {
		mslrAddBoxInFrame(b.buckets[mslrMatFrame], panelFrame, 0, railY, sz*railOffZ, railW, 0.05, 0.05)
	}

	// Inter-panel & end mounting clamps on the purlin rails.
	for i := 0; i <= n; i++ {
		cx := -totalW*0.5 + float64(i)*(panelW+gap) - gap*0.5
		if i == 0 {
			cx = -totalW*0.5 - 0.015
		} else if i == n {
			cx = totalW*0.5 + 0.015
		}
		for _, sz := range []float64{-1, 1} {
			mslrAddBoxInFrame(b.buckets[mslrMatSteel], panelFrame, cx, 0, sz*railOffZ, 0.035, panelT+0.015, 0.065)
		}
	}

	// Galvanized steel A-frame support bays along X.
	bayCount := 2
	if n >= 3 && n <= 4 {
		bayCount = 3
	} else if n >= 5 {
		bayCount = 4
	}
	baySpanX := math.Max(0.70, totalW-0.55)
	if n == 1 {
		baySpanX = panelW * 0.64
	}

	// World anchor positions of front and rear rail attachment points.
	frontRailPt := panelFrame.Point(0, railY-0.025, railOffZ)
	rearRailPt := panelFrame.Point(0, railY-0.025, -railOffZ)

	footZFront := math.Max(0.28, frontRailPt[2]+0.08)
	footZRear := math.Min(-0.28, rearRailPt[2]-0.08)
	if math.Abs(footZFront-footZRear) < 0.70 {
		footZFront = 0.42
		footZRear = -0.42
	}

	padH := 0.10
	legR := 0.032

	for i := 0; i < bayCount; i++ {
		t := 0.0
		if bayCount > 1 {
			t = float64(i)/float64(bayCount-1) - 0.5
		}
		bx := t * baySpanX

		// Concrete footing pads & steel anchor plates at Y = 0.
		for _, fz := range []float64{footZFront, footZRear} {
			mslrAddBox(b.buckets[mslrMatBase], bx, padH*0.5, fz, 0.28, padH, 0.28, 0, 0, 0)
			mslrAddBox(b.buckets[mslrMatSteel], bx, padH+0.012, fz, 0.16, 0.024, 0.16, 0, 0, 0)
		}

		pFrontBase := [3]float64{bx, padH + 0.02, footZFront}
		pRearBase := [3]float64{bx, padH + 0.02, footZRear}
		pFrontTop := [3]float64{bx, frontRailPt[1], frontRailPt[2]}
		pRearTop := [3]float64{bx, rearRailPt[1], rearRailPt[2]}

		// Front and rear galvanized steel legs.
		mslrAddStrut(b.buckets[mslrMatSteel], pFrontBase, pFrontTop, legR, 8)
		mslrAddStrut(b.buckets[mslrMatSteel], pRearBase, pRearTop, legR, 8)

		// Sloped rafter beam connecting front and rear rail brackets under the purlins.
		mslrAddStrut(b.buckets[mslrMatSteel], pFrontTop, pRearTop, legR*0.92, 8)

		// Diagonal K-brace and horizontal tie bar between front and rear legs.
		midFront := [3]float64{bx, padH + (pFrontTop[1]-padH)*0.55, footZFront + (pFrontTop[2]-footZFront)*0.55}
		midRear := [3]float64{bx, padH + (pRearTop[1]-padH)*0.32, footZRear + (pRearTop[2]-footZRear)*0.32}
		mslrAddStrut(b.buckets[mslrMatSteel], midFront, midRear, legR*0.68, 8)
		mslrAddStrut(b.buckets[mslrMatSteel], pFrontTop, midRear, legR*0.62, 8)
	}

	// Longitudinal rear cross-brace between outer A-frame bays.
	if bayCount >= 2 {
		leftX := -0.5 * baySpanX
		rightX := 0.5 * baySpanX
		braceY := padH + (rearRailPt[1]-padH)*0.48
		braceZ := footZRear + (rearRailPt[2]-footZRear)*0.48
		mslrAddStrut(b.buckets[mslrMatSteel], [3]float64{leftX, braceY, braceZ}, [3]float64{rightX, braceY, braceZ}, legR*0.65, 8)
	}

	// Weatherproof electrical junction / combiner box mounted on the rear right support.
	jbX := 0.5 * baySpanX
	if bayCount == 3 {
		jbX = 0
	}
	jbY := math.Max(0.42, padH+(rearRailPt[1]-padH)*0.45)
	jbZ := footZRear - 0.10
	mslrAddBox(b.buckets[mslrMatDark], jbX, jbY, jbZ, 0.26, 0.30, 0.14, 0, 0, 0)
	// Hinged cover rim & status strip on junction box.
	mslrAddBox(b.buckets[mslrMatFrame], jbX, jbY, jbZ-0.074, 0.22, 0.25, 0.012, 0, 0, 0)
	mslrAddBox(b.buckets[mslrMatGrid], jbX+0.06, jbY+0.08, jbZ-0.082, 0.05, 0.02, 0.008, 0, 0, 0)
	// Steel conduit pipe running from junction box down into ground.
	mslrAddCylinderY(b.buckets[mslrMatSteel], jbX-0.05, 0, jbY-0.14, jbZ, 0.018, 0.018, 8)
	// Ground conduit collar.
	mslrAddCylinderY(b.buckets[mslrMatBase], jbX-0.05, 0, 0.05, jbZ, 0.045, 0.038, 8)
	_ = cosT
}

// ---------------------------------------------------------------------------
// Style 2: Tracker (Single-pillar motorized dual-axis sun-tracking pedestal)
// ---------------------------------------------------------------------------

func mslrBuildTracker(b *mslrBuilder, cfg mslrNormalizedOpts) {
	panelW := 0.96
	panelD := 1.52
	panelT := 0.045
	gap := 0.028
	n := cfg.panels
	totalW := float64(n)*panelW + float64(n-1)*gap

	// Heavy concrete pedestal foundation at Y = 0.
	baseH := 0.22
	mslrAddCylinderY(b.buckets[mslrMatBase], 0, 0, baseH, 0, 0.58, 0.50, 8)
	// Steel anchor flange and 4 corner bolts.
	flangeY := baseH + 0.035
	mslrAddCylinderY(b.buckets[mslrMatSteel], 0, baseH, flangeY, 0, 0.34, 0.34, 12)
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		bx := math.Cos(ang) * 0.27
		bz := math.Sin(ang) * 0.27
		mslrAddCylinderY(b.buckets[mslrMatDark], bx, flangeY, flangeY+0.04, bz, 0.024, 0.024, 6)
	}

	// Central vertical steel pedestal column tall enough for 75° tilt clearance.
	mastTopY := 1.65
	mastR := 0.115
	mslrAddCylinderY(b.buckets[mslrMatSteel], 0, flangeY, mastTopY, 0, mastR*1.08, mastR, 14)

	// Gusset ribs around the mast base.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		gx := math.Cos(ang) * (mastR + 0.06)
		gz := math.Sin(ang) * (mastR + 0.06)
		mslrAddBox(b.buckets[mslrMatSteel], gx, flangeY+0.12, gz, 0.14, 0.24, 0.025, 0, -ang, 0)
	}

	// Azimuth slew-drive housing & motor pod (yaw-only frame).
	yawFrame := mslrFrame{
		origin:  [3]float64{0, mastTopY, 0},
		tiltRad: 0,
		yawRad:  cfg.yawRad,
	}
	// Slew-drive ring collar.
	mslrAddCylinderY(b.buckets[mslrMatDark], 0, mastTopY-0.08, mastTopY+0.10, 0, mastR*1.42, mastR*1.42, 16)
	// Side-mounted azimuth stepper/worm motor housing (rotates with yaw).
	mslrAddBoxInFrame(b.buckets[mslrMatDark], yawFrame, mastR*1.55, 0.01, -0.05, 0.18, 0.14, 0.22)
	mslrAddBoxInFrame(b.buckets[mslrMatFrame], yawFrame, mastR*1.65, 0.01, -0.17, 0.12, 0.10, 0.06)

	// Dual-axis elevation yoke rising from the slew drive to the tilt pivot axle.
	pivotY := mastTopY + 0.30
	yokeHalfX := 0.17
	mslrAddBoxInFrame(b.buckets[mslrMatSteel], yawFrame, 0, 0.12, 0, yokeHalfX*2+0.08, 0.06, 0.18)
	for _, sx := range []float64{-1, 1} {
		mslrAddBoxInFrame(b.buckets[mslrMatSteel], yawFrame, sx*yokeHalfX, 0.22, 0, 0.045, 0.24, 0.14)
	}
	// Horizontal elevation pivot axle pin.
	pAxleL := yawFrame.Point(-yokeHalfX-0.05, 0.30, 0)
	pAxleR := yawFrame.Point(yokeHalfX+0.05, 0.30, 0)
	mslrAddStrut(b.buckets[mslrMatDark], pAxleL, pAxleR, 0.036, 10)

	// Tilted + yawed panel head frame centered at pivotY.
	headFrame := mslrFrame{
		origin:  [3]float64{0, pivotY, 0},
		tiltRad: cfg.tiltRad,
		yawRad:  cfg.yawRad,
	}

	// Central steel torque tube & cross-ribs supporting the panels.
	tubeY := 0.07
	mslrAddBoxInFrame(b.buckets[mslrMatSteel], headFrame, 0, tubeY, 0, totalW+0.08, 0.075, 0.075)
	// Two cross purlin rails along X.
	railOffZ := panelD * 0.28
	railY := tubeY + 0.055
	for _, sz := range []float64{-1, 1} {
		mslrAddBoxInFrame(b.buckets[mslrMatFrame], headFrame, 0, railY, sz*railOffZ, totalW+0.10, 0.04, 0.045)
	}
	// Cross-arms tying torque tube to the purlin rails.
	armCount := 2
	if n >= 4 {
		armCount = 3
	}
	armSpanX := math.Max(0.55, totalW*0.65)
	for i := 0; i < armCount; i++ {
		t := 0.0
		if armCount > 1 {
			t = float64(i)/float64(armCount-1) - 0.5
		}
		ax := t * armSpanX
		mslrAddBoxInFrame(b.buckets[mslrMatSteel], headFrame, ax, tubeY+0.02, 0, 0.05, 0.05, panelD*0.68)
	}

	// Photovoltaic panel modules resting above the purlin rails.
	panelY := railY + 0.02 + panelT*0.5
	startX := -totalW*0.5 + panelW*0.5
	for i := 0; i < n; i++ {
		px := startX + float64(i)*(panelW+gap)
		mslrAddPanelModule(b, headFrame, px, panelY, 0, panelW, panelD, panelT, 0.03, 4, 6, true)
	}

	// Hydraulic tilt actuator: lower clevis on rotating mast collar -> rear arm on tilted head.
	lowerClevis := yawFrame.Point(0, -0.34, -mastR-0.09)
	mslrAddBoxInFrame(b.buckets[mslrMatSteel], yawFrame, 0, -0.34, -mastR-0.04, 0.09, 0.09, 0.12)
	upperClevis := headFrame.Point(0, tubeY-0.03, -panelD*0.26)
	mslrAddBoxInFrame(b.buckets[mslrMatSteel], headFrame, 0, tubeY-0.01, -panelD*0.26, 0.08, 0.08, 0.08)

	// Split actuator into dark hydraulic cylinder barrel (lower 58%) and chrome piston rod (upper 42%).
	midAct := [3]float64{
		lowerClevis[0] + (upperClevis[0]-lowerClevis[0])*0.58,
		lowerClevis[1] + (upperClevis[1]-lowerClevis[1])*0.58,
		lowerClevis[2] + (upperClevis[2]-lowerClevis[2])*0.58,
	}
	mslrAddStrut(b.buckets[mslrMatDark], lowerClevis, midAct, 0.038, 10)
	mslrAddStrut(b.buckets[mslrMatSteel], midAct, upperClevis, 0.021, 10)
}

// ---------------------------------------------------------------------------
// Style 3: Rooftop (Low-profile angled urban rooftop rail rack + ballast)
// ---------------------------------------------------------------------------

func mslrBuildRooftop(b *mslrBuilder, cfg mslrNormalizedOpts) {
	panelW := 1.02
	panelD := 1.56
	panelT := 0.042
	gap := 0.026
	n := cfg.panels
	totalW := float64(n)*panelW + float64(n-1)*gap

	sinT := math.Sin(cfg.tiltRad)
	frontClearY := 0.16
	pivotY := frontClearY + (panelD*0.5)*sinT + 0.04
	panelFrame := mslrFrame{
		origin:  [3]float64{0, pivotY, 0},
		tiltRad: cfg.tiltRad,
		yawRad:  0,
	}

	// Photovoltaic modules.
	startX := -totalW*0.5 + panelW*0.5
	for i := 0; i < n; i++ {
		px := startX + float64(i)*(panelW+gap)
		mslrAddPanelModule(b, panelFrame, px, 0, 0, panelW, panelD, panelT, 0.03, 4, 6, false)
	}

	// Extruded aluminum mounting rails beneath panels.
	railOffZ := panelD * 0.32
	railY := -panelT*0.5 - 0.026
	railW := totalW + 0.16
	for _, sz := range []float64{-1, 1} {
		mslrAddBoxInFrame(b.buckets[mslrMatFrame], panelFrame, 0, railY, sz*railOffZ, railW, 0.04, 0.045)
	}

	// Ground-level rooftop base skids & concrete ballast blocks along X.
	frontRailPt := panelFrame.Point(0, railY-0.02, railOffZ)
	rearRailPt := panelFrame.Point(0, railY-0.02, -railOffZ)

	skidZFront := frontRailPt[2] + 0.05
	skidZRear := rearRailPt[2] - 0.08
	if math.Abs(skidZFront-skidZRear) < 0.65 {
		skidZFront = 0.36
		skidZRear = -0.36
	}
	skidLenZ := math.Abs(skidZFront - skidZRear)
	skidMidZ := 0.5 * (skidZFront + skidZRear)

	bayCount := n + 1
	if bayCount > 5 {
		bayCount = 5
	}
	baySpanX := math.Max(0.76, totalW-0.16)
	if n == 1 {
		baySpanX = panelW * 0.72
	}

	padH := 0.022
	skidH := 0.04

	for i := 0; i < bayCount; i++ {
		t := 0.0
		if bayCount > 1 {
			t = float64(i)/float64(bayCount-1) - 0.5
		}
		bx := t * baySpanX

		// EPDM rubber roof protection pads at front & rear.
		mslrAddBox(b.buckets[mslrMatDark], bx, padH*0.5, skidZFront, 0.22, padH, 0.26, 0, 0, 0)
		mslrAddBox(b.buckets[mslrMatDark], bx, padH*0.5, skidZRear, 0.24, padH, 0.30, 0, 0, 0)

		// Longitudinal aluminum base skid channel connecting front & rear pads.
		mslrAddBox(b.buckets[mslrMatFrame], bx, padH+skidH*0.5, skidMidZ, 0.055, skidH, skidLenZ+0.12, 0, 0, 0)

		// Front short riser and rear taller riser leg up to the panel rails.
		pFrontBase := [3]float64{bx, padH + skidH, frontRailPt[2]}
		pFrontTop := [3]float64{bx, frontRailPt[1], frontRailPt[2]}
		mslrAddStrut(b.buckets[mslrMatFrame], pFrontBase, pFrontTop, 0.022, 8)

		pRearBase := [3]float64{bx, padH + skidH, rearRailPt[2]}
		pRearTop := [3]float64{bx, rearRailPt[1], rearRailPt[2]}
		mslrAddStrut(b.buckets[mslrMatFrame], pRearBase, pRearTop, 0.024, 8)

		// Diagonal rear stabilizer strut when tilt raises the rear rail.
		if rearRailPt[1] > padH+skidH+0.12 {
			mslrAddStrut(b.buckets[mslrMatSteel], [3]float64{bx, padH + skidH, skidMidZ}, pRearTop, 0.017, 6)
		}

		// Heavy concrete ballast block seated on the rear ballast tray.
		ballastH := 0.11
		mslrAddBox(b.buckets[mslrMatBase], bx, padH+skidH+ballastH*0.5, skidZRear-0.02, 0.20, ballastH, 0.24, 0, 0, 0)
	}

	// Aerodynamic rear sheet-metal wind-deflector baffle behind the tilted modules.
	if rearRailPt[1] > 0.24 {
		baffleTop := panelFrame.Point(0, -panelT*0.5, -panelD*0.47)
		baffleBotY := padH + skidH + 0.04
		baffleBotZ := rearRailPt[2] - 0.12
		baffleDy := baffleTop[1] - baffleBotY
		baffleDz := baffleTop[2] - baffleBotZ
		baffleLen := math.Sqrt(baffleDy*baffleDy + baffleDz*baffleDz)
		if baffleLen > 0.08 {
			baffleAng := math.Atan2(baffleDz, baffleDy)
			midY := 0.5 * (baffleTop[1] + baffleBotY)
			midZ := 0.5 * (baffleTop[2] + baffleBotZ)
			mslrAddBox(b.buckets[mslrMatSteel], 0, midY, midZ, totalW*0.96, baffleLen, 0.014, baffleAng, 0, 0)
		}
	}

	// Compact rooftop combiner box on the right skid rail.
	cbX := 0.5*baySpanX + 0.14
	mslrAddBox(b.buckets[mslrMatDark], cbX, padH+0.09, skidMidZ, 0.16, 0.14, 0.20, 0, 0, 0)
	mslrAddBox(b.buckets[mslrMatSteel], cbX+0.11, padH+0.06, skidMidZ, 0.08, 0.025, 0.025, 0, 0, 0)
}

// ---------------------------------------------------------------------------
// Style 4: Portable (Survival/camping foldable suitcase solar charger)
// ---------------------------------------------------------------------------

func mslrBuildPortable(b *mslrBuilder, cfg mslrNormalizedOpts) {
	leafW := 0.44
	leafD := 0.64
	leafT := 0.024
	hingeGap := 0.016
	n := cfg.panels
	totalW := float64(n)*leafW + float64(n-1)*hingeGap

	sinT := math.Sin(cfg.tiltRad)
	cosT := math.Cos(cfg.tiltRad)
	// Bottom edge rests on compact rubber feet at Y = 0.02.
	footClear := 0.022
	pivotY := footClear + (leafD*0.5)*sinT + (leafT*0.5)*cosT
	panelFrame := mslrFrame{
		origin:  [3]float64{0, pivotY, 0},
		tiltRad: cfg.tiltRad,
		yawRad:  0,
	}

	startX := -totalW*0.5 + leafW*0.5
	for i := 0; i < n; i++ {
		lx := startX + float64(i)*(leafW+hingeGap)
		mslrAddPanelModule(b, panelFrame, lx, 0, 0, leafW, leafD, leafT, 0.022, 3, 5, false)

		// Rugged corner rubber bumper guards on each leaf.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx := lx + sx*(leafW*0.5-0.014)
				cz := sz * (leafD*0.5 - 0.014)
				mslrAddBoxInFrame(b.buckets[mslrMatDark], panelFrame, cx, 0, cz, 0.036, leafT+0.008, 0.036)
			}
		}

		// Folding hinge knuckles between adjacent suitcase leaves.
		if i < n-1 {
			hx := lx + leafW*0.5 + hingeGap*0.5
			for _, sz := range []float64{-0.20, 0.20} {
				mslrAddBoxInFrame(b.buckets[mslrMatSteel], panelFrame, hx, -0.003, sz, hingeGap+0.016, 0.016, 0.055)
			}
		}

		// Integrated rear kickstand leg propping the leaf up from Y = 0.
		hingeTop := panelFrame.Point(lx, -leafT*0.5-0.006, -leafD*0.26)
		if cfg.tiltDeg >= 5.0 {
			// Kickstand foot reaches ground behind the panel.
			footZ := hingeTop[2] - math.Max(0.16, hingeTop[1]*0.55)
			pFoot := [3]float64{lx, 0.012, footZ}
			// Twin U-shaped tubular kickstand legs + crossbar at foot.
			legOffX := leafW * 0.26
			for _, sx := range []float64{-1, 1} {
				p0 := [3]float64{hingeTop[0] + sx*legOffX, hingeTop[1], hingeTop[2]}
				p1 := [3]float64{pFoot[0] + sx*legOffX, pFoot[1], pFoot[2]}
				mslrAddStrut(b.buckets[mslrMatSteel], p0, p1, 0.009, 6)
			}
			mslrAddStrut(b.buckets[mslrMatDark],
				[3]float64{pFoot[0] - legOffX, pFoot[1], pFoot[2]},
				[3]float64{pFoot[0] + legOffX, pFoot[1], pFoot[2]},
				0.012, 6,
			)
		} else {
			// Flat mode: kickstands stowed neatly underneath, rubber feet touch Y = 0.
			mslrAddBoxInFrame(b.buckets[mslrMatSteel], panelFrame, lx, -leafT*0.5-0.01, -0.04, leafW*0.55, 0.014, leafD*0.55)
		}
	}

	// Rugged carry handle on the top edge of the center leaf.
	handleZ := -leafD*0.5 - 0.025
	mslrAddBoxInFrame(b.buckets[mslrMatDark], panelFrame, 0, 0, handleZ-0.016, 0.16, 0.022, 0.024)
	for _, sx := range []float64{-1, 1} {
		mslrAddBoxInFrame(b.buckets[mslrMatSteel], panelFrame, sx*0.072, 0, handleZ+0.005, 0.018, 0.018, 0.042)
	}

	// Rear charge-controller pouch & output cable stub on the center leaf.
	mslrAddBoxInFrame(b.buckets[mslrMatDark], panelFrame, 0, -leafT*0.5-0.024, 0.08, 0.17, 0.042, 0.12)
	mslrAddBoxInFrame(b.buckets[mslrMatGrid], panelFrame, 0, -leafT*0.5-0.046, 0.08, 0.06, 0.006, 0.035)
	// Short coiled power cable lead stub.
	pCable0 := panelFrame.Point(0.085, -leafT*0.5-0.024, 0.08)
	pCable1 := panelFrame.Point(0.16, -leafT*0.5-0.045, 0.14)
	mslrAddStrut(b.buckets[mslrMatDark], pCable0, pCable1, 0.008, 6)
}

// ---------------------------------------------------------------------------
// Style 5: Wing (Sci-fi spacecraft/satellite deployable twin-mast solar wing)
// ---------------------------------------------------------------------------

func mslrBuildWing(b *mslrBuilder, cfg mslrNormalizedOpts) {
	bayW := 1.05
	wingSpanZ := 1.24
	panelT := 0.026
	bayGap := 0.04
	n := cfg.panels
	totalW := float64(n)*bayW + float64(n-1)*bayGap

	// Grounded spacecraft hull docking root & rotary alpha-gimbal pedestal at Y = 0.
	baseH := 0.20
	mslrAddCylinderY(b.buckets[mslrMatBase], 0, 0, baseH, 0, 0.44, 0.38, 8)
	// Gold Kapton thermal blanket ring & titanium docking flange.
	mslrAddCylinderY(b.buckets[mslrMatGrid], 0, baseH, baseH+0.10, 0, 0.34, 0.34, 12)
	gimbalY := 0.96
	mslrAddCylinderY(b.buckets[mslrMatBase], 0, baseH+0.10, gimbalY-0.14, 0, 0.22, 0.18, 12)
	// Rotary alpha-gimbal drive hub centered at (0, gimbalY, 0).
	mslrAddCylinderAxisX(b.buckets[mslrMatSteel], 0, gimbalY, 0, 0.15, 0.42, 12)
	mslrAddCylinderAxisX(b.buckets[mslrMatGrid], 0, gimbalY, 0, 0.165, 0.12, 12)

	// Wing frame pitched around X by -tilt (faces sun direction).
	wingFrame := mslrFrame{
		origin:  [3]float64{0, gimbalY, 0},
		tiltRad: cfg.tiltRad,
		yawRad:  0,
	}

	// Central open-frame triangulated truss boom spanning the full wing width.
	boomHalfW := totalW*0.5 + 0.22
	boomHalfY := 0.055
	boomHalfZ := 0.065
	// 4 longitudinal truss chords along X.
	for _, sy := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := wingFrame.Point(-boomHalfW, sy*boomHalfY, sz*boomHalfZ)
			p1 := wingFrame.Point(boomHalfW, sy*boomHalfY, sz*boomHalfZ)
			mslrAddStrut(b.buckets[mslrMatSteel], p0, p1, 0.013, 6)
		}
	}
	// Diagonal truss lacing struts along the central boom.
	trussSegs := n * 3
	if trussSegs < 4 {
		trussSegs = 4
	}
	for i := 0; i < trussSegs; i++ {
		x0 := -boomHalfW + 2*boomHalfW*float64(i)/float64(trussSegs)
		x1 := -boomHalfW + 2*boomHalfW*float64(i+1)/float64(trussSegs)
		mslrAddStrut(b.buckets[mslrMatSteel],
			wingFrame.Point(x0, -boomHalfY, boomHalfZ),
			wingFrame.Point(x1, boomHalfY, boomHalfZ),
			0.008, 5,
		)
		mslrAddStrut(b.buckets[mslrMatSteel],
			wingFrame.Point(x0, boomHalfY, -boomHalfZ),
			wingFrame.Point(x1, -boomHalfY, -boomHalfZ),
			0.008, 5,
		)
		mslrAddStrut(b.buckets[mslrMatSteel],
			wingFrame.Point(x0, -boomHalfY, -boomHalfZ),
			wingFrame.Point(x0, boomHalfY, boomHalfZ),
			0.008, 5,
		)
	}

	// Twin outer deployable guide masts running parallel to the central truss along ±Z edges.
	wingEdgeZ := wingSpanZ*0.5 + 0.14
	for _, sz := range []float64{-1, 1} {
		p0 := wingFrame.Point(-boomHalfW, 0, sz*wingEdgeZ)
		p1 := wingFrame.Point(boomHalfW, 0, sz*wingEdgeZ)
		mslrAddStrut(b.buckets[mslrMatSteel], p0, p1, 0.016, 8)
		// End tensioner caps on each guide mast.
		for _, sx := range []float64{-1, 1} {
			mslrAddBoxInFrame(b.buckets[mslrMatGrid], wingFrame, sx*boomHalfW, 0, sz*wingEdgeZ, 0.05, 0.05, 0.05)
		}
	}

	// Cross-spreader tension bars at each accordion fold station.
	for i := 0; i <= n; i++ {
		sx := -totalW*0.5 + float64(i)*(bayW+bayGap) - bayGap*0.5
		if i == 0 {
			sx = -boomHalfW + 0.04
		} else if i == n {
			sx = boomHalfW - 0.04
		}
		pBack := wingFrame.Point(sx, 0, -wingEdgeZ)
		pFront := wingFrame.Point(sx, 0, wingEdgeZ)
		mslrAddStrut(b.buckets[mslrMatFrame], pBack, pFront, 0.014, 6)
	}

	// Accordion photovoltaic wing blanket bays flanking both sides of the central truss boom.
	blanketD := (wingSpanZ - 0.24) * 0.5
	blanketOffZ := boomHalfZ + 0.06 + blanketD*0.5
	startX := -totalW*0.5 + bayW*0.5
	for i := 0; i < n; i++ {
		bx := startX + float64(i)*(bayW+bayGap)
		// Slight accordion ripple along Y so bays read as a deployable folded wing blanket.
		yRipple := 0.012
		if i%2 == 1 {
			yRipple = -0.012
		}
		for _, sz := range []float64{-1, 1} {
			cz := sz * blanketOffZ
			mslrAddPanelModule(b, wingFrame, bx, yRipple, cz, bayW, blanketD, panelT, 0.022, 4, 3, false)
			// Gold Kapton backing foil plate on the underside of each spacecraft blanket.
			mslrAddBoxInFrame(b.buckets[mslrMatGrid], wingFrame, bx, yRipple-panelT*0.5-0.003, cz, bayW*0.92, 0.005, blanketD*0.90)
		}
	}

	// Tip telemetry/docking sensor pods at ±X ends of the central truss boom.
	for _, sx := range []float64{-1, 1} {
		mslrAddBoxInFrame(b.buckets[mslrMatBase], wingFrame, sx*(boomHalfW+0.06), 0, 0, 0.12, 0.14, 0.16)
		mslrAddBoxInFrame(b.buckets[mslrMatGrid], wingFrame, sx*(boomHalfW+0.125), 0, 0, 0.02, 0.08, 0.08)
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives
// ---------------------------------------------------------------------------

func mslrAddQuad(bk *mslrBucket, p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	mslrAddTri(bk, p0, p1, p2, n, uv0, uv1, uv2)
	mslrAddTri(bk, p0, p2, p3, n, uv0, uv2, uv3)
}

func mslrAddTri(bk *mslrBucket, p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	nx, ny, nz := mslrNormalize3(n[0], n[1], n[2])
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	if cx*nx+cy*ny+cz*nz < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}

	base := uint32(len(bk.positions))
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	bk.normals = append(bk.normals, nv, nv, nv)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func mslrAddBox(bk *mslrBucket, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		p := mslrRotateXYZ([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{p[0] + cx, p[1] + cy, p[2] + cz}
	}
	xn := func(nx, ny, nz float64) [3]float64 {
		return mslrRotateXYZ([3]float64{nx, ny, nz}, rx, ry, rz)
	}
	mslrEmitBoxFaces(bk, hx, hy, hz, sx, sy, sz, xf, xn)
}

func mslrAddBoxInFrame(bk *mslrBucket, f mslrFrame, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return f.Point(cx+lx, cy+ly, cz+lz)
	}
	xn := func(nx, ny, nz float64) [3]float64 {
		return f.Normal(nx, ny, nz)
	}
	mslrEmitBoxFaces(bk, hx, hy, hz, sx, sy, sz, xf, xn)
}

func mslrEmitBoxFaces(
	bk *mslrBucket,
	hx, hy, hz, sx, sy, sz float64,
	xf func(lx, ly, lz float64) [3]float64,
	xn func(nx, ny, nz float64) [3]float64,
) {
	// +X, -X, +Y, -Y, +Z, -Z faces.
	mslrAddQuad(bk, xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), xn(1, 0, 0),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	mslrAddQuad(bk, xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), xn(-1, 0, 0),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	mslrAddQuad(bk, xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), xn(0, 1, 0),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	mslrAddQuad(bk, xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), xn(0, -1, 0),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	mslrAddQuad(bk, xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), xn(0, 0, 1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	mslrAddQuad(bk, xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), xn(0, 0, -1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
}

func mslrAddCylinderY(bk *mslrBucket, cx, y0, y1, cz, r0, r1 float64, segs int) {
	phase := 0.0
	if segs == 4 {
		phase = math.Pi * 0.25
	} else if segs == 8 {
		phase = math.Pi / 8
	}
	h := y1 - y0
	dr := r0 - r1
	cBot := [3]float64{cx, y0, cz}
	cTop := [3]float64{cx, y1, cz}
	for i := 0; i < segs; i++ {
		a0 := phase + 2*math.Pi*float64(i)/float64(segs)
		a1 := phase + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p0b := [3]float64{cx + c0*r0, y0, cz + s0*r0}
		p1b := [3]float64{cx + c1*r0, y0, cz + s1*r0}
		p0t := [3]float64{cx + c0*r1, y1, cz + s0*r1}
		p1t := [3]float64{cx + c1*r1, y1, cz + s1*r1}

		mslrAddQuad(bk, p0b, p1b, p1t, p0t, [3]float64{cm * h, dr, sm * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		mslrAddTri(bk, cBot, p1b, p0b, [3]float64{0, -1, 0}, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mslrAddTri(bk, cTop, p0t, p1t, [3]float64{0, 1, 0}, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
	}
}

func mslrAddCylinderAxisX(bk *mslrBucket, cx, cy, cz, r, length float64, segs int) {
	x0, x1 := cx-length*0.5, cx+length*0.5
	c0 := [3]float64{x0, cy, cz}
	c1 := [3]float64{x1, cy, cz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		cos0, sin0 := math.Cos(a0), math.Sin(a0)
		cos1, sin1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p00 := [3]float64{x0, cy + cos0*r, cz + sin0*r}
		p01 := [3]float64{x0, cy + cos1*r, cz + sin1*r}
		p10 := [3]float64{x1, cy + cos0*r, cz + sin0*r}
		p11 := [3]float64{x1, cy + cos1*r, cz + sin1*r}

		mslrAddQuad(bk, p00, p10, p11, p01, [3]float64{0, math.Cos(midA), math.Sin(midA)},
			[2]float64{0, u0}, [2]float64{1, u0}, [2]float64{1, u1}, [2]float64{0, u1})
		mslrAddTri(bk, c0, p01, p00, [3]float64{-1, 0, 0}, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mslrAddTri(bk, c1, p10, p11, [3]float64{1, 0, 0}, [2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

// mslrAddStrut emits a capped cylinder connecting p0 to p1 with radius r.
func mslrAddStrut(bk *mslrBucket, p0, p1 [3]float64, r float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	var up [3]float64
	if math.Abs(ay) < 0.9 {
		up = [3]float64{0, 1, 0}
	} else {
		up = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mslrNormalize3(
		up[1]*az-up[2]*ay,
		up[2]*ax-up[0]*az,
		up[0]*ay-up[1]*ax,
	)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		o0 := [3]float64{(c0*ux + s0*vx) * r, (c0*uy + s0*vy) * r, (c0*uz + s0*vz) * r}
		o1 := [3]float64{(c1*ux + s1*vx) * r, (c1*uy + s1*vy) * r, (c1*uz + s1*vz) * r}
		nm := [3]float64{cm*ux + sm*vx, cm*uy + sm*vy, cm*uz + sm*vz}

		q00 := [3]float64{p0[0] + o0[0], p0[1] + o0[1], p0[2] + o0[2]}
		q01 := [3]float64{p0[0] + o1[0], p0[1] + o1[1], p0[2] + o1[2]}
		q10 := [3]float64{p1[0] + o0[0], p1[1] + o0[1], p1[2] + o0[2]}
		q11 := [3]float64{p1[0] + o1[0], p1[1] + o1[1], p1[2] + o1[2]}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mslrAddQuad(bk, q00, q01, q11, q10, nm,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		mslrAddTri(bk, p0, q01, q00, [3]float64{-ax, -ay, -az},
			[2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mslrAddTri(bk, p1, q10, q11, [3]float64{ax, ay, az},
			[2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

// ---------------------------------------------------------------------------
// Math, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mslrRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mslrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mslrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mslrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mslrCleanZero(v[0]), mslrCleanZero(v[1]), mslrCleanZero(v[2])}
}

func mslrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mslrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mslrSRGBToLinear(float64(r) / 255.0),
		mslrSRGBToLinear(float64(g) / 255.0),
		mslrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mslrSRGBToLinear(c float64) float64 {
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

func mslrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsolar-*.tmp")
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
