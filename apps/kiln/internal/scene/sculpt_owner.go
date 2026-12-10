package scene

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// Owner views of a sculpt's mesh, which kiln sculpt -preview-by colours the preview by.
const (
	SculptOwnerPrimitive = "primitive"
	SculptOwnerGroup     = "group"
	SculptOwnerMaterial  = "material"
	SculptOwnerBone      = "bone"
)

// SculptOwnerUse is one primitive and the vertices of the final mesh it owns: those where its share of the shape weights (shapeBlend: Blend's fold over k in which every primitive but a paint takes its share) is the largest, so a paint, whatever it binds, owns no vertex and a cut owns the surface it cuts.
type SculptOwnerUse struct {
	// Primitive is the index in the file's primitives list and Field the primitive's path, "primitives[i]" or "primitives[i]#j" for copy j of a repeated one, followed by its name in brackets when it has one; Name is that name and Line the line of the primitive in the file.
	Primitive   int     `json:"primitive"`
	Field       string  `json:"field"`
	Name        string  `json:"name,omitempty"`
	Line        int     `json:"line,omitempty"`
	Vertices    int     `json:"vertices"`
	VertexShare float64 `json:"vertexShare"`
}

// SculptFragment is a piece of the main solid's surface that does not connect to its largest piece: the primitive that owns it (an index into the compiled primitives) at its centroid, its triangles, the longest side of its bounds, its centroid in sculpt space, and its gap, the shortest distance from its vertices to the largest piece's.
type SculptFragment struct {
	Owner     int
	Triangles int
	Size      float64
	Gap       float64
	Centroid  [3]float64
}

// SculptOwnership is who owns the final mesh of a sculpt: every primitive's vertices and the stray pieces of the main solid.
type SculptOwnership struct {
	// Owners lists every primitive, repeated copies one by one, in the order the sculpt expands them.
	Owners []SculptOwnerUse
	// Fragments lists the main solid's pieces other than its largest, largest first; the shells of surface: separate groups are meant to stand apart and are not counted.
	Fragments []SculptFragment
	// owner is each vertex's owning primitive, per part, -1 for none.
	owner [][]int32
}

// AnalyzeSculptOwners finds, on the final mesh of sc (a sculpt built by WrapSculptAsScene or BuildSculptShellScene, toWorld the transform its mesh modifiers applied), the primitive owning each vertex, every vertex blending on the field of the surface it came from, and the pieces of the main solid's surface: triangles connected through vertices welded by position, sorted by size, each piece but the largest a fragment owned by the primitive with the most weight at its centroid. data is the sculpt file, for the primitives' lines.
func AnalyzeSculptOwners(sc *Scene, f *SculptField, toWorld math3d.Mat4, data []byte) (*SculptOwnership, error) {
	return AnalyzeSculptOwnersCtx(context.Background(), sc, f, toWorld, data)
}

// AnalyzeSculptOwnersCtx is AnalyzeSculptOwners that stops promptly when ctx is cancelled.
func AnalyzeSculptOwnersCtx(ctx context.Context, sc *Scene, f *SculptField, toWorld math3d.Mat4, data []byte) (*SculptOwnership, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 {
		return nil, errors.New("sculpt owners: expected one drawable")
	}
	if err := takeShellTags(sc, f); err != nil {
		return nil, err
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return nil, errors.New("sculpt owners: the mesh transform is not invertible")
	}
	owner, err := sculptVertexOwnersCtx(ctx, sc, f, inv, SculptOwnerPrimitive)
	if err != nil {
		return nil, err
	}
	o := &SculptOwnership{owner: owner}
	counts := make([]int, len(f.prims))
	total := 0
	for _, part := range o.owner {
		for _, id := range part {
			if id >= 0 {
				counts[id]++
			}
			total++
		}
	}
	o.Owners = make([]SculptOwnerUse, len(f.prims))
	for i := range f.prims {
		line, _ := sculptFindField(data, f.paths[i])
		u := SculptOwnerUse{Primitive: f.srcs[i], Field: f.label(f.paths[i]), Line: line, Vertices: counts[i]}
		if n := f.names[f.srcs[i]]; n != "" {
			u.Name = n + strings.TrimPrefix(f.paths[i], loaderr.Path("primitives", f.srcs[i]))
		}
		if total > 0 {
			u.VertexShare = math.Round(float64(counts[i])/float64(total)*1e6) / 1e6
		}
		o.Owners[i] = u
	}
	if !f.noMain {
		o.Fragments = f.mainFragments(sc, inv)
	}
	return o, nil
}

// sculptVertexOwners is the owner of every vertex of every part of sc in the view by: the primitive with the largest shape weight (shapeBlend), its group (-1 for none), the material with the most colour weight, as PaintSculpt assigns materials, or the bone with the most skin weight, as SkinSculpt binds them (-1 without bones). Ties go to the lower index.
func sculptVertexOwners(sc *Scene, f *SculptField, inv math3d.Mat4, by string) [][]int32 {
	out, _ := sculptVertexOwnersCtx(context.Background(), sc, f, inv, by)
	return out
}

func sculptVertexOwnersCtx(ctx context.Context, sc *Scene, f *SculptField, inv math3d.Mat4, by string) ([][]int32, error) {
	d := sc.Built.Drawables[0]
	out := make([][]int32, len(d.Parts))
	for pi := range d.Parts {
		pos := d.Parts[pi].Mesh.Positions
		ids := make([]int32, len(pos))
		if err := parallelChunksCtx(ctx, len(pos), func(lo, hi int) {
			w := make([]float64, len(f.prims))
			matW := make([]float64, len(f.materials))
			var ws *sculptWeightScratch
			if by == SculptOwnerBone && len(f.bones) > 0 {
				ws = newSculptWeightScratch(f)
			}
			for v := lo; v < hi; v++ {
				if (v&63) == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(pos[v])
				x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
				sf := f.surfaceField(sc.shellTag(pi, v))
				switch by {
				case SculptOwnerMaterial:
					sf.Blend(x, y, z, 0, w, nil, false)
					clear(matW)
					for i, wi := range w {
						matW[f.prims[i].mat] += wi
					}
					ids[v] = int32(argmax(matW))
				case SculptOwnerBone:
					ids[v] = -1
					if ws != nil {
						js, bw := sf.boneWeights(x, y, z, ws)
						ids[v] = int32(js[argmax([]float64{float64(bw.X), float64(bw.Y), float64(bw.Z), float64(bw.W)})])
					}
				default:
					sf.shapeBlend(x, y, z, w)
					i := argmax(w)
					switch {
					case i < 0 || w[i] <= 0:
						ids[v] = -1
					case by == SculptOwnerGroup:
						ids[v] = f.prims[i].group
					default:
						ids[v] = int32(i)
					}
				}
			}
		}); err != nil {
			return nil, err
		}
		out[pi] = ids
	}
	return out, nil
}

// argmax is the index of the largest value of w, the first on ties, or -1 for an empty w.
func argmax(w []float64) int {
	best := -1
	for i, v := range w {
		if best < 0 || v > w[best] {
			best = i
		}
	}
	return best
}

// mainFragments splits the main solid's triangles of sc (surface tag 0, positions mapped to sculpt space by inv) into pieces and returns every piece but the largest as a fragment.
func (f *SculptField) mainFragments(sc *Scene, inv math3d.Mat4) []SculptFragment {
	d := sc.Built.Drawables[0]
	ids := map[quantVert]int32{}
	var pos [][3]float64
	var tris [][3]int32
	for pi := range d.Parts {
		m := d.Parts[pi].Mesh
		weld := make([]int32, len(m.Positions))
		for v, p := range m.Positions {
			if sc.shellTag(pi, v) != 0 {
				weld[v] = -1
				continue
			}
			k := quantizeWorld(p)
			id, ok := ids[k]
			if !ok {
				id = int32(len(pos))
				ids[k] = id
				q := inv.TransformPoint(p)
				pos = append(pos, [3]float64{float64(q.X), float64(q.Y), float64(q.Z)})
			}
			weld[v] = id
		}
		for t := 0; t+2 < len(m.Indices); t += 3 {
			a, b, c := weld[m.Indices[t]], weld[m.Indices[t+1]], weld[m.Indices[t+2]]
			if a < 0 || b < 0 || c < 0 || a == b || b == c || a == c {
				continue
			}
			tris = append(tris, [3]int32{a, b, c})
		}
	}
	shells, shellOf := weldShells(pos, tris)
	if len(shells) < 2 {
		return nil
	}
	vertShell := make([]int, len(pos))
	for ti, t := range tris {
		for _, v := range t {
			vertShell[v] = shellOf[ti]
		}
	}
	var main [][3]float64
	members := make([][][3]float64, len(shells))
	for v, p := range pos {
		if k := vertShell[v]; k == 0 {
			main = append(main, p)
		} else {
			members[k] = append(members[k], p)
		}
	}
	w := make([]float64, len(f.prims))
	out := make([]SculptFragment, 0, len(shells)-1)
	for k := 1; k < len(shells); k++ {
		sh := &shells[k]
		c := sh.centroid()
		f.shapeBlend(c[0], c[1], c[2], w)
		out = append(out, SculptFragment{Owner: max(argmax(w), 0), Triangles: sh.tris, Size: sh.size(), Gap: shellGap(members[k], sh.lo, sh.hi, main), Centroid: c})
	}
	return out
}

// shellGap is the shortest distance between a vertex of frag, whose bounds are lo and hi, and a vertex of main. A main vertex farther from the bounds than the best distance so far cannot beat it, so only the vertices near the fragment are compared one by one.
func shellGap(frag [][3]float64, lo, hi [3]float64, main [][3]float64) float64 {
	best := math.Inf(1)
	for _, p := range main {
		var box float64
		for c := range 3 {
			if e := math.Max(lo[c]-p[c], p[c]-hi[c]); e > 0 {
				box += e * e
			}
		}
		if box >= best {
			continue
		}
		for _, q := range frag {
			if d := sq(p[0]-q[0]) + sq(p[1]-q[1]) + sq(p[2]-q[2]); d < best {
				best = d
			}
		}
	}
	return math.Sqrt(best)
}

// Diagnostics adds the findings ownership settles to ds, the diagnostics kiln sculpt collected before extracting the surface: a sculpt-fragment warning on the line of the primitive owning each fragment, a sculpt-primitive-buried note for every union primitive that owns no vertex, and it turns each sculpt-thin-feature warning into a note unless its primitive owns a fragment or no vertex, and each sculpt-thin-feature note about a fine tip or rim into a warning when its primitive, in any of its repeated copies, owns a fragment, so a warning stays exactly where the mesh shows the damage.
func (o *SculptOwnership) Diagnostics(file string, data []byte, f *SculptField, ds []diag.Diagnostic) []diag.Diagnostic {
	fragmented := map[int]bool{}
	// crumbs counts the fragments of each authored primitive, over its repeated copies, and firstCrumb is its largest one, since a tip note is reported once per authored primitive.
	crumbs := map[int]int{}
	firstCrumb := map[int]SculptFragment{}
	for _, fr := range o.Fragments {
		fragmented[fr.Owner] = true
		src := f.srcs[fr.Owner]
		if crumbs[src] == 0 {
			firstCrumb[src] = fr
		}
		crumbs[src]++
	}
	byPath := make(map[string]int, len(f.paths))
	for i, p := range f.paths {
		byPath[p] = i
	}
	for k := range ds {
		d := &ds[k]
		if d.Code != diag.CodeSculptThinFeature {
			continue
		}
		i, ok := byPath[d.Field]
		if !ok {
			continue
		}
		switch {
		case d.Severity == diag.Warning && !fragmented[i] && o.Owners[i].Vertices > 0:
			d.Severity = diag.Info
			d.Message += "; here it came out in one piece, so this is a note"
		case d.Severity == diag.Info && crumbs[f.srcs[i]] > 0:
			// A fine tip or rim is meant to round off, but this one crumbled into stray pieces, so it is not left alone.
			src := f.srcs[i]
			fr := firstCrumb[src]
			d.Severity = diag.Warning
			d.Message += fmt.Sprintf("; here it also left %s of the surface, each a sculpt-fragment warning on this line, so this is a warning", plural(crumbs[src], "stray piece", "stray pieces"))
			d.Fix = f.fragmentFix(fr.Owner, &f.prims[fr.Owner], f.tag(f.paths[fr.Owner]), fr)
		}
	}
	pieces := len(o.Fragments) + 1
	twin := f.mirrorTwins(o.Fragments)
	for k, fr := range o.Fragments {
		if twin[k] >= 0 && twin[k] < k {
			// The pair's warning went on its first fragment.
			continue
		}
		i := fr.Owner
		cp := &f.prims[i]
		label := f.tag(f.paths[i])
		line, col := sculptFindField(data, f.paths[i])
		msg := fmt.Sprintf("%s owns a stray piece of the surface, %d triangles %.3g m across, %.3g m from the main body, so the mesh is %d separate pieces", label, fr.Triangles, fr.Size, fr.Gap, pieces)
		switch ax := "xyz"[max(f.mirAx, 0)]; {
		case twin[k] >= 0:
			msg = fmt.Sprintf("%s owns two stray pieces of the surface, mirror images of each other across the %c = 0 plane, each %d triangles %.3g m across, %.3g m from the main body, so the mesh is %d separate pieces", label, ax, fr.Triangles, fr.Size, fr.Gap, pieces)
		case f.mirAx >= 0 && cp.mirrorAxis != "":
			side := "+"
			if fr.Centroid[f.mirAx] < 0 {
				side = "-"
			}
			msg = fmt.Sprintf("%s owns a stray piece of the surface on its %s%c side, %d triangles %.3g m across, %.3g m from the main body, so the mesh is %d separate pieces", label, side, ax, fr.Triangles, fr.Size, fr.Gap, pieces)
		}
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptFragment,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    f.paths[i],
			Message:  msg,
			Fix:      f.fragmentFix(i, cp, label, fr),
		})
	}
	for i := range f.prims {
		cp := &f.prims[i]
		if cp.op != "union" || o.Owners[i].Vertices > 0 {
			continue
		}
		line, col := sculptFindField(data, f.paths[i])
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeSculptPrimitiveBuried,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    f.paths[i],
			Message:  fmt.Sprintf("%s (%s) owns no vertex of the mesh: it lies inside other primitives, is cut away, or extracted nothing", f.tag(f.paths[i]), cp.shape),
			Fix:      "nothing, if it only fills the inside; otherwise move or grow it until it reaches the surface",
		})
	}
	return ds
}

// mirrorTwins pairs each fragment of a mirrored sculpt with its mirror image, another fragment of the same primitive whose centroid is its own reflected across the mirror plane to within a voxel and whose triangles differ by at most a tenth, so a pair is reported once: twin[k] is the index of fragment k's twin, -1 for none. A fragment centred on the plane is its own image and has none.
func (f *SculptField) mirrorTwins(frags []SculptFragment) []int {
	twin := make([]int, len(frags))
	for k := range twin {
		twin[k] = -1
	}
	if f.mirAx < 0 {
		return twin
	}
	for a := range frags {
		if twin[a] >= 0 || math.Abs(frags[a].Centroid[f.mirAx]) <= f.voxel {
			continue
		}
		for b := a + 1; b < len(frags); b++ {
			fa, fb := &frags[a], &frags[b]
			if twin[b] >= 0 || fa.Owner != fb.Owner || 10*absInt(fa.Triangles-fb.Triangles) > max(fa.Triangles, fb.Triangles) {
				continue
			}
			r := fb.Centroid
			r[f.mirAx] = -r[f.mirAx]
			if dist3(fa.Centroid, r) <= f.voxel {
				twin[a], twin[b] = b, a
				break
			}
		}
	}
	return twin
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// fragmentFix is the change that joins primitive i's fragment fr to the main body: where the primitive is thinner than two voxels, the resolution or thickness that samples it, the resolution that keeps a connection broken by sampling (a gap of at most two voxels), or else overlapping the primitive with the body. The primitive's thickness there is twice its depth at the fragment's centroid, when that lies inside it, so a tube tapering to a tip that crumbles is thin there however thick its root.
func (f *SculptField) fragmentFix(i int, cp *compiledPrim, label string, fr SculptFragment) string {
	sf, setRes := f.gridOf(i)
	t := primThickness(cp)
	if d, _ := f.primDistance(i, fr.Centroid[0], fr.Centroid[1], fr.Centroid[2]); d < 0 {
		t = math.Min(t, -2*d)
	}
	if t < sculptThinVoxels*sf.voxel {
		return sf.thinFix(setRes, cp, t)
	}
	gap := fr.Gap
	if gap <= sculptThinVoxels*sf.voxel {
		if res := sf.resolutionFor(sf.voxel / 2); res > 0 {
			return fmt.Sprintf("a connection thinner than two voxels of %.3g m broke in sampling: set %s to %d or more, or make %s at least %.3g m thick where it joins the body", sf.voxel, setRes, res, label, sculptThinVoxels*sf.voxel) + sf.separateHint(cp, sf.voxel)
		}
		return fmt.Sprintf("a connection thinner than two voxels of %.3g m broke in sampling: make %s at least %.3g m thick where it joins the body", sf.voxel, label, sculptThinVoxels*sf.voxel) + sf.separateHint(cp, sf.voxel)
	}
	return fmt.Sprintf("move or grow %s by %.3g m so it overlaps the body, or put it in a group with surface: separate if it is meant to stand apart", label, gap)
}

// View is the owner of every vertex of sc, per part, in the view by (SculptOwnerPrimitive, SculptOwnerGroup, SculptOwnerMaterial or SculptOwnerBone), and a legend of the owners holding at least one vertex in id order, without the screen positions only a camera gives: the primitive's index in the expanded list, the group's, the material's (0 the document's own) or the bone's, -1 for vertices of no group or no bone.
func (o *SculptOwnership) View(sc *Scene, f *SculptField, toWorld math3d.Mat4, data []byte, by string) ([][]int32, []SculptLegendEntry, error) {
	ids := o.owner
	if by != SculptOwnerPrimitive {
		inv, ok := toWorld.Inverse()
		if !ok {
			return nil, nil, errors.New("sculpt owners: the mesh transform is not invertible")
		}
		ids = sculptVertexOwners(sc, f, inv, by)
	}
	counts := map[int32]int{}
	total := 0
	for _, part := range ids {
		for _, id := range part {
			counts[id]++
			total++
		}
	}
	var legend []SculptLegendEntry
	for id := int32(-1); int(id) < max(len(f.prims), len(f.groups), len(f.materials), len(f.bones)); id++ {
		n := counts[id]
		if n == 0 {
			continue
		}
		e := SculptLegendEntry{ID: int(id), Colour: SculptOwnerColour(int(id)), VertexShare: math.Round(float64(n)/float64(total)*1e6) / 1e6}
		field := ""
		switch {
		case id < 0:
			e.Name = "(no " + by + ")"
		case by == SculptOwnerPrimitive:
			field, e.Name = f.paths[id], f.tag(f.paths[id])
		case by == SculptOwnerGroup:
			field, e.Name = loaderr.Path("groups", int(id)), f.groups[id].name
		case by == SculptOwnerMaterial:
			e.Name = f.materials[id].name
			if id > 0 {
				field = loaderr.Path("materials", int(id)-1)
			}
		default:
			field, e.Name = loaderr.Path("bones", int(id)), f.bones[id].name
		}
		if field != "" {
			e.Line, _ = sculptFindField(data, field)
		}
		legend = append(legend, e)
	}
	return ids, legend, nil
}

// SculptLegendEntry is one owner of a -preview-by view: its id in the view, name, line in the sculpt file (0 for none), colour in the preview, share of the mesh's vertices, and the mean of its vertices' positions in the preview, in pixels from the top-left corner.
type SculptLegendEntry struct {
	ID             int        `json:"id"`
	Name           string     `json:"name"`
	Line           int        `json:"line,omitempty"`
	Colour         string     `json:"colour"`
	VertexShare    float64    `json:"vertexShare"`
	ScreenCentroid [2]float64 `json:"screenCentroid"`
}

// sculptOwnerPalette is the fixed table of preview colours, sRGB, which owner id k takes entry k mod its length of; sculptNoOwnerColour is the colour of id -1.
var sculptOwnerPalette = [...][3]uint8{
	{230, 25, 75}, {60, 180, 75}, {67, 99, 216}, {245, 130, 49}, {145, 30, 180},
	{66, 212, 244}, {240, 50, 230}, {191, 239, 69}, {250, 190, 212}, {70, 153, 144},
	{220, 190, 255}, {154, 99, 36}, {255, 250, 200}, {128, 0, 0}, {170, 255, 195},
	{128, 128, 0}, {255, 216, 177}, {0, 0, 117}, {255, 225, 25}, {255, 255, 255},
}

var sculptNoOwnerColour = [3]uint8{128, 128, 128}

// SculptOwnerRGB is the sRGB preview colour of owner id.
func SculptOwnerRGB(id int) [3]uint8 {
	if id < 0 {
		return sculptNoOwnerColour
	}
	return sculptOwnerPalette[id%len(sculptOwnerPalette)]
}

// SculptOwnerColour is SculptOwnerRGB as "#rrggbb".
func SculptOwnerColour(id int) string {
	c := SculptOwnerRGB(id)
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}
