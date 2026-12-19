package sceneperf

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshvisible"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// HLODGroup is the group of every proxy object kiln hlod adds to a scene, by which a later run finds and replaces them.
const HLODGroup = "kiln-hlod"

// HLODMode chooses how kiln hlod builds a cell's proxy.
type HLODMode string

const (
	// HLODMerge joins the cell's objects, decimates them to the triangle budget and rebakes their materials into one atlas.
	HLODMerge HLODMode = "merge"
	// HLODRemesh voxel-remeshes the cell's objects as one surface, unwraps it and bakes colour and normals from them.
	HLODRemesh HLODMode = "remesh"
)

// hlodRemeshResolution is the voxel count along the longest side of a cell's objects in remesh mode.
const hlodRemeshResolution = 256

// hlodDefaultFOV is the vertical field of view, in degrees, NSGo Game gives a perspective camera without one.
const hlodDefaultFOV = 60

// HLODOptions configures BuildHLOD.
type HLODOptions struct {
	// CellSize is the edge, in metres, of the XZ grid cells level 1 clusters by; level 2 clusters 2x2 of them.
	CellSize float64
	// Levels is 1, or 2 to cluster the level 1 proxies again.
	Levels int
	Mode   HLODMode
	// TexSize is the width and height of each proxy's textures, a power of two from 64.
	TexSize int
	// Screen is the fraction of the screen height below which a proxy replaces what it stands for.
	Screen float64
	// MaxTris caps each proxy's triangles; 0 keeps merge mode's joined triangles and remesh mode's extraction.
	MaxTris int
	// Visible, when set, removes from each proxy the triangles none of its viewpoints sees: from the cell's objects before merge mode joins and decimates them, so the budget goes to what is seen, and from the remeshed surface in remesh mode, whose voxels need the closed source.
	Visible *scenemeshvisible.Options
}

// HLODProxyReport describes one proxy.
type HLODProxyReport struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	// Cell is the proxy's XZ cell, in level 1 cells for level 1 and in 2x2 blocks of them for level 2.
	Cell []int  `json:"cell"`
	File string `json:"file,omitempty"`
	// SourceObjects are the scene objects the proxy replaces: props for level 1, level 1 proxies for level 2.
	SourceObjects   []string        `json:"sourceObjects"`
	SourceTriangles int             `json:"sourceTriangles"`
	SourceMaterials int             `json:"sourceMaterials"`
	Triangles       int             `json:"triangles"`
	Materials       int             `json:"materials"`
	Textures        int             `json:"textures"`
	TextureSize     int             `json:"textureSize"`
	Bounds          *scenecore4.Box `json:"bounds"`
	// Begin is the camera distance from the proxy's centre beyond which it draws, fading in over BeginMargin.
	Begin       float64 `json:"begin"`
	BeginMargin float64 `json:"beginMargin"`
	// End is, for a level 1 proxy under a level 2 one, the distance beyond which it fades out; 0 draws it however far.
	End float64 `json:"end,omitempty"`
	// Visible reports what HLODOptions.Visible removed.
	Visible *scenemeshvisible.Report `json:"visible,omitempty"`
}

// HLODProxy is one proxy: its report and its world-space model.
type HLODProxy struct {
	Report HLODProxyReport
	Built  *scenemodel.Built
	Range  sceneformat.VisibilityRangeDoc
}

// HLODSkip names an object that draws but stays out of the HLODs, and why.
type HLODSkip struct {
	Object string `json:"object"`
	Reason string `json:"reason"`
}

// HLODResult is what BuildHLOD built.
type HLODResult struct {
	// Proxies are the level 1 proxies by cell, then the level 2 ones.
	Proxies []HLODProxy
	// Ranges holds the visibility range each replaced object takes, so it gives way to its proxy.
	Ranges  map[string]sceneformat.VisibilityRangeDoc
	Skipped []HLODSkip
	// FOV is the vertical field of view, in degrees, the switch distances assume.
	FOV         float64
	Diagnostics []diag.Diagnostic
}

// ParseHLODMode parses a -mode value.
func ParseHLODMode(s string) (HLODMode, error) {
	switch m := HLODMode(strings.ToLower(strings.TrimSpace(s))); m {
	case HLODMerge, HLODRemesh:
		return m, nil
	}
	return "", fmt.Errorf("want merge or remesh, got %q", s)
}

// hlodSource is the world-space geometry of the objects one proxy replaces.
type hlodSource struct {
	built   *scenemodel.Built
	objects []string
	// centers holds, per object, the centres of its parts' world bounds, the points NSGo Game measures each part's camera distance from.
	centers map[string][]math3d.Vec3
	tris    int
	mats    int
}

// hlodCellObject is a static object and the cell its world bounds centre falls in.
type hlodCellObject struct {
	id   string
	cell chunkCell
	ds   []*scenemodel.Drawable
}

// BuildHLOD clusters the static, visible top-level objects of sc by the XZ cell of their world bounds centre, as kiln partition assigns cells, builds one proxy per cell and, with Levels 2, one per 2x2 block of level 1 proxies, and works out the visibility ranges that hand each object over to its proxy. sc is left as it was.
//
// NSGo Game measures each part's camera distance from the centre of its own bounds, and fade "dependencies" fades like "self" with no link between a proxy and what it replaces (https://github.com/nsgo-dev/nsgo-game/issues/4086), so the hand-over is in distances alone: a proxy draws beyond D, where its bounding sphere covers Screen of the screen height, fading in over a tenth of D, and each object it replaces fades out over that band pushed out by R, the farthest any of their parts' centres lies from the proxy's. Wherever the proxy has not begun to draw, every part it replaces is still fully drawn.
func BuildHLOD(sc *sceneclothedit1.Scene, opts HLODOptions) (*HLODResult, error) {
	if sc == nil || sc.Built == nil || sc.Doc == nil {
		return nil, errors.New("hlod: needs a 3D scene")
	}
	switch {
	case !(opts.CellSize > 0) || math.IsInf(opts.CellSize, 0):
		return nil, fmt.Errorf("hlod: cell size must be positive and finite, got %v", opts.CellSize)
	case opts.Levels != 1 && opts.Levels != 2:
		return nil, fmt.Errorf("hlod: levels must be 1 or 2, got %d", opts.Levels)
	case !scenecore5.IsValidBakeSize(opts.TexSize):
		return nil, fmt.Errorf("hlod: texture size must be a power of two between 64 and %d, got %d", scenecore3.MaxTextureSize, opts.TexSize)
	case !(opts.Screen > 0 && opts.Screen < 1):
		return nil, fmt.Errorf("hlod: screen size must be between 0 and 1, got %v", opts.Screen)
	case opts.MaxTris < 0:
		return nil, fmt.Errorf("hlod: max triangles must be at least 0, got %d", opts.MaxTris)
	}
	if _, err := ParseHLODMode(string(opts.Mode)); err != nil {
		return nil, fmt.Errorf("hlod: mode: %w", err)
	}

	res := &HLODResult{Ranges: map[string]sceneformat.VisibilityRangeDoc{}, FOV: hlodFOV(sc.Built)}
	cotHalf := 1 / math.Tan(res.FOV*math.Pi/360)

	objs, skipped := hlodStaticObjects(sc, opts.CellSize)
	res.Skipped = skipped
	cells := map[chunkCell][]hlodCellObject{}
	for _, o := range objs {
		cells[o.cell] = append(cells[o.cell], o)
	}
	keys := sortedCells(cells)

	var level1 []*HLODProxy
	for _, cell := range keys {
		src := hlodSourceFromObjects(cells[cell])
		id := fmt.Sprintf("hlod1_%d_%d", cell.ix, cell.iz)
		p, ds, err := buildHLODProxy(id, src, opts)
		if err != nil {
			return nil, fmt.Errorf("hlod: %s: %w", id, err)
		}
		res.Diagnostics = append(res.Diagnostics, ds...)
		p.Report.Level = 1
		p.Report.Cell = []int{cell.ix, cell.iz}
		hlodHandOver(p, src, cotHalf, opts.Screen, res.Ranges)
		level1 = append(level1, p)
	}

	var level2 []*HLODProxy
	if opts.Levels == 2 && len(level1) > 0 {
		blocks := map[chunkCell][]*HLODProxy{}
		for _, p := range level1 {
			b := chunkCell{ix: floorDiv2(p.Report.Cell[0]), iz: floorDiv2(p.Report.Cell[1])}
			blocks[b] = append(blocks[b], p)
		}
		for _, block := range sortedCells(blocks) {
			children := blocks[block]
			src := hlodSourceFromProxies(children)
			id := fmt.Sprintf("hlod2_%d_%d", block.ix, block.iz)
			p, ds, err := buildHLODProxy(id, src, opts)
			if err != nil {
				return nil, fmt.Errorf("hlod: %s: %w", id, err)
			}
			res.Diagnostics = append(res.Diagnostics, ds...)
			p.Report.Level = 2
			p.Report.Cell = []int{block.ix, block.iz}
			ranges := map[string]sceneformat.VisibilityRangeDoc{}
			hlodHandOver(p, src, cotHalf, opts.Screen, ranges)
			// A level 1 proxy must finish fading in before it starts fading out; a coarse block that would switch sooner switches later instead.
			for _, c := range children {
				r := ranges[c.Report.ID]
				if need := c.Range.Begin + c.Range.BeginMargin; r.End-r.EndMargin < need {
					shift := need - (r.End - r.EndMargin)
					p.Range.Begin += shift
					for k, v := range ranges {
						v.End += shift
						ranges[k] = v
					}
				}
			}
			p.Report.Begin = float64(p.Range.Begin)
			for _, c := range children {
				r := ranges[c.Report.ID]
				c.Range.End, c.Range.EndMargin = r.End, r.EndMargin
				c.Report.End = float64(r.End)
			}
			level2 = append(level2, p)
		}
	}

	for _, p := range append(level1, level2...) {
		res.Proxies = append(res.Proxies, *p)
	}
	return res, nil
}

// hlodFOV returns the vertical field of view, in degrees, of the first perspective camera of b that sets one, else NSGo Game's default.
func hlodFOV(b *scenemodel.Built) float64 {
	for _, c := range b.Cameras {
		if c == nil || c.Doc.Projection == sceneformat.ProjectionOrthographic || c.Doc.FOV == nil {
			continue
		}
		if f := float64(*c.Doc.FOV); f > 0 && f < 180 {
			return f
		}
	}
	return hlodDefaultFOV
}

// hlodHandOver sets p's visibility range from its bounds and adds to ranges the range each object of src takes: p draws from D, where its bounding sphere covers screen of the screen height, fading in over D/10, and each object fades out over the same band pushed out by the farthest of their part centres from p's centre.
func hlodHandOver(p *HLODProxy, src *hlodSource, cotHalf, screen float64, ranges map[string]sceneformat.VisibilityRangeDoc) {
	bounds := proxyBounds(p.Built)
	center := bounds.Center()
	radius := float64(bounds.HalfExtents().Len())
	d := radius * cotHalf / screen
	margin := d / 10
	reach := 0.0
	for _, id := range src.objects {
		for _, c := range src.centers[id] {
			reach = max(reach, float64(c.Sub(center).Len()))
		}
	}
	p.Range = sceneformat.VisibilityRangeDoc{Begin: float32(d), BeginMargin: float32(margin), Fade: sceneformat.VisibilityFadeDependencies}
	p.Report.Begin, p.Report.BeginMargin = float64(p.Range.Begin), float64(p.Range.BeginMargin)
	end := float32(d + margin + reach)
	for _, id := range src.objects {
		ranges[id] = sceneformat.VisibilityRangeDoc{End: end, EndMargin: float32(margin), Fade: sceneformat.VisibilityFadeDependencies}
	}
}

// proxyBounds returns the bounds of b's vertices, which are in world space.
func proxyBounds(b *scenemodel.Built) math3d.AABB {
	box := math3d.AABBEmpty()
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			box = box.Union(d.Parts[pi].Mesh.Bounds())
		}
	}
	return box
}

// hlodStaticObjects returns the top-level objects of sc that can stand in a proxy, in document order with their cells, and the drawing objects that cannot with why. Previous proxies are left out, and a visibility range with fade dependencies, which only a previous run's hand-over writes, does not count as the object's own.
func hlodStaticObjects(sc *sceneclothedit1.Scene, cellSize float64) ([]hlodCellObject, []HLODSkip) {
	byObject := map[string][]*scenemodel.Drawable{}
	for _, d := range sc.Built.Drawables {
		if d != nil && d.Node != nil {
			byObject[d.Object] = append(byObject[d.Object], d)
		}
	}
	declared := map[string]bool{}
	raw := sc.Src
	if raw == nil {
		raw = sc.Doc
	}
	for _, l := range raw.Layers {
		for _, o := range l.Objects {
			declared[o.ID] = true
		}
	}
	anim := scenelod.AnimatedNodes(sc.Built)
	var (
		out     []hlodCellObject
		skipped []HLODSkip
	)
	for _, l := range sc.Doc.Layers {
		for i := range l.Objects {
			o := &l.Objects[i]
			if slices.Contains(o.Groups, HLODGroup) {
				continue
			}
			ds := byObject[o.ID]
			if len(ds) == 0 {
				continue
			}
			reason := hlodSkipReason(o, ds, anim)
			if reason == "" && !declared[o.ID] {
				reason = "not declared in the scene file"
			}
			if reason != "" {
				skipped = append(skipped, HLODSkip{Object: o.ID, Reason: reason})
				continue
			}
			box := math3d.AABBEmpty()
			for _, d := range ds {
				w := d.Node.WorldMatrix()
				for pi := range d.Parts {
					if scenecore2.TriangleCount(d.Parts[pi].Mesh) > 0 {
						box = box.Union(d.Parts[pi].Mesh.Bounds().Transform(w))
					}
				}
			}
			if box.Empty() {
				continue
			}
			c := box.Center()
			out = append(out, hlodCellObject{id: o.ID, cell: partitionCell(float64(c.X), float64(c.Y), float64(c.Z), cellSize, PartitionMode2D), ds: ds})
		}
	}
	return out, skipped
}

// hlodStaticComponents are the components an object can carry and still never move or change how it draws.
var hlodStaticComponents = []string{
	sceneformat.Collider3DComponentName, sceneformat.Trigger3DComponentName, sceneformat.CoverPointComponentName,
	sceneformat.NavLinkComponentName, sceneformat.SmartObjectComponentName, sceneformat.SoundComponentName,
}

// hlodSkipReason says why object o, drawn by ds, cannot stand in a proxy, or returns "".
func hlodSkipReason(o *sceneformat.ObjectDoc, ds []*scenemodel.Drawable, anim map[*scene3d.Node]bool) string {
	switch {
	case o.Visible != nil && !*o.Visible:
		return "hidden"
	case len(o.Children) > 0:
		return "has child objects"
	case o.Skin != nil:
		return "skinned"
	case o.Fur != nil:
		return "has fur"
	case o.VisibilityRange != nil && o.VisibilityRange.Fade != sceneformat.VisibilityFadeDependencies:
		return "has a visibility range of its own"
	}
	names := make([]string, 0, len(o.Components))
	for name := range o.Components {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == sceneformat.Body3DComponentName {
			kind := "dynamic"
			if m, ok := o.Components[name].(map[string]any); ok {
				if k, ok := m["kind"].(string); ok && k != "" {
					kind = k
				}
			}
			if kind != "static" {
				return "dynamic: a " + kind + " body3d"
			}
			continue
		}
		if !slices.Contains(hlodStaticComponents, name) {
			return "dynamic: component " + name
		}
	}
	for _, d := range ds {
		switch {
		case !scenecore4.NodeChainVisible(d.Node):
			return "hidden"
		case d.Skin != nil:
			return "skinned"
		case d.MorphTargetNames() != nil:
			return "has morph targets"
		case scenelod.HasAnimatedAncestor(d.Node, anim):
			return "animated"
		}
	}
	return ""
}

// hlodSourceFromObjects copies the parts of objs into world space on one drawable, each material numbered once however many objects use it.
func hlodSourceFromObjects(objs []hlodCellObject) *hlodSource {
	src := newHLODSource()
	mats := &hlodMaterials{texCache: map[*scenemodel.Texture][32]byte{}}
	for _, o := range objs {
		src.objects = append(src.objects, o.id)
		for _, d := range o.ds {
			w := d.Node.WorldMatrix()
			for pi := range d.Parts {
				p := d.Parts[pi]
				if scenecore2.TriangleCount(p.Mesh) == 0 {
					continue
				}
				src.centers[o.id] = append(src.centers[o.id], p.Mesh.Bounds().Transform(w).Center())
				p.Mesh = scenecore2.CloneMesh(p.Mesh)
				p = scenelod.TransformPart(p, w)
				src.Add(p, mats.Id(p.Material))
			}
		}
	}
	src.mats = len(mats.slots)
	return src
}

// hlodSourceFromProxies copies the parts of the level 1 proxies ps, already in world space, onto one drawable, each proxy's atlas its own material.
func hlodSourceFromProxies(ps []*HLODProxy) *hlodSource {
	src := newHLODSource()
	mats := &hlodMaterials{texCache: map[*scenemodel.Texture][32]byte{}}
	for _, px := range ps {
		id := px.Report.ID
		src.objects = append(src.objects, id)
		for _, d := range px.Built.Drawables {
			for pi := range d.Parts {
				p := d.Parts[pi]
				src.centers[id] = append(src.centers[id], p.Mesh.Bounds().Center())
				p.Mesh = scenecore2.CloneMesh(p.Mesh)
				src.Add(p, mats.Id(p.Material))
			}
		}
	}
	src.mats = len(mats.slots)
	return src
}

func newHLODSource() *hlodSource {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("source")
	_ = root.AddChild(n)
	return &hlodSource{
		built: &scenemodel.Built{
			Layers:    map[string]*scene3d.Node{"main": root},
			Objects:   map[string]*scene3d.Node{"source": n},
			Drawables: []*scenemodel.Drawable{{Node: n, Object: "source"}},
		},
		centers: map[string][]math3d.Vec3{},
	}
}

// add appends part p, drawn with material matID, to the source's drawable.
func (s *hlodSource) Add(p scenemodel.Part, matID uint32) {
	d := s.built.Drawables[0]
	p.Skin, p.LODs, p.Lightmap = nil, nil, nil
	p.MaterialID = matID
	p.MeshID = uint32(len(d.Parts) + 1)
	d.Parts = append(d.Parts, p)
	s.tris += scenecore2.TriangleCount(p.Mesh)
	s.built.Meshes = len(d.Parts)
}

// hlodMaterials numbers materials from 1, giving equal ones one number.
type hlodMaterials struct {
	slots    []scenemodel.Material
	texCache map[*scenemodel.Texture][32]byte
}

func (m *hlodMaterials) Id(mat scenemodel.Material) uint32 {
	for i := range m.slots {
		if m.slots[i].Name == mat.Name && scenelod.MaterialsApproxEqual(m.slots[i], mat, 0, m.texCache) {
			return uint32(i + 1)
		}
	}
	m.slots = append(m.slots, mat)
	return uint32(len(m.slots))
}

// buildHLODProxy builds the proxy of src in opts.Mode. In merge mode the parts sharing a material join, the whole decimates to opts.MaxTris as one mesh and kiln atlas -mode rebake bakes its materials into one; in remesh mode RemeshBuilt rebuilds src as one surface at opts.MaxTris, which is unwrapped and baked from src with BakeMaps.
func buildHLODProxy(id string, src *hlodSource, opts HLODOptions) (*HLODProxy, []diag.Diagnostic, error) {
	var (
		b   *scenemodel.Built
		ds  []diag.Diagnostic
		vis *scenemeshvisible.Report
		err error
	)
	srcTris := src.tris
	if opts.Mode == HLODRemesh {
		b, ds, err = remeshHLODProxy(id, src, opts)
		if err == nil && opts.Visible != nil {
			vis, err = cullUnseen(b, opts.Visible)
		}
	} else {
		if opts.Visible != nil {
			if vis, err = cullUnseen(src.built, opts.Visible); err != nil {
				return nil, nil, err
			}
			src.tris = vis.KeptTriangles
		}
		b, ds, err = mergeHLODProxy(id, src, opts)
	}
	if err != nil {
		return nil, nil, err
	}
	// The proxy draws as one object named after it.
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(id)
	_ = root.AddChild(n)
	var parts []scenemodel.Part
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && scenecore4.NodeChainVisible(d.Node) {
			parts = append(parts, d.Parts...)
		}
	}
	out := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{id: n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: id, Parts: parts}},
	}
	mats := map[uint32]bool{}
	texs := map[*scenemodel.Texture]bool{}
	tris := 0
	for pi := range parts {
		parts[pi].MeshID = uint32(pi + 1)
		mats[parts[pi].MaterialID] = true
		tris += scenecore2.TriangleCount(parts[pi].Mesh)
		m := &parts[pi].Material
		for _, t := range []*scenemodel.Texture{m.BaseColorTexture, m.MetallicRoughnessTexture, m.RoughnessTexture, m.NormalTexture, m.OcclusionTexture, m.EmissiveTexture, m.TransmissionTexture} {
			if scenelod.HasTextureImage(t) {
				texs[t] = true
			}
		}
	}
	out.Meshes, out.Materials = len(parts), len(mats)
	bounds := proxyBounds(out)
	n.SetLocalBounds(bounds)
	return &HLODProxy{
		Built: out,
		Report: HLODProxyReport{
			ID:              id,
			SourceObjects:   slices.Clone(src.objects),
			SourceTriangles: srcTris,
			SourceMaterials: src.mats,
			Triangles:       tris,
			Materials:       len(mats),
			Textures:        len(texs),
			TextureSize:     opts.TexSize,
			Bounds:          scenescatter.InternalBox(bounds),
			Visible:         vis,
		},
	}, ds, nil
}

// cullUnseen removes from b, in world space, the triangles none of o's viewpoints sees.
func cullUnseen(b *scenemodel.Built, o *scenemeshvisible.Options) (*scenemeshvisible.Report, error) {
	rep, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{Cleanup: scenemesh.CleanupOptions{Visible: o}})
	if err != nil {
		return nil, err
	}
	return rep.Cleanup.Visible, nil
}

// mergeHLODProxy joins src's parts and bakes their materials into one atlas with kiln atlas -mode rebake. Within opts.MaxTris the parts sharing a material join and the atlas is baked onto them; over it, they join as one surface of positions alone, without the UV seams, hard edges and material borders that would hold the decimation back, which decimates to the budget and takes normals smoothed within hlodSmoothAngle, and the atlas is baked onto it from the parts as far as the decimation moved the surface.
func mergeHLODProxy(id string, src *hlodSource, opts HLODOptions) (*scenemodel.Built, []diag.Diagnostic, error) {
	atlas := scenelod.MaterialAtlasOptions{Size: opts.TexSize, Margin: hlodMargin(opts.TexSize), Mode: scenelod.MaterialAtlasRebake, JoinParts: true}
	b := src.built
	if opts.MaxTris > 0 && src.tris > opts.MaxTris {
		b = sceneclothedit2.WrapSculptAsScene(id, []scenemodel.Part{bareSurface(src.built)}).Built
		if _, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{TargetTriangles: opts.MaxTris}); err != nil {
			return nil, nil, err
		}
		autoSmoothNormals(&b.Drawables[0].Parts[0].Mesh)
		atlas.RebakeSource, atlas.RebakeReach = src.built, surfaceGap(src.built, b)
	} else {
		scenelod.JoinPartsByMaterial(b)
	}
	at, err := BuildMaterialAtlas(b, atlas)
	if err != nil {
		return nil, nil, err
	}
	return b, at.Diagnostics, nil
}

// bareSurface joins the visible parts of b, whose vertices are in world space, into one part of positions alone, welding the vertices that share a position, which UV seams and hard edges had kept apart, so the decimation can move them together.
func bareSurface(b *scenemodel.Built) scenemodel.Part {
	type key [3]int64
	q := func(v float32) int64 { return int64(math.Round(float64(v) / 1e-5)) }
	weld := map[key]uint32{}
	var m render3d.Mesh
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			remap := make([]uint32, len(p.Mesh.Positions))
			for i, v := range p.Mesh.Positions {
				k := key{q(v.X), q(v.Y), q(v.Z)}
				at, ok := weld[k]
				if !ok {
					at = uint32(len(m.Positions))
					weld[k] = at
					m.Positions = append(m.Positions, v)
				}
				remap[i] = at
			}
			idx := p.Mesh.Indices
			if len(idx) == 0 {
				idx = make([]uint32, len(p.Mesh.Positions))
				for i := range idx {
					idx[i] = uint32(i)
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				a, b, c := remap[idx[t]], remap[idx[t+1]], remap[idx[t+2]]
				if a != b && b != c && a != c {
					m.Indices = append(m.Indices, a, b, c)
				}
			}
		}
	}
	return scenemodel.Part{Mesh: m, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1}}
}

// hlodSmoothAngle is the angle, in degrees, between two faces of a decimated proxy above which their shared edge shades hard.
const hlodSmoothAngle = 40

// autoSmoothNormals gives m, which has positions and indices alone, a normal per triangle corner averaged over the triangles around its vertex within hlodSmoothAngle of the corner's own, splitting the vertex where those normals differ.
func autoSmoothNormals(m *render3d.Mesh) {
	nt := len(m.Indices) / 3
	face := make([]math3d.Vec3, nt)
	around := make([][]int, len(m.Positions))
	for t := range nt {
		a, b, c := m.Positions[m.Indices[3*t]], m.Positions[m.Indices[3*t+1]], m.Positions[m.Indices[3*t+2]]
		face[t] = b.Sub(a).Cross(c.Sub(a)) // area-weighted
		for k := range 3 {
			v := m.Indices[3*t+k]
			around[v] = append(around[v], t)
		}
	}
	cosMax := float32(math.Cos(hlodSmoothAngle * math.Pi / 180))
	type corner struct {
		v uint32
		n [3]int64
	}
	seen := map[corner]uint32{}
	var out render3d.Mesh
	out.Indices = make([]uint32, len(m.Indices))
	for t := range nt {
		ft := face[t].Norm()
		for k := range 3 {
			v := m.Indices[3*t+k]
			var sum math3d.Vec3
			for _, o := range around[v] {
				if face[o].Norm().Dot(ft) >= cosMax {
					sum = sum.Add(face[o])
				}
			}
			n := ft
			if sum.LenSq() > 1e-24 {
				n = sum.Norm()
			}
			key := corner{v, [3]int64{int64(math.Round(float64(n.X) * 1e4)), int64(math.Round(float64(n.Y) * 1e4)), int64(math.Round(float64(n.Z) * 1e4))}}
			at, ok := seen[key]
			if !ok {
				at = uint32(len(out.Positions))
				seen[key] = at
				out.Positions = append(out.Positions, m.Positions[v])
				out.Normals = append(out.Normals, n)
			}
			out.Indices[3*t+k] = at
		}
	}
	*m = out
}

// surfaceGap returns how far a ray must reach from b's surface to find a's, where b was decimated from a: a quarter more than the farthest any vertex or triangle centre of either lies from the other surface, and at least a thousandth of a's diagonal.
func surfaceGap(a, b *scenemodel.Built) float64 {
	ta, lo, hi, _, _, _ := scenemesh.CollectRemeshSource(a)
	tb, _, _, _, _, _ := scenemesh.CollectRemeshSource(b)
	gap := 0.0
	for _, pair := range [2][2][][3][3]float64{{ta, tb}, {tb, ta}} {
		bvh := scenecore8.NewSurfaceBVH(pair[1])
		for _, t := range pair[0] {
			c := [3]float64{(t[0][0] + t[1][0] + t[2][0]) / 3, (t[0][1] + t[1][1] + t[2][1]) / 3, (t[0][2] + t[1][2] + t[2][2]) / 3}
			for _, p := range [4][3]float64{t[0], t[1], t[2], c} {
				_, d := bvh.Closest(p, nil)
				gap = max(gap, d)
			}
		}
	}
	diag := math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	return max(1.25*gap, 1e-3*diag)
}

func remeshHLODProxy(id string, src *hlodSource, opts HLODOptions) (*scenemodel.Built, []diag.Diagnostic, error) {
	low, rep, err := RemeshBuilt(src.built, scenemesh.RemeshOptions{Name: id, Resolution: hlodRemeshResolution, Smooth: 2, TargetTriangles: opts.MaxTris})
	if err != nil {
		return nil, nil, err
	}
	b := low.Built
	if _, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{UnwrapUV: true}); err != nil {
		return nil, nil, err
	}
	if _, err := sceneuvpack.PackBuiltUVs(b, "", sceneuvpack.UVPackOptions{Size: opts.TexSize, Margin: hlodMargin(opts.TexSize)}); err != nil {
		return nil, nil, err
	}
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			d.Parts[pi].Material = scenemodel.Material{Name: id, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1}
		}
	}
	// The remeshed surface lies within about a voxel of the objects it was built from, so rays that far each way reach them without crossing to a neighbour.
	bake, err := sceneassembly.BakeMaps(src.built, b, sceneassembly.BakeMapsOptions{
		Size:       opts.TexSize,
		Maps:       sceneassembly.BakeMapSet{BaseColor: true, Normal: true},
		Margin:     hlodMargin(opts.TexSize),
		MarginSet:  true,
		CageOffset: 2 * rep.VoxelSize,
		MaxRayDist: 4 * rep.VoxelSize,
		Name:       id,
	})
	if err != nil {
		return nil, nil, err
	}
	return b, bake.Diagnostics, nil
}

// StripHLOD removes from doc what a previous kiln hlod wrote: the objects of HLODGroup, and the fade dependencies visibility ranges it gave the objects they replaced.
func StripHLOD(doc *sceneformat.SceneDoc) {
	for li := range doc.Layers {
		objs := doc.Layers[li].Objects[:0]
		for _, o := range doc.Layers[li].Objects {
			if slices.Contains(o.Groups, HLODGroup) {
				continue
			}
			if o.VisibilityRange != nil && o.VisibilityRange.Fade == sceneformat.VisibilityFadeDependencies {
				o.VisibilityRange = nil
			}
			objs = append(objs, o)
		}
		doc.Layers[li].Objects = objs
	}
}

// ApplyHLOD writes res into doc in place of a previous run's: each replaced object's visibility range, and per proxy an object of HLODGroup drawing the model modelRef names for it with its range, in the layer of the first object it replaces, after the layer's objects.
func ApplyHLOD(doc *sceneformat.SceneDoc, res *HLODResult, modelRef func(id string) string) error {
	if doc == nil || res == nil {
		return errors.New("hlod: nil document")
	}
	if doc.Version < 4 {
		return fmt.Errorf("hlod: a visibility range needs scene version 4 or later, the scene is version %d", doc.Version)
	}
	StripHLOD(doc)
	layerOf := map[string]int{}
	for li := range doc.Layers {
		for _, o := range doc.Layers[li].Objects {
			layerOf[o.ID] = li
		}
	}
	for _, p := range res.Proxies {
		if _, taken := layerOf[p.Report.ID]; taken || sceneobject.FindObjectDoc(doc, p.Report.ID) != nil {
			return fmt.Errorf("hlod: the scene already has an object %q of its own", p.Report.ID)
		}
	}
	ids := make([]string, 0, len(res.Ranges))
	for id := range res.Ranges {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		o := sceneobject.FindObjectDoc(doc, id)
		if o == nil {
			continue
		}
		r := res.Ranges[id]
		o.VisibilityRange = &r
	}
	for _, p := range res.Proxies {
		li, ok := layerOf[p.Report.SourceObjects[0]]
		if !ok {
			return fmt.Errorf("hlod: %s replaces %s, which the scene file does not declare", p.Report.ID, p.Report.SourceObjects[0])
		}
		r := p.Range
		doc.Layers[li].Objects = append(doc.Layers[li].Objects, sceneformat.ObjectDoc{
			ID:              p.Report.ID,
			Groups:          []string{HLODGroup},
			Model:           modelRef(p.Report.ID),
			VisibilityRange: &r,
		})
		layerOf[p.Report.ID] = li
	}
	return nil
}

func sortedCells[V any](m map[chunkCell]V) []chunkCell {
	keys := make([]chunkCell, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].ix != keys[j].ix {
			return keys[i].ix < keys[j].ix
		}
		return keys[i].iz < keys[j].iz
	})
	return keys
}

func floorDiv2(v int) int { return int(math.Floor(float64(v) / 2)) }

// hlodMargin is the gutter, in texels, kept around each UV island of a proxy texture size texels wide: 2 up to 512 texels, then a texel per 256.
func hlodMargin(size int) int { return max(2, size/256) }
