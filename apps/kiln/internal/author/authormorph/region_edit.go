package authormorph

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Region edit operations and modes.
const (
	// RegionExtrude moves the selected faces along their normal and joins them to the rest of the mesh with side walls.
	RegionExtrude = "extrude"
	// RegionInset shrinks the selected faces inside their outline and joins them to it with a ring of faces.
	RegionInset = "inset"
	// RegionModeRegion treats each edge-connected patch of selected faces as one region: walls or rings only along its outline.
	RegionModeRegion = "region"
	// RegionModeIndividual treats each selected face on its own, a polygon the mesh keeps or a triangle, with walls or rings along all its edges.
	RegionModeIndividual = "individual"

	// rgnFlatRatio is the length of a patch's area-weighted normal sum, as a share of its area, below which the patch is treated as closed and each vertex moves along its own normal.
	rgnFlatRatio = 1e-3
	// rgnMinMiter bounds how far an inset corner moves: at most width divided by this.
	rgnMinMiter = 0.25
)

// RegionEditOptions configures RegionEditBuilt and RegionEditGLB.
type RegionEditOptions struct {
	// Operation is RegionExtrude or RegionInset.
	Operation string
	// Faces picks the faces to edit; the zero value picks every face.
	Faces FaceSelector
	// Individual edits each selected triangle on its own (RegionModeIndividual) instead of each connected patch as one region.
	Individual bool
	// Depth is how far in metres the selected faces move along the patch's normal: the extrusion height, or the raise (positive) or recess (negative) of the inset faces. A closed patch, such as every face of a box, moves each vertex along its own normal instead. Extrude needs it non-zero.
	Depth float64
	// Width is how far in metres an inset moves the patch's outline inward along the surface; inset needs it above 0.
	Width float64
	// OpenInner drops the inset faces, leaving only the ring, a hole through the patch.
	OpenInner bool
}

// RegionEditReport summarizes a RegionEditBuilt or RegionEditGLB run.
type RegionEditReport struct {
	Input           string     `json:"input,omitempty"`
	Output          string     `json:"output,omitempty"`
	Operation       string     `json:"operation"`
	Mode            string     `json:"mode"`
	Depth           float64    `json:"depth"`
	Width           float64    `json:"width,omitempty"`
	OpenInner       bool       `json:"openInner,omitempty"`
	Primitives      int        `json:"primitives"`
	FacesSelected   int        `json:"facesSelected"`
	Regions         int        `json:"regions"`
	BoundaryEdges   int        `json:"boundaryEdges"`
	VerticesBefore  int        `json:"verticesBefore"`
	VerticesAfter   int        `json:"verticesAfter"`
	TrianglesBefore int        `json:"trianglesBefore"`
	TrianglesAfter  int        `json:"trianglesAfter"`
	BoundsMin       [3]float64 `json:"boundsMin"`
	BoundsMax       [3]float64 `json:"boundsMax"`
	// Warnings lists what the written file leaves out of the edited scene, such as coarser detail levels or morph targets the exporter could not write; RegionEditGLB fills it and the commands report it as diagnostics.
	Warnings []diag.Diagnostic `json:"-"`
}

func (o *RegionEditOptions) normalize() error {
	o.Operation = strings.ToLower(strings.TrimSpace(o.Operation))
	if math.IsNaN(o.Depth) || math.IsInf(o.Depth, 0) {
		return fmt.Errorf("region %s: depth must be finite, got %v", o.Operation, o.Depth)
	}
	switch o.Operation {
	case RegionExtrude:
		if o.Depth == 0 {
			return errors.New("region extrude: depth must be non-zero")
		}
		if o.Width != 0 || o.OpenInner {
			return errors.New("region extrude: width and open inner apply to inset only")
		}
	case RegionInset:
		if math.IsNaN(o.Width) || math.IsInf(o.Width, 0) || o.Width <= 0 {
			return fmt.Errorf("region inset: width must be finite and > 0, got %v", o.Width)
		}
	default:
		return fmt.Errorf("region edit: operation must be %s or %s, got %q", RegionExtrude, RegionInset, o.Operation)
	}
	return nil
}

// rgnPart is one mesh a region edit rewrites, with its place in the welded world-space selection mesh.
type rgnPart struct {
	d   *scenemodel.Drawable
	pi  int
	lod bool
	// level is the index in Part.LODs of the detail level a lod part edits.
	level int
	mesh  *render3d.Mesh
	vcols *[]math3d.Vec4
	skin  **scenemodel.PartSkin
	mat   int
	wm    math3d.Mat4
	invM3 math3d.Mat3
	flip  bool
	tris  [][3]uint32
	// faces is the polygon of each of tris, nil when the mesh keeps none.
	faces []int32
	vbase int
	tbase int
	// shown holds the edited positions at the default morph weights when the mesh was turned back into its morph base, for the report's bounds.
	shown []math3d.Vec3
}

// rgnTopo is the selection and region structure over the welded mesh of a set of parts.
type rgnTopo struct {
	sm   *SelectMesh
	weld []int
	// face numbers the polygon each triangle is part of, over all parts, or is nil when none keeps any.
	face   []int
	comp   []int
	ncomp  int
	count  map[[3]int]int
	offset map[[2]int][3]float64
}

// RegionEditGLB loads inPath, extrudes or insets the faces opts.Faces picks, and writes the result atomically to outPath, keeping materials and animations.
func RegionEditGLB(inPath, outPath string, opts RegionEditOptions) (RegionEditReport, error) {
	if strings.TrimSpace(inPath) == "" || strings.TrimSpace(outPath) == "" {
		return RegionEditReport{}, errors.New("region edit: input and output paths are required")
	}
	if err := opts.normalize(); err != nil {
		return RegionEditReport{}, err
	}
	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return RegionEditReport{}, fmt.Errorf("region %s: %w", opts.Operation, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return RegionEditReport{}, fmt.Errorf("region %s: %w", opts.Operation, err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return RegionEditReport{}, fmt.Errorf("region %s: load %s: %w", opts.Operation, inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return RegionEditReport{}, fmt.Errorf("region %s: load %s: %s", opts.Operation, inPath, d.Message)
			}
		}
		return RegionEditReport{}, fmt.Errorf("region %s: load %s: empty scene", opts.Operation, inPath)
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	rep, err := RegionEditBuilt(sc.Built, opts)
	if err != nil {
		return RegionEditReport{}, err
	}
	glb, exp, err := sceneexportglb.ExportGLB(sc.Built, anims)
	if err != nil {
		return RegionEditReport{}, fmt.Errorf("region %s: export glb: %w", opts.Operation, err)
	}
	seen := map[scenemodel.ExportSkipped]bool{}
	for _, sk := range exp.Skipped {
		if seen[sk] {
			continue
		}
		seen[sk] = true
		msg := fmt.Sprintf("the written file leaves out %s of %q", sk.Kind, sk.Target)
		if sk.Detail != "" {
			msg += ": " + sk.Detail
		}
		rep.Warnings = append(rep.Warnings, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, Stage: diag.StageMesh, File: outPath, Message: msg})
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return RegionEditReport{}, fmt.Errorf("region %s: mkdir: %w", opts.Operation, err)
	}
	if err := minsWriteFileAtomic(outPath, glb); err != nil {
		return RegionEditReport{}, fmt.Errorf("region %s: write %s: %w", opts.Operation, outPath, err)
	}
	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// RegionEditBuilt extrudes or insets the faces opts.Faces picks across the visible parts of b in place. Selection and regions are worked out on all parts together, welded by world position, so a patch spanning two parts gets no wall at their seam; each detail level is edited the same way, on the parts that have it together. It fails, leaving b unchanged, when the width or depth would turn selected faces inside out.
func RegionEditBuilt(b *scenemodel.Built, opts RegionEditOptions) (RegionEditReport, error) {
	if b == nil {
		return RegionEditReport{}, errors.New("region edit: nil built scene")
	}
	if err := opts.normalize(); err != nil {
		return RegionEditReport{}, err
	}
	rep := RegionEditReport{Operation: opts.Operation, Mode: RegionModeRegion, Depth: opts.Depth, Width: opts.Width, OpenInner: opts.OpenInner}
	if opts.Individual {
		rep.Mode = RegionModeIndividual
	}
	var parts []*rgnPart
	// lodLevels[li] holds the parts that have detail level li, so each level is welded across parts as the parts themselves are.
	type lodRef struct {
		d  *scenemodel.Drawable
		pi int
	}
	var lodLevels [][]lodRef
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !rgnNodeVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			parts = append(parts, rgnNewPart(d, pi, &p.Mesh, &p.VertexColors, &p.Skin, int(p.MaterialID), false))
			for li := range p.LODs {
				if len(p.LODs[li].Mesh.Positions) > 0 {
					for len(lodLevels) <= li {
						lodLevels = append(lodLevels, nil)
					}
					lodLevels[li] = append(lodLevels[li], lodRef{d, pi})
				}
			}
		}
	}
	if len(parts) == 0 {
		return rep, errors.New("region edit: the scene has no visible mesh")
	}
	topo, err := rgnBuildTopo(parts, opts)
	if err != nil {
		return rep, err
	}
	rep.Primitives = len(parts)
	for i, c := range topo.comp {
		if c >= 0 && (i == 0 || topo.face == nil || topo.face[i] != topo.face[i-1]) {
			rep.FacesSelected++
		}
	}
	rep.Regions = topo.ncomp
	if rep.FacesSelected == 0 {
		return rep, errors.New("region edit: the face selector picked no faces")
	}
	if err := topo.checkFolds(opts, ""); err != nil {
		return rep, err
	}
	type lodGroup struct {
		level int
		parts []*rgnPart
		topo  *rgnTopo
	}
	var lodGroups []lodGroup
	for li, refs := range lodLevels {
		if len(refs) == 0 {
			continue
		}
		g := lodGroup{level: li}
		for _, l := range refs {
			p := &l.d.Parts[l.pi]
			lod := &p.LODs[li]
			g.parts = append(g.parts, rgnNewPart(l.d, l.pi, &lod.Mesh, &lod.VertexColors, &lod.Skin, int(p.MaterialID), true))
			g.parts[len(g.parts)-1].level = li
		}
		if g.topo, err = rgnBuildTopo(g.parts, opts); err != nil {
			return rep, err
		}
		if err := g.topo.checkFolds(opts, fmt.Sprintf(" on detail level %d", li)); err != nil {
			return rep, err
		}
		lodGroups = append(lodGroups, g)
	}
	var bMin, bMax [3]float64
	hasBounds := false
	for _, p := range parts {
		rep.VerticesBefore += len(p.mesh.Positions)
		rep.TrianglesBefore += len(p.tris)
		if topo.touches(p) {
			edges, err := rgnEmit(p, topo, opts)
			if err != nil {
				return rep, err
			}
			rep.BoundaryEdges += edges
		}
		rep.VerticesAfter += len(p.mesh.Positions)
		rep.TrianglesAfter += len(p.mesh.Indices) / 3
		shown := p.mesh.Positions
		if p.shown != nil {
			shown = p.shown
		}
		minsAccumulateBounds(shown, &p.wm, &bMin, &bMax, &hasBounds)
	}
	for _, g := range lodGroups {
		for _, lp := range g.parts {
			if !g.topo.touches(lp) {
				continue
			}
			if _, err := rgnEmit(lp, g.topo, opts); err != nil {
				return rep, err
			}
			lod := &lp.d.Parts[lp.pi].LODs[g.level]
			lod.Vertices = uint32(len(lod.Mesh.Positions))
			lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
		}
	}
	if hasBounds {
		rep.BoundsMin, rep.BoundsMax = bMin, bMax
	}
	return rep, nil
}

func rgnNewPart(d *scenemodel.Drawable, pi int, m *render3d.Mesh, vcols *[]math3d.Vec4, skin **scenemodel.PartSkin, mat int, lod bool) *rgnPart {
	p := &rgnPart{d: d, pi: pi, lod: lod, mesh: m, vcols: vcols, skin: skin, mat: mat, wm: math3d.Mat4Identity(), invM3: math3d.Mat3Identity()}
	if d.Node != nil {
		p.wm = d.Node.WorldMatrix()
		m3 := p.wm.Mat3()
		if inv, ok := m3.Inverse(); ok {
			p.invM3 = inv
		}
		p.flip = m3.Det() < 0
	}
	p.tris = minsExtractTriangles(m)
	if f := meshfaces.Read(m); f.Polygons > 0 && len(f.Of) == len(p.tris) {
		p.faces = f.Of
	}
	return p
}

func rgnNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

// rgnBuildTopo welds the parts' world positions, runs the selector and works out the regions, their outline edges and how each region vertex moves.
func rgnBuildTopo(parts []*rgnPart, opts RegionEditOptions) (*rgnTopo, error) {
	var world [][3]float64
	var mag []float64
	for _, p := range parts {
		p.vbase = len(world)
		m := &p.wm
		for _, v := range p.mesh.Positions {
			w := m.TransformPoint(v)
			world = append(world, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
			// The largest term of the float32 transform, or of its result, bounds the rounding error of this world position.
			g := max(math.Abs(float64(w.X)), math.Abs(float64(w.Y)), math.Abs(float64(w.Z)))
			for r := range 3 {
				g = max(g, math.Abs(float64(m[r]*v.X)), math.Abs(float64(m[r+4]*v.Y)), math.Abs(float64(m[r+8]*v.Z)), math.Abs(float64(m[r+12])))
			}
			mag = append(mag, g)
		}
	}
	t := &rgnTopo{sm: &SelectMesh{Weights: map[string][]float64{}}}
	t.weld = rgnWeld(world, mag, &t.sm.Pos)
	kept := slices.ContainsFunc(parts, func(p *rgnPart) bool { return p.faces != nil })
	faces := 0
	for _, p := range parts {
		if kept {
			for ti := range p.tris {
				if ti == 0 || p.faces == nil || p.faces[ti] != p.faces[ti-1] {
					faces++
				}
				t.face = append(t.face, faces-1)
			}
		}
		p.tbase = len(t.sm.Tris)
		for _, tri := range p.tris {
			w := [3]int{t.weld[p.vbase+int(tri[0])], t.weld[p.vbase+int(tri[1])], t.weld[p.vbase+int(tri[2])]}
			if p.flip {
				w[1], w[2] = w[2], w[1]
			}
			t.sm.Tris = append(t.sm.Tris, w)
			t.sm.Material = append(t.sm.Material, p.mat)
		}
	}
	for _, g := range opts.Faces.Groups() {
		vg, err := authormeshchair.MdefParseVGroup(g)
		if err != nil || vg == nil {
			return nil, fmt.Errorf("region %s: vertex group %q must be joint:<name> or color:r|g|b|a", opts.Operation, g)
		}
		ws := make([]float64, len(t.sm.Pos))
		found := false
		for _, p := range parts {
			var cols []math3d.Vec4
			if p.vcols != nil {
				cols = *p.vcols
			}
			var skin *scenemodel.PartSkin
			if p.skin != nil {
				skin = *p.skin
			}
			pw, ok := authormeshchair.MdefVGroupWeights(authormeshchair.MdefPart{D: p.d, Mesh: p.mesh, Colors: cols, Skin: skin}, vg)
			if !ok {
				continue
			}
			found = true
			for i, w := range pw {
				wi := t.weld[p.vbase+i]
				ws[wi] = max(ws[wi], w)
			}
		}
		if found {
			t.sm.Weights[g] = ws
		}
	}
	sel, err := SelectFaces(t.sm, opts.Faces)
	if err != nil {
		return nil, fmt.Errorf("region %s: %w", opts.Operation, err)
	}
	for i, tri := range t.sm.Tris {
		if tri[0] == tri[1] || tri[1] == tri[2] || tri[2] == tri[0] || !rgnFiniteVec(t.sm.Pos[tri[0]]) || !rgnFiniteVec(t.sm.Pos[tri[1]]) || !rgnFiniteVec(t.sm.Pos[tri[2]]) {
			sel[i] = false
		}
	}
	t.wholeFaces(sel)
	t.components(sel, opts.Individual)
	t.count = map[[3]int]int{}
	for i, tri := range t.sm.Tris {
		if c := t.comp[i]; c >= 0 {
			for e := range 3 {
				k := faceSelEdgeKey(tri[e], tri[(e+1)%3])
				t.count[[3]int{k[0], k[1], c}]++
			}
		}
	}
	t.offsets(opts)
	return t, nil
}

// rgnWeld merges positions that lie within a tolerance of each other on every axis and returns each input's welded index, appending the welded positions to out. A point's tolerance is a few float32 steps of mag, the largest magnitude that went into computing it, so seam vertices of parts under different node transforms still meet while a vertex far from the origin does not coarsen the weld of small features elsewhere; two points weld when they are within the larger of their tolerances. Points are bucketed in grids whose cells are powers of two: the grid of each tolerance level holds every welded point of that level or a finer one, so a point finds every partner within reach in the 27 cells around it in its own level's grid and the coarser ones. A non-finite position welds to nothing.
func rgnWeld(pos [][3]float64, mag []float64, out *[][3]float64) []int {
	weld := make([]int, len(pos))
	tol := make([]float64, len(pos))
	lvl := make([]int, len(pos))
	var levels []int
	for i, p := range pos {
		if !rgnFiniteVec(p) || !rgnFinite(mag[i]) {
			tol[i] = -1
			continue
		}
		tol[i] = max(mag[i]*rgnWeldFloatSteps, rgnWeldMinTol)
		// Frexp gives tol as f * 2^lvl with f in [0.5, 1), so 2^lvl is the smallest power of two above it.
		_, lvl[i] = math.Frexp(tol[i])
		levels = append(levels, lvl[i])
	}
	slices.Sort(levels)
	levels = slices.Compact(levels)
	grids := make([]map[[3]int64][]int, len(levels))
	for j := range grids {
		grids[j] = map[[3]int64][]int{}
	}
	var wtol []float64
	for i, p := range pos {
		if tol[i] < 0 {
			weld[i] = len(*out)
			*out = append(*out, p)
			wtol = append(wtol, 0)
			continue
		}
		j0, _ := slices.BinarySearch(levels, lvl[i])
		best := -1
		for j := j0; j < len(levels); j++ {
			k := rgnWeldKey(p, levels[j])
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						for _, w := range grids[j][[3]int64{k[0] + dx, k[1] + dy, k[2] + dz}] {
							if best >= 0 && w >= best {
								continue
							}
							q, lim := (*out)[w], max(tol[i], wtol[w])
							if math.Abs(q[0]-p[0]) <= lim && math.Abs(q[1]-p[1]) <= lim && math.Abs(q[2]-p[2]) <= lim {
								best = w
							}
						}
					}
				}
			}
		}
		if best < 0 {
			best = len(*out)
			*out = append(*out, p)
			wtol = append(wtol, tol[i])
			for j := j0; j < len(levels); j++ {
				k := rgnWeldKey(p, levels[j])
				grids[j][k] = append(grids[j][k], best)
			}
		}
		weld[i] = best
	}
	return weld
}

const (
	// rgnWeldFloatSteps is four float32 epsilons: the share of a coordinate's magnitude by which two transforms of the same point may differ.
	rgnWeldFloatSteps = 4 * 0x1p-23
	// rgnWeldMinTol is the tolerance of a point at the origin.
	rgnWeldMinTol = 1e-9
)

// rgnWeldKey is the cell of p in the grid whose cells are 2^level wide.
func rgnWeldKey(p [3]float64, level int) [3]int64 {
	cell := math.Ldexp(1, level)
	return [3]int64{int64(math.Floor(p[0] / cell)), int64(math.Floor(p[1] / cell)), int64(math.Floor(p[2] / cell))}
}

func rgnFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func rgnFiniteVec(p [3]float64) bool { return rgnFinite(p[0]) && rgnFinite(p[1]) && rgnFinite(p[2]) }

// wholeFaces selects a polygon as a whole when the larger part of its area is selected, and no part of it otherwise.
func (t *rgnTopo) wholeFaces(sel []bool) {
	for from := 0; from < len(t.face); {
		to := from + 1
		for to < len(t.face) && t.face[to] == t.face[from] {
			to++
		}
		in, all := 0.0, 0.0
		for i := from; i < to && to-from > 1; i++ {
			tri := t.sm.Tris[i]
			a := faceSelLen(faceSelCross(faceSelSub(t.sm.Pos[tri[1]], t.sm.Pos[tri[0]]), faceSelSub(t.sm.Pos[tri[2]], t.sm.Pos[tri[0]])))
			all += a
			if sel[i] {
				in += a
			}
		}
		for i := from; i < to && to-from > 1; i++ {
			sel[i] = in > all/2
		}
		from = to
	}
}

// components numbers the selected triangles' regions in order of their first triangle: edge-connected patches, or one per face when individual.
func (t *rgnTopo) components(sel []bool, individual bool) {
	n := len(t.sm.Tris)
	t.comp = make([]int, n)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for i := 1; individual && i < len(t.face); i++ {
		if sel[i] && t.face[i] == t.face[i-1] {
			parent[i] = find(i - 1)
		}
	}
	if !individual {
		first := map[[2]int]int{}
		for i, tri := range t.sm.Tris {
			if !sel[i] {
				continue
			}
			for e := range 3 {
				k := faceSelEdgeKey(tri[e], tri[(e+1)%3])
				if j, ok := first[k]; ok {
					ra, rb := find(i), find(j)
					if ra != rb {
						parent[max(ra, rb)] = min(ra, rb)
					}
				} else {
					first[k] = i
				}
			}
		}
	}
	ids := map[int]int{}
	for i := range n {
		if !sel[i] {
			t.comp[i] = -1
			continue
		}
		r := find(i)
		id, ok := ids[r]
		if !ok {
			id = len(ids)
			ids[r] = id
		}
		t.comp[i] = id
	}
	t.ncomp = len(ids)
}

func (t *rgnTopo) boundary(a, b, c int) bool {
	k := faceSelEdgeKey(a, b)
	return t.count[[3]int{k[0], k[1], c}] == 1
}

// offsets works out, in world space, how far each (region, welded vertex) moves.
func (t *rgnTopo) offsets(opts RegionEditOptions) {
	sumN := make([][3]float64, t.ncomp)
	area := make([]float64, t.ncomp)
	vertN := map[[2]int][3]float64{}
	for i, tri := range t.sm.Tris {
		c := t.comp[i]
		if c < 0 {
			continue
		}
		a, b, d := t.sm.Pos[tri[0]], t.sm.Pos[tri[1]], t.sm.Pos[tri[2]]
		cr := faceSelCross(faceSelSub(b, a), faceSelSub(d, a))
		sumN[c] = faceSelAdd(sumN[c], cr)
		area[c] += faceSelLen(cr)
		for _, v := range tri {
			k := [2]int{c, v}
			vertN[k] = faceSelAdd(vertN[k], cr)
		}
	}
	regionN := make([][3]float64, t.ncomp)
	for c := range t.ncomp {
		if faceSelLen(sumN[c]) > rgnFlatRatio*area[c] {
			regionN[c] = faceSelNorm(sumN[c])
		}
	}
	t.offset = make(map[[2]int][3]float64, len(vertN))
	for k, n := range vertN {
		dir := regionN[k[0]]
		if faceSelLen(dir) == 0 {
			dir = faceSelNorm(n)
		}
		t.offset[k] = faceSelScale(dir, opts.Depth)
	}
	if opts.Operation != RegionInset {
		return
	}
	inward := map[[2]int][][3]float64{}
	for i, tri := range t.sm.Tris {
		c := t.comp[i]
		if c < 0 {
			continue
		}
		a, b, d := t.sm.Pos[tri[0]], t.sm.Pos[tri[1]], t.sm.Pos[tri[2]]
		fn := faceSelNorm(faceSelCross(faceSelSub(b, a), faceSelSub(d, a)))
		for e := range 3 {
			va, vb := tri[e], tri[(e+1)%3]
			if !t.boundary(va, vb, c) {
				continue
			}
			in := faceSelNorm(faceSelCross(fn, faceSelNorm(faceSelSub(t.sm.Pos[vb], t.sm.Pos[va]))))
			if faceSelLen(in) == 0 {
				continue
			}
			inward[[2]int{c, va}] = append(inward[[2]int{c, va}], in)
			inward[[2]int{c, vb}] = append(inward[[2]int{c, vb}], in)
		}
	}
	for k, dirs := range inward {
		var sum [3]float64
		for _, d := range dirs {
			sum = faceSelAdd(sum, d)
		}
		m := faceSelNorm(sum)
		if faceSelLen(m) == 0 {
			m = dirs[0]
		}
		minDot := 1.0
		for _, d := range dirs {
			minDot = min(minDot, faceSelDot(m, d))
		}
		t.offset[k] = faceSelAdd(t.offset[k], faceSelScale(m, opts.Width/max(minDot, rgnMinMiter)))
	}
}

// checkFolds fails when a selected triangle's moved copy faces away from the triangle, has collapsed to no area or has an outline edge running backwards: an inset wider than the face or region it shrinks, or a depth that takes a closed selection through itself, turns faces inside out. where names the detail level in the message.
func (t *rgnTopo) checkFolds(opts RegionEditOptions, where string) error {
	folded, total := 0, 0
	for i, tri := range t.sm.Tris {
		c := t.comp[i]
		if c < 0 {
			continue
		}
		total++
		var p, q [3][3]float64
		for k, v := range tri {
			p[k] = t.sm.Pos[v]
			q[k] = faceSelAdd(p[k], t.offset[[2]int{c, v}])
		}
		before := faceSelCross(faceSelSub(p[1], p[0]), faceSelSub(p[2], p[0]))
		after := faceSelCross(faceSelSub(q[1], q[0]), faceSelSub(q[2], q[0]))
		// A triangle of a polygon may be flat between corners on one straight edge.
		flat := t.face != nil && (i > 0 && t.face[i-1] == t.face[i] || i+1 < len(t.face) && t.face[i+1] == t.face[i]) && faceSelLen(before) <= 1e-6*faceSelLen(faceSelSub(p[1], p[0]))*faceSelLen(faceSelSub(p[2], p[0]))
		bad := !flat && !(faceSelDot(before, after) > 0)
		// An inset past a face's middle mirrors it through the middle, which keeps its normal but reverses its outline edges and so crosses the ring.
		for e := range 3 {
			if !bad && t.boundary(tri[e], tri[(e+1)%3], c) {
				bad = !(faceSelDot(faceSelSub(p[(e+1)%3], p[e]), faceSelSub(q[(e+1)%3], q[e])) > 0)
			}
		}
		if bad {
			folded++
		}
	}
	if folded == 0 {
		return nil
	}
	if opts.Operation == RegionInset && opts.Depth != 0 {
		return fmt.Errorf("region inset: width %gm with depth %gm turns %d of %d selected faces inside out%s; use a smaller width or depth", opts.Width, opts.Depth, folded, total, where)
	}
	if opts.Operation == RegionInset {
		return fmt.Errorf("region inset: width %gm turns %d of %d selected faces inside out%s, as it is wider than the faces along the outline it moves; use a smaller width", opts.Width, folded, total, where)
	}
	return fmt.Errorf("region extrude: depth %gm turns %d of %d selected faces inside out%s, as it takes the selection through itself; use a smaller depth", opts.Depth, folded, total, where)
}

// touches reports whether t selected any of p's triangles; a part it did not touch is left exactly as it was, tangents and morph targets included.
func (t *rgnTopo) touches(p *rgnPart) bool {
	for _, c := range t.comp[p.tbase : p.tbase+len(p.tris)] {
		if c >= 0 {
			return true
		}
	}
	return false
}

// rgnEmit rewrites p's mesh: unselected triangles keep their vertices, selected ones get moved copies, and each region outline edge gets a wall (extrude) or ring quad (inset). It returns the number of outline edges it joined.
func rgnEmit(p *rgnPart, t *rgnTopo, opts RegionEditOptions) (int, error) {
	m := p.mesh
	n := len(m.Positions)
	hasNorm := len(m.Normals) == n
	b := &rgnBuffer{}
	for i := range n {
		b.add(i, m.Positions[i], math3d.Vec3{})
	}
	moved := map[[2]int]uint32{}
	movedIdx := func(c int, raw uint32) uint32 {
		k := [2]int{c, int(raw)}
		if idx, ok := moved[k]; ok {
			return idx
		}
		off := t.offset[[2]int{c, t.weld[p.vbase+int(raw)]}]
		lo := p.invM3.MulVec3(math3d.Vec3{X: float32(off[0]), Y: float32(off[1]), Z: float32(off[2])})
		var nrm math3d.Vec3
		if hasNorm {
			nrm = m.Normals[raw]
		}
		idx := b.add(int(raw), m.Positions[raw].Add(lo), nrm)
		moved[k] = idx
		return idx
	}
	flatVert := func(src int, pos math3d.Vec3, nrm math3d.Vec3) uint32 {
		return b.add(src, pos, nrm)
	}
	var out meshfaces.Builder
	edges := 0
	// face and walls hold the polygon being written and the quads around it, which follow it.
	var face, walls []uint32
	flush := func() {
		if len(face) > 0 {
			out.Keep(face...)
		}
		for q := 0; q < len(walls); q += 6 {
			out.Keep(walls[q : q+6]...)
		}
		face, walls = face[:0], walls[:0]
	}
	for ti, tri := range p.tris {
		if p.faces == nil || ti > 0 && p.faces[ti] != p.faces[ti-1] {
			flush()
		}
		c := t.comp[p.tbase+ti]
		if c < 0 {
			face = append(face, tri[0], tri[1], tri[2])
			continue
		}
		top := [3]uint32{movedIdx(c, tri[0]), movedIdx(c, tri[1]), movedIdx(c, tri[2])}
		if opts.Operation != RegionInset || !opts.OpenInner {
			face = append(face, top[0], top[1], top[2])
		}
		for e := range 3 {
			la, lb := tri[e], tri[(e+1)%3]
			if !t.boundary(t.weld[p.vbase+int(la)], t.weld[p.vbase+int(lb)], c) {
				continue
			}
			edges++
			ta, tb := top[e], top[(e+1)%3]
			if opts.Operation == RegionInset && opts.Depth == 0 {
				walls = append(walls, la, lb, tb, la, tb, ta)
				continue
			}
			pa, pb, pta, ptb := m.Positions[la], m.Positions[lb], b.pos[ta], b.pos[tb]
			wn := rgnQuadNormal(pa, pb, ptb, pta)
			a0 := flatVert(int(la), pa, wn)
			b0 := flatVert(int(lb), pb, wn)
			b1 := flatVert(int(lb), ptb, wn)
			a1 := flatVert(int(la), pta, wn)
			walls = append(walls, a0, b0, b1, a0, b1, a1)
		}
	}
	flush()
	kept := out.KeptIf(m.Faces)
	if err := b.write(p, out.Indices, hasNorm); err != nil {
		return 0, err
	}
	p.mesh.Faces = kept
	return edges, nil
}

func rgnQuadNormal(a, b, c, d math3d.Vec3) math3d.Vec3 {
	v := func(x math3d.Vec3) [3]float64 { return [3]float64{float64(x.X), float64(x.Y), float64(x.Z)} }
	n := faceSelCross(faceSelSub(v(c), v(a)), faceSelSub(v(d), v(b)))
	n = faceSelNorm(n)
	if faceSelLen(n) == 0 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: minsCleanZero(float32(n[0])), Y: minsCleanZero(float32(n[1])), Z: minsCleanZero(float32(n[2]))}
}

// rgnBuffer collects output vertices as copies of source vertices with a new position and, for added vertices, a new normal.
type rgnBuffer struct {
	src []int
	pos []math3d.Vec3
	nrm []math3d.Vec3
}

func (b *rgnBuffer) add(src int, pos, nrm math3d.Vec3) uint32 {
	b.src = append(b.src, src)
	b.pos = append(b.pos, pos)
	b.nrm = append(b.nrm, nrm)
	return uint32(len(b.src) - 1)
}

// write drops unused vertices, gathers every per-vertex attribute and morph target delta from the source vertices and stores the new mesh in p.
func (b *rgnBuffer) write(p *rgnPart, idx []uint32, hasNorm bool) error {
	m := p.mesh
	n := len(m.Positions)
	used := make([]bool, len(b.src))
	for _, i := range idx {
		used[i] = true
	}
	remap := make([]uint32, len(b.src))
	var keep []int
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keep))
			keep = append(keep, i)
		}
	}
	for i := range idx {
		idx[i] = remap[idx[i]]
	}
	src := make([]int, len(keep))
	for k, i := range keep {
		src[k] = b.src[i]
	}
	out := render3d.Mesh{Indices: idx, Positions: make([]math3d.Vec3, len(keep))}
	for k, i := range keep {
		out.Positions[k] = b.pos[i]
	}
	if hasNorm {
		out.Normals = make([]math3d.Vec3, len(keep))
		for k, i := range keep {
			if i < n {
				out.Normals[k] = m.Normals[i]
			} else {
				out.Normals[k] = b.nrm[i]
			}
		}
	}
	out.UVs = rgnGather(m.UVs, n, src)
	out.UV2s = rgnGather(m.UV2s, n, src)
	out.Colors = rgnGather(m.Colors, n, src)
	out.LinearColors = rgnGather(m.LinearColors, n, src)
	if len(m.Custom) > 0 {
		out.Custom = make(map[string]render3d.VertexAttribute, len(m.Custom))
		for name, a := range m.Custom {
			if a.Components < 1 || len(a.Data) != n*a.Components {
				continue
			}
			data := make([]float32, 0, len(src)*a.Components)
			for _, s := range src {
				data = append(data, a.Data[s*a.Components:(s+1)*a.Components]...)
			}
			a.Data = data
			out.Custom[name] = a
		}
	}
	if p.vcols != nil {
		*p.vcols = rgnGather(*p.vcols, n, src)
		if len(*p.vcols) == len(src) && len(out.LinearColors) == len(src) {
			out.LinearColors = *p.vcols
		}
	}
	if p.skin != nil && *p.skin != nil && len((*p.skin).Joints) == n && len((*p.skin).Weights) == n {
		cp := **p.skin
		cp.Joints = rgnGather(cp.Joints, n, src)
		cp.Weights = rgnGather(cp.Weights, n, src)
		*p.skin = &cp
	}
	var targets []scenemodel.MorphTarget
	var weights, posedAt []float32
	if p.lod && p.level > 0 && p.d != nil {
		// A coarser detail level's own targets are rebuilt on its edited mesh as the part's are; the part's weights drive them, so they are left as they are.
		targets = p.d.LODMorphTargets(p.pi, p.level)
		if len(targets) != len(p.d.MorphTargetNames()) {
			// A level loaded with another target count than the drawable's, which its weights do not drive, keeps none on its edited mesh.
			targets = nil
			if err := p.d.SetLODMorphTargets(p.pi, p.level, nil); err != nil {
				return err
			}
		}
	}
	if !p.lod && p.d != nil {
		targets = p.d.MorphTargets(p.pi)
		weights = p.d.MorphWeights()
		if len(targets) > 0 && rgnPosedAtWeights(p.d, p.pi, weights) {
			posedAt = weights
		}
	}
	hadTan := len(m.Tangents) == n && n > 0
	*m = out
	if len(targets) == 0 {
		if hadTan {
			minsRefreshTangents(m)
		}
		return nil
	}
	// Morph targets are rebuilt on the new vertices, each taking its source vertex's deltas, so a moved face or a wall corner follows the expression of the corner it came from; SetMorphTargets also rebases the targets on the edited mesh, which keeping the old targets would not.
	for ti := range targets {
		targets[ti].Positions = rgnGather(targets[ti].Positions, n, src)
		targets[ti].Normals = rgnGather(targets[ti].Normals, n, src)
	}
	// SetMorphTargets takes the mesh as the base shape at zero weights, so a mesh that holds the shape at the model's default weights (glTF mesh.weights) first sheds their deltas, or the restored weights would apply them a second time.
	if posedAt != nil {
		p.shown = slices.Clone(m.Positions)
		rgnUnpose(m, targets, posedAt)
	}
	if hadTan {
		minsRefreshTangents(m)
	}
	if p.lod {
		if err := p.d.SetLODMorphTargets(p.pi, p.level, targets); err != nil {
			return fmt.Errorf("region edit: morph targets of %q part %d detail level %d: %w", p.d.Object, p.pi, p.level, err)
		}
		return nil
	}
	if err := p.d.SetMorphTargets(p.pi, targets); err != nil {
		return fmt.Errorf("region edit: morph targets of %q part %d: %w", p.d.Object, p.pi, err)
	}
	if len(weights) > 0 {
		if err := p.d.SetMorphWeights(weights); err != nil {
			return fmt.Errorf("region edit: morph weights of %q: %w", p.d.Object, err)
		}
	}
	return nil
}

// rgnPosedAtWeights reports whether part pi of d holds its shape at d's current morph weights, some of them non-zero, as a part loaded from a glTF mesh with non-zero mesh.weights does, rather than its morph base, as a part given its targets by SetMorphTargets does. A part whose weights were changed after loading reads as its base, since NSGo Game does not expose the weights it was built at.
func rgnPosedAtWeights(d *scenemodel.Drawable, pi int, weights []float32) bool {
	if !slices.ContainsFunc(weights, func(w float32) bool { return w != 0 }) {
		return false
	}
	// A copy without the skin poses only the morph, which is what Mesh holds.
	rigid := *d
	rigid.Skin = nil
	posed, _ := rigid.PosedMesh(pi)
	return slices.Equal(posed.Positions, d.Parts[pi].Mesh.Positions)
}

// rgnUnpose turns m, a shape at weights of targets, into its morph base: each position less its weighted deltas and, where the targets move normals, each normal less its weighted normal deltas, renormalized.
func rgnUnpose(m *render3d.Mesh, targets []scenemodel.MorphTarget, weights []float32) {
	normals := false
	for ti, w := range weights {
		if w == 0 || ti >= len(targets) {
			continue
		}
		for i, dp := range targets[ti].Positions {
			m.Positions[i] = m.Positions[i].Sub(dp.Scale(w))
		}
		if len(targets[ti].Normals) == len(m.Normals) && len(m.Normals) > 0 {
			normals = true
			for i, dn := range targets[ti].Normals {
				m.Normals[i] = m.Normals[i].Sub(dn.Scale(w))
			}
		}
	}
	if normals {
		for i, nv := range m.Normals {
			if nv.Len() > 0 {
				m.Normals[i] = nv.Norm()
			}
		}
	}
}

func rgnGather[T any](in []T, n int, src []int) []T {
	if len(in) != n || n == 0 {
		return nil
	}
	out := make([]T, len(src))
	for k, s := range src {
		out[k] = in[s]
	}
	return out
}
