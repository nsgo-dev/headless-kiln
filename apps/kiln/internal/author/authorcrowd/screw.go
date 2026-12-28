package authorcrowd

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultScrewPreset is the default lathe profile preset.
	DefaultScrewPreset = "chalice"
	// DefaultScrewSteps is the default angular segment count per iteration.
	DefaultScrewSteps = 24
	// MinScrewSteps is the minimum angular segment count per iteration.
	MinScrewSteps = 3
	// MaxScrewSteps is the maximum angular segment count per iteration.
	MaxScrewSteps = 256
	// DefaultScrewAngleDeg is the default sweep angle in degrees per iteration.
	DefaultScrewAngleDeg = 360.0
	// DefaultScrewPitch is the default axial translation in metres per iteration.
	DefaultScrewPitch = 0.0
	// DefaultSpringCoilPitch is the default helical pitch in metres for the spring-coil preset.
	DefaultSpringCoilPitch = 0.35
	// DefaultScrewIterations is the default number of revolution turns.
	DefaultScrewIterations = 1
	// DefaultSpringCoilIterations is the default number of turns for the spring-coil preset.
	DefaultSpringCoilIterations = 4
	// MinScrewIterations is the minimum number of revolution turns.
	MinScrewIterations = 1
	// MaxScrewIterations is the maximum number of revolution turns.
	MaxScrewIterations = 32
	// DefaultScrewAxis is the default revolution axis.
	DefaultScrewAxis = "y"
	// DefaultScrewHardAngleDeg is the default profile crease angle threshold in degrees.
	DefaultScrewHardAngleDeg = 45.0

	screwAxisEps = 1e-6
	screwMinArea = 1e-12
)

// ScrewPoint is a 2D (radius, height) profile sample in metres.
type ScrewPoint struct {
	R float64
	Y float64
}

// ScrewOptions configures GenerateScrew and GenerateScrewMesh.
type ScrewOptions struct {
	// Preset selects a built-in lathe/helical profile (default "chalice"; ignored when Profile is non-empty).
	Preset string
	// Profile is an optional semicolon-separated list of "r,y" float pairs, or comma-separated list of "r:y" pairs, overriding Preset.
	Profile string
	// Steps is the number of angular segments per turn (default 24, clamped 3..128).
	Steps int
	// AngleDeg is the sweep angle per iteration in degrees (default 360.0); a negative angle sweeps the other way round the axis.
	AngleDeg float64
	// ScrewPitch is the axial translation in metres per turn (default 0.0; 0.35 for spring-coil when unset).
	ScrewPitch    float64
	ScrewPitchSet bool
	// Iterations is the number of revolution turns (default 1, clamped 1..32; 4 for spring-coil when unset).
	Iterations    int
	IterationsSet bool
	// Axis is the revolution axis: "y" (default), "x", or "z".
	Axis string
	// CapEnds caps open top/bottom rings at r > 0 or partial-angle / helical start and end faces (default true).
	CapEnds    bool
	CapEndsSet bool
	// SmoothNormals enables smooth radial and profile shading with crease preservation (default true).
	SmoothNormals    bool
	SmoothNormalsSet bool
	// HardAngleDeg is the profile corner angle in degrees above which normals split into a sharp crease (default 45).
	HardAngleDeg float64
	HardAngleSet bool
	// Color is an optional sRGB hex material tint (#RRGGBB).
	Color string
	// Metallic is an optional PBR metallic factor in [0, 1].
	Metallic    float64
	MetallicSet bool
	// Roughness is an optional PBR roughness factor in [0, 1].
	Roughness    float64
	RoughnessSet bool
	// Scale multiplies the profile and the pitch, and so the whole result (0 means 1).
	Scale float64
}

// ScrewBounds records an axis-aligned bounding box in metres.
type ScrewBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// ScrewReport summarizes the generated rotational or helical mesh.
type ScrewReport struct {
	Preset        string      `json:"preset"`
	ProfilePoints int         `json:"profilePoints"`
	Steps         int         `json:"steps"`
	AngleDeg      float64     `json:"angleDeg"`
	ScrewPitch    float64     `json:"screwPitch"`
	Iterations    int         `json:"iterations"`
	Axis          string      `json:"axis"`
	Scale         float64     `json:"scale,omitempty"`
	Vertices      int         `json:"vertices"`
	Triangles     int         `json:"triangles"`
	Bounds        ScrewBounds `json:"bounds"`
}

type screwMaterialDefaults struct {
	colorHex  string
	metallic  float64
	roughness float64
}

// screwPlainMaterial is the light grey of the vase, goblet, wine-bottle, column, spring, bolt-thread and ribbed-nozzle presets.
var screwPlainMaterial = screwMaterialDefaults{colorHex: "#CBD5E1", metallic: 0.1, roughness: 0.45}

type screwNormalizedOpts struct {
	preset        string
	points        []ScrewPoint
	isClosed      bool
	steps         int
	angleDeg      float64
	mirror        bool
	scale         float64
	screwPitch    float64
	iterations    int
	axis          string
	capEnds       bool
	smoothNormals bool
	hardAngleDeg  float64
	colorLin      [3]float32
	metallic      float64
	roughness     float64
}

var screwPresetOrder = []string{
	"chalice",
	"amphora",
	"pillar",
	"bottle",
	"cannon",
	"chess-pawn",
	"nozzle",
	"lamp-post",
	"spring-coil",
	"vase",
	"goblet",
	"wine-bottle",
	"column",
	"spring",
	"bolt-thread",
	"ribbed-nozzle",
}

// screwHelix is the pitch and turn count a helical preset uses when -screw and -iterations are not given.
type screwHelix struct {
	pitch      float64
	iterations int
}

// screwHelicalPresets are the presets that coil by default.
var screwHelicalPresets = map[string]screwHelix{
	"spring-coil": {DefaultSpringCoilPitch, DefaultSpringCoilIterations},
	"spring":      {0.14, 4},
	"bolt-thread": {0.08, 5},
}

// ScrewPresets returns the canonical list of built-in screw/lathe profile preset names.
func ScrewPresets() []string {
	out := make([]string, len(screwPresetOrder))
	copy(out, screwPresetOrder)
	return out
}

// ParseScrewColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseScrewColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("screw: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("screw: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

// ParseScrewProfile parses a semicolon-separated list of "r,y" float pairs, or a comma-separated list of "r:y" pairs, into 2D profile points.
func ParseScrewProfile(spec string) ([]ScrewPoint, error) {
	if strings.Contains(spec, ":") {
		spec = strings.ReplaceAll(strings.ReplaceAll(spec, ",", ";"), ":", ",")
	}
	trimmed := strings.Trim(strings.TrimSpace(spec), ";")
	if trimmed == "" {
		return nil, fmt.Errorf("screw: profile must contain at least 2 r,y points")
	}
	rawPairs := strings.Split(trimmed, ";")
	pts := make([]ScrewPoint, 0, len(rawPairs))
	for i, raw := range rawPairs {
		pair := strings.TrimSpace(raw)
		if pair == "" {
			return nil, fmt.Errorf("screw: empty profile point at index %d", i)
		}
		parts := strings.Split(pair, ",")
		if len(parts) != 2 {
			return nil, fmt.Errorf("screw: profile point %d (%q) must be r,y", i, pair)
		}
		r, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(r) || math.IsInf(r, 0) {
			return nil, fmt.Errorf("screw: invalid radius in profile point %d (%q)", i, pair)
		}
		if r < 0 {
			return nil, fmt.Errorf("screw: profile radius must be >= 0 at point %d, got %v", i, r)
		}
		y, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || math.IsNaN(y) || math.IsInf(y, 0) {
			return nil, fmt.Errorf("screw: invalid height in profile point %d (%q)", i, pair)
		}
		p := ScrewPoint{R: r, Y: y}
		if len(pts) > 0 && screwDist2D(pts[len(pts)-1], p) < 1e-9 {
			continue
		}
		pts = append(pts, p)
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("screw: profile must contain at least 2 distinct points, got %d", len(pts))
	}
	hasPositiveR := false
	for _, p := range pts {
		if p.R > screwAxisEps {
			hasPositiveR = true
			break
		}
	}
	if !hasPositiveR {
		return nil, fmt.Errorf("screw: profile must have at least one point with radius > 0")
	}
	return pts, nil
}

// GenerateScrew builds a complete single-mesh scenemodel.Built and ScrewReport from opts.
func GenerateScrew(opts ScrewOptions) (*scenemodel.Built, ScrewReport, error) {
	cfg, err := screwNormalizeOptions(opts)
	if err != nil {
		return nil, ScrewReport{}, err
	}
	mesh, rep := screwBuildMesh(cfg)

	matName := "screw_" + strings.ReplaceAll(cfg.preset, "-", "_")
	mat := scenemodel.Material{
		Name:      matName,
		BaseColor: math3d.Vec4{X: cfg.colorLin[0], Y: cfg.colorLin[1], Z: cfg.colorLin[2], W: 1},
		Metallic:  float32(cfg.metallic),
		Roughness: float32(cfg.roughness),
		// A thread whose profile is not a loop, or a surface without its caps, shows its inside.
		DoubleSided: !cfg.capEnds || !cfg.isClosed && math.Abs(cfg.screwPitch) >= 1e-9,
	}

	root := scene3d.NewNode("main")
	nodeName := "screw_" + strings.ReplaceAll(cfg.preset, "-", "_")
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

// GenerateScrewMesh builds a standalone render3d.Mesh and ScrewReport from opts.
func GenerateScrewMesh(opts ScrewOptions) (render3d.Mesh, ScrewReport, error) {
	cfg, err := screwNormalizeOptions(opts)
	if err != nil {
		return render3d.Mesh{}, ScrewReport{}, err
	}
	mesh, rep := screwBuildMesh(cfg)
	return mesh, rep, nil
}

func screwNormalizeOptions(o ScrewOptions) (screwNormalizedOpts, error) {
	var cfg screwNormalizedOpts
	var matDef screwMaterialDefaults

	if strings.TrimSpace(o.Profile) != "" {
		pts, err := ParseScrewProfile(o.Profile)
		if err != nil {
			return cfg, err
		}
		cfg.preset = "custom"
		cfg.points = pts
		matDef = screwMaterialDefaults{colorHex: "#c8c4bc", metallic: 0.10, roughness: 0.50}
	} else {
		preset := strings.ToLower(strings.TrimSpace(o.Preset))
		if preset == "" {
			preset = DefaultScrewPreset
		}
		pts, def, ok := screwPresetProfile(preset)
		if !ok {
			return cfg, fmt.Errorf("screw: unknown preset %q (expected one of: %s)", o.Preset, strings.Join(screwPresetOrder, ", "))
		}
		cfg.preset = preset
		cfg.points = pts
		matDef = def
	}

	if len(cfg.points) >= 4 && screwDist2D(cfg.points[0], cfg.points[len(cfg.points)-1]) < screwAxisEps {
		cfg.isClosed = true
	}

	steps := o.Steps
	if steps == 0 {
		steps = DefaultScrewSteps
	}
	if steps < MinScrewSteps {
		steps = MinScrewSteps
	}
	if steps > MaxScrewSteps {
		steps = MaxScrewSteps
	}
	cfg.steps = steps

	angle := o.AngleDeg
	if angle == 0 {
		angle = DefaultScrewAngleDeg
	}
	if math.IsNaN(angle) || math.IsInf(angle, 0) {
		return cfg, fmt.Errorf("screw: angle must be finite and non-zero, got %v", o.AngleDeg)
	}
	cfg.angleDeg = math.Abs(angle)
	cfg.mirror = angle < 0

	helix, helical := screwHelicalPresets[cfg.preset]
	pitch := o.ScrewPitch
	if !o.ScrewPitchSet && helical {
		pitch = helix.pitch
	}
	if math.IsNaN(pitch) || math.IsInf(pitch, 0) {
		return cfg, fmt.Errorf("screw: pitch must be finite, got %v", pitch)
	}
	cfg.screwPitch = pitch

	iters := o.Iterations
	if !o.IterationsSet && iters == 0 {
		if helical {
			iters = helix.iterations
		} else {
			iters = DefaultScrewIterations
		}
	}
	if iters < MinScrewIterations {
		iters = MinScrewIterations
	}
	if iters > MaxScrewIterations {
		iters = MaxScrewIterations
	}
	cfg.iterations = iters

	axis := strings.ToLower(strings.TrimSpace(o.Axis))
	if axis == "" {
		axis = DefaultScrewAxis
	}
	switch axis {
	case "y", "x", "z":
		cfg.axis = axis
	default:
		return cfg, fmt.Errorf("screw: axis must be x, y, or z, got %q", o.Axis)
	}

	cfg.capEnds = true
	if o.CapEndsSet {
		cfg.capEnds = o.CapEnds
	}

	cfg.smoothNormals = true
	if o.SmoothNormalsSet {
		cfg.smoothNormals = o.SmoothNormals
	}

	hardAngle := DefaultScrewHardAngleDeg
	if o.HardAngleSet || o.HardAngleDeg != 0 {
		hardAngle = o.HardAngleDeg
	}
	if math.IsNaN(hardAngle) || math.IsInf(hardAngle, 0) || hardAngle < 0 || hardAngle > 180 {
		return cfg, fmt.Errorf("screw: hard-angle must be in [0, 180], got %v", hardAngle)
	}
	cfg.hardAngleDeg = hardAngle

	colorHex := matDef.colorHex
	if strings.TrimSpace(o.Color) != "" {
		colorHex = o.Color
	}
	lin, err := ParseScrewColor(colorHex)
	if err != nil {
		return cfg, err
	}
	cfg.colorLin = lin

	metallic := matDef.metallic
	if o.MetallicSet {
		metallic = o.Metallic
	}
	if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
		return cfg, fmt.Errorf("screw: metallic must be in [0, 1], got %v", metallic)
	}
	cfg.metallic = metallic

	roughness := matDef.roughness
	if o.RoughnessSet {
		roughness = o.Roughness
	}
	if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
		return cfg, fmt.Errorf("screw: roughness must be in [0, 1], got %v", roughness)
	}
	cfg.roughness = roughness

	cfg.scale = 1
	if o.Scale != 0 {
		if math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) || o.Scale < 0 {
			return cfg, fmt.Errorf("screw: scale must be finite and > 0, got %v", o.Scale)
		}
		cfg.scale = o.Scale
		scaled := make([]ScrewPoint, len(cfg.points))
		for i, p := range cfg.points {
			scaled[i] = ScrewPoint{R: p.R * o.Scale, Y: p.Y * o.Scale}
		}
		cfg.points = scaled
		cfg.screwPitch *= o.Scale
	}

	return cfg, nil
}

type screwMeshBuilder struct {
	positions [][3]float64
	normals   [][3]float64
	uvs       [][2]float64
	indices   []uint32
}

func (b *screwMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p)
	b.normals = append(b.normals, screwNormalize3(n))
	b.uvs = append(b.uvs, [2]float64{u, v})
	return idx
}

func (b *screwMeshBuilder) AddTri(i0, i1, i2 uint32) {
	p0, p1, p2 := b.positions[i0], b.positions[i1], b.positions[i2]
	if screwTriArea64(p0, p1, p2) <= screwMinArea {
		return
	}
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *screwMeshBuilder) AddFlatTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := screwSub3(p1, p0)
	e2 := screwSub3(p2, p0)
	cr := screwCross3(e1, e2)
	area2 := screwLen3(cr)
	if area2 <= 2*screwMinArea {
		return
	}
	n := [3]float64{cr[0] / area2, cr[1] / area2, cr[2] / area2}
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	b.indices = append(b.indices, i0, i1, i2)
}

type screwStripNode struct {
	pt   ScrewPoint
	n2   [2]float64 // 2D unit outward normal (nr, ny)
	vTex float64    // normalized arc-length V coordinate in [0, 1]
}

func screwBuildMesh(cfg screwNormalizedOpts) (render3d.Mesh, ScrewReport) {
	pts := cfg.points
	m := len(pts)
	numSegs := m - 1

	// Compute cumulative arc-length V coordinates.
	arcV := make([]float64, m)
	totalLen := 0.0
	for i := 1; i < m; i++ {
		totalLen += screwDist2D(pts[i-1], pts[i])
		arcV[i] = totalLen
	}
	if totalLen > 1e-12 {
		for i := range arcV {
			arcV[i] /= totalLen
		}
	}

	// Compute per-segment 2D outward unit normals (nr, ny) = normalize(dy, -dr).
	segN := make([][2]float64, numSegs)
	for i := 0; i < numSegs; i++ {
		dr := pts[i+1].R - pts[i].R
		dy := pts[i+1].Y - pts[i].Y
		l := math.Hypot(dr, dy)
		if l > 1e-12 {
			segN[i] = [2]float64{dy / l, -dr / l}
		} else {
			segN[i] = [2]float64{1, 0}
		}
	}

	// Partition profile segments into smooth strips split at sharp corners (> hardAngleDeg).
	hardAngleRad := cfg.hardAngleDeg * math.Pi / 180.0
	isSharpCorner := func(nA, nB [2]float64) bool {
		if !cfg.smoothNormals {
			return true
		}
		dot := nA[0]*nB[0] + nA[1]*nB[1]
		if dot > 1 {
			dot = 1
		}
		if dot < -1 {
			dot = -1
		}
		return math.Acos(dot) > hardAngleRad+1e-6
	}

	// Build strips of profile nodes. Each strip has consecutive segments with smooth interior normals.
	var strips [][]screwStripNode
	curStart := 0
	for i := 1; i < numSegs; i++ {
		if isSharpCorner(segN[i-1], segN[i]) {
			strips = append(strips, screwMakeStrip(pts, segN, arcV, curStart, i, false))
			curStart = i
		}
	}
	strips = append(strips, screwMakeStrip(pts, segN, arcV, curStart, numSegs, false))

	// For a closed profile whose wrap corner (last seg -> first seg) is smooth, average the endpoint normals.
	if cfg.isClosed && cfg.smoothNormals && !isSharpCorner(segN[numSegs-1], segN[0]) {
		avg := screwNormalize2([2]float64{
			segN[numSegs-1][0] + segN[0][0],
			segN[numSegs-1][1] + segN[0][1],
		})
		strips[0][0].n2 = avg
		lastStrip := strips[len(strips)-1]
		lastStrip[len(lastStrip)-1].n2 = avg
	}

	totalSteps := cfg.steps * cfg.iterations
	angleRadPerTurn := cfg.angleDeg * math.Pi / 180.0
	hPrime := cfg.screwPitch / angleRadPerTurn // axial rise per radian

	var b screwMeshBuilder

	evalPos := func(p ScrewPoint, step int) [3]float64 {
		turns := float64(step) / float64(cfg.steps)
		theta := turns * angleRadPerTurn
		dy := turns * cfg.screwPitch
		return [3]float64{
			p.R * math.Cos(theta),
			p.Y + dy,
			p.R * math.Sin(theta),
		}
	}

	evalNormal := func(p ScrewPoint, n2 [2]float64, step int) [3]float64 {
		turns := float64(step) / float64(cfg.steps)
		theta := turns * angleRadPerTurn
		ct, st := math.Cos(theta), math.Sin(theta)
		if math.Abs(hPrime) < 1e-12 || p.R < screwAxisEps {
			return screwNormalize3([3]float64{n2[0] * ct, n2[1], n2[0] * st})
		}
		// Profile tangent (dr, dy) = (-ny, nr); helical tangent = (-r*sin, hPrime, r*cos).
		dr := -n2[1]
		dy := n2[0]
		ts := [3]float64{dr * ct, dy, dr * st}
		tt := [3]float64{-p.R * st, hPrime, p.R * ct}
		cr := screwCross3(ts, tt)
		if screwLen3(cr) < 1e-12 {
			return screwNormalize3([3]float64{n2[0] * ct, n2[1], n2[0] * st})
		}
		return screwNormalize3(cr)
	}

	// Emit revolved / helical surface strips.
	for _, strip := range strips {
		rows := len(strip)
		cols := totalSteps + 1
		if cfg.smoothNormals {
			grid := make([]uint32, rows*cols)
			for i, node := range strip {
				for j := 0; j <= totalSteps; j++ {
					u := float64(j) / float64(cfg.steps)
					p := evalPos(node.pt, j)
					n := evalNormal(node.pt, node.n2, j)
					grid[i*cols+j] = b.AddVertex(p, n, u, node.vTex)
				}
			}
			for i := 0; i < rows-1; i++ {
				r0 := strip[i].pt.R
				r1 := strip[i+1].pt.R
				pole0 := r0 < screwAxisEps
				pole1 := r1 < screwAxisEps
				if pole0 && pole1 {
					continue
				}
				for j := 0; j < totalSteps; j++ {
					v00 := grid[i*cols+j]
					v10 := grid[(i+1)*cols+j]
					v01 := grid[i*cols+(j+1)]
					v11 := grid[(i+1)*cols+(j+1)]
					switch {
					case pole0:
						b.AddTri(v00, v10, v11)
					case pole1:
						b.AddTri(v00, v11, v01)
					default:
						b.AddTri(v00, v10, v11)
						b.AddTri(v00, v11, v01)
					}
				}
			}
		} else {
			for i := 0; i < rows-1; i++ {
				n0 := strip[i]
				n1 := strip[i+1]
				pole0 := n0.pt.R < screwAxisEps
				pole1 := n1.pt.R < screwAxisEps
				if pole0 && pole1 {
					continue
				}
				for j := 0; j < totalSteps; j++ {
					u0 := float64(j) / float64(cfg.steps)
					u1 := float64(j+1) / float64(cfg.steps)
					p00 := evalPos(n0.pt, j)
					p10 := evalPos(n1.pt, j)
					p01 := evalPos(n0.pt, j+1)
					p11 := evalPos(n1.pt, j+1)
					uv00 := [2]float64{u0, n0.vTex}
					uv10 := [2]float64{u0, n1.vTex}
					uv01 := [2]float64{u1, n0.vTex}
					uv11 := [2]float64{u1, n1.vTex}
					switch {
					case pole0:
						b.AddFlatTri(p00, p10, p11, uv00, uv10, uv11)
					case pole1:
						b.AddFlatTri(p00, p11, p01, uv00, uv11, uv01)
					default:
						b.AddFlatTri(p00, p10, p11, uv00, uv10, uv11)
						b.AddFlatTri(p00, p11, p01, uv00, uv11, uv01)
					}
				}
			}
		}
	}

	// Emit end caps when requested.
	totalAngleDeg := cfg.angleDeg * float64(cfg.iterations)
	isFullTurn := math.Abs(cfg.screwPitch) < 1e-9 && totalAngleDeg >= 360.0-1e-4

	if cfg.capEnds {
		if cfg.isClosed {
			if !isFullTurn {
				loop := pts[:len(pts)-1]
				screwAddPlanarProfileCap(&b, loop, 0, 0, true)
				endTheta := float64(cfg.iterations) * angleRadPerTurn
				endRise := float64(cfg.iterations) * cfg.screwPitch
				screwAddPlanarProfileCap(&b, loop, endTheta, endRise, false)
			}
		} else if math.Abs(cfg.screwPitch) < 1e-9 {
			// Cap open bottom/top rings when r > 0.
			pFirst := pts[0]
			pLast := pts[m-1]
			if pFirst.R > screwAxisEps {
				screwAddDiskCap(&b, pFirst.R, pFirst.Y, totalSteps, cfg.steps, angleRadPerTurn, false)
			}
			if pLast.R > screwAxisEps {
				screwAddDiskCap(&b, pLast.R, pLast.Y, totalSteps, cfg.steps, angleRadPerTurn, true)
			}
			// For partial angular sweeps (e.g. 180 or 270 deg), cap the start and end meridian cross-sections.
			if !isFullTurn {
				poly := make([]ScrewPoint, 0, m+2)
				poly = append(poly, pts...)
				if pLast.R > screwAxisEps {
					poly = append(poly, ScrewPoint{R: 0, Y: pLast.Y})
				}
				if pFirst.R > screwAxisEps {
					poly = append(poly, ScrewPoint{R: 0, Y: pFirst.Y})
				}
				screwAddPlanarProfileCap(&b, poly, 0, 0, true)
				endTheta := float64(cfg.iterations) * angleRadPerTurn
				screwAddPlanarProfileCap(&b, poly, endTheta, 0, false)
			}
		}
	}

	// A negative angle sweeps the other way: mirror across the plane through the axis and the profile, and turn the triangles round so they still face out.
	if cfg.mirror {
		for i := range b.positions {
			b.positions[i][2] = -b.positions[i][2]
			b.normals[i][2] = -b.normals[i][2]
		}
		for i := 0; i+2 < len(b.indices); i += 3 {
			b.indices[i+1], b.indices[i+2] = b.indices[i+2], b.indices[i+1]
		}
	}

	// Apply axis rotation (right-handed, determinant +1) and Y-axis ground alignment.
	for i := range b.positions {
		b.positions[i] = screwRotateAxis(b.positions[i], cfg.axis)
		b.normals[i] = screwNormalize3(screwRotateAxis(b.normals[i], cfg.axis))
	}

	if cfg.axis == "y" && len(b.positions) > 0 {
		minY := b.positions[0][1]
		for _, p := range b.positions[1:] {
			if p[1] < minY {
				minY = p[1]
			}
		}
		if math.Abs(minY) > 1e-12 {
			for i := range b.positions {
				b.positions[i][1] -= minY
			}
		}
	}

	// Convert to render3d.Mesh and measure bounds.
	nVerts := len(b.positions)
	pos := make([]math3d.Vec3, nVerts)
	nrm := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	var bounds ScrewBounds
	if nVerts > 0 {
		p0 := b.positions[0]
		mn := p0
		mx := p0
		for i := 0; i < nVerts; i++ {
			p := b.positions[i]
			n := b.normals[i]
			uv := b.uvs[i]
			pos[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
			nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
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
		bounds = ScrewBounds{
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
	screwEnsureTangents(&mesh)

	rep := ScrewReport{
		Preset:        cfg.preset,
		ProfilePoints: len(cfg.points),
		Steps:         cfg.steps,
		AngleDeg:      cfg.angleDeg,
		ScrewPitch:    cfg.screwPitch,
		Iterations:    cfg.iterations,
		Axis:          cfg.axis,
		Vertices:      len(mesh.Positions),
		Triangles:     len(mesh.Indices) / 3,
		Bounds:        bounds,
	}
	if cfg.mirror {
		rep.AngleDeg = -cfg.angleDeg
	}
	if cfg.scale != 1 {
		rep.Scale = cfg.scale
	}
	return mesh, rep
}

func screwMakeStrip(pts []ScrewPoint, segN [][2]float64, arcV []float64, segStart, segEnd int, _ bool) []screwStripNode {
	// segStart..segEnd-1 are the segment indices; vertex indices are segStart..segEnd.
	count := segEnd - segStart + 1
	out := make([]screwStripNode, count)
	for k := 0; k < count; k++ {
		vi := segStart + k
		var n2 [2]float64
		switch {
		case k == 0:
			n2 = segN[segStart]
		case k == count-1:
			n2 = segN[segEnd-1]
		default:
			n2 = screwNormalize2([2]float64{
				segN[vi-1][0] + segN[vi][0],
				segN[vi-1][1] + segN[vi][1],
			})
		}
		out[k] = screwStripNode{
			pt:   pts[vi],
			n2:   n2,
			vTex: arcV[vi],
		}
	}
	return out
}

func screwAddDiskCap(b *screwMeshBuilder, radius, y float64, totalSteps, stepsPerTurn int, angleRadPerTurn float64, top bool) {
	normal := [3]float64{0, -1, 0}
	if top {
		normal = [3]float64{0, 1, 0}
	}
	center := b.AddVertex([3]float64{0, y, 0}, normal, 0.5, 0.5)
	ring := make([]uint32, totalSteps+1)
	for j := 0; j <= totalSteps; j++ {
		turns := float64(j) / float64(stepsPerTurn)
		theta := turns * angleRadPerTurn
		ct, st := math.Cos(theta), math.Sin(theta)
		p := [3]float64{radius * ct, y, radius * st}
		ring[j] = b.AddVertex(p, normal, 0.5+0.5*ct, 0.5+0.5*st)
	}
	for j := 0; j < totalSteps; j++ {
		if top {
			b.AddTri(center, ring[j+1], ring[j])
		} else {
			b.AddTri(center, ring[j], ring[j+1])
		}
	}
}

func screwAddPlanarProfileCap(b *screwMeshBuilder, poly []ScrewPoint, theta, yOffset float64, isStart bool) {
	cleaned := screwCleanPolygon2D(poly)
	if len(cleaned) < 3 {
		return
	}
	tris := screwTriangulate2D(cleaned)
	if len(tris) == 0 {
		return
	}

	ct, st := math.Cos(theta), math.Sin(theta)
	// Tangent along +theta is (-sin(theta), 0, cos(theta)).
	// Start cap faces -theta; end cap faces +theta.
	normal := [3]float64{-st, 0, ct}
	if isStart {
		normal = [3]float64{st, 0, -ct}
	}

	minR, maxR := cleaned[0].R, cleaned[0].R
	minY, maxY := cleaned[0].Y, cleaned[0].Y
	for _, p := range cleaned[1:] {
		if p.R < minR {
			minR = p.R
		}
		if p.R > maxR {
			maxR = p.R
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	spanR := math.Max(maxR-minR, 1e-6)
	spanY := math.Max(maxY-minY, 1e-6)

	verts := make([]uint32, len(cleaned))
	for i, p := range cleaned {
		pos := [3]float64{p.R * ct, p.Y + yOffset, p.R * st}
		u := (p.R - minR) / spanR
		v := (p.Y - minY) / spanY
		verts[i] = b.AddVertex(pos, normal, u, v)
	}

	for _, t := range tris {
		i0, i1, i2 := verts[t[0]], verts[t[1]], verts[t[2]]
		// Orient triangle so its geometric normal agrees with the desired outward cap normal.
		p0, p1, p2 := b.positions[i0], b.positions[i1], b.positions[i2]
		cr := screwCross3(screwSub3(p1, p0), screwSub3(p2, p0))
		if screwDot3(cr, normal) < 0 {
			i1, i2 = i2, i1
		}
		b.AddTri(i0, i1, i2)
	}
}

func screwCleanPolygon2D(pts []ScrewPoint) []ScrewPoint {
	out := make([]ScrewPoint, 0, len(pts))
	for _, p := range pts {
		if len(out) > 0 && screwDist2D(out[len(out)-1], p) < 1e-7 {
			continue
		}
		out = append(out, p)
	}
	if len(out) > 1 && screwDist2D(out[0], out[len(out)-1]) < 1e-7 {
		out = out[:len(out)-1]
	}
	return out
}

// screwTriangulate2D triangulates a simple 2D polygon in (R, Y) via ear clipping.
func screwTriangulate2D(poly []ScrewPoint) [][3]int {
	n := len(poly)
	if n < 3 {
		return nil
	}
	// Ensure CCW orientation in (R, Y) for ear testing.
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += poly[i].R*poly[j].Y - poly[j].R*poly[i].Y
	}
	if math.Abs(area) < 1e-12 {
		return nil
	}
	idx := make([]int, n)
	if area > 0 {
		for i := 0; i < n; i++ {
			idx[i] = i
		}
	} else {
		for i := 0; i < n; i++ {
			idx[i] = n - 1 - i
		}
	}

	tris := make([][3]int, 0, n-2)
	guard := n * n
	for len(idx) > 3 && guard > 0 {
		guard--
		earFound := false
		m := len(idx)
		for i := 0; i < m; i++ {
			prev := idx[(i+m-1)%m]
			curr := idx[i]
			next := idx[(i+1)%m]
			a, b, c := poly[prev], poly[curr], poly[next]
			if screwCross2D(a, b, c) <= 1e-12 {
				continue
			}
			contains := false
			for k := 0; k < m; k++ {
				vi := idx[k]
				if vi == prev || vi == curr || vi == next {
					continue
				}
				if screwPointInTri2D(poly[vi], a, b, c) {
					contains = true
					break
				}
			}
			if contains {
				continue
			}
			tris = append(tris, [3]int{prev, curr, next})
			idx = append(idx[:i], idx[i+1:]...)
			earFound = true
			break
		}
		if !earFound {
			// Fallback: clip the vertex with largest positive cross product.
			bestI := 0
			bestCross := -math.MaxFloat64
			for i := 0; i < m; i++ {
				prev := idx[(i+m-1)%m]
				curr := idx[i]
				next := idx[(i+1)%m]
				cr := screwCross2D(poly[prev], poly[curr], poly[next])
				if cr > bestCross {
					bestCross = cr
					bestI = i
				}
			}
			prev := idx[(bestI+m-1)%m]
			curr := idx[bestI]
			next := idx[(bestI+1)%m]
			if bestCross > 1e-12 {
				tris = append(tris, [3]int{prev, curr, next})
			}
			idx = append(idx[:bestI], idx[bestI+1:]...)
		}
	}
	if len(idx) == 3 {
		tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
	}
	return tris
}

func screwCross2D(a, b, c ScrewPoint) float64 {
	return (b.R-a.R)*(c.Y-a.Y) - (b.Y-a.Y)*(c.R-a.R)
}

func screwPointInTri2D(p, a, b, c ScrewPoint) bool {
	c1 := screwCross2D(a, b, p)
	c2 := screwCross2D(b, c, p)
	c3 := screwCross2D(c, a, p)
	return c1 >= -1e-12 && c2 >= -1e-12 && c3 >= -1e-12
}

func screwRotateAxis(v [3]float64, axis string) [3]float64 {
	switch axis {
	case "x":
		// Map +Y -> +X via +90 deg rotation around Z (det = +1).
		return [3]float64{v[1], -v[0], v[2]}
	case "z":
		// Map +Y -> +Z via +90 deg rotation around X (det = +1).
		return [3]float64{v[0], -v[2], v[1]}
	default:
		return v
	}
}

func screwEnsureTangents(m *render3d.Mesh) {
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
			t := screwNormalize3(screwCross3(up, n))
			m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
		}
	}
}

func screwDist2D(a, b ScrewPoint) float64 {
	return math.Hypot(b.R-a.R, b.Y-a.Y)
}

func screwNormalize2(v [2]float64) [2]float64 {
	l := math.Hypot(v[0], v[1])
	if l < 1e-12 {
		return [2]float64{1, 0}
	}
	return [2]float64{v[0] / l, v[1] / l}
}

func screwSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func screwCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func screwDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func screwLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func screwNormalize3(v [3]float64) [3]float64 {
	l := screwLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func screwTriArea64(p0, p1, p2 [3]float64) float64 {
	return 0.5 * screwLen3(screwCross3(screwSub3(p1, p0), screwSub3(p2, p0)))
}

func screwPresetProfile(name string) ([]ScrewPoint, screwMaterialDefaults, bool) {
	switch name {
	case "chalice":
		// Fantasy goblet with flared foot, knopped stem, and hollow curved bowl (~0.32 m tall).
		pts := []ScrewPoint{
			{0.000, 0.000},
			{0.075, 0.000},
			{0.075, 0.012},
			{0.062, 0.022},
			{0.036, 0.038},
			{0.020, 0.055},
			{0.017, 0.088},
			{0.030, 0.105},
			{0.030, 0.118},
			{0.017, 0.135},
			{0.022, 0.160},
			{0.055, 0.185},
			{0.082, 0.225},
			{0.094, 0.275},
			{0.098, 0.312},
			{0.092, 0.320},
			{0.084, 0.314},
			{0.074, 0.260},
			{0.052, 0.205},
			{0.022, 0.175},
			{0.000, 0.168},
		}
		return pts, screwMaterialDefaults{colorHex: "#d4af37", metallic: 0.88, roughness: 0.25}, true

	case "amphora":
		// Classical tapered clay jar / potion urn with narrow neck and flared lip (~0.75 m tall).
		pts := []ScrewPoint{
			{0.000, 0.000},
			{0.095, 0.000},
			{0.102, 0.022},
			{0.082, 0.048},
			{0.125, 0.130},
			{0.190, 0.245},
			{0.238, 0.375},
			{0.232, 0.465},
			{0.175, 0.535},
			{0.095, 0.575},
			{0.074, 0.615},
			{0.078, 0.680},
			{0.115, 0.725},
			{0.118, 0.748},
			{0.098, 0.750},
			{0.068, 0.705},
			{0.058, 0.610},
			{0.000, 0.560},
		}
		return pts, screwMaterialDefaults{colorHex: "#b86b43", metallic: 0.0, roughness: 0.82}, true

	case "pillar":
		// Classical architectural column with plinth, Attic base moldings, entasis shaft, and capital (3.0 m tall).
		pts := []ScrewPoint{
			{0.000, 0.000},
			{0.420, 0.000},
			{0.420, 0.160},
			{0.375, 0.175},
			{0.395, 0.215},
			{0.370, 0.255},
			{0.315, 0.295},
			{0.350, 0.335},
			{0.345, 0.370},
			{0.285, 0.405},
			{0.292, 0.950},
			{0.282, 1.550},
			{0.262, 2.150},
			{0.242, 2.550},
			{0.272, 2.590},
			{0.252, 2.630},
			{0.305, 2.710},
			{0.380, 2.810},
			{0.440, 2.835},
			{0.440, 3.000},
			{0.000, 3.000},
		}
		return pts, screwMaterialDefaults{colorHex: "#d8d3c8", metallic: 0.0, roughness: 0.72}, true

	case "bottle":
		// Glass potion/wine bottle with rounded shoulder, narrow neck, and collar ring (~0.32 m tall).
		pts := []ScrewPoint{
			{0.000, 0.000},
			{0.054, 0.000},
			{0.058, 0.014},
			{0.058, 0.178},
			{0.054, 0.198},
			{0.042, 0.218},
			{0.026, 0.234},
			{0.019, 0.248},
			{0.019, 0.294},
			{0.025, 0.300},
			{0.025, 0.309},
			{0.021, 0.314},
			{0.022, 0.320},
			{0.015, 0.320},
			{0.014, 0.275},
			{0.000, 0.268},
		}
		return pts, screwMaterialDefaults{colorHex: "#2f7d57", metallic: 0.05, roughness: 0.15}, true

	case "cannon":
		// Tapered naval/medieval cannon barrel with cascabel breech knob, reinforcing rings, and hollow bore (1.8 m).
		pts := []ScrewPoint{
			{0.000, 0.000},
			{0.038, 0.010},
			{0.058, 0.036},
			{0.056, 0.068},
			{0.032, 0.094},
			{0.048, 0.112},
			{0.185, 0.125},
			{0.212, 0.145},
			{0.212, 0.175},
			{0.192, 0.195},
			{0.174, 0.640},
			{0.192, 0.660},
			{0.192, 0.688},
			{0.168, 0.708},
			{0.148, 1.135},
			{0.166, 1.155},
			{0.166, 1.182},
			{0.142, 1.202},
			{0.124, 1.610},
			{0.158, 1.710},
			{0.158, 1.755},
			{0.142, 1.800},
			{0.088, 1.800},
			{0.085, 0.320},
			{0.000, 0.300},
		}
		return pts, screwMaterialDefaults{colorHex: "#3b3f45", metallic: 0.82, roughness: 0.42}, true

	case "chess-pawn":
		// Classic Staunton lathe-turned chess pawn (~0.12 m tall).
		pts := []ScrewPoint{
			{0.000, 0.000},
			{0.038, 0.000},
			{0.038, 0.010},
			{0.033, 0.016},
			{0.035, 0.022},
			{0.028, 0.028},
			{0.021, 0.038},
			{0.016, 0.054},
			{0.013, 0.070},
			{0.023, 0.074},
			{0.023, 0.079},
			{0.012, 0.083},
			{0.018, 0.090},
			{0.021, 0.100},
			{0.019, 0.110},
			{0.011, 0.117},
			{0.000, 0.120},
		}
		return pts, screwMaterialDefaults{colorHex: "#e6dcc8", metallic: 0.0, roughness: 0.35}, true

	case "nozzle":
		// Sci-fi rocket engine bell / thruster nozzle with hollow parabolic exhaust cavity (1.4 m tall).
		pts := []ScrewPoint{
			{0.000, 1.020},
			{0.145, 0.980},
			{0.235, 0.820},
			{0.340, 0.560},
			{0.445, 0.260},
			{0.515, 0.000},
			{0.555, 0.000},
			{0.525, 0.160},
			{0.460, 0.340},
			{0.480, 0.370},
			{0.440, 0.400},
			{0.370, 0.600},
			{0.390, 0.630},
			{0.345, 0.660},
			{0.260, 0.860},
			{0.195, 1.040},
			{0.255, 1.140},
			{0.330, 1.240},
			{0.330, 1.400},
			{0.000, 1.400},
		}
		return pts, screwMaterialDefaults{colorHex: "#7c8590", metallic: 0.85, roughness: 0.30}, true

	case "lamp-post":
		// Ornate turned streetlamp / baluster post (~3.25 m tall).
		pts := []ScrewPoint{
			{0.000, 0.000},
			{0.280, 0.000},
			{0.280, 0.100},
			{0.240, 0.150},
			{0.255, 0.220},
			{0.205, 0.360},
			{0.145, 0.460},
			{0.180, 0.640},
			{0.155, 0.800},
			{0.105, 0.940},
			{0.095, 1.450},
			{0.080, 2.050},
			{0.068, 2.520},
			{0.135, 2.600},
			{0.135, 2.650},
			{0.090, 2.710},
			{0.195, 2.790},
			{0.220, 2.940},
			{0.245, 3.040},
			{0.150, 3.100},
			{0.045, 3.160},
			{0.000, 3.250},
		}
		return pts, screwMaterialDefaults{colorHex: "#2a2e33", metallic: 0.78, roughness: 0.45}, true

	case "spring-coil":
		// Closed circular wire cross-section (major radius 0.25 m, wire radius 0.045 m) for helical springs.
		const (
			majorR = 0.25
			minorR = 0.045
			segs   = 12
		)
		pts := make([]ScrewPoint, segs+1)
		for i := 0; i <= segs; i++ {
			phi := 2.0 * math.Pi * float64(i) / float64(segs)
			pts[i] = ScrewPoint{
				R: majorR + minorR*math.Cos(phi),
				Y: minorR * math.Sin(phi),
			}
		}
		return pts, screwMaterialDefaults{colorHex: "#9aa3ad", metallic: 0.90, roughness: 0.28}, true

	case "vase":
		// Classic ceramic amphora/vase with base foot, rounded belly, narrow neck, and flared lip (~0.60 m).
		return []ScrewPoint{
			{0.000, 0.000},
			{0.115, 0.000},
			{0.120, 0.025},
			{0.098, 0.055},
			{0.140, 0.140},
			{0.195, 0.250},
			{0.190, 0.340},
			{0.130, 0.430},
			{0.088, 0.495},
			{0.095, 0.545},
			{0.135, 0.590},
			{0.125, 0.600},
			{0.082, 0.550},
			{0.075, 0.490},
		}, screwPlainMaterial, true

	case "goblet":
		// Medieval chalice/wine goblet with flared foot, baluster stem, and wide cup (~0.28 m).
		return []ScrewPoint{
			{0.000, 0.000},
			{0.068, 0.000},
			{0.066, 0.012},
			{0.045, 0.024},
			{0.018, 0.040},
			{0.016, 0.090},
			{0.026, 0.105},
			{0.017, 0.120},
			{0.020, 0.148},
			{0.062, 0.172},
			{0.085, 0.215},
			{0.088, 0.265},
			{0.084, 0.280},
			{0.078, 0.280},
			{0.074, 0.220},
			{0.048, 0.175},
			{0.000, 0.160},
		}, screwPlainMaterial, true

	case "wine-bottle":
		// Tapered glass wine bottle with punt base, tall neck, and collar rim (~0.32 m).
		return []ScrewPoint{
			{0.000, 0.000},
			{0.042, 0.000},
			{0.044, 0.012},
			{0.044, 0.185},
			{0.036, 0.215},
			{0.018, 0.245},
			{0.017, 0.300},
			{0.021, 0.305},
			{0.021, 0.314},
			{0.018, 0.320},
			{0.013, 0.320},
			{0.013, 0.265},
		}, screwPlainMaterial, true

	case "column":
		// Classical Roman pedestal column with torus base, gently tapered shaft, and flared capital (~2.40 m).
		return []ScrewPoint{
			{0.000, 0.000},
			{0.340, 0.000},
			{0.340, 0.100},
			{0.300, 0.125},
			{0.325, 0.165},
			{0.285, 0.205},
			{0.240, 0.245},
			{0.255, 0.275},
			{0.225, 0.310},
			{0.218, 1.150},
			{0.198, 2.020},
			{0.225, 2.055},
			{0.205, 2.085},
			{0.265, 2.160},
			{0.325, 2.240},
			{0.345, 2.290},
			{0.345, 2.400},
			{0.000, 2.400},
		}, screwPlainMaterial, true

	case "spring":
		// Closed circular wire cross-section (major radius 0.18 m, wire radius 0.032 m) for helical springs.
		const (
			majorR = 0.18
			minorR = 0.032
			segs   = 12
		)
		pts := make([]ScrewPoint, segs+1)
		for i := 0; i <= segs; i++ {
			phi := 2.0 * math.Pi * float64(i) / float64(segs)
			pts[i] = ScrewPoint{
				R: majorR + minorR*math.Cos(phi),
				Y: minorR * math.Sin(phi),
			}
		}
		return pts, screwPlainMaterial, true

	case "bolt-thread":
		// Machined trapezoidal screw thread profile spanning one 0.08 m pitch.
		return []ScrewPoint{
			{0.080, 0.000},
			{0.080, 0.012},
			{0.115, 0.034},
			{0.115, 0.046},
			{0.080, 0.068},
			{0.080, 0.080},
		}, screwPlainMaterial, true

	case "ribbed-nozzle":
		// Sci-fi rocket engine bell nozzle with exterior cooling ribs and hollow parabolic cavity (~1.20 m).
		return []ScrewPoint{
			{0.000, 0.880},
			{0.130, 0.840},
			{0.215, 0.690},
			{0.315, 0.450},
			{0.415, 0.180},
			{0.460, 0.000},
			{0.495, 0.000},
			{0.465, 0.140},
			{0.405, 0.300},
			{0.425, 0.325},
			{0.388, 0.350},
			{0.325, 0.520},
			{0.345, 0.545},
			{0.305, 0.570},
			{0.230, 0.740},
			{0.175, 0.900},
			{0.235, 1.000},
			{0.290, 1.080},
			{0.290, 1.200},
			{0.000, 1.200},
		}, screwPlainMaterial, true

	default:
		return nil, screwMaterialDefaults{}, false
	}
}
