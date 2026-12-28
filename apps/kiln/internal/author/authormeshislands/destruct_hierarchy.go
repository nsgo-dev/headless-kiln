package authormeshislands

import (
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultDestructLevelPieces is the Voronoi piece count of every level below the first when LevelPieces is not given.
	DefaultDestructLevelPieces = 4
	// MaxDestructLevels bounds the hierarchy depth; each level multiplies the chunk count.
	MaxDestructLevels = 4
	// DestructBondStressPerThreshold converts a material preset's BreakThreshold into the stress, in pascals, an automatic bond holds per square metre of shared cut face.
	DestructBondStressPerThreshold = 1e4
	// destructMinBondAreaFrac is the smallest shared cut-face area, as a fraction of the prop's squared diagonal, that makes two chunks neighbours; smaller contacts are slivers along an edge.
	destructMinBondAreaFrac = 1e-5
)

// DestructExportEngines lists the engines BuildDestructibleKit writes import files for.
var DestructExportEngines = []string{"unreal", "unity", "godot", "nsgo"}

// DestructAnchor selects the chunks of the first level that stay static; their descendants inherit it.
type DestructAnchor struct {
	// Spec is the anchor as written: ground, y<h or node=<name>.
	Spec string
	// Ground anchors chunks touching the plane under the prop's lowest point.
	Ground bool
	// Below anchors chunks reaching below this height when HasBelow is set.
	Below    float64
	HasBelow bool
	// Node anchors chunks overlapping the named node of the source model, whose world bounds NodeBounds holds.
	Node       string
	NodeBounds *cadcore.BBox
}

// ParseDestructAnchor parses ground, y<h or node=<name>.
func ParseDestructAnchor(s string) (*DestructAnchor, error) {
	spec := strings.TrimSpace(s)
	switch {
	case spec == "ground":
		return &DestructAnchor{Spec: spec, Ground: true}, nil
	case strings.HasPrefix(spec, "y<"):
		h, err := strconv.ParseFloat(strings.TrimSpace(spec[2:]), 64)
		if err != nil || math.IsNaN(h) || math.IsInf(h, 0) {
			return nil, fmt.Errorf("anchor %q: want y<height in metres", s)
		}
		return &DestructAnchor{Spec: spec, Below: h, HasBelow: true}, nil
	case strings.HasPrefix(spec, "node="):
		name := strings.TrimSpace(spec[5:])
		if name == "" {
			return nil, fmt.Errorf("anchor %q: node= needs a node name", s)
		}
		return &DestructAnchor{Spec: spec, Node: name}, nil
	}
	return nil, fmt.Errorf("anchor %q: want ground, y<height or node=<name>", s)
}

// DestructNeighbour is a chunk of the same level sharing cut-face area with the chunk listing it, and the bond between them.
type DestructNeighbour struct {
	ID           string     `json:"id"`
	Area         float64    `json:"area"`
	Centroid     [3]float64 `json:"centroid"`
	BondStrength float64    `json:"bondStrength"`
}

// DestructExportFile is one engine import file of a kit.
type DestructExportFile struct {
	Name string
	Data []byte
}

func (o DestructKitOptions) hierarchical() bool {
	return o.Levels > 0 || len(o.LevelPieces) > 0 || o.Anchor != nil || o.Connectivity || o.BondStrength != 0 || len(o.DamageThresholds) > 0 || len(o.Exports) > 0
}

type destructLooks struct {
	name           string
	preset         DestructMaterialPreset
	outerMat       scenemodel.Material
	innerMat       scenemodel.Material
	innerColor     color.RGBA
	innerRoughness float64
}

// destructPiece is one chunk of the hierarchy; pieces are ordered level by level, children after their parent and in parent order.
type destructPiece struct {
	shard    cadcore.FractureShard
	name     string
	level    int
	parent   int
	children []int
	nodePos  cadcore.Vec3
	expDir   cadcore.Vec3
	anchored bool
	cut      []destructCutTri
	nbrs     []DestructNeighbour
}

func destructLevelPieces(opts DestructKitOptions) ([]int, error) {
	levels := opts.Levels
	if levels == 0 {
		levels = max(len(opts.LevelPieces), 1)
	}
	if levels < 1 || levels > MaxDestructLevels {
		return nil, fmt.Errorf("destruct: levels must be in [1, %d], got %d", MaxDestructLevels, levels)
	}
	if len(opts.LevelPieces) > 0 {
		if len(opts.LevelPieces) != levels {
			return nil, fmt.Errorf("destruct: %d level piece counts for %d levels", len(opts.LevelPieces), levels)
		}
		for i, n := range opts.LevelPieces {
			if n < 1 {
				return nil, fmt.Errorf("destruct: level %d pieces must be >= 1, got %d", i+1, n)
			}
		}
		return slices.Clone(opts.LevelPieces), nil
	}
	out := make([]int, levels)
	out[0] = opts.Chunks
	for i := 1; i < levels; i++ {
		out[i] = DefaultDestructLevelPieces
	}
	return out, nil
}

// destructLevelSeed derives the Voronoi seed of the fracture of one parent chunk, so each chunk breaks differently and the whole hierarchy stays a function of Seed.
func destructLevelSeed(seed int64, level, parent int) int64 {
	x := uint64(seed) ^ uint64(level)<<48 ^ uint64(parent+1)*0x9e3779b97f4a7c15
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return int64(x)
}

// fractureDestructLevels fractures the prop's solids with cad.FractureSolids, then every chunk of each level again for the next.
func fractureDestructLevels(solids []*cadcore.PolyMesh, opts DestructKitOptions, pieces []int) ([]destructPiece, *cadcore.FractureResult, error) {
	fres, err := cadcore.FractureSolids(solids, cadcore.FractureOptions{
		Pieces:        pieces[0],
		Seed:          opts.Seed,
		Impact:        opts.Impact,
		ImpactBias:    opts.RadialBias,
		Margin:        opts.Margin,
		InnerMaterial: DestructInnerMaterialName,
	})
	if err != nil {
		return nil, nil, err
	}
	out := make([]destructPiece, 0, len(fres.Shards))
	for i, sh := range fres.Shards {
		out = append(out, destructPiece{shard: sh, name: fmt.Sprintf("chunk_%03d", i), level: 1, parent: -1})
	}
	start := 0
	for level := 2; level <= len(pieces); level++ {
		end := len(out)
		for pi := start; pi < end; pi++ {
			parent := out[pi].shard
			src := []*cadcore.PolyMesh{parent.Mesh}
			if parent.Solids != nil {
				src = slices.Clone(parent.Solids)
			}
			for i := range src {
				src[i] = src[i].Clone()
				src[i].Translate(parent.CenterOfMass)
			}
			sub, err := cadcore.FractureSolids(src, cadcore.FractureOptions{
				Pieces:        pieces[level-1],
				Seed:          destructLevelSeed(opts.Seed, level, pi),
				Margin:        opts.Margin,
				InnerMaterial: DestructInnerMaterialName,
			})
			if err != nil {
				return nil, nil, fmt.Errorf("destruct: level %d fracture of %s: %w", level, out[pi].name, err)
			}
			for ci, sh := range sub.Shards {
				out[pi].children = append(out[pi].children, len(out))
				out = append(out, destructPiece{shard: sh, name: fmt.Sprintf("%s_%03d", out[pi].name, ci), level: level, parent: pi})
			}
		}
		start = end
	}
	return out, fres, nil
}

func buildDestructHierarchy(solids []*cadcore.PolyMesh, opts DestructKitOptions, looks destructLooks) (*DestructKitResult, error) {
	pieces, err := destructLevelPieces(opts)
	if err != nil {
		return nil, err
	}
	levels := len(pieces)
	if len(opts.DamageThresholds) > 0 && len(opts.DamageThresholds) != levels {
		return nil, fmt.Errorf("destruct: %d damage thresholds for %d levels", len(opts.DamageThresholds), levels)
	}
	for _, d := range opts.DamageThresholds {
		if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 {
			return nil, fmt.Errorf("destruct: damage thresholds must be >= 0, got %v", d)
		}
	}
	if math.IsNaN(opts.BondStrength) || math.IsInf(opts.BondStrength, 0) || opts.BondStrength < 0 {
		return nil, fmt.Errorf("destruct: bond strength must be >= 0, got %v", opts.BondStrength)
	}
	for _, e := range opts.Exports {
		if !slices.Contains(DestructExportEngines, e) {
			return nil, fmt.Errorf("destruct: unknown export %q (want one of %s)", e, strings.Join(DestructExportEngines, ", "))
		}
	}
	if a := opts.Anchor; a != nil && a.Node != "" && a.NodeBounds == nil {
		return nil, fmt.Errorf("destruct: anchor node %q has no bounds", a.Node)
	}

	ps, fres, err := fractureDestructLevels(solids, opts, pieces)
	if err != nil {
		return nil, err
	}

	m := joinSolids(solids)
	intactBounds := fres.InputBounds
	intactCOM := destructPolyMeshCOM(m, intactBounds.Center())
	uvOrigin := intactBounds.Center()
	propDiag := intactBounds.Size().Len()
	if propDiag < 1e-6 {
		propDiag = 1.0
	}
	uvScale := 1.0 / propDiag

	intactScene := buildIntactDestructScene(looks.name, m, looks.outerMat, uvOrigin, uvScale)
	intactGLB, err := sceneexportglb.EncodeGLBFull(intactScene.Built, nil)
	if err != nil {
		return nil, fmt.Errorf("destruct: encode intact.glb: %w", err)
	}

	explosionOrigin := intactCOM
	if opts.Impact != nil {
		explosionOrigin = *opts.Impact
	}
	for i := range ps {
		p := &ps[i]
		com := p.shard.CenterOfMass
		origin, base, spread := explosionOrigin, com, opts.ExplodePreview
		if p.parent >= 0 {
			par := &ps[p.parent]
			origin = par.shard.CenterOfMass
			base = par.nodePos.Add(com.Sub(origin))
			spread = opts.ExplodePreview * math.Pow(0.5, float64(p.level-1))
		}
		dir := com.Sub(origin)
		if dir.LenSq() < 1e-18 {
			dir = destructFallbackDir(i)
		} else {
			dir = dir.Norm()
		}
		p.expDir = dir
		p.nodePos = base
		if spread > 0 {
			p.nodePos = base.Add(dir.Scale(spread))
		}
	}

	anchorDestructPieces(ps, opts.Anchor, intactBounds, propDiag)

	connectivity := opts.Connectivity || len(opts.Exports) > 0
	bondStress := 0.0
	if connectivity {
		if opts.BondStrength == 0 {
			bondStress = looks.preset.BreakThreshold * DestructBondStressPerThreshold
		}
		connectDestructPieces(ps, propDiag, bondStress, opts.BondStrength)
	}

	counts := make([]int, levels)
	chunks := make([]DestructChunkRecord, 0, len(ps))
	allWatertight := true
	for i := range ps {
		p := &ps[i]
		sh := p.shard
		counts[p.level-1]++
		if !sh.Watertight {
			allWatertight = false
		}
		massKg := sh.Volume * looks.preset.DensityKgM3
		localBounds := sh.Mesh.Bounds()
		inertia := computeBoxInertiaDiag(massKg, localBounds)
		anchored := p.anchored
		rec := DestructChunkRecord{
			Name:            p.name,
			Volume:          authormeshchest.Sig6(sh.Volume),
			MassKg:          authormeshchest.Sig6(massKg),
			CenterOfMass:    Vec3Arr6(sh.CenterOfMass),
			NodePosition:    Vec3Arr6(p.nodePos),
			AABBMin:         Vec3Arr6(localBounds.Min.Add(sh.CenterOfMass)),
			AABBMax:         Vec3Arr6(localBounds.Max.Add(sh.CenterOfMass)),
			InertiaDiag:     [3]float64{authormeshchest.Sig6(inertia[0]), authormeshchest.Sig6(inertia[1]), authormeshchest.Sig6(inertia[2])},
			ExplosionDir:    Vec3Arr6(p.expDir),
			DebrisVFXAnchor: Vec3Arr6(computeDebrisVFXAnchor(sh.Mesh, sh.CenterOfMass, DestructInnerMaterialName)),
			Triangles:       sh.Triangles,
			Vertices:        sh.Vertices,
			Watertight:      sh.Watertight,
			Level:           p.level,
			Anchored:        &anchored,
			Neighbours:      p.nbrs,
		}
		if p.parent >= 0 {
			rec.Parent = ps[p.parent].name
		}
		chunks = append(chunks, rec)
	}

	fracturedScene := buildHierarchyDestructScene(looks, ps, false, uvOrigin, uvScale)
	fracturedGLB, err := sceneexportglb.EncodeGLBFull(fracturedScene.Built, nil)
	if err != nil {
		return nil, fmt.Errorf("destruct: encode fractured.glb: %w", err)
	}

	totalMassKg := fres.TotalVolume * looks.preset.DensityKgM3
	var impactArr *[3]float64
	radialBiasOut := 0.0
	if opts.Impact != nil {
		a := Vec3Arr6(*opts.Impact)
		impactArr = &a
		radialBiasOut = authormorph.Round6(opts.RadialBias)
	}
	manifest := DestructManifest{
		Version:                DestructManifestVersion,
		Name:                   looks.name,
		IntactFile:             "intact." + opts.meshExt(),
		FracturedFile:          "fractured." + opts.meshExt(),
		MaterialPreset:         looks.preset,
		ChunkCount:             len(chunks),
		TotalVolume:            authormeshchest.Sig6(fres.TotalVolume),
		TotalMassKg:            authormeshchest.Sig6(totalMassKg),
		RecommendedSwapImpulse: authormeshchest.Sig6(looks.preset.BreakThreshold * math.Sqrt(max(totalMassKg, 0.01))),
		ImpactPoint:            impactArr,
		RadialBias:             radialBiasOut,
		ExplodePreview:         authormorph.Round6(opts.ExplodePreview),
		Seed:                   opts.Seed,
		InnerColor:             fmt.Sprintf("#%02x%02x%02x", looks.innerColor.R, looks.innerColor.G, looks.innerColor.B),
		InnerRoughness:         authormorph.Round6(looks.innerRoughness),
		IntactBoundsMin:        Vec3Arr6(intactBounds.Min),
		IntactBoundsMax:        Vec3Arr6(intactBounds.Max),
		IntactCenterOfMass:     Vec3Arr6(intactCOM),
		Watertight:             allWatertight,
		Chunks:                 chunks,
		Levels:                 levels,
		LevelChunkCounts:       counts,
		BondStressPa:           authormeshchest.Sig6(bondStress),
		BondStrengthFixed:      authormeshchest.Sig6(opts.BondStrength),
		DamageThresholds:       slices.Clone(opts.DamageThresholds),
	}
	if opts.Anchor != nil {
		manifest.Anchor = opts.Anchor.Spec
	}

	exports, err := writeDestructExports(looks, ps, chunks, manifest, opts.Exports, uvOrigin, uvScale)
	if err != nil {
		return nil, err
	}
	for _, f := range exports {
		manifest.ExportFiles = append(manifest.ExportFiles, f.Name)
	}

	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("destruct: marshal manifest: %w", err)
	}
	manifestJSON = append(manifestJSON, '\n')
	return &DestructKitResult{
		IntactGLB:      intactGLB,
		FracturedGLB:   fracturedGLB,
		IntactScene:    intactScene,
		FracturedScene: fracturedScene,
		ManifestJSON:   manifestJSON,
		Manifest:       manifest,
		Exports:        exports,
	}, nil
}

// anchorDestructPieces marks the first-level chunks a matches, then hands the mark down to their descendants.
func anchorDestructPieces(ps []destructPiece, a *DestructAnchor, intact cadcore.BBox, diag float64) {
	if a == nil {
		return
	}
	tol := 1e-4 * diag
	for i := range ps {
		p := &ps[i]
		if p.parent >= 0 {
			p.anchored = ps[p.parent].anchored
			continue
		}
		b := p.shard.Mesh.Bounds()
		lo, hi := b.Min.Add(p.shard.CenterOfMass), b.Max.Add(p.shard.CenterOfMass)
		switch {
		case a.Ground:
			p.anchored = lo.Y <= intact.Min.Y+tol
		case a.HasBelow:
			p.anchored = lo.Y < a.Below
		case a.NodeBounds != nil:
			nb := *a.NodeBounds
			p.anchored = min(hi.X, nb.Max.X)-max(lo.X, nb.Min.X) > tol &&
				min(hi.Y, nb.Max.Y)-max(lo.Y, nb.Min.Y) > tol &&
				min(hi.Z, nb.Max.Z)-max(lo.Z, nb.Min.Z) > tol
		}
	}
}

// destructCutTri is one world-space triangle of a chunk's interior cut faces, with its plane n·p = d.
type destructCutTri struct {
	v      [3]cadcore.Vec3
	n      cadcore.Vec3
	d      float64
	lo, hi cadcore.Vec3
}

func destructCutTriangles(sh cadcore.FractureShard) []destructCutTri {
	inner := cadcore.NewPolyMesh()
	inner.Verts = sh.Mesh.Verts
	for _, f := range sh.Mesh.Faces {
		if f.Material == DestructInnerMaterialName {
			inner.AddFace(f.Verts, f.Tag, f.Smooth)
		}
	}
	var out []destructCutTri
	for _, t := range inner.Triangles() {
		for k := range t {
			t[k] = t[k].Add(sh.CenterOfMass)
		}
		n := t[1].Sub(t[0]).Cross(t[2].Sub(t[0]))
		if n.LenSq() < 1e-30 {
			continue
		}
		n = n.Norm()
		c := destructCutTri{v: t, n: n, d: n.Dot(t[0]), lo: t[0], hi: t[0]}
		for _, p := range t[1:] {
			c.lo = cadcore.Vec3{X: min(c.lo.X, p.X), Y: min(c.lo.Y, p.Y), Z: min(c.lo.Z, p.Z)}
			c.hi = cadcore.Vec3{X: max(c.hi.X, p.X), Y: max(c.hi.Y, p.Y), Z: max(c.hi.Z, p.Z)}
		}
		out = append(out, c)
	}
	return out
}

// connectDestructPieces finds the chunks of each level that share cut-face area. The Voronoi fracture tags every face it cuts with the inner material, and two chunks touch exactly where such faces of theirs lie on one plane facing each other, so the shared area is the overlap of those opposing triangles; no contact query is needed. Bonds carry stress × area, or fixed when stress is 0.
func connectDestructPieces(ps []destructPiece, diag, stress, fixed float64) {
	tol := 1e-5 * diag
	minArea := destructMinBondAreaFrac * diag * diag
	for i := range ps {
		ps[i].cut = destructCutTriangles(ps[i].shard)
	}
	for i := range ps {
		for j := i + 1; j < len(ps); j++ {
			a, b := &ps[i], &ps[j]
			if a.level != b.level {
				continue
			}
			area, centroid := destructSharedArea(a.cut, b.cut, tol)
			if area <= minArea {
				continue
			}
			strength := fixed
			if stress > 0 {
				strength = stress * area
			}
			c := Vec3Arr6(centroid)
			a.nbrs = append(a.nbrs, DestructNeighbour{ID: b.name, Area: authormeshchest.Sig6(area), Centroid: c, BondStrength: authormeshchest.Sig6(strength)})
			b.nbrs = append(b.nbrs, DestructNeighbour{ID: a.name, Area: authormeshchest.Sig6(area), Centroid: c, BondStrength: authormeshchest.Sig6(strength)})
		}
	}
	for i := range ps {
		ps[i].cut = nil
		slices.SortFunc(ps[i].nbrs, func(x, y DestructNeighbour) int { return strings.Compare(x.ID, y.ID) })
	}
}

func destructSharedArea(as, bs []destructCutTri, tol float64) (float64, cadcore.Vec3) {
	var area float64
	var weighted cadcore.Vec3
	for i := range as {
		a := &as[i]
		for j := range bs {
			b := &bs[j]
			if a.n.Dot(b.n) > -0.9999 || math.Abs(a.d+b.d) > tol {
				continue
			}
			if a.lo.X > b.hi.X+tol || b.lo.X > a.hi.X+tol || a.lo.Y > b.hi.Y+tol || b.lo.Y > a.hi.Y+tol || a.lo.Z > b.hi.Z+tol || b.lo.Z > a.hi.Z+tol {
				continue
			}
			ar, c := destructTriOverlap(a, b)
			if ar > 0 {
				area += ar
				weighted = weighted.Add(c.Scale(ar))
			}
		}
	}
	if area <= 0 {
		return 0, cadcore.Vec3{}
	}
	return area, weighted.Scale(1 / area)
}

// destructTriOverlap returns the area and centroid of the overlap of two coplanar triangles, clipping a by b in a's plane.
func destructTriOverlap(a, b *destructCutTri) (float64, cadcore.Vec3) {
	u, v := planarUVBasis(a.n)
	o := a.v[0]
	to2 := func(p cadcore.Vec3) [2]float64 { d := p.Sub(o); return [2]float64{d.Dot(u), d.Dot(v)} }
	subject := [][2]float64{to2(a.v[0]), to2(a.v[1]), to2(a.v[2])}
	clip := [][2]float64{to2(b.v[0]), to2(b.v[1]), to2(b.v[2])}
	if polyArea2(subject) < 0 {
		slices.Reverse(subject)
	}
	if polyArea2(clip) < 0 {
		slices.Reverse(clip)
	}
	poly := subject
	for k := range clip {
		if len(poly) == 0 {
			break
		}
		e0, e1 := clip[k], clip[(k+1)%len(clip)]
		side := func(p [2]float64) float64 {
			return (e1[0]-e0[0])*(p[1]-e0[1]) - (e1[1]-e0[1])*(p[0]-e0[0])
		}
		var next [][2]float64
		for i := range poly {
			p, q := poly[i], poly[(i+1)%len(poly)]
			sp, sq := side(p), side(q)
			if sp >= 0 {
				next = append(next, p)
			}
			if (sp >= 0) != (sq >= 0) {
				t := sp / (sp - sq)
				next = append(next, [2]float64{p[0] + t*(q[0]-p[0]), p[1] + t*(q[1]-p[1])})
			}
		}
		poly = next
	}
	if len(poly) < 3 {
		return 0, cadcore.Vec3{}
	}
	a2 := polyArea2(poly)
	if a2 <= 0 {
		return 0, cadcore.Vec3{}
	}
	var cx, cy float64
	for i := range poly {
		p, q := poly[i], poly[(i+1)%len(poly)]
		cr := p[0]*q[1] - q[0]*p[1]
		cx += (p[0] + q[0]) * cr
		cy += (p[1] + q[1]) * cr
	}
	cx /= 3 * a2
	cy /= 3 * a2
	return a2 / 2, o.Add(u.Scale(cx)).Add(v.Scale(cy))
}

// polyArea2 returns twice the signed area of a 2D polygon, positive when counter-clockwise.
func polyArea2(p [][2]float64) float64 {
	var s float64
	for i := range p {
		q := p[(i+1)%len(p)]
		s += p[i][0]*q[1] - q[0]*p[i][1]
	}
	return s
}

// buildHierarchyDestructScene lays the chunks out as nodes under one root named after the prop: each chunk under its parent, and only the deepest level drawing, so a parent draws as its children. rest places every chunk at its center of mass; otherwise the exploded node positions are used.
func buildHierarchyDestructScene(looks destructLooks, ps []destructPiece, rest bool, uvOrigin cadcore.Vec3, uvScale float64) *sceneclothedit1.Scene {
	const (
		outerMatID uint32 = 1
		innerMatID uint32 = 2
	)
	main := scene3d.NewNode("main")
	root := scene3d.NewNode(looks.name)
	_ = main.AddChild(root)
	objects := map[string]*scene3d.Node{looks.name: root}
	nodes := make([]*scene3d.Node, len(ps))
	var drawables []*scenemodel.Drawable
	matNames := map[uint32]string{}
	var meshID uint32
	pos := func(i int) cadcore.Vec3 {
		if rest {
			return ps[i].shard.CenterOfMass
		}
		return ps[i].nodePos
	}
	for i := range ps {
		p := &ps[i]
		n := scene3d.NewNode(p.name)
		local := pos(i)
		parent := root
		if p.parent >= 0 {
			local = local.Sub(pos(p.parent))
			parent = nodes[p.parent]
		}
		n.SetPosition(math3d.Vec3{X: float32(local.X), Y: float32(local.Y), Z: float32(local.Z)})
		_ = parent.AddChild(n)
		nodes[i] = n
		objects[p.name] = n
		if len(p.children) > 0 {
			continue
		}
		d := &scenemodel.Drawable{Node: n, Object: p.name}
		for _, tp := range TriangulateWithPlanarUVs(p.shard.Mesh, p.shard.CenterOfMass, uvOrigin, uvScale, DestructOuterMaterialName) {
			meshID++
			mat, matID := looks.outerMat, outerMatID
			if tp.Material == DestructInnerMaterialName {
				mat, matID = looks.innerMat, innerMatID
				matNames[innerMatID] = DestructInnerMaterialName
			} else {
				matNames[outerMatID] = DestructOuterMaterialName
			}
			d.Parts = append(d.Parts, scenemodel.Part{Mesh: tp.Mesh, MeshID: meshID, Material: mat, MaterialID: matID})
		}
		drawables = append(drawables, d)
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": main},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(meshID),
		Materials: len(matNames),
	}
	scenelod.NameMaterials(b, matNames)
	return &sceneclothedit1.Scene{Path: looks.name + "-fractured.glb", Built: b, MaterialNames: matNames}
}

// destructNodeBounds returns the world bounds of the triangles drawn by every node named name, and their descendants, in the model at path.
func destructNodeBounds(path, name string) (cadcore.BBox, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return cadcore.BBox{}, err
	}
	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	if err != nil {
		return cadcore.BBox{}, err
	}
	lo := cadcore.Vec3{X: math.Inf(1), Y: math.Inf(1), Z: math.Inf(1)}
	hi := lo.Neg()
	found := false
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		under := false
		for n := d.Node; n != nil; n = n.Parent() {
			if n.Name == name {
				under = true
				break
			}
		}
		if !under {
			continue
		}
		w := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, v := range p.Mesh.Positions {
				q := w.TransformPoint(v)
				found = true
				lo = cadcore.Vec3{X: min(lo.X, float64(q.X)), Y: min(lo.Y, float64(q.Y)), Z: min(lo.Z, float64(q.Z))}
				hi = cadcore.Vec3{X: max(hi.X, float64(q.X)), Y: max(hi.Y, float64(q.Y)), Z: max(hi.Z, float64(q.Z))}
			}
		}
	}
	if !found {
		return cadcore.BBox{}, fmt.Errorf("destruct: anchor node %q draws nothing in %s", name, path)
	}
	return cadcore.BBox{Min: lo, Max: hi}, nil
}
