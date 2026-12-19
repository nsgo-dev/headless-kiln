package authorcore

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mpipDefaultPreset          = "l-bend"
	mpipDefaultRadius          = 0.1
	mpipDefaultSides           = 12
	mpipMinSides               = 3
	mpipMaxSides               = 64
	mpipDefaultStepsPerSegment = 8
	mpipMinStepsPerSegment     = 1
	mpipMaxStepsPerSegment     = 64
	mpipDefaultUVTileV         = 1.0
	mpipDefaultColor           = "#7a8490"
	mpipDefaultMaterial        = "pipe"
	mpipDefaultMetallic        = 0.35
	mpipDefaultRoughness       = 0.45
	mpipEps                    = 1e-9
)

var mpipPresetOrder = []string{
	"l-bend",
	"u-bend",
	"s-curve",
	"arch",
	"coil",
}

// MeshPipeOptions configures BuildMeshPipe and WriteMeshPipeGLB.
type MeshPipeOptions struct {
	// Points is an ordered list of 3D control points in meters. When non-empty,
	// it overrides Preset.
	Points [][3]float64
	// Preset selects a built-in 3D path (l-bend, u-bend, s-curve, arch, coil;
	// default "l-bend"). Ignored when Points is non-empty.
	Preset string
	// Smooth subdivides the path using a centripetal Catmull-Rom spline with
	// StepsPerSegment samples per segment (default true). When false, sweeps
	// directly along the control polyline.
	Smooth bool
	// StepsPerSegment is the subdivision count per spline segment when Smooth is
	// true (default 8, range 1..64).
	StepsPerSegment int
	// Closed seamlessly closes the path loop from the last point back to the
	// first (default false).
	Closed bool
	// Radius is the cross-section radius in meters (> 0, default 0.1).
	Radius float64
	// EndRadius is the optional end cross-section radius in meters for tapered
	// pipes (0 uses Radius; must be >= 0).
	EndRadius float64
	// Sides is the number of radial cross-section segments (default 12, range 3..64).
	Sides int
	// CapEnds closes open start and end circles with flat disk caps when Closed
	// is false (default true).
	CapEnds bool
	// UVTileV is the UV V-coordinate scale per meter of arc length (> 0, default 1.0).
	UVTileV float64
	// Color is the base PBR material color as hex #RRGGBB (default "#7a8490").
	Color string
	// MaterialName is the material name embedded in the GLB (default "pipe").
	MaterialName string
}

// DefaultMeshPipeOptions returns the default procedural pipe sweep options.
func DefaultMeshPipeOptions() MeshPipeOptions {
	return MeshPipeOptions{
		Preset:          mpipDefaultPreset,
		Smooth:          true,
		StepsPerSegment: mpipDefaultStepsPerSegment,
		Closed:          false,
		Radius:          mpipDefaultRadius,
		EndRadius:       0,
		Sides:           mpipDefaultSides,
		CapEnds:         true,
		UVTileV:         mpipDefaultUVTileV,
		Color:           mpipDefaultColor,
		MaterialName:    mpipDefaultMaterial,
	}
}

// MeshPipeReport summarizes a BuildMeshPipe or WriteMeshPipeGLB run.
type MeshPipeReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset,omitempty"`
	ControlPoints int        `json:"controlPoints"`
	PathSamples   int        `json:"pathSamples"`
	Sides         int        `json:"sides"`
	Radius        float64    `json:"radius"`
	EndRadius     float64    `json:"endRadius"`
	ArcLength     float64    `json:"arcLength"`
	Closed        bool       `json:"closed"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

// MeshPipePresets returns the canonical list of supported preset names.
func MeshPipePresets() []string {
	out := make([]string, len(mpipPresetOrder))
	copy(out, mpipPresetOrder)
	return out
}

// ParseMeshPipePoints parses a semicolon-separated list of "x,y,z" 3D points.
func ParseMeshPipePoints(spec string) ([][3]float64, error) {
	trimmed := strings.Trim(strings.TrimSpace(spec), ";")
	if trimmed == "" {
		return nil, errors.New("meshpipe: points list must contain at least 2 x,y,z coordinates")
	}
	rawPts := strings.Split(trimmed, ";")
	pts := make([][3]float64, 0, len(rawPts))
	for i, raw := range rawPts {
		item := strings.TrimSpace(raw)
		if item == "" {
			return nil, fmt.Errorf("meshpipe: empty point at index %d", i)
		}
		coords := strings.Split(item, ",")
		if len(coords) != 3 {
			return nil, fmt.Errorf("meshpipe: point %d (%q) must be x,y,z", i, item)
		}
		var p [3]float64
		for k := 0; k < 3; k++ {
			v, err := strconv.ParseFloat(strings.TrimSpace(coords[k]), 64)
			if err != nil || !mpipIsFinite(v) {
				return nil, fmt.Errorf("meshpipe: invalid coordinate in point %d (%q)", i, item)
			}
			p[k] = v
		}
		pts = append(pts, p)
	}
	return pts, nil
}

// ParseMeshPipeColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB in [0, 1].
func ParseMeshPipeColor(s string) ([3]float32, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("meshpipe: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("meshpipe: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mpipSRGBToLinear(r)),
		float32(mpipSRGBToLinear(g)),
		float32(mpipSRGBToLinear(b)),
	}, nil
}

type mpipNormalizedOpts struct {
	preset       string
	points       [][3]float64
	smooth       bool
	steps        int
	closed       bool
	radius       float64
	endRadius    float64
	sides        int
	capEnds      bool
	uvTileV      float64
	colorLin     [3]float32
	materialName string
}

func mpipNormalizeOptions(o MeshPipeOptions) (mpipNormalizedOpts, error) {
	var cfg mpipNormalizedOpts

	var rawPts [][3]float64
	if len(o.Points) > 0 {
		rawPts = make([][3]float64, len(o.Points))
		for i, p := range o.Points {
			if !mpipIsFinite(p[0]) || !mpipIsFinite(p[1]) || !mpipIsFinite(p[2]) {
				return cfg, fmt.Errorf("meshpipe: point %d has non-finite coordinate", i)
			}
			rawPts[i] = p
		}
		cfg.preset = ""
	} else {
		presetName := strings.ToLower(strings.TrimSpace(o.Preset))
		if presetName == "" {
			presetName = mpipDefaultPreset
		}
		pts, ok := mpipPresetPoints(presetName)
		if !ok {
			return cfg, fmt.Errorf("meshpipe: unknown preset %q (expected one of: %s)", o.Preset, strings.Join(mpipPresetOrder, ", "))
		}
		rawPts = pts
		cfg.preset = presetName
	}

	// Deduplicate consecutive coincident points.
	dedup := make([][3]float64, 0, len(rawPts))
	for _, p := range rawPts {
		if len(dedup) > 0 && mpipDist3(dedup[len(dedup)-1], p) < mpipEps {
			continue
		}
		dedup = append(dedup, p)
	}
	if o.Closed && len(dedup) > 1 && mpipDist3(dedup[0], dedup[len(dedup)-1]) < mpipEps {
		dedup = dedup[:len(dedup)-1]
	}

	if o.Closed {
		if len(dedup) < 3 {
			return cfg, fmt.Errorf("meshpipe: closed path requires at least 3 distinct points, got %d", len(dedup))
		}
	} else {
		if len(dedup) < 2 {
			return cfg, fmt.Errorf("meshpipe: path requires at least 2 distinct points, got %d", len(dedup))
		}
	}
	cfg.points = dedup
	cfg.smooth = o.Smooth
	cfg.closed = o.Closed

	steps := o.StepsPerSegment
	if steps == 0 {
		steps = mpipDefaultStepsPerSegment
	}
	if steps < mpipMinStepsPerSegment || steps > mpipMaxStepsPerSegment {
		return cfg, fmt.Errorf("meshpipe: steps per segment must be in [%d, %d], got %d", mpipMinStepsPerSegment, mpipMaxStepsPerSegment, steps)
	}
	cfg.steps = steps

	if !mpipIsFinite(o.Radius) || o.Radius <= 0 {
		return cfg, fmt.Errorf("meshpipe: radius must be finite and > 0, got %v", o.Radius)
	}
	cfg.radius = o.Radius

	if !mpipIsFinite(o.EndRadius) || o.EndRadius < 0 {
		return cfg, fmt.Errorf("meshpipe: end radius must be finite and >= 0, got %v", o.EndRadius)
	}
	if o.EndRadius == 0 {
		cfg.endRadius = o.Radius
	} else {
		cfg.endRadius = o.EndRadius
	}

	if o.Sides < mpipMinSides || o.Sides > mpipMaxSides {
		return cfg, fmt.Errorf("meshpipe: sides must be in [%d, %d], got %d", mpipMinSides, mpipMaxSides, o.Sides)
	}
	cfg.sides = o.Sides
	cfg.capEnds = o.CapEnds && !o.Closed

	uvTileV := o.UVTileV
	if uvTileV == 0 {
		uvTileV = mpipDefaultUVTileV
	}
	if !mpipIsFinite(uvTileV) || uvTileV <= 0 {
		return cfg, fmt.Errorf("meshpipe: uv-tile-v must be finite and > 0, got %v", uvTileV)
	}
	cfg.uvTileV = uvTileV

	colorHex := strings.TrimSpace(o.Color)
	if colorHex == "" {
		colorHex = mpipDefaultColor
	}
	lin, err := ParseMeshPipeColor(colorHex)
	if err != nil {
		return cfg, err
	}
	cfg.colorLin = lin

	matName := strings.TrimSpace(o.MaterialName)
	if matName == "" {
		matName = mpipDefaultMaterial
	}
	cfg.materialName = matName

	return cfg, nil
}

// BuildMeshPipe sweeps a circular or polygonal profile along the configured 3D
// path using rotation-minimizing parallel-transport frames and returns a
// self-contained single-mesh scenemodel.Built along with its MeshPipeReport.
func BuildMeshPipe(opts MeshPipeOptions) (*scenemodel.Built, MeshPipeReport, error) {
	cfg, err := mpipNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPipeReport{}, err
	}

	mesh, rep, err := mpipBuildMesh(cfg)
	if err != nil {
		return nil, MeshPipeReport{}, err
	}

	mat := scenemodel.Material{
		Name:      cfg.materialName,
		BaseColor: math3d.Vec4{X: cfg.colorLin[0], Y: cfg.colorLin[1], Z: cfg.colorLin[2], W: 1},
		Metallic:  mpipDefaultMetallic,
		Roughness: mpipDefaultRoughness,
	}

	root := scene3d.NewNode("main")
	nodeName := "meshpipe"
	if cfg.preset != "" {
		nodeName = "meshpipe_" + strings.ReplaceAll(cfg.preset, "-", "_")
	}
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
	scenelod.NameMaterials(b, map[uint32]string{matID: cfg.materialName})
	return b, rep, nil
}

// WriteMeshPipeGLB builds the swept pipe mesh from opts and writes it
// atomically as a GLB to outPath.
func WriteMeshPipeGLB(outPath string, opts MeshPipeOptions) (MeshPipeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPipeReport{}, errors.New("meshpipe: output path is required")
	}
	b, rep, err := BuildMeshPipe(opts)
	if err != nil {
		return MeshPipeReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return MeshPipeReport{}, fmt.Errorf("meshpipe: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPipeReport{}, fmt.Errorf("meshpipe: mkdir: %w", err)
	}
	if err := mpipWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPipeReport{}, fmt.Errorf("meshpipe: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mpipFrame struct {
	pos [3]float64
	t   [3]float64 // unit tangent
	n   [3]float64 // unit normal
	b   [3]float64 // unit binormal = t x n, so (n, b, t) is right-handed
	s   float64    // cumulative arc length
	r   float64    // tube radius at this ring
}

type mpipMeshBuilder struct {
	positions [][3]float64
	normals   [][3]float64
	uvs       [][2]float64
	indices   []uint32
}

func (b *mpipMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p)
	b.normals = append(b.normals, n)
	b.uvs = append(b.uvs, [2]float64{u, v})
	return idx
}

func (b *mpipMeshBuilder) AddTri(a, c, d uint32) {
	b.indices = append(b.indices, a, c, d)
}

func mpipBuildMesh(cfg mpipNormalizedOpts) (render3d.Mesh, MeshPipeReport, error) {
	samples := mpipSamplePath(cfg.points, cfg.smooth, cfg.steps, cfg.closed)
	m := len(samples)
	if m < 2 {
		return render3d.Mesh{}, MeshPipeReport{}, errors.New("meshpipe: sampled path has fewer than 2 points")
	}

	// Cumulative arc length along the sampled path.
	arcS := make([]float64, m)
	for i := 1; i < m; i++ {
		arcS[i] = arcS[i-1] + mpipDist3(samples[i-1], samples[i])
	}
	totalLen := arcS[m-1]
	if cfg.closed {
		totalLen += mpipDist3(samples[m-1], samples[0])
	}
	if totalLen <= mpipEps {
		return render3d.Mesh{}, MeshPipeReport{}, errors.New("meshpipe: path has zero total arc length")
	}

	frames := mpipComputeBishopFrames(samples, arcS, totalLen, cfg.closed, cfg.radius, cfg.endRadius)

	// Build tube rings. For closed loops, emit an extra seam ring at the end
	// with identical geometry to ring 0 and v = totalLen * uvTileV.
	ringCount := m
	if cfg.closed {
		ringCount = m + 1
	}
	sides := cfg.sides
	cols := sides + 1 // extra column for u = 1.0 UV seam

	var mb mpipMeshBuilder
	mb.positions = make([][3]float64, 0, ringCount*cols+2*(sides+2))
	mb.normals = make([][3]float64, 0, ringCount*cols+2*(sides+2))
	mb.uvs = make([][2]float64, 0, ringCount*cols+2*(sides+2))
	mb.indices = make([]uint32, 0, (ringCount-1)*sides*6+2*sides*3)

	drds := 0.0
	if !cfg.closed && totalLen > mpipEps {
		drds = (cfg.endRadius - cfg.radius) / totalLen
	}

	ringBase := make([]uint32, ringCount)
	for ri := 0; ri < ringCount; ri++ {
		f := frames[ri%m]
		vCoord := f.s * cfg.uvTileV
		if cfg.closed && ri == m {
			vCoord = totalLen * cfg.uvTileV
		}
		ringBase[ri] = uint32(len(mb.positions))
		for j := 0; j < cols; j++ {
			angleIdx := j % sides
			theta := 2.0 * math.Pi * float64(angleIdx) / float64(sides)
			ct := math.Cos(theta)
			st := math.Sin(theta)
			radial := mpipAdd3(mpipScale3(f.n, ct), mpipScale3(f.b, st))
			pos := mpipAdd3(f.pos, mpipScale3(radial, f.r))
			// Outward normal accounts for linear taper slope dr/ds.
			nrm := mpipNormalize3(mpipSub3(radial, mpipScale3(f.t, drds)))
			uCoord := float64(j) / float64(sides)
			mb.AddVertex(pos, nrm, uCoord, vCoord)
		}
	}

	// Stitch quads between consecutive rings.
	// With (n, b, t) right-handed, dTheta x dS points radially outward, so
	// (v00, v01, v11) and (v00, v11, v10) have outward CCW winding.
	for ri := 0; ri < ringCount-1; ri++ {
		r0 := ringBase[ri]
		r1 := ringBase[ri+1]
		for j := 0; j < sides; j++ {
			v00 := r0 + uint32(j)
			v01 := r0 + uint32(j+1)
			v10 := r1 + uint32(j)
			v11 := r1 + uint32(j+1)
			mb.AddTri(v00, v01, v11)
			mb.AddTri(v00, v11, v10)
		}
	}

	// Cap open start and end circles when requested.
	if cfg.capEnds {
		mpipAddCap(&mb, frames[0], sides, false)
		mpipAddCap(&mb, frames[m-1], sides, true)
	}

	nVerts := len(mb.positions)
	pos := make([]math3d.Vec3, nVerts)
	nrm := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	var bMin, bMax [3]float64
	if nVerts > 0 {
		bMin = mb.positions[0]
		bMax = mb.positions[0]
		for i := 0; i < nVerts; i++ {
			p := mb.positions[i]
			n := mb.normals[i]
			uv := mb.uvs[i]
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
		bMin = mpipCleanVec3(bMin)
		bMax = mpipCleanVec3(bMax)
	}

	mesh := render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   mb.indices,
	}
	mpipComputeTangents(&mesh)

	rep := MeshPipeReport{
		Preset:        cfg.preset,
		ControlPoints: len(cfg.points),
		PathSamples:   m,
		Sides:         cfg.sides,
		Radius:        cfg.radius,
		EndRadius:     cfg.endRadius,
		ArcLength:     totalLen,
		Closed:        cfg.closed,
		Vertices:      nVerts,
		Triangles:     len(mb.indices) / 3,
		BoundsMin:     bMin,
		BoundsMax:     bMax,
	}
	return mesh, rep, nil
}

func mpipAddCap(mb *mpipMeshBuilder, f mpipFrame, sides int, isEnd bool) {
	capNormal := mpipScale3(f.t, -1)
	if isEnd {
		capNormal = f.t
	}
	centerIdx := mb.AddVertex(f.pos, capNormal, 0.5, 0.5)
	ring := make([]uint32, sides)
	for j := 0; j < sides; j++ {
		theta := 2.0 * math.Pi * float64(j) / float64(sides)
		ct := math.Cos(theta)
		st := math.Sin(theta)
		radial := mpipAdd3(mpipScale3(f.n, ct), mpipScale3(f.b, st))
		pos := mpipAdd3(f.pos, mpipScale3(radial, f.r))
		u := 0.5 + 0.5*ct
		v := 0.5 + 0.5*st
		ring[j] = mb.AddVertex(pos, capNormal, u, v)
	}
	for j := 0; j < sides; j++ {
		next := (j + 1) % sides
		if isEnd {
			mb.AddTri(centerIdx, ring[j], ring[next])
		} else {
			mb.AddTri(centerIdx, ring[next], ring[j])
		}
	}
}

// mpipSamplePath returns the sampled centerline points. When smooth is true,
// it evaluates a centripetal Catmull-Rom spline (alpha = 0.5) with steps
// subdivisions per segment.
func mpipSamplePath(pts [][3]float64, smooth bool, steps int, closed bool) [][3]float64 {
	n := len(pts)
	if !smooth || steps <= 1 {
		out := make([][3]float64, n)
		copy(out, pts)
		return out
	}

	if closed {
		out := make([][3]float64, 0, n*steps)
		for i := 0; i < n; i++ {
			p0 := pts[(i-1+n)%n]
			p1 := pts[i]
			p2 := pts[(i+1)%n]
			p3 := pts[(i+2)%n]
			for k := 0; k < steps; k++ {
				u := float64(k) / float64(steps)
				out = append(out, mpipCatmullRomCentripetal(p0, p1, p2, p3, u))
			}
		}
		return out
	}

	// Open path: reflect phantom endpoints so the curve passes smoothly through
	// pts[0] and pts[n-1] with natural tangents.
	out := make([][3]float64, 0, (n-1)*steps+1)
	for i := 0; i < n-1; i++ {
		var p0, p3 [3]float64
		p1 := pts[i]
		p2 := pts[i+1]
		if i == 0 {
			p0 = mpipSub3(mpipScale3(p1, 2), p2)
		} else {
			p0 = pts[i-1]
		}
		if i == n-2 {
			p3 = mpipSub3(mpipScale3(p2, 2), p1)
		} else {
			p3 = pts[i+2]
		}
		for k := 0; k < steps; k++ {
			u := float64(k) / float64(steps)
			out = append(out, mpipCatmullRomCentripetal(p0, p1, p2, p3, u))
		}
	}
	out = append(out, pts[n-1])
	return out
}

// mpipCatmullRomCentripetal evaluates a centripetal (alpha = 0.5) Catmull-Rom
// spline segment between p1 (u=0) and p2 (u=1).
func mpipCatmullRomCentripetal(p0, p1, p2, p3 [3]float64, u float64) [3]float64 {
	if u <= 0 {
		return p1
	}
	if u >= 1 {
		return p2
	}
	dt0 := math.Sqrt(mpipDist3(p0, p1))
	dt1 := math.Sqrt(mpipDist3(p1, p2))
	dt2 := math.Sqrt(mpipDist3(p2, p3))
	if dt1 < mpipEps {
		return p1
	}
	if dt0 < mpipEps {
		dt0 = dt1
	}
	if dt2 < mpipEps {
		dt2 = dt1
	}
	t0 := 0.0
	t1 := t0 + dt0
	t2 := t1 + dt1
	t3 := t2 + dt2
	t := t1 + u*(t2-t1)

	a1 := mpipLerp3(p0, p1, (t-t0)/(t1-t0))
	a2 := mpipLerp3(p1, p2, (t-t1)/(t2-t1))
	a3 := mpipLerp3(p2, p3, (t-t2)/(t3-t2))
	b1 := mpipLerp3(a1, a2, (t-t0)/(t2-t0))
	b2 := mpipLerp3(a2, a3, (t-t1)/(t3-t1))
	return mpipLerp3(b1, b2, (t-t1)/(t2-t1))
}

// mpipComputeBishopFrames builds twist-free Rotation-Minimizing Frames along
// samples using Wang et al.'s double-reflection method. For closed loops, the
// accumulated holonomy twist is distributed smoothly along arc length so the
// closing seam matches ring 0 exactly.
func mpipComputeBishopFrames(samples [][3]float64, arcS []float64, totalLen float64, closed bool, startR, endR float64) []mpipFrame {
	m := len(samples)
	tangents := make([][3]float64, m)
	for i := 0; i < m; i++ {
		if closed {
			prev := samples[(i-1+m)%m]
			next := samples[(i+1)%m]
			d0 := mpipNormalize3(mpipSub3(samples[i], prev))
			d1 := mpipNormalize3(mpipSub3(next, samples[i]))
			sum := mpipAdd3(d0, d1)
			if mpipLen3(sum) > mpipEps {
				tangents[i] = mpipNormalize3(sum)
			} else {
				tangents[i] = d0
			}
		} else {
			switch i {
			case 0:
				tangents[i] = mpipNormalize3(mpipSub3(samples[1], samples[0]))
			case m - 1:
				tangents[i] = mpipNormalize3(mpipSub3(samples[m-1], samples[m-2]))
			default:
				d0 := mpipNormalize3(mpipSub3(samples[i], samples[i-1]))
				d1 := mpipNormalize3(mpipSub3(samples[i+1], samples[i]))
				sum := mpipAdd3(d0, d1)
				if mpipLen3(sum) > mpipEps {
					tangents[i] = mpipNormalize3(sum)
				} else {
					tangents[i] = d0
				}
			}
		}
	}

	// Initial frame normal N0 orthogonal to T0.
	ref := [3]float64{0, 1, 0}
	if math.Abs(mpipDot3(tangents[0], ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	n0 := mpipNormalize3(mpipSub3(ref, mpipScale3(tangents[0], mpipDot3(ref, tangents[0]))))

	frames := make([]mpipFrame, m)
	curN := n0
	for i := 0; i < m; i++ {
		if i > 0 {
			curN = mpipDoubleReflect(samples[i-1], tangents[i-1], curN, samples[i], tangents[i])
		}
		curB := mpipNormalize3(mpipCross3(tangents[i], curN))
		r := startR
		if !closed && totalLen > mpipEps {
			frac := arcS[i] / totalLen
			r = startR + (endR-startR)*frac
		}
		frames[i] = mpipFrame{
			pos: samples[i],
			t:   tangents[i],
			n:   curN,
			b:   curB,
			s:   arcS[i],
			r:   r,
		}
	}

	// For closed curves, measure holonomy twist across the closing segment
	// (m-1 -> 0) and distribute its negation linearly along arc length.
	if closed && totalLen > mpipEps {
		endN := mpipDoubleReflect(samples[m-1], tangents[m-1], frames[m-1].n, samples[0], tangents[0])
		twist := math.Atan2(mpipDot3(endN, frames[0].b), mpipDot3(endN, frames[0].n))
		if math.Abs(twist) > 1e-12 {
			for i := 1; i < m; i++ {
				angle := -twist * (arcS[i] / totalLen)
				ca := math.Cos(angle)
				sa := math.Sin(angle)
				nOld := frames[i].n
				bOld := frames[i].b
				frames[i].n = mpipNormalize3(mpipAdd3(mpipScale3(nOld, ca), mpipScale3(bOld, sa)))
				frames[i].b = mpipNormalize3(mpipCross3(frames[i].t, frames[i].n))
			}
		}
	}

	return frames
}

func mpipDoubleReflect(p0, t0, n0, p1, t1 [3]float64) [3]float64 {
	v1 := mpipSub3(p1, p0)
	c1 := mpipDot3(v1, v1)
	nL := n0
	tL := t0
	if c1 > 1e-18 {
		nL = mpipSub3(n0, mpipScale3(v1, 2.0*mpipDot3(v1, n0)/c1))
		tL = mpipSub3(t0, mpipScale3(v1, 2.0*mpipDot3(v1, t0)/c1))
	}
	v2 := mpipSub3(t1, tL)
	c2 := mpipDot3(v2, v2)
	n1 := nL
	if c2 > 1e-18 {
		n1 = mpipSub3(nL, mpipScale3(v2, 2.0*mpipDot3(v2, nL)/c2))
	}
	// Re-orthogonalize against t1 to eliminate floating-point drift.
	proj := mpipSub3(n1, mpipScale3(t1, mpipDot3(n1, t1)))
	if mpipLen3(proj) > mpipEps {
		return mpipNormalize3(proj)
	}
	ref := [3]float64{0, 1, 0}
	if math.Abs(mpipDot3(t1, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	return mpipNormalize3(mpipSub3(ref, mpipScale3(t1, mpipDot3(ref, t1))))
}

func mpipPresetPoints(name string) ([][3]float64, bool) {
	switch name {
	case "l-bend":
		return [][3]float64{
			{0, 0, 0},
			{0, 1, 0},
			{1, 1, 0},
		}, true
	case "u-bend":
		return [][3]float64{
			{0, 0, 0},
			{0, 1.2, 0},
			{1.0, 1.2, 0},
			{1.0, 0, 0},
		}, true
	case "s-curve":
		return [][3]float64{
			{0, 0, 0},
			{0, 0.8, 0.4},
			{0.8, 1.6, 0.4},
			{0.8, 2.4, 0},
		}, true
	case "arch":
		return [][3]float64{
			{-1.0, 0, 0},
			{-1.0, 1.2, 0},
			{0, 2.0, 0},
			{1.0, 1.2, 0},
			{1.0, 0, 0},
		}, true
	case "coil":
		const (
			turns   = 2
			perTurn = 8
			coilR   = 0.6
			height  = 1.6
		)
		total := turns*perTurn + 1
		pts := make([][3]float64, total)
		for i := 0; i < total; i++ {
			frac := float64(i) / float64(total-1)
			ang := 2.0 * math.Pi * float64(turns) * frac
			pts[i] = [3]float64{
				mpipCleanZero(coilR * math.Cos(ang)),
				mpipCleanZero(height * frac),
				mpipCleanZero(coilR * math.Sin(ang)),
			}
		}
		return pts, true
	default:
		return nil, false
	}
}

func mpipComputeTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && GenerateGLTFAwareTangents(m) == nil {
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
		dot := mpipDot3(n3, t)
		ortho := mpipSub3(t, mpipScale3(n3, dot))
		l := mpipLen3(ortho)
		var out [3]float64
		w := 1.0
		if l > 1e-9 {
			out = mpipScale3(ortho, 1.0/l)
			cr := mpipCross3(n3, t)
			if mpipDot3(cr, tan2[i]) < 0 {
				w = -1.0
			}
		} else {
			ref := [3]float64{1, 0, 0}
			if math.Abs(n3[0]) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			out = mpipNormalize3(mpipCross3(ref, n3))
		}
		tangents[i] = math3d.Vec4{X: float32(out[0]), Y: float32(out[1]), Z: float32(out[2]), W: float32(w)}
	}
	m.Tangents = tangents
}

func mpipWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshpipe-*.tmp")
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

func mpipIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpipAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mpipSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mpipScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mpipLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mpipDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mpipCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mpipLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mpipDist3(a, b [3]float64) float64 {
	return mpipLen3(mpipSub3(a, b))
}

func mpipNormalize3(v [3]float64) [3]float64 {
	l := mpipLen3(v)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mpipCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpipCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpipCleanZero(v[0]), mpipCleanZero(v[1]), mpipCleanZero(v[2])}
}

func mpipSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}
