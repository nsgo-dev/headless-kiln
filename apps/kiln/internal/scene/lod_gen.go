package scene

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const (
	// DefaultLODPixelError is the default screen-space geometric error tolerance in pixels
	// used to derive Unreal/Unity screen-height transition thresholds.
	DefaultLODPixelError = 1.5
	// DefaultLODReferenceHeight is the reference viewport height in pixels for screen-size calibration.
	DefaultLODReferenceHeight = 1080.0
)

// LODGenPreset names a calibrated target-ratio profile for game-engine LOD chains.
const (
	LODPresetHero    = "hero"
	LODPresetProp    = "prop"
	LODPresetFoliage = "foliage"
	LODPresetMobile  = "mobile"
)

// LODGenPresetRatios returns the calibrated triangle-retention ratios for preset.
func LODGenPresetRatios(preset string) ([]float64, error) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case LODPresetHero:
		return []float64{1.0, 0.5, 0.25, 0.1}, nil
	case LODPresetProp, "":
		return []float64{1.0, 0.45, 0.18, 0.08}, nil
	case LODPresetFoliage:
		return []float64{1.0, 0.5, 0.2}, nil
	case LODPresetMobile:
		return []float64{1.0, 0.4, 0.15}, nil
	default:
		return nil, fmt.Errorf("unknown LOD preset %q (want hero, prop, foliage or mobile)", preset)
	}
}

// ResolveLODGenRatios validates explicit ratios or resolves a named preset.
func ResolveLODGenRatios(preset string, ratios []float64) (string, []float64, error) {
	if len(ratios) > 0 {
		out := make([]float64, len(ratios))
		for i, r := range ratios {
			if math.IsNaN(r) || math.IsInf(r, 0) || r <= 0 || r > 1 {
				return "", nil, fmt.Errorf("LOD ratio %g must be in (0, 1]", r)
			}
			if i > 0 && r >= ratios[i-1] {
				return "", nil, fmt.Errorf("LOD ratios must strictly decrease, got %g after %g", r, ratios[i-1])
			}
			out[i] = r
		}
		return "", out, nil
	}
	name := strings.ToLower(strings.TrimSpace(preset))
	if name == "" {
		name = LODPresetProp
	}
	r, err := LODGenPresetRatios(name)
	if err != nil {
		return "", nil, err
	}
	return name, r, nil
}

// LODGenOptions configures BuildLODChain.
type LODGenOptions struct {
	// Preset selects a calibrated ratio schedule (hero, prop, foliage, mobile) when Ratios is empty.
	Preset string
	// Ratios overrides Preset with explicit strictly decreasing triangle ratios in (0, 1].
	Ratios []float64
	// MaxError is an optional QEM simplification error ceiling (0 disables).
	MaxError float32
	// CacheSize is the FIFO post-transform vertex cache size for ACMR/ATVR reporting (default 16).
	CacheSize int
	// PixelErrorTolerance is the screen-space geometric error budget in pixels (default 1.5).
	PixelErrorTolerance float64
	// ReferenceHeight is the reference viewport height in pixels (default 1080).
	ReferenceHeight float64
}

// LODGenLevelReport holds geometry, GPU cache, surface deviation and screen-size transition metrics for one LOD level.
type LODGenLevelReport struct {
	Level      int     `json:"level"`
	Ratio      float64 `json:"ratio"`
	Triangles  int     `json:"triangles"`
	Vertices   int     `json:"vertices"`
	ACMR       float64 `json:"acmr"`
	ATVR       float64 `json:"atvr"`
	MaxError   float64 `json:"maxError"`
	MeanError  float64 `json:"meanError"`
	ScreenSize float64 `json:"screenSize"`
	// Billboard names the card layout (cross, tri or quad) of a far level drawn as a billboard card in place of geometry (LODGenChain.AppendCard).
	Billboard string `json:"billboard,omitempty"`
	// Joints counts the joints the level's skins bind and DroppedJoints names those it drops, once ApplyBoneLOD has run.
	Joints        int      `json:"joints,omitempty"`
	DroppedJoints []string `json:"droppedJoints,omitempty"`
	// AOMean is the level's mean baked vertex AO, once BakeLODVertexAO has run.
	AOMean *float64 `json:"aoMean,omitempty"`
	File   string   `json:"file,omitempty"`
}

// LODGenLevel pairs one LOD level's report with its captured drawable parts and, for drawables whose skin the level binds fewer joints of (ApplyBoneLOD), the skin it draws them with.
type LODGenLevel struct {
	Report LODGenLevelReport
	Parts  LODParts
	Skins  map[*scenemodel.Drawable]*scenemodel.Skin
}

// LODGenChain holds the complete calibrated LOD chain produced by BuildLODChain.
type LODGenChain struct {
	Preset               string        `json:"preset,omitempty"`
	BoundingSphereRadius float64       `json:"boundingSphereRadius"`
	BoundingDiagonal     float64       `json:"boundingDiagonal"`
	Levels               []LODGenLevel `json:"-"`
	// Card, when set, is a far level after Levels drawn as a billboard card; its report is the last of Reports.
	Card    *LODGenCard         `json:"-"`
	Reports []LODGenLevelReport `json:"levels"`
}

// LODGenCard is the far level of a LOD chain drawn as a billboard card, such as BuildBillboardMesh builds: the drawable of the card's own scene, in world space, with its own textured alpha-cutout material.
type LODGenCard struct {
	Report   LODGenLevelReport
	Drawable *scenemodel.Drawable
}

// AppendCard makes card, drawn in mode, the far level of c, drawn below screenSize, which must lie below the screen size of c's coarsest level.
func (c *LODGenChain) AppendCard(card *scenemodel.Drawable, mode string, screenSize float64) error {
	if c.Card != nil {
		return fmt.Errorf("lodgen: chain already has a far card")
	}
	if card == nil || len(card.Parts) == 0 {
		return fmt.Errorf("lodgen: far card has no geometry")
	}
	n := len(c.Levels)
	if n == 0 {
		return fmt.Errorf("lodgen: empty LOD chain")
	}
	if last := c.Levels[n-1].Report.ScreenSize; math.IsNaN(screenSize) || screenSize <= 0 || screenSize >= last {
		return fmt.Errorf("far card screen size %g must be above 0 and below LOD%d's %g", screenSize, n-1, last)
	}
	rep := LODGenLevelReport{Level: n, ScreenSize: screenSize, Billboard: mode}
	for _, p := range card.Parts {
		rep.Vertices += len(p.Mesh.Positions)
		if len(p.Mesh.Indices) > 0 {
			rep.Triangles += len(p.Mesh.Indices) / 3
		} else {
			rep.Triangles += len(p.Mesh.Positions) / 3
		}
	}
	if base := c.Levels[0].Report.Triangles; base > 0 {
		rep.Ratio = roundTo(float64(rep.Triangles)/float64(base), 6)
	}
	c.Card = &LODGenCard{Report: rep, Drawable: card}
	c.Reports = append(c.Reports, rep)
	return nil
}

// BuildLODChain generates a calibrated, GPU-optimized LOD chain from b.
// Each level is simplified from the original base mesh using Kiln's QEM simplifier
// (preserving UV seams, vertex colors, skins and morph targets), then reordered with
// OptimizeBuilt (Forsyth vertex cache + vertex-fetch locality), measured against LOD0
// via surfaceBVH closest-point deviation, and assigned monotonically decreasing
// Unreal/Unity screen-height transition thresholds. b is restored to its original
// geometry before returning.
func BuildLODChain(ctx context.Context, b *scenemodel.Built, opts LODGenOptions) (*LODGenChain, error) {
	if b == nil {
		return nil, fmt.Errorf("lodgen: built scene is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	presetName, ratios, err := ResolveLODGenRatios(opts.Preset, opts.Ratios)
	if err != nil {
		return nil, err
	}

	cacheSize := opts.CacheSize
	if cacheSize <= 0 {
		cacheSize = DefaultOptimizeCacheSize
	}
	if cacheSize > MaxOptimizeCacheSize {
		cacheSize = MaxOptimizeCacheSize
	}
	pixelTol := opts.PixelErrorTolerance
	if pixelTol <= 0 || math.IsNaN(pixelTol) || math.IsInf(pixelTol, 0) {
		pixelTol = DefaultLODPixelError
	}
	refHeight := opts.ReferenceHeight
	if refHeight <= 0 || math.IsNaN(refHeight) || math.IsInf(refHeight, 0) {
		refHeight = DefaultLODReferenceHeight
	}

	restore := SnapshotDrawableMeshes(b)
	defer restore()

	baseSurface := CaptureSurface(b)
	if baseSurface.Triangles() == 0 {
		return nil, fmt.Errorf("lodgen: model has no visible triangles")
	}

	levels := make([]LODGenLevel, len(ratios))
	reports := make([]LODGenLevelReport, len(ratios))

	var lod0Surface *RestSurface
	var sphereRadius, bboxDiag float64

	for i, ratio := range ratios {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		restore()

		if ratio < 1.0 {
			_, err := ApplyMeshModifiersCtx(ctx, b, MeshProcessOptions{
				DecimateRatio: float32(ratio),
				MaxError:      opts.MaxError,
			})
			if err != nil {
				return nil, fmt.Errorf("lod %d (ratio %g): %w", i, ratio, err)
			}
		}

		optRep := OptimizeBuilt(b, OptimizeOptions{CacheSize: cacheSize})

		var maxErr, meanErr float64
		if i == 0 {
			lod0Surface = CaptureSurface(b)
			sphereRadius, bboxDiag = boundingSphereMetrics(lod0Surface.tris)
			if ratio < 1.0 {
				dev := baseSurface.Deviation(b, math3d.Mat4Identity())
				maxErr, meanErr = dev.Max, dev.Mean
			}
		} else {
			dev := lod0Surface.Deviation(b, math3d.Mat4Identity())
			maxErr, meanErr = dev.Max, dev.Mean
		}

		rep := LODGenLevelReport{
			Level:     i,
			Ratio:     ratio,
			Triangles: optRep.After.Triangles,
			Vertices:  optRep.After.Vertices,
			ACMR:      roundTo(optRep.After.ACMR, 4),
			ATVR:      roundTo(optRep.After.ATVR, 4),
			MaxError:  roundTo(maxErr, 6),
			MeanError: roundTo(meanErr, 6),
		}
		reports[i] = rep
		levels[i] = LODGenLevel{
			Report: rep,
			Parts:  CaptureLODParts(b),
		}
	}

	assignLODScreenSizes(reports, sphereRadius, pixelTol, refHeight)
	for i := range levels {
		levels[i].Report.ScreenSize = reports[i].ScreenSize
	}

	return &LODGenChain{
		Preset:               presetName,
		BoundingSphereRadius: roundTo(sphereRadius, 6),
		BoundingDiagonal:     roundTo(bboxDiag, 6),
		Levels:               levels,
		Reports:              reports,
	}, nil
}

// ExportLODLevelGLB exports a single LOD level from chain as a standalone binary glTF (.glb), restoring b to its original geometry before returning. A level whose skins bind fewer joints (ApplyBoneLOD) still carries its finest level's whole skeleton and every animation channel, so every level file of a character shares one skeleton; only its skins' joints are the subset.
func ExportLODLevelGLB(b *scenemodel.Built, level LODGenLevel, anims []scenemodel.GLBAnimation) ([]byte, error) {
	if b == nil {
		return nil, fmt.Errorf("lodgen: built scene is nil")
	}
	restore := SnapshotDrawableMeshes(b)
	defer restore()

	RestoreLODParts(level.Parts)
	skins, cuts := levelExportSkins(level.Skins)
	defer swapLODSkins(skins)()
	data, _, err := ExportGLB(b, anims)
	if err != nil {
		return nil, err
	}
	if len(cuts) > 0 {
		return cutLevelSkins(data, cuts)
	}
	return data, nil
}

// ExportCombinedLODGLB exports all levels of chain into a single multi-LOD binary glTF (.glb)
// with sibling nodes named <base>_LOD0, <base>_LOD1, ..., restoring b before returning.
func ExportCombinedLODGLB(b *scenemodel.Built, chain *LODGenChain, anims []scenemodel.GLBAnimation) ([]byte, LODSiblings, error) {
	if b == nil {
		return nil, LODSiblings{}, fmt.Errorf("lodgen: built scene is nil")
	}
	if chain == nil || len(chain.Levels) == 0 {
		return nil, LODSiblings{}, fmt.Errorf("lodgen: empty LOD chain")
	}

	restore := SnapshotDrawableMeshes(b)
	defer restore()

	RestoreLODParts(chain.Levels[0].Parts)

	// Ensure every visible finest-level node carries an explicit _LOD0 suffix so the
	// combined GLB contains <base>_LOD0, <base>_LOD1, ... consistently.
	type savedName struct {
		node *scene3d.Node
		name string
	}
	var saved []savedName
	defer func() {
		for _, s := range saved {
			s.node.Name = s.name
		}
	}()

	meshIdx := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || len(d.Parts) == 0 || !nodeChainVisible(d.Node) {
			continue
		}
		orig := d.Node.Name
		if _, lv, ok := gltf.ParseLODNodeName(orig); ok && lv == 0 {
			continue
		}
		base := orig
		if base == "" {
			base = fmt.Sprintf("mesh_%d", meshIdx)
		}
		meshIdx++
		saved = append(saved, savedName{node: d.Node, name: orig})
		d.Node.Name = lodName(base, 0)
	}

	var sib LODSiblings
	if len(chain.Levels) > 1 {
		coarse := make([]LODParts, len(chain.Levels)-1)
		for i := 1; i < len(chain.Levels); i++ {
			coarse[i-1] = chain.Levels[i].Parts
		}
		var removeSiblings func()
		sib, removeSiblings = AddLODSiblings(b, coarse, false)
		defer removeSiblings()
		for d, levels := range sib.Drawables {
			for k, nd := range levels {
				if s := chain.Levels[k+1].Skins[d]; nd != nil && s != nil {
					nd.Skin = s
				}
			}
		}
	}
	if chain.Card != nil {
		removeCard, err := addLODCard(b, chain.Card.Drawable, len(chain.Levels))
		if err != nil {
			return nil, sib, err
		}
		defer removeCard()
	}

	data, _, err := ExportGLB(b, anims)
	if err != nil {
		return nil, sib, err
	}
	return data, sib, nil
}

// swapLODSkins gives each drawable of skins its skin there and returns the function that gives the drawables their own skins back.
func swapLODSkins(skins map[*scenemodel.Drawable]*scenemodel.Skin) func() {
	saved := make(map[*scenemodel.Drawable]*scenemodel.Skin, len(skins))
	for d, s := range skins {
		saved[d], d.Skin = d.Skin, s
	}
	return func() {
		for d, s := range saved {
			d.Skin = s
		}
	}
}

// addLODCard adds card, a drawable in world space, to b as level of the first visible drawable whose node ExportCombinedLODGLB named <base>_LOD0: a sibling node named <base>_LOD<level>, the only node at that level, so engines that group a file's <name>_LOD<n> nodes by level, as Unity and Unreal do, draw the card alone there. The card keeps its own material, under a MaterialID and MeshID of its own. The returned function removes it again.
func addLODCard(b *scenemodel.Built, card *scenemodel.Drawable, level int) (func(), error) {
	var anchor *scenemodel.Drawable
	var base string
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || len(d.Parts) == 0 || !nodeChainVisible(d.Node) || d.Node.Parent() == nil {
			continue
		}
		if lb, lv, ok := gltf.ParseLODNodeName(d.Node.Name); ok && lv == 0 {
			anchor, base = d, lb
			break
		}
	}
	if anchor == nil {
		return nil, fmt.Errorf("lodgen: no named node to hold the far card")
	}
	parent := anchor.Node.Parent()
	name := lodName(base, level)
	for _, ch := range parent.Children() {
		if ch.Name == name {
			return nil, fmt.Errorf("lodgen: a node is already named %q", name)
		}
	}
	// The card was built in world space; its node sits under parent, so its vertices move into parent's space.
	toLocal, ok := parent.WorldMatrix().Inverse()
	if !ok {
		return nil, fmt.Errorf("lodgen: node %q has a singular transform", parent.Name)
	}
	normalTo := parent.WorldMatrix().Transpose()
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			nextMesh = max(nextMesh, p.MeshID+1)
			nextMat = max(nextMat, p.MaterialID+1)
		}
	}
	parts := make([]scenemodel.Part, len(card.Parts))
	for i, p := range card.Parts {
		m := p.Mesh
		m.Positions = make([]math3d.Vec3, len(p.Mesh.Positions))
		for j, v := range p.Mesh.Positions {
			m.Positions[j] = toLocal.TransformPoint(v)
		}
		if len(p.Mesh.Normals) > 0 {
			m.Normals = make([]math3d.Vec3, len(p.Mesh.Normals))
			for j, n := range p.Mesh.Normals {
				m.Normals[j] = normalTo.TransformDir(n).Norm()
			}
		}
		m.Tangents = nil
		if err := regeneratePartTangents(&m); err != nil {
			return nil, fmt.Errorf("lodgen: far card tangents: %w", err)
		}
		p.Mesh = m
		p.MeshID = nextMesh + uint32(i)
		p.MaterialID = nextMat + uint32(i)
		p.LODs = nil
		parts[i] = p
	}
	node := scene3d.NewNode(name)
	node.Layer = anchor.Node.Layer
	if err := parent.AddChild(node); err != nil {
		return nil, err
	}
	nd := &scenemodel.Drawable{Node: node, Object: name, Parts: parts}
	b.Drawables = append(b.Drawables, nd)
	return func() {
		parent.RemoveChild(node)
		if i := slices.Index(b.Drawables, nd); i >= 0 {
			b.Drawables = slices.Delete(b.Drawables, i, i+1)
		}
	}, nil
}

// boundingSphereMetrics computes the AABB-centered bounding sphere radius and AABB diagonal
// of tris in world space.
func boundingSphereMetrics(tris [][3][3]float64) (radius, diag float64) {
	if len(tris) == 0 {
		return 0, 0
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range t {
			for a := range 3 {
				lo[a] = math.Min(lo[a], p[a])
				hi[a] = math.Max(hi[a], p[a])
			}
		}
	}
	diag = vec3Len(sub3(hi, lo))
	center := [3]float64{
		0.5 * (lo[0] + hi[0]),
		0.5 * (lo[1] + hi[1]),
		0.5 * (lo[2] + hi[2]),
	}
	var maxR2 float64
	for _, t := range tris {
		for _, p := range t {
			d := sub3(p, center)
			if r2 := dot3(d, d); r2 > maxR2 {
				maxR2 = r2
			}
		}
	}
	return math.Sqrt(maxR2), diag
}

// assignLODScreenSizes computes Unreal/Unity screen-height transition thresholds in (0, 1]
// from bounding sphere radius and geometric error tolerance, guaranteed strictly monotonically decreasing.
func assignLODScreenSizes(reports []LODGenLevelReport, radius, pixelTol, refHeight float64) {
	if len(reports) == 0 {
		return
	}
	reports[0].ScreenSize = 1.0
	for i := 1; i < len(reports); i++ {
		// Area-proportional upper bound from triangle ratio so planar meshes with zero
		// geometric error still receive sensible, well-spaced transition thresholds.
		s := math.Sqrt(reports[i].Ratio)
		if s > 0.95 {
			s = 0.95
		}
		if s < 0.01 {
			s = 0.01
		}
		if radius > 0 && reports[i].MaxError > 0 {
			// Projected screen-height fraction at which maxError equals pixelTol pixels:
			//   e_px = (maxError / (2*R)) * screenSize * refHeight <= pixelTol
			//   => screenSize <= (2 * R * pixelTol) / (maxError * refHeight)
			sErr := (2.0 * radius * pixelTol) / (reports[i].MaxError * refHeight)
			if sErr < s {
				s = sErr
			}
		}
		s = roundTo(s, 4)

		prev := reports[i-1].ScreenSize
		if s >= prev {
			s = roundTo(prev*0.75, 4)
			if s >= prev {
				s = prev * 0.5
			}
		}
		if s <= 0 {
			s = prev * 0.5
		}
		reports[i].ScreenSize = s
	}
}

func roundTo(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	pow := math.Pow10(decimals)
	return math.Round(v*pow) / pow
}
