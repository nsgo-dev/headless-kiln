package authormeshshrinkwrap

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mscrDefaultPreset     = "vase"
	mscrDefaultAxis       = "y"
	mscrDefaultSteps      = 32
	mscrMinSteps          = 3
	mscrMaxSteps          = 256
	mscrDefaultAngleDeg   = 360.0
	mscrDefaultScrew      = 0.0
	mscrSpringScrew       = 0.14
	mscrSpringIterations  = 4
	mscrBoltScrew         = 0.08
	mscrBoltIterations    = 5
	mscrDefaultIterations = 1
	mscrMinIterations     = 1
	mscrMaxIterations     = 32
	mscrDefaultScale      = 1.0
	mscrDefaultColor      = "#CBD5E1"
	mscrDefaultMetallic   = 0.1
	mscrDefaultRoughness  = 0.45
	mscrCreaseCosLimit    = 0.7071067811865476 // cos(45 deg)
	mscrAxisEps           = 1e-6
	mscrMinArea           = 1e-12
)

var mscrPresetOrder = []string{
	"vase",
	"goblet",
	"bottle",
	"column",
	"spring",
	"bolt-thread",
	"nozzle",
	"custom",
}

// MeshScrewPoint is a 2D (radius, height) profile point in meters.
type MeshScrewPoint struct {
	R float64
	Y float64
}

// MeshScrewOptions configures ScrewMeshBuild and ScrewMeshGLB.
type MeshScrewOptions struct {
	// Preset selects a built-in lathe/helical profile (vase, goblet, bottle, column,
	// spring, bolt-thread, nozzle, or custom; default "vase"). Ignored when Profile is non-empty.
	Preset string
	// Profile is an optional comma-separated list of "r:y" pairs overriding Preset (e.g. "0.5:0,0.2:0.5,0.4:1.0").
	Profile string
	// Axis is the revolution axis: "x", "y" (default), or "z" (case-insensitive).
	Axis string
	// Steps is the number of angular segments per iteration (default 32, range 3..256).
	Steps int
	// AngleDeg is the angular sweep per iteration in degrees (default 360.0, range -360..360, non-zero).
	AngleDeg float64
	// Screw is the axial helical advance per full iteration in meters (default 0.0;
	// defaults to 0.14 for spring and 0.08 for bolt-thread when unset).
	Screw float64
	// ScrewExplicit marks Screw as explicitly provided so 0 overrides preset defaults.
	ScrewExplicit bool
	// Iterations is the number of stacked helical turns (default 1, range 1..32;
	// 0 selects preset default: 4 for spring, 5 for bolt-thread, 1 for others).
	Iterations int
	// CapEnds closes open top/bottom circular caps when Screw == 0 and |AngleDeg| == 360 (default true).
	CapEnds bool
	// Scale is a uniform output size multiplier (> 0, default 1.0).
	Scale float64
	// Color is the base PBR material color as hex #RRGGBB (default "#CBD5E1").
	Color string
	// Metallic is the PBR metallic factor in [0, 1] (default 0.1).
	Metallic float64
	// Roughness is the PBR roughness factor in [0, 1] (default 0.45).
	Roughness float64
}

// DefaultMeshScrewOptions returns the default screw/lathe options.
func DefaultMeshScrewOptions() MeshScrewOptions {
	return MeshScrewOptions{
		Preset:     mscrDefaultPreset,
		Axis:       mscrDefaultAxis,
		Steps:      mscrDefaultSteps,
		AngleDeg:   mscrDefaultAngleDeg,
		Screw:      mscrDefaultScrew,
		Iterations: 0,
		CapEnds:    true,
		Scale:      mscrDefaultScale,
		Color:      mscrDefaultColor,
		Metallic:   mscrDefaultMetallic,
		Roughness:  mscrDefaultRoughness,
	}
}

// MeshScrewReport summarizes a ScrewMeshBuild or ScrewMeshGLB run.
type MeshScrewReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Axis       string     `json:"axis"`
	Steps      int        `json:"steps"`
	Iterations int        `json:"iterations"`
	AngleDeg   float64    `json:"angleDeg"`
	Screw      float64    `json:"screw"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

// MeshScrewPresets returns the canonical list of supported preset names.
func MeshScrewPresets() []string {
	out := make([]string, len(mscrPresetOrder))
	copy(out, mscrPresetOrder)
	return out
}

// ParseMeshScrewAxis validates and normalizes a revolution axis ("x", "y", or "z").
func ParseMeshScrewAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("meshscrew: axis %q must be x, y or z", s)
	}
}

// ParseMeshScrewColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB in [0, 1].
func ParseMeshScrewColor(s string) ([3]float32, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("meshscrew: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("meshscrew: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mscrSRGBToLinear(r)),
		float32(mscrSRGBToLinear(g)),
		float32(mscrSRGBToLinear(b)),
	}, nil
}

// ParseMeshScrewProfile parses a comma-separated list of "r:y" pairs into 2D profile points.
func ParseMeshScrewProfile(spec string) ([]MeshScrewPoint, error) {
	trimmed := strings.Trim(strings.TrimSpace(spec), ",")
	if trimmed == "" {
		return nil, errors.New("meshscrew: profile must contain at least 2 r:y points")
	}
	rawPairs := strings.Split(trimmed, ",")
	pts := make([]MeshScrewPoint, 0, len(rawPairs))
	for i, raw := range rawPairs {
		pair := strings.TrimSpace(raw)
		if pair == "" {
			return nil, fmt.Errorf("meshscrew: empty profile point at index %d", i)
		}
		parts := strings.Split(pair, ":")
		if len(parts) != 2 {
			return nil, fmt.Errorf("meshscrew: profile point %d (%q) must be r:y", i, pair)
		}
		r, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || !mscrIsFinite(r) {
			return nil, fmt.Errorf("meshscrew: invalid radius in profile point %d (%q)", i, pair)
		}
		if r < 0 {
			return nil, fmt.Errorf("meshscrew: profile radius must be >= 0 at point %d, got %v", i, r)
		}
		y, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || !mscrIsFinite(y) {
			return nil, fmt.Errorf("meshscrew: invalid height in profile point %d (%q)", i, pair)
		}
		p := MeshScrewPoint{R: r, Y: y}
		if len(pts) > 0 && mscrDist2D(pts[len(pts)-1], p) < 1e-9 {
			continue
		}
		pts = append(pts, p)
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("meshscrew: profile must contain at least 2 distinct points, got %d", len(pts))
	}
	hasPositiveR := false
	for _, p := range pts {
		if p.R > mscrAxisEps {
			hasPositiveR = true
			break
		}
	}
	if !hasPositiveR {
		return nil, errors.New("meshscrew: profile must have at least one point with radius > 0")
	}
	return pts, nil
}

type mscrNormalizedOpts struct {
	preset     string
	points     []MeshScrewPoint
	axis       string
	steps      int
	angleDeg   float64
	screw      float64
	iterations int
	capEnds    bool
	scale      float64
	colorLin   [3]float32
	metallic   float64
	roughness  float64
}

func mscrNormalizeOptions(o MeshScrewOptions) (mscrNormalizedOpts, error) {
	var cfg mscrNormalizedOpts

	presetName := strings.ToLower(strings.TrimSpace(o.Preset))
	profileSpec := strings.TrimSpace(o.Profile)

	if profileSpec != "" {
		pts, err := ParseMeshScrewProfile(profileSpec)
		if err != nil {
			return cfg, err
		}
		cfg.preset = "custom"
		cfg.points = pts
	} else {
		if presetName == "" {
			presetName = mscrDefaultPreset
		}
		if presetName == "custom" {
			return cfg, errors.New("meshscrew: preset \"custom\" requires -profile \"r0:y0,r1:y1,...\"")
		}
		pts, ok := mscrPresetProfile(presetName)
		if !ok {
			return cfg, fmt.Errorf("meshscrew: unknown preset %q (expected one of: %s)", o.Preset, strings.Join(mscrPresetOrder, ", "))
		}
		cfg.preset = presetName
		cfg.points = pts
	}

	axisStr := o.Axis
	if strings.TrimSpace(axisStr) == "" {
		axisStr = mscrDefaultAxis
	}
	axis, err := ParseMeshScrewAxis(axisStr)
	if err != nil {
		return cfg, err
	}
	cfg.axis = axis

	if o.Steps < mscrMinSteps || o.Steps > mscrMaxSteps {
		return cfg, fmt.Errorf("meshscrew: steps must be in [%d, %d], got %d", mscrMinSteps, mscrMaxSteps, o.Steps)
	}
	cfg.steps = o.Steps

	if !mscrIsFinite(o.AngleDeg) || o.AngleDeg == 0 || o.AngleDeg < -360.0 || o.AngleDeg > 360.0 {
		return cfg, fmt.Errorf("meshscrew: angle must be non-zero and in [-360, 360], got %v", o.AngleDeg)
	}
	cfg.angleDeg = o.AngleDeg

	if !mscrIsFinite(o.Screw) {
		return cfg, fmt.Errorf("meshscrew: screw pitch must be finite, got %v", o.Screw)
	}
	screwVal := o.Screw
	if !o.ScrewExplicit && screwVal == 0 {
		switch cfg.preset {
		case "spring":
			screwVal = mscrSpringScrew
		case "bolt-thread":
			screwVal = mscrBoltScrew
		}
	}
	cfg.screw = screwVal

	iters := o.Iterations
	if iters == 0 {
		switch cfg.preset {
		case "spring":
			iters = mscrSpringIterations
		case "bolt-thread":
			iters = mscrBoltIterations
		default:
			iters = mscrDefaultIterations
		}
	}
	if iters < mscrMinIterations || iters > mscrMaxIterations {
		return cfg, fmt.Errorf("meshscrew: iterations must be in [%d, %d], got %d", mscrMinIterations, mscrMaxIterations, iters)
	}
	cfg.iterations = iters

	cfg.capEnds = o.CapEnds

	if !mscrIsFinite(o.Scale) || o.Scale <= 0 {
		return cfg, fmt.Errorf("meshscrew: scale must be finite and > 0, got %v", o.Scale)
	}
	cfg.scale = o.Scale

	colorHex := strings.TrimSpace(o.Color)
	if colorHex == "" {
		colorHex = mscrDefaultColor
	}
	lin, err := ParseMeshScrewColor(colorHex)
	if err != nil {
		return cfg, err
	}
	cfg.colorLin = lin

	if !mscrIsFinite(o.Metallic) || o.Metallic < 0 || o.Metallic > 1 {
		return cfg, fmt.Errorf("meshscrew: metallic must be in [0, 1], got %v", o.Metallic)
	}
	cfg.metallic = o.Metallic

	if !mscrIsFinite(o.Roughness) || o.Roughness < 0 || o.Roughness > 1 {
		return cfg, fmt.Errorf("meshscrew: roughness must be in [0, 1], got %v", o.Roughness)
	}
	cfg.roughness = o.Roughness

	return cfg, nil
}

// ScrewMeshBuild revolves the configured 2D profile around opts.Axis and returns a
// self-contained single-mesh scenemodel.Built along with its MeshScrewReport.
func ScrewMeshBuild(opts MeshScrewOptions) (*scenemodel.Built, MeshScrewReport, error) {
	cfg, err := mscrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshScrewReport{}, err
	}

	mesh, rep := mscrBuildMesh(cfg)

	matName := "meshscrew_" + strings.ReplaceAll(cfg.preset, "-", "_")
	mat := scenemodel.Material{
		Name:      matName,
		BaseColor: math3d.Vec4{X: cfg.colorLin[0], Y: cfg.colorLin[1], Z: cfg.colorLin[2], W: 1},
		Metallic:  float32(cfg.metallic),
		Roughness: float32(cfg.roughness),
	}

	root := scene3d.NewNode("main")
	nodeName := "meshscrew_" + strings.ReplaceAll(cfg.preset, "-", "_")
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

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{nodeName: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	scenelod.NameMaterials(b, map[uint32]string{matID: matName})
	return b, rep, nil
}

// ScrewMeshGLB builds the revolved/helical mesh from opts and writes it atomically as a GLB to outPath.
func ScrewMeshGLB(outPath string, opts MeshScrewOptions) (MeshScrewReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshScrewReport{}, errors.New("meshscrew: output path is required")
	}
	b, rep, err := ScrewMeshBuild(opts)
	if err != nil {
		return MeshScrewReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return MeshScrewReport{}, fmt.Errorf("meshscrew: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshScrewReport{}, fmt.Errorf("meshscrew: mkdir: %w", err)
	}
	if err := mscrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshScrewReport{}, fmt.Errorf("meshscrew: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mscrMeshBuilder struct {
	positions [][3]float64
	normals   [][3]float64
	uvs       [][2]float64
	indices   []uint32
}

func (b *mscrMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p)
	b.normals = append(b.normals, mscrNormalize3(n))
	b.uvs = append(b.uvs, [2]float64{u, v})
	return idx
}

func (b *mscrMeshBuilder) AddTri(i0, i1, i2 uint32) {
	p0, p1, p2 := b.positions[i0], b.positions[i1], b.positions[i2]
	if mscrTriArea(p0, p1, p2) <= mscrMinArea {
		return
	}
	b.indices = append(b.indices, i0, i1, i2)
}

type mscrStripNode struct {
	pt   MeshScrewPoint
	n2   [2]float64 // 2D unit outward normal (nr, ny)
	vTex float64
}

func mscrBuildMesh(cfg mscrNormalizedOpts) (render3d.Mesh, MeshScrewReport) {
	// Scale profile points and screw pitch uniformly by cfg.scale.
	pts := make([]MeshScrewPoint, len(cfg.points))
	for i, p := range cfg.points {
		pts[i] = MeshScrewPoint{R: p.R * cfg.scale, Y: p.Y * cfg.scale}
	}
	scaledScrew := cfg.screw * cfg.scale

	m := len(pts)
	numSegs := m - 1

	// Compute cumulative normalized arc-length V coordinates along the profile.
	arcV := make([]float64, m)
	totalArc := 0.0
	for i := 1; i < m; i++ {
		totalArc += mscrDist2D(pts[i-1], pts[i])
		arcV[i] = totalArc
	}
	if totalArc > 0 {
		for i := range arcV {
			arcV[i] /= totalArc
		}
	}

	// Compute 2D outward segment normals: for tangent (dr, dy), outward normal is (dy, -dr) normalized.
	segN := make([][2]float64, numSegs)
	for i := 0; i < numSegs; i++ {
		dr := pts[i+1].R - pts[i].R
		dy := pts[i+1].Y - pts[i].Y
		segN[i] = mscrNormalize2([2]float64{dy, -dr})
	}

	// Split profile into smooth strips across sharp corners (> 45 deg).
	var strips [][]mscrStripNode
	segStart := 0
	for i := 1; i < numSegs; i++ {
		dot := segN[i-1][0]*segN[i][0] + segN[i-1][1]*segN[i][1]
		if dot < mscrCreaseCosLimit {
			strips = append(strips, mscrMakeStrip(pts, segN, arcV, segStart, i))
			segStart = i
		}
	}
	strips = append(strips, mscrMakeStrip(pts, segN, arcV, segStart, numSegs))

	// Check whether the profile is closed (last point equals first point) so smooth seam normals blend.
	profileClosed := mscrDist2D(pts[0], pts[m-1]) < 1e-6*cfg.scale
	if profileClosed && len(strips) == 1 && numSegs >= 2 {
		dot := segN[0][0]*segN[numSegs-1][0] + segN[0][1]*segN[numSegs-1][1]
		if dot >= mscrCreaseCosLimit {
			avg := mscrNormalize2([2]float64{segN[0][0] + segN[numSegs-1][0], segN[0][1] + segN[numSegs-1][1]})
			strips[0][0].n2 = avg
			strips[0][len(strips[0])-1].n2 = avg
		}
	}

	totalSteps := cfg.iterations * cfg.steps
	angleRad := cfg.angleDeg * math.Pi / 180.0
	reverseWinding := cfg.angleDeg < 0

	var b mscrMeshBuilder
	for _, strip := range strips {
		sn := len(strip)
		if sn < 2 {
			continue
		}
		grid := make([][]uint32, totalSteps+1)
		for s := 0; s <= totalSteps; s++ {
			uFrac := float64(s) / float64(cfg.steps)
			theta := uFrac * angleRad
			hOffset := uFrac * scaledScrew
			row := make([]uint32, sn)
			for j, node := range strip {
				pos := mscrMapPoint(cfg.axis, node.pt.R, node.pt.Y+hOffset, theta)
				nrm := mscrMapNormal(cfg.axis, node.n2[0], node.n2[1], theta)
				row[j] = b.AddVertex(pos, nrm, uFrac, node.vTex)
			}
			grid[s] = row
		}
		for s := 0; s < totalSteps; s++ {
			for j := 0; j < sn-1; j++ {
				i00 := grid[s][j]
				i10 := grid[s+1][j]
				i11 := grid[s+1][j+1]
				i01 := grid[s][j+1]
				if reverseWinding {
					b.AddTri(i00, i11, i10)
					b.AddTri(i00, i01, i11)
				} else {
					b.AddTri(i00, i10, i11)
					b.AddTri(i00, i11, i01)
				}
			}
		}
	}

	// Cap open top/bottom circular ends when requested, non-helical, and full 360-degree sweep.
	fullCircle := math.Abs(math.Abs(cfg.angleDeg)-360.0) < 1e-6
	if cfg.capEnds && !profileClosed && math.Abs(scaledScrew) <= mscrAxisEps && fullCircle {
		if pts[0].R > mscrAxisEps {
			mscrAddDiskCap(&b, cfg.axis, pts[0].R, pts[0].Y, cfg.steps, false)
		}
		if pts[m-1].R > mscrAxisEps {
			mscrAddDiskCap(&b, cfg.axis, pts[m-1].R, pts[m-1].Y, cfg.steps, true)
		}
	}

	// Ground mesh at y = 0 when revolving around the Y axis.
	nVerts := len(b.positions)
	if cfg.axis == "y" && nVerts > 0 {
		minY := b.positions[0][1]
		for i := 1; i < nVerts; i++ {
			if b.positions[i][1] < minY {
				minY = b.positions[i][1]
			}
		}
		if minY != 0 {
			for i := 0; i < nVerts; i++ {
				b.positions[i][1] -= minY
			}
		}
	}

	// Convert to render3d.Mesh and measure final bounds.
	pos := make([]math3d.Vec3, nVerts)
	nrm := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	var bMin, bMax [3]float64
	if nVerts > 0 {
		bMin = b.positions[0]
		bMax = b.positions[0]
		for i := 0; i < nVerts; i++ {
			p := b.positions[i]
			n := b.normals[i]
			uv := b.uvs[i]
			pos[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
			nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
			uvs[i] = math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])}
			for k := 0; k < 3; k++ {
				if p[k] < bMin[k] {
					bMin[k] = p[k]
				}
				if p[k] > bMax[k] {
					bMax[k] = p[k]
				}
			}
		}
		bMin = mscrCleanVec3(bMin)
		bMax = mscrCleanVec3(bMax)
	}

	mesh := render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   b.indices,
	}
	mscrComputeTangents(&mesh)

	rep := MeshScrewReport{
		Preset:     cfg.preset,
		Axis:       cfg.axis,
		Steps:      cfg.steps,
		Iterations: cfg.iterations,
		AngleDeg:   mscrCleanZero(cfg.angleDeg),
		Screw:      mscrCleanZero(cfg.screw),
		Vertices:   len(mesh.Positions),
		Triangles:  len(mesh.Indices) / 3,
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return mesh, rep
}

func mscrMakeStrip(pts []MeshScrewPoint, segN [][2]float64, arcV []float64, segStart, segEnd int) []mscrStripNode {
	count := segEnd - segStart + 1
	out := make([]mscrStripNode, count)
	for k := 0; k < count; k++ {
		vi := segStart + k
		var n2 [2]float64
		switch {
		case k == 0:
			n2 = segN[segStart]
		case k == count-1:
			n2 = segN[segEnd-1]
		default:
			n2 = mscrNormalize2([2]float64{
				segN[vi-1][0] + segN[vi][0],
				segN[vi-1][1] + segN[vi][1],
			})
		}
		out[k] = mscrStripNode{
			pt:   pts[vi],
			n2:   n2,
			vTex: arcV[vi],
		}
	}
	return out
}

func mscrAddDiskCap(b *mscrMeshBuilder, axis string, r, h float64, steps int, top bool) {
	ny := -1.0
	if top {
		ny = 1.0
	}
	nrm := mscrMapNormal(axis, 0, ny, 0)
	centerPos := mscrMapPoint(axis, 0, h, 0)
	centerIdx := b.AddVertex(centerPos, nrm, 0.5, 0.5)

	ring := make([]uint32, steps+1)
	for s := 0; s <= steps; s++ {
		theta := 2.0 * math.Pi * float64(s) / float64(steps)
		p := mscrMapPoint(axis, r, h, theta)
		u := 0.5 + 0.5*math.Cos(theta)
		v := 0.5 + 0.5*math.Sin(theta)
		ring[s] = b.AddVertex(p, nrm, u, v)
	}
	for s := 0; s < steps; s++ {
		if top {
			b.AddTri(centerIdx, ring[s], ring[s+1])
		} else {
			b.AddTri(centerIdx, ring[s+1], ring[s])
		}
	}
}

// mscrMapPoint maps cylindrical (r, h, theta) onto right-handed 3D coordinates around axis.
// All three axes share a right-handed frame (e_r0, e_r90, e_axis) with e_r0 x e_r90 = e_axis.
func mscrMapPoint(axis string, r, h, theta float64) [3]float64 {
	c := math.Cos(theta)
	s := math.Sin(theta)
	switch axis {
	case "x":
		return [3]float64{h, r * c, r * s}
	case "z":
		return [3]float64{r * c, r * s, h}
	default: // "y"
		return [3]float64{r * c, h, -r * s}
	}
}

func mscrMapNormal(axis string, nr, ny, theta float64) [3]float64 {
	return mscrNormalize3(mscrMapPoint(axis, nr, ny, theta))
}

func mscrComputeTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && authorcore.GenerateGLTFAwareTangents(m) == nil {
		return
	}
	n := len(m.Positions)
	if n == 0 || len(m.Normals) != n || len(m.UVs) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		uv0, uv1, uv2 := m.UVs[i0], m.UVs[i1], m.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(uv1.X - uv0.X)
		t1 := float64(uv1.Y - uv0.Y)
		s2 := float64(uv2.X - uv0.X)
		t2 := float64(uv2.Y - uv0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		invDet := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * invDet, (t2*y1 - t1*y2) * invDet, (t2*z1 - t1*z2) * invDet}
		tdir := [3]float64{(s1*x2 - s2*x1) * invDet, (s1*y2 - s2*y1) * invDet, (s1*z2 - s2*z1) * invDet}
		for _, idx := range [3]uint32{i0, i1, i2} {
			for k := 0; k < 3; k++ {
				tan1[idx][k] += sdir[k]
				tan2[idx][k] += tdir[k]
			}
		}
	}

	tangents := make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nv := m.Normals[i]
		n3 := [3]float64{float64(nv.X), float64(nv.Y), float64(nv.Z)}
		t := tan1[i]
		dot := n3[0]*t[0] + n3[1]*t[1] + n3[2]*t[2]
		ortho := [3]float64{t[0] - n3[0]*dot, t[1] - n3[1]*dot, t[2] - n3[2]*dot}
		l := mscrLen3(ortho)
		var out [3]float64
		w := 1.0
		if l > 1e-9 {
			out = [3]float64{ortho[0] / l, ortho[1] / l, ortho[2] / l}
			cr := mscrCross3(n3, t)
			if cr[0]*tan2[i][0]+cr[1]*tan2[i][1]+cr[2]*tan2[i][2] < 0 {
				w = -1.0
			}
		} else {
			ref := [3]float64{1, 0, 0}
			if math.Abs(n3[0]) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			out = mscrNormalize3(mscrCross3(ref, n3))
		}
		tangents[i] = math3d.Vec4{X: float32(out[0]), Y: float32(out[1]), Z: float32(out[2]), W: float32(w)}
	}
	m.Tangents = tangents
}

func mscrPresetProfile(name string) ([]MeshScrewPoint, bool) {
	switch name {
	case "vase":
		// Classic ceramic amphora/vase with base foot, rounded belly, narrow neck, and flared lip (~0.60 m).
		return []MeshScrewPoint{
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
		}, true

	case "goblet":
		// Medieval chalice/wine goblet with flared foot, baluster stem, and wide cup (~0.28 m).
		return []MeshScrewPoint{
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
		}, true

	case "bottle":
		// Tapered glass wine bottle with punt base, tall neck, and collar rim (~0.32 m).
		return []MeshScrewPoint{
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
		}, true

	case "column":
		// Classical Roman pedestal column with torus base, gently tapered shaft, and flared capital (~2.40 m).
		return []MeshScrewPoint{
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
		}, true

	case "spring":
		// Closed circular wire cross-section (major radius 0.18 m, wire radius 0.032 m) for helical springs.
		const (
			majorR = 0.18
			minorR = 0.032
			segs   = 12
		)
		pts := make([]MeshScrewPoint, segs+1)
		for i := 0; i <= segs; i++ {
			phi := 2.0 * math.Pi * float64(i) / float64(segs)
			pts[i] = MeshScrewPoint{
				R: majorR + minorR*math.Cos(phi),
				Y: minorR * math.Sin(phi),
			}
		}
		return pts, true

	case "bolt-thread":
		// Machined trapezoidal screw thread profile spanning one 0.08 m pitch.
		return []MeshScrewPoint{
			{0.080, 0.000},
			{0.080, 0.012},
			{0.115, 0.034},
			{0.115, 0.046},
			{0.080, 0.068},
			{0.080, 0.080},
		}, true

	case "nozzle":
		// Sci-fi rocket engine bell nozzle with exterior cooling ribs and hollow parabolic cavity (~1.20 m).
		return []MeshScrewPoint{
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
		}, true

	default:
		return nil, false
	}
}

func mscrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshscrew-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

func mscrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mscrDist2D(a, b MeshScrewPoint) float64 {
	return math.Hypot(a.R-b.R, a.Y-b.Y)
}

func mscrNormalize2(v [2]float64) [2]float64 {
	l := math.Hypot(v[0], v[1])
	if l <= 1e-12 {
		return [2]float64{1, 0}
	}
	return [2]float64{v[0] / l, v[1] / l}
}

func mscrLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mscrNormalize3(v [3]float64) [3]float64 {
	l := mscrLen3(v)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mscrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mscrTriArea(a, b, c [3]float64) float64 {
	e1 := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	e2 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	return 0.5 * mscrLen3(mscrCross3(e1, e2))
}

func mscrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mscrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mscrCleanZero(v[0]), mscrCleanZero(v[1]), mscrCleanZero(v[2])}
}

func mscrSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}
