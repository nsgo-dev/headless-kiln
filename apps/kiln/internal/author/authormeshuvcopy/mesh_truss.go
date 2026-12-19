package authormeshuvcopy

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultTrussRadius is the default polygonal strut radius in metres.
	DefaultTrussRadius = 0.025
	// DefaultTrussSides is the default number of radial segments per strut.
	DefaultTrussSides = 6
	// MinTrussSides is the minimum allowed radial segments per strut.
	MinTrussSides = 3
	// MaxTrussSides is the maximum allowed radial segments per strut.
	MaxTrussSides = 12
	// DefaultTrussFeatureAngleDeg keeps all unique edges when 0.
	DefaultTrussFeatureAngleDeg = 0.0
	// DefaultTrussNodeScale is the default joint connector node radius multiplier relative to Radius.
	DefaultTrussNodeScale = 1.25
	// MinTrussNodeScale is the minimum allowed joint node radius multiplier.
	MinTrussNodeScale = 0.5
	// MaxTrussNodeScale is the maximum allowed joint node radius multiplier.
	MaxTrussNodeScale = 3.0
	// DefaultTrussColor is the default painted-steel sRGB hex colour for truss struts.
	DefaultTrussColor = "#3a4048"
	// DefaultTrussMetallic is the default PBR metallic factor for truss struts.
	DefaultTrussMetallic = 0.75
	// DefaultTrussRoughness is the default PBR roughness factor for truss struts.
	DefaultTrussRoughness = 0.35

	trssQuantTol    = 1e-5
	trssInvQuantTol = 1.0 / trssQuantTol
	trssMinTriArea  = 1e-12
	trssMinEdgeLen  = 1e-7
)

// TrussOptions configures BuildTrussBuilt and BuildTrussGLB.
type TrussOptions struct {
	// Radius is the polygonal strut cylinder radius in metres (> 0, default 0.025).
	Radius float64
	// Sides is the radial segment count per strut (3..12, default 6).
	Sides int
	// FeatureAngleDeg is the dihedral angle threshold in degrees (0..180, default 0).
	// When > 0, interior edges whose two adjacent faces have dihedral angle < FeatureAngleDeg are skipped.
	FeatureAngleDeg float64
	// Nodes places joint connector nodes at every vertex incident to kept edges so corners seal cleanly.
	Nodes bool
	// NodeScale scales each joint node radius relative to Radius (0.5..3.0, default 1.25).
	NodeScale float64
	// KeepOriginal retains the original solid mesh geometry underneath the generated truss frame.
	KeepOriginal bool
	// Color is the optional sRGB #RRGGBB strut material colour (default #3a4048).
	Color string
	// Metallic is the PBR metallic factor in [0, 1] (default 0.75).
	Metallic float64
	// Roughness is the PBR roughness factor in [0, 1] (default 0.35).
	Roughness float64
}

// DefaultTrussOptions returns the default structural truss generation settings.
func DefaultTrussOptions() TrussOptions {
	return TrussOptions{
		Radius:          DefaultTrussRadius,
		Sides:           DefaultTrussSides,
		FeatureAngleDeg: DefaultTrussFeatureAngleDeg,
		Nodes:           true,
		NodeScale:       DefaultTrussNodeScale,
		KeepOriginal:    false,
		Color:           DefaultTrussColor,
		Metallic:        DefaultTrussMetallic,
		Roughness:       DefaultTrussRoughness,
	}
}

// TrussReport summarizes the edges, joint nodes, triangle counts and bounds produced by BuildTrussBuilt or BuildTrussGLB.
type TrussReport struct {
	Input            string     `json:"input,omitempty"`
	Output           string     `json:"output,omitempty"`
	UniqueEdges      int        `json:"uniqueEdges"`
	KeptEdges        int        `json:"keptEdges"`
	SkippedFlatEdges int        `json:"skippedFlatEdges"`
	JointNodes       int        `json:"jointNodes"`
	TrianglesBefore  int        `json:"trianglesBefore"`
	TrianglesAfter   int        `json:"trianglesAfter"`
	BoundsMin        [3]float64 `json:"boundsMin"`
	BoundsMax        [3]float64 `json:"boundsMax"`
}

// ParseTrussColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseTrussColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("truss: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("truss: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(trssSRGBToLinear(r)),
		float32(trssSRGBToLinear(g)),
		float32(trssSRGBToLinear(b)),
	}, nil
}

func trssSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func trssNormalizeOptions(o *TrussOptions) ([3]float32, error) {
	if math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0) || o.Radius < 0 {
		return [3]float32{}, fmt.Errorf("truss: radius must be > 0, got %v", o.Radius)
	}
	if o.Radius == 0 {
		o.Radius = DefaultTrussRadius
	}
	if o.Sides == 0 {
		o.Sides = DefaultTrussSides
	}
	if o.Sides < MinTrussSides || o.Sides > MaxTrussSides {
		return [3]float32{}, fmt.Errorf("truss: sides must be between %d and %d, got %d", MinTrussSides, MaxTrussSides, o.Sides)
	}
	if math.IsNaN(o.FeatureAngleDeg) || math.IsInf(o.FeatureAngleDeg, 0) || o.FeatureAngleDeg < 0 || o.FeatureAngleDeg > 180 {
		return [3]float32{}, fmt.Errorf("truss: feature-angle must be in [0, 180], got %v", o.FeatureAngleDeg)
	}
	if math.IsNaN(o.NodeScale) || math.IsInf(o.NodeScale, 0) || o.NodeScale < 0 {
		return [3]float32{}, fmt.Errorf("truss: node-scale must be in [%.2f, %.2f], got %v", MinTrussNodeScale, MaxTrussNodeScale, o.NodeScale)
	}
	if o.NodeScale == 0 {
		o.NodeScale = DefaultTrussNodeScale
	}
	if o.NodeScale < MinTrussNodeScale || o.NodeScale > MaxTrussNodeScale {
		return [3]float32{}, fmt.Errorf("truss: node-scale must be in [%.2f, %.2f], got %v", MinTrussNodeScale, MaxTrussNodeScale, o.NodeScale)
	}
	if math.IsNaN(o.Metallic) || math.IsInf(o.Metallic, 0) || o.Metallic < 0 || o.Metallic > 1 {
		return [3]float32{}, fmt.Errorf("truss: metallic must be in [0, 1], got %v", o.Metallic)
	}
	if math.IsNaN(o.Roughness) || math.IsInf(o.Roughness, 0) || o.Roughness < 0 || o.Roughness > 1 {
		return [3]float32{}, fmt.Errorf("truss: roughness must be in [0, 1], got %v", o.Roughness)
	}
	if strings.TrimSpace(o.Color) == "" {
		o.Color = DefaultTrussColor
	}
	lin, err := ParseTrussColor(o.Color)
	if err != nil {
		return [3]float32{}, err
	}
	return lin, nil
}

// BuildTrussGLB loads inPath, converts its mesh edges into polygonal struts and optional joint nodes,
// and writes the resulting deterministic GLB atomically to outPath.
func BuildTrussGLB(inPath, outPath string, opts TrussOptions) (TrussReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TrussReport{}, errors.New("truss: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return TrussReport{}, errors.New("truss: output path is required")
	}
	if _, err := trssNormalizeOptions(&opts); err != nil {
		return TrussReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return TrussReport{}, fmt.Errorf("truss: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return TrussReport{}, fmt.Errorf("truss: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return TrussReport{}, fmt.Errorf("truss: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return TrussReport{}, fmt.Errorf("truss: load %s: %s", inPath, d.Message)
			}
		}
		return TrussReport{}, fmt.Errorf("truss: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := BuildTrussBuilt(sc.Built, opts)
	if err != nil {
		return TrussReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return TrussReport{}, fmt.Errorf("truss: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TrussReport{}, fmt.Errorf("truss: mkdir: %w", err)
	}
	if err := trssWriteFileAtomic(outPath, glbBytes); err != nil {
		return TrussReport{}, fmt.Errorf("truss: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// BuildTrussBuilt converts the edges of every drawable in b into polygonal struts and optional joint nodes in place.
func BuildTrussBuilt(b *scenemodel.Built, opts TrussOptions) (TrussReport, error) {
	if b == nil {
		return TrussReport{}, errors.New("truss: nil built scene")
	}
	lin, err := trssNormalizeOptions(&opts)
	if err != nil {
		return TrussReport{}, err
	}

	var maxMeshID, maxMatID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID > maxMeshID {
				maxMeshID = p.MeshID
			}
			if p.MaterialID > maxMatID {
				maxMatID = p.MaterialID
			}
		}
	}

	trussMat := scenemodel.Material{
		Name:      "truss_frame",
		BaseColor: math3d.Vec4{X: lin[0], Y: lin[1], Z: lin[2], W: 1},
		Metallic:  float32(opts.Metallic),
		Roughness: float32(opts.Roughness),
	}
	trussMatID := maxMatID + 1
	if !opts.KeepOriginal {
		trussMatID = 0
	}

	var rep TrussReport
	var bMin, bMax [3]float64
	hasBounds := false
	addedTruss := false

	for _, d := range b.Drawables {
		if d == nil || len(d.Parts) == 0 {
			continue
		}
		var wm *math3d.Mat4
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			wm = &m
		}

		trussMesh, dStats := trssBuildDrawableMesh(d.Parts, opts)
		rep.UniqueEdges += dStats.uniqueEdges
		rep.KeptEdges += dStats.keptEdges
		rep.SkippedFlatEdges += dStats.skippedFlatEdges
		rep.JointNodes += dStats.jointNodes
		rep.TrianglesBefore += dStats.trianglesBefore

		if opts.KeepOriginal {
			if len(trussMesh.Positions) > 0 {
				maxMeshID++
				d.Parts = append(d.Parts, scenemodel.Part{
					Mesh:       trussMesh,
					MeshID:     maxMeshID,
					MaterialID: trussMatID,
					Material:   trussMat,
				})
				addedTruss = true
			}
		} else {
			for pi := range d.Parts {
				if targets := d.MorphTargets(pi); len(targets) > 0 {
					_ = d.SetMorphTargets(pi, nil)
				}
			}
			if len(trussMesh.Positions) > 0 {
				meshID := d.Parts[0].MeshID
				d.Parts = []scenemodel.Part{
					{
						Mesh:       trussMesh,
						MeshID:     meshID,
						MaterialID: trussMatID,
						Material:   trussMat,
					},
				}
				addedTruss = true
			} else {
				d.Parts = nil
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			rep.TrianglesAfter += trssTriCount(&p.Mesh)
			trssAccumulateBounds(p.Mesh.Positions, wm, &bMin, &bMax, &hasBounds)
		}
	}

	if addedTruss {
		if opts.KeepOriginal {
			if int(maxMeshID)+1 > b.Meshes {
				b.Meshes = int(maxMeshID) + 1
			}
			if int(trussMatID)+1 > b.Materials {
				b.Materials = int(trussMatID) + 1
			}
		} else {
			b.Materials = 1
		}
	}

	if hasBounds {
		rep.BoundsMin = bMin
		rep.BoundsMax = bMax
	}
	return rep, nil
}

type trssPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type trssEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type trssEdgeInfo struct {
	key     trssEdgeKey
	normals [][3]float64
}

type trssSpatialVert struct {
	sum   [3]float64
	count int
}

type trssDrawableStats struct {
	uniqueEdges      int
	keptEdges        int
	skippedFlatEdges int
	jointNodes       int
	trianglesBefore  int
}

func trssBuildDrawableMesh(parts []scenemodel.Part, opts TrussOptions) (render3d.Mesh, trssDrawableStats) {
	posToID := make(map[trssPosKey]int)
	verts := make([]trssSpatialVert, 0)
	edgesByKey := make(map[trssEdgeKey]*trssEdgeInfo)

	idOf := func(p math3d.Vec3) int {
		key := trssPosKey{
			X: int64(math.Round(float64(p.X) * trssInvQuantTol)),
			Y: int64(math.Round(float64(p.Y) * trssInvQuantTol)),
			Z: int64(math.Round(float64(p.Z) * trssInvQuantTol)),
		}
		if id, ok := posToID[key]; ok {
			verts[id].sum[0] += float64(p.X)
			verts[id].sum[1] += float64(p.Y)
			verts[id].sum[2] += float64(p.Z)
			verts[id].count++
			return id
		}
		id := len(verts)
		posToID[key] = id
		verts = append(verts, trssSpatialVert{
			sum:   [3]float64{float64(p.X), float64(p.Y), float64(p.Z)},
			count: 1,
		})
		return id
	}

	var stats trssDrawableStats
	for pi := range parts {
		m := &parts[pi].Mesh
		n := len(m.Positions)
		if n == 0 {
			continue
		}
		spatialIDs := make([]int, n)
		for i, p := range m.Positions {
			if !trssIsFiniteVec3(p) {
				spatialIDs[i] = -1
				continue
			}
			spatialIDs[i] = idOf(p)
		}

		tc := trssTriCount(m)
		stats.trianglesBefore += tc
		for t := range tc {
			i0, i1, i2 := trssTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			s0, s1, s2 := spatialIDs[i0], spatialIDs[i1], spatialIDs[i2]
			if s0 < 0 || s1 < 0 || s2 < 0 || s0 == s1 || s1 == s2 || s2 == s0 {
				continue
			}
			p0 := trssVec3To64(m.Positions[i0])
			p1 := trssVec3To64(m.Positions[i1])
			p2 := trssVec3To64(m.Positions[i2])
			fn, area := trssTriangleNormalArea(p0, p1, p2)
			if area < trssMinTriArea {
				continue
			}
			triEdges := [3]trssEdgeKey{
				trssMakeEdgeKey(s0, s1),
				trssMakeEdgeKey(s1, s2),
				trssMakeEdgeKey(s2, s0),
			}
			for _, ek := range triEdges {
				info := edgesByKey[ek]
				if info == nil {
					info = &trssEdgeInfo{key: ek}
					edgesByKey[ek] = info
				}
				info.normals = append(info.normals, fn)
			}
		}
	}

	if len(edgesByKey) == 0 {
		return render3d.Mesh{}, stats
	}

	canonicalPos := make([][3]float64, len(verts))
	for i, sv := range verts {
		inv := 1.0 / float64(sv.count)
		canonicalPos[i] = [3]float64{sv.sum[0] * inv, sv.sum[1] * inv, sv.sum[2] * inv}
	}

	allEdges := make([]*trssEdgeInfo, 0, len(edgesByKey))
	for _, info := range edgesByKey {
		allEdges = append(allEdges, info)
	}
	sort.Slice(allEdges, func(i, j int) bool {
		if allEdges[i].key.A != allEdges[j].key.A {
			return allEdges[i].key.A < allEdges[j].key.A
		}
		return allEdges[i].key.B < allEdges[j].key.B
	})

	stats.uniqueEdges = len(allEdges)

	keptEdges := make([]trssEdgeKey, 0, len(allEdges))
	incidentSet := make(map[int]struct{})
	for _, info := range allEdges {
		if opts.FeatureAngleDeg > 0 && len(info.normals) == 2 {
			angleDeg := trssDihedralAngleDeg(info.normals[0], info.normals[1])
			if angleDeg < opts.FeatureAngleDeg {
				stats.skippedFlatEdges++
				continue
			}
		}
		keptEdges = append(keptEdges, info.key)
		incidentSet[info.key.A] = struct{}{}
		incidentSet[info.key.B] = struct{}{}
	}
	stats.keptEdges = len(keptEdges)

	if len(keptEdges) == 0 {
		return render3d.Mesh{}, stats
	}

	var out render3d.Mesh
	for _, ek := range keptEdges {
		trssAppendStrut(&out, canonicalPos[ek.A], canonicalPos[ek.B], opts.Radius, opts.Sides, !opts.Nodes)
	}

	if opts.Nodes {
		incidentIDs := make([]int, 0, len(incidentSet))
		for id := range incidentSet {
			incidentIDs = append(incidentIDs, id)
		}
		sort.Ints(incidentIDs)
		stats.jointNodes = len(incidentIDs)

		nodeRadius := opts.Radius * opts.NodeScale
		latSegs := max(4, (opts.Sides+2)/2)
		lonSegs := max(6, opts.Sides)
		for _, id := range incidentIDs {
			trssAppendJointNode(&out, canonicalPos[id], nodeRadius, latSegs, lonSegs)
		}
	}

	trssRefreshTangents(&out)
	return out, stats
}

func trssAppendStrut(out *render3d.Mesh, p0, p1 [3]float64, radius float64, sides int, capEnds bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= trssMinEdgeLen {
		return
	}
	dir := [3]float64{dx / length, dy / length, dz / length}

	var ref [3]float64
	if math.Abs(dir[1]) < 0.9 {
		ref = [3]float64{0, 1, 0}
	} else {
		ref = [3]float64{1, 0, 0}
	}
	u := trssNormalize64(trssCross64(ref, dir))
	v := trssNormalize64(trssCross64(dir, u))

	vScale := length / (2.0 * math.Pi * radius)
	ringBase := uint32(len(out.Positions))

	for i := 0; i <= sides; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(theta), math.Sin(theta)
		radial := [3]float64{
			u[0]*c + v[0]*s,
			u[1]*c + v[1]*s,
			u[2]*c + v[2]*s,
		}
		n32 := trssVec64To32(radial)
		uCoord := float32(float64(i) / float64(sides))

		v0 := [3]float64{
			p0[0] + radial[0]*radius,
			p0[1] + radial[1]*radius,
			p0[2] + radial[2]*radius,
		}
		v1 := [3]float64{
			p1[0] + radial[0]*radius,
			p1[1] + radial[1]*radius,
			p1[2] + radial[2]*radius,
		}
		out.Positions = append(out.Positions, trssVec64To32(v0), trssVec64To32(v1))
		out.Normals = append(out.Normals, n32, n32)
		out.UVs = append(out.UVs,
			math3d.Vec2{X: uCoord, Y: 0},
			math3d.Vec2{X: uCoord, Y: float32(vScale)},
		)
	}

	for i := range sides {
		a0 := ringBase + uint32(i*2)
		a1 := a0 + 1
		b0 := a0 + 2
		b1 := a0 + 3
		out.Indices = append(out.Indices, a0, b0, b1, a0, b1, a1)
	}

	if capEnds {
		// Start cap at p0 facing -dir.
		negDir := trssVec64To32([3]float64{-dir[0], -dir[1], -dir[2]})
		startCenter := uint32(len(out.Positions))
		out.Positions = append(out.Positions, trssVec64To32(p0))
		out.Normals = append(out.Normals, negDir)
		out.UVs = append(out.UVs, math3d.Vec2{X: 0.5, Y: 0.5})

		startRing := uint32(len(out.Positions))
		for i := range sides {
			theta := 2.0 * math.Pi * float64(i) / float64(sides)
			c, s := math.Cos(theta), math.Sin(theta)
			radial := [3]float64{u[0]*c + v[0]*s, u[1]*c + v[1]*s, u[2]*c + v[2]*s}
			vp := [3]float64{p0[0] + radial[0]*radius, p0[1] + radial[1]*radius, p0[2] + radial[2]*radius}
			out.Positions = append(out.Positions, trssVec64To32(vp))
			out.Normals = append(out.Normals, negDir)
			out.UVs = append(out.UVs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range sides {
			next := (i + 1) % sides
			out.Indices = append(out.Indices, startCenter, startRing+uint32(next), startRing+uint32(i))
		}

		// End cap at p1 facing +dir.
		posDir := trssVec64To32(dir)
		endCenter := uint32(len(out.Positions))
		out.Positions = append(out.Positions, trssVec64To32(p1))
		out.Normals = append(out.Normals, posDir)
		out.UVs = append(out.UVs, math3d.Vec2{X: 0.5, Y: 0.5})

		endRing := uint32(len(out.Positions))
		for i := range sides {
			theta := 2.0 * math.Pi * float64(i) / float64(sides)
			c, s := math.Cos(theta), math.Sin(theta)
			radial := [3]float64{u[0]*c + v[0]*s, u[1]*c + v[1]*s, u[2]*c + v[2]*s}
			vp := [3]float64{p1[0] + radial[0]*radius, p1[1] + radial[1]*radius, p1[2] + radial[2]*radius}
			out.Positions = append(out.Positions, trssVec64To32(vp))
			out.Normals = append(out.Normals, posDir)
			out.UVs = append(out.UVs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range sides {
			next := (i + 1) % sides
			out.Indices = append(out.Indices, endCenter, endRing+uint32(i), endRing+uint32(next))
		}
	}
}

func trssAppendJointNode(out *render3d.Mesh, center [3]float64, radius float64, latSegs, lonSegs int) {
	base := uint32(len(out.Positions))
	stride := lonSegs + 1

	for r := 0; r <= latSegs; r++ {
		vFrac := float64(r) / float64(latSegs)
		phi := math.Pi * vFrac
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		for c := 0; c <= lonSegs; c++ {
			uFrac := float64(c) / float64(lonSegs)
			theta := 2.0 * math.Pi * uFrac
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			px := center[0] + nx*radius
			py := center[1] + ny*radius
			pz := center[2] + nz*radius

			out.Positions = append(out.Positions, trssVec64To32([3]float64{px, py, pz}))
			out.Normals = append(out.Normals, trssVec64To32([3]float64{nx, ny, nz}))
			out.UVs = append(out.UVs, math3d.Vec2{X: float32(uFrac), Y: float32(vFrac)})
		}
	}

	for r := range latSegs {
		for c := range lonSegs {
			p00 := base + uint32(r*stride+c)
			p01 := p00 + 1
			p10 := p00 + uint32(stride)
			p11 := p10 + 1
			if r != 0 {
				out.Indices = append(out.Indices, p00, p01, p11)
			}
			if r != latSegs-1 {
				out.Indices = append(out.Indices, p00, p11, p10)
			}
		}
	}
}

func trssMakeEdgeKey(u, v int) trssEdgeKey {
	if u < v {
		return trssEdgeKey{A: u, B: v}
	}
	return trssEdgeKey{A: v, B: u}
}

func trssDihedralAngleDeg(n0, n1 [3]float64) float64 {
	dot := n0[0]*n1[0] + n0[1]*n1[1] + n0[2]*n1[2]
	if dot > 1 {
		dot = 1
	} else if dot < -1 {
		dot = -1
	}
	return math.Acos(dot) * 180.0 / math.Pi
}

func trssTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	if len(m.Positions) >= 3 {
		return len(m.Positions) / 3
	}
	return 0
}

func trssTriIndices(m *render3d.Mesh, t int) (uint32, uint32, uint32) {
	if len(m.Indices) > 0 {
		return m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
	}
	base := uint32(3 * t)
	return base, base + 1, base + 2
}

func trssIsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func trssVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func trssVec64To32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: trssCleanZero(float32(v[0])),
		Y: trssCleanZero(float32(v[1])),
		Z: trssCleanZero(float32(v[2])),
	}
}

func trssCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func trssCross64(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func trssNormalize64(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func trssTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func trssRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	if len(m.Tangents) > 0 {
		m.Tangents = nil
	}
}

func trssAccumulateBounds(positions []math3d.Vec3, wm *math3d.Mat4, bMin, bMax *[3]float64, hasBounds *bool) {
	for _, pos := range positions {
		p := pos
		if wm != nil {
			p = wm.TransformPoint(pos)
		}
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if !*hasBounds {
			*bMin = [3]float64{x, y, z}
			*bMax = [3]float64{x, y, z}
			*hasBounds = true
		} else {
			bMin[0] = min(bMin[0], x)
			bMin[1] = min(bMin[1], y)
			bMin[2] = min(bMin[2], z)
			bMax[0] = max(bMax[0], x)
			bMax[1] = max(bMax[1], y)
			bMax[2] = max(bMax[2], z)
		}
	}
}

func trssWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".truss-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
