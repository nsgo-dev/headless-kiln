package sceneclothedit2

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// sculptShell is one separate shell: the group it belongs to, the member it is made of (-1 for a shell of the whole group), its field, the axis it is sampled on one side of and reflected across (-1 for none), its Taubin iterations, and the field path its diagnostics go on.
type sculptShell struct {
	Group  int `json:"-" yaml:"-" xml:"-"`
	Member int32
	Field  *SculptField
	Mirror int `json:"-" yaml:"-" xml:"-"`
	Smooth int
	Path   string
	// members are the primitives of its fold: the group's, or its member and the cuts that reach it.
	members []int32
}

// compileShells makes the shells of every separate group, in group declaration order and then member order, each sampled at its group's resolution or res.
func (f *SculptField) compileShells(res int, docMirror string) {
	for gi := range f.Groups {
		g := &f.Groups[gi]
		if !g.Separate || len(g.Members) == 0 {
			continue
		}
		f.joinHand(g)
		sets := [][]int32{g.Members}
		if g.PerMember {
			sets = f.memberSets(gi)
		}
		if f.primShell == nil {
			f.primShell = make([]int32, len(f.Prims))
		}
		for _, ms := range sets {
			sh := f.newShell(gi, ms, res, docMirror)
			for _, m := range ms {
				// A cut through several members counts as part of the first.
				if f.primShell[m] == 0 {
					f.primShell[m] = int32(len(f.Shells) + 1)
				}
			}
			f.Shells = append(f.Shells, sh)
		}
	}
}

// newShell is the shell of group gi made of the members ms.
func (f *SculptField) newShell(gi int, ms []int32, res int, docMirror string) sculptShell {
	g := &f.Groups[gi]
	sh := sculptShell{Group: gi, Member: -1, Smooth: g.Smooth, Path: loaderr.Path("groups", gi)}
	sub := *f
	sub.Shells, sub.primShell, sub.NoMain = nil, nil, false
	sub.Res, sub.ResKey = res, ""
	if g.Res > 0 {
		sub.Res, sub.ResKey = g.Res, g.ResKey
	}
	if g.PerMember {
		// The member and its cuts are all its shell's fold visits, so they are the group's only members there.
		sub.Groups = slices.Clone(f.Groups)
		sub.Groups[gi].Members = ms
		sh.Member, sh.Path = ms[0], f.Paths[ms[0]]
		sub.Res = pieceRes(&f.Prims[ms[0]], sub.Res, f.Draft)
	}
	// The shell's own members and every paint, in the order the fused fold would visit them: the members together at the group's first member, so a paint declared before the group is painted over by it and a later one paints over it, as when the group is fused. A blend shell's fold also visits the main solid's primitives, as the fused fold does.
	first := f.Groups[gi].Members[0]
	sub.order = make([]int32, 0, len(ms))
	placed := false
	for i := range f.Prims {
		if !placed && int32(i) >= first {
			sub.order = append(sub.order, ms...)
			placed = true
		}
		if f.Prims[i].Op == "paint" || (g.Blend && f.Prims[i].Group < 0) {
			sub.order = append(sub.order, int32(i))
		}
		if g.Blend && f.Prims[i].Group >= 0 && !f.Groups[f.Prims[i].Group].Separate && int32(i) == f.Groups[f.Prims[i].Group].Members[0] {
			sub.order = append(sub.order, f.Groups[f.Prims[i].Group].Members...)
		}
	}
	sh.members, sh.Field = ms, &sub
	f.sizeShell(&sh, docMirror)
	return sh
}

// joinHand gives the group of a hand a fillet with the arm when the two are of one colour, as bare skin is; out of a sleeve or a bracer the hand comes with a clean edge.
func (f *SculptField) joinHand(g *scenesculpt.CompiledGroup) {
	if g.Hand == nil || !(*g.Hand > 0) {
		return
	}
	hand := &f.Prims[g.Members[0]]
	if hand.Tube == nil || len(hand.Tube.Segs) == 0 {
		return
	}
	// The hand's first solid starts inside the arm.
	at := hand.Tube.Segs[0].A
	arm, deep := -1, 0.0
	for i := range f.Prims {
		p := &f.Prims[i]
		if p.Op != "union" || p.Group >= 0 && (f.Groups[p.Group].Separate || f.Groups[p.Group].Op != "union") {
			continue
		}
		if d := scenesculpt.EvalPrim(p, at[0], at[1], at[2]); d < deep {
			arm, deep = i, d
		}
	}
	if arm >= 0 && f.Prims[arm].Mat == hand.Mat && f.Prims[arm].Color == hand.Color {
		g.Blend, g.K = true, *g.Hand
	}
}

// mirrorsAbout reports whether every primitive of the main solid and every paint within reach of the members ms, or of their reflection, is mirrored itself, so the surface about ms is the same on both sides.
func (f *SculptField) mirrorsAbout(ms []int32, reach float64, docMirror string) bool {
	in := func(i int32) bool { return slices.Contains(ms, i) }
	lo, hi := scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, false)
	ax := scenesculpt.AxisIdx(docMirror)
	for i := range f.Prims {
		p := &f.Prims[i]
		if p.MirrorAxis != "" || in(int32(i)) || p.Op != "paint" && p.Group >= 0 && f.Groups[p.Group].Separate {
			continue
		}
		l, h := scenesculpt.PrimBounds(p)
		for range 2 {
			near := true
			for c := range 3 {
				near = near && l[c] <= hi[c]+reach && h[c] >= lo[c]-reach
			}
			if near {
				return false
			}
			l[ax], h[ax] = -h[ax], -l[ax]
		}
	}
	return true
}

// sizeShell gives sh's field the grid its resolution asks for, and sets the axis the shell is reflected across when one side of the mirror plane holds all of it.
func (f *SculptField) sizeShell(sh *sculptShell, docMirror string) {
	sub, g, ms := sh.Field, &f.Groups[sh.Group], sh.members
	sh.Mirror = -1
	in := func(i int32) bool { return slices.Contains(ms, i) }
	maxK, allMirror, anyMirror := 0.0, true, false
	for _, m := range ms {
		maxK = math.Max(maxK, f.Prims[m].K)
		mirrors := f.Prims[m].MirrorAxis != ""
		allMirror, anyMirror = allMirror && mirrors, anyMirror || mirrors
	}
	if g.Blend {
		// The fillet reaches k beyond the group's field, and the sculpt's other primitives need not mirror, so the shell is never sampled on one side and reflected, but for a hand with nothing one-sided about it.
		sub.Clip = sh.Group + 1
		maxK += g.K
		allMirror = allMirror && g.Hand != nil && f.mirrorsAbout(ms, maxK, docMirror)
	}
	lo, hi := scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, false)
	sub.MirAx = -1
	var half scenesculpt.SculptGridDims
	if anyMirror {
		ax := scenesculpt.AxisIdx(docMirror)
		if allMirror {
			// A shell whose box lies wholly on one side of the mirror plane is sampled there alone, at the voxel its own size gives, and its reflection is the mirror image of that surface.
			d := scenesculpt.SizeSculptGrid(lo, hi, maxK, sub.Res, -1)
			half = d
			top := d.MinB[ax] + float64([3]int{d.Nx, d.Ny, d.Nz}[ax])*d.Voxel
			if d.MinB[ax] > 0 || top < 0 {
				sub.setGrid(d)
				sh.Mirror = ax
				if sub.Clip != 0 {
					sub.clipAx = ax + 1
				}
				return
			}
		}
		lo, hi = scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, true)
		sub.MirAx = ax
	}
	d := scenesculpt.SizeSculptGrid(lo, hi, maxK, sub.Res, sub.MirAx)
	if half.Voxel > 0 && !f.Draft {
		// Two halves so close to the plane that they share a grid keep the voxel either would have alone: a brow or an ear just off the middle is sampled as finely as one farther out. The grid is at most about twice as long as a half's own, and the resolution an author reads and raises stays the half's.
		for res := sub.Res + 1; d.Voxel > half.Voxel && res <= 2*scenesculpt.SculptMaxResolution; res++ {
			d = scenesculpt.SizeSculptGrid(lo, hi, maxK, res, sub.MirAx)
		}
		d.Span, d.Inflation = half.Span, half.Inflation
	}
	sub.setGrid(d)
}

// surfaceField is the field of the surface tag names: the main solid for 0, shell k-1 for k.
func (f *SculptField) SurfaceField(tag int32) *SculptField {
	if tag <= 0 {
		return f
	}
	return f.Shells[tag-1].Field
}

// HasShells reports whether the sculpt has separate shells, which kiln sculpt then extracts, smooths and decimates one by one with BuildSculptShellScene.
func (f *SculptField) HasShells() bool { return len(f.Shells) > 0 }

// polygonizeShells extracts the main solid and then every shell, each on its own grid, refusing them once they sample more than maxTris triangles together, and adds up what dual contouring did across them; a reflected shell's feature vertices count twice, as its mirror image carries them too. A shell that extracts no surface gives an empty piece; when no surface extracts anything it is errSculptEmpty.
//
// The surfaces are extracted in parallel, each capped at what it could take alone, and then taken in order, each held to what the ones before it left, so the meshes, the counts and the first error are those of extracting them one after another.
func (f *SculptField) PolygonizeShells(maxTris int) ([]scenesculpt.SculptPiece, scenesculpt.SculptExtraction, error) {
	return f.PolygonizeShellsCtx(context.Background(), maxTris)
}

func (f *SculptField) PolygonizeShellsCtx(ctx context.Context, maxTris int) ([]scenesculpt.SculptPiece, scenesculpt.SculptExtraction, error) {
	return f.polygonizeShells(ctx, maxTris, nil)
}

// shellCounts are the triangles the grids of a sculpt's surfaces sample at the resolutions they have, without mirror images; shells is nil when they are not known.
type shellCounts struct {
	main   int
	shells []int
}

// errShellsOver is the error of polygonizeShells when the surfaces sample so much more than they may that it did not extract them all.
var errShellsOver = errors.New("the surfaces sample too many triangles")

// surelyOver is the share of the limit past which what the grids sample is over it whatever extracting does: that moves a few corners of a grid, and a few triangles with them.
const surelyOver = 1.25

// polygonizeShells is PolygonizeShellsCtx. With counts it fills them in, and extracts no more surfaces once they are surely over maxTris.
func (f *SculptField) polygonizeShells(ctx context.Context, maxTris int, counts *shellCounts) ([]scenesculpt.SculptPiece, scenesculpt.SculptExtraction, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, scenesculpt.SculptExtraction{}, err
	}
	type job struct {
		field  *SculptField
		tag    int32
		mirror int
		// est is the triangles the grid would sample, and mesh, ext and err the extraction when est fit the cap.
		est  int
		mesh render3d.Mesh
		ext  scenesculpt.SculptExtraction
		err  error
		// own makes the mesh of a surface that needs no grid, nil for any other, and gridded is what a grid would take for a tube laid without one.
		own     func() render3d.Mesh
		gridded int
	}
	var jobs []job
	if !f.NoMain {
		jobs = append(jobs, job{field: f, tag: 0, mirror: -1})
	}
	for k := range f.Shells {
		jobs = append(jobs, job{field: f.Shells[k].Field, tag: int32(k + 1), mirror: f.Shells[k].Mirror, own: f.ownMesh(int32(k + 1))})
	}
	// limit is the most a surface may sample with left triangles to go, half for a shell whose mirror image doubles it.
	limit := func(j *job, left int) int {
		if j.mirror >= 0 {
			return left / 2
		}
		return left
	}
	var sampled atomic.Int64
	over := func(more int) bool {
		return float64(sampled.Add(int64(more))) > surelyOver*float64(maxTris) && counts != nil
	}
	if err := scenesculpt.ParallelCtx(ctx, len(jobs), func(i int) {
		j := &jobs[i]
		if j.own != nil {
			j.mesh, j.mirror = j.own(), -1
			over(len(j.mesh.Indices) / 3)
			return
		}
		if m, gridded := f.sweptShell(j.tag); gridded > 0 {
			j.mesh, j.mirror, j.gridded = m, -1, gridded
			over(len(m.Indices) / 3)
			return
		}
		g, gerr := NewSculptGridCtx(ctx, j.field)
		if gerr != nil {
			j.err = gerr
			return
		}
		est, serr := g.sampledTrianglesCtx(ctx)
		if serr != nil {
			j.err = serr
			return
		}
		j.est = est
		if j.mirror >= 0 {
			est *= 2
		}
		if over(est) || j.est > limit(j, maxTris) {
			return
		}
		j.mesh, _, j.ext, j.err = j.field.extractGridCtx(ctx, g, maxTris)
	}); err != nil {
		return nil, scenesculpt.SculptExtraction{}, err
	}
	if counts != nil {
		*counts = shellCounts{}
		if slices.ContainsFunc(jobs, func(j job) bool { return j.err != nil }) {
			if over(0) {
				// Which error comes first is for extracting them all to say.
				return f.PolygonizeShellsCtx(ctx, maxTris)
			}
		} else {
			counts.shells = make([]int, len(f.Shells))
			for i := range jobs {
				if jobs[i].tag == 0 {
					counts.main = jobs[i].est
				} else {
					counts.shells[jobs[i].tag-1] = jobs[i].est
				}
			}
			if over(0) {
				return nil, scenesculpt.SculptExtraction{}, errShellsOver
			}
		}
	}

	var out []scenesculpt.SculptPiece
	ext := scenesculpt.SculptExtraction{SharpFeatures: make([]int, len(f.Sharp))}
	used := 0
	for i := range jobs {
		j := &jobs[i]
		if budget := limit(j, maxTris-used); j.est > budget {
			if used == 0 {
				return nil, ext, j.field.sampledLimitErr(j.est, budget)
			}
			return nil, ext, f.SharedLimitErr(j.tag, j.est, j.mirror >= 0, maxTris, out)
		}
		m, e, err := j.mesh, j.ext, j.err
		if j.tag > 0 && (errors.Is(err, scenesculpt.ErrSculptEmpty) || errors.Is(err, scenesculpt.ErrSculptNoTriangles)) {
			m, e, err = render3d.Mesh{}, scenesculpt.SculptExtraction{}, nil
		}
		if err != nil {
			return nil, ext, err
		}
		if j.mirror >= 0 && len(m.Indices) > 0 {
			m = scenesculpt.WithReflection(m, j.mirror)
			ext.Add(e)
		}
		ext.Add(e)
		out = append(out, scenesculpt.SculptPiece{Tag: j.tag, Mesh: m, Fixed: j.own != nil, Gridded: j.gridded})
		used += len(m.Indices) / 3
	}
	if used == 0 {
		return nil, ext, scenesculpt.ErrSculptEmpty
	}
	return out, ext, nil
}

// surfaceName is how an error names the surface tag names: the main solid, or a shell by its group and, with shells: member, its member.
func (f *SculptField) surfaceName(tag int32) string {
	if tag <= 0 {
		return "the main solid"
	}
	sh := &f.Shells[tag-1]
	name := fmt.Sprintf("%s (%s)", loaderr.Path("groups", sh.Group), f.Groups[sh.Group].Name)
	if sh.Member >= 0 {
		name += " member " + f.Label(sh.Path)
	}
	return name
}

// sharedLimitErr is the error of the surface tag names when it would sample est triangles (twice that with its mirror image when mirrored), more than what the surfaces extracted before it, done, left of the maxTris they share. It names the shared limit and every earlier surface's triangles, so it holds while only later surfaces change, and the resolution it suggests fits what is left.
func (f *SculptField) SharedLimitErr(tag int32, est int, mirrored bool, maxTris int, done []scenesculpt.SculptPiece) error {
	sf := f.SurfaceField(tag)
	used, largest, most := 0, int32(0), -1
	var took []string
	for _, pc := range done {
		n := len(pc.Mesh.Indices) / 3
		used += n
		if n == 0 {
			continue
		}
		took = append(took, fmt.Sprintf("%s %d", f.surfaceName(pc.Tag), n))
		if n > most {
			largest, most = pc.Tag, n
		}
	}
	left, tris, twice := maxTris-used, est, ""
	if mirrored {
		tris, twice = 2*est, " with its mirror image"
	}
	fit := max(scenesculpt.SculptMinResolution, int(float64(sf.Res)*math.Sqrt(float64(left)/float64(tris))*0.97))
	key := sf.ResKey
	if key == "" {
		key = "resolution"
	}
	return scenesculpt.SculptFieldErr(key, "%s at resolution %d samples about %d triangles%s, more than the %d left of the %d kiln sculpt extracts across every surface after the surfaces before it took theirs (%s): the triangles budget decimates only after extraction, so memory grows with the sampled triangles, about 1 GB per million; set resolution to about %d or less, or lower the resolution of %s, which took the most", f.surfaceName(tag), sf.Res, tris, twice, left, maxTris, strings.Join(took, ", "), fit, f.surfaceName(largest))
}

// memberSets are the folds of the shells of g, whose members are each a surface of its own: every union member with the cuts after it, as the fused group would cut it. A cut that stays clear of a member is left out of its fold. One written between members that reaches several of them, when it may have been meant for the one before it alone, leaves a note.
func (f *SculptField) memberSets(gi int) [][]int32 {
	g := &f.Groups[gi]
	var sets [][]int32
	cuts := map[int32]int{}
	for n, m := range g.Members {
		if f.Prims[m].Op != "union" {
			continue
		}
		set := []int32{m}
		if f.Prims[m].OwnMesh() {
			// An eye is a lens drawn without a grid, and feathers are vanes, which no cut shapes.
			sets = append(sets, set)
			continue
		}
		for _, c := range g.Members[n+1:] {
			if op := f.Prims[c].Op; op == "intersect" || op == "subtract" && (g.Deform != nil || f.cutReaches(g, c, m)) {
				set = append(set, c)
				cuts[c]++
			}
		}
		sets = append(sets, set)
	}
	later := false
	for _, c := range slices.Backward(g.Members) {
		if f.Prims[c].Op == "union" {
			later = true
		} else if later && cuts[c] > 1 {
			f.notes = append(f.notes, scenesculpt.SculptNote{Src: f.Srcs[c], Code: diag.CodeSculptMemberCut, Field: f.Paths[c] + ".op", Key: "op",
				Why: fmt.Sprintf("it cuts %d of the shells before it in group %q, every one it reaches", cuts[c], g.Name),
				Fix: "leave it when it should cut them all; to cut only one, make the cut smaller, or give that member and the cut a group of their own"})
		}
	}
	return sets
}

// cutReaches reports whether the boxes of cut c and member m of g, with their mirror images, meet within the cut's blend and the surface detail.
func (f *SculptField) cutReaches(g *scenesculpt.CompiledGroup, c, m int32) bool {
	reach := f.Prims[c].K
	for _, d := range []*scenesculpt.CompiledDetail{f.Detail, g.Detail, f.Prims[c].Detail, f.Prims[m].Detail} {
		if d != nil {
			reach += d.Amp
		}
	}
	boxes := func(i int32) [][2][3]float64 {
		lo, hi := scenesculpt.PrimBounds(&f.Prims[i])
		out := [][2][3]float64{{lo, hi}}
		if ax := f.Prims[i].MirrorAxis; ax != "" {
			k := scenesculpt.AxisIdx(ax)
			lo[k], hi[k] = -hi[k], -lo[k]
			out = append(out, [2][3]float64{lo, hi})
		}
		return out
	}
	for _, a := range boxes(c) {
		for _, b := range boxes(m) {
			if a[0][0]-reach <= b[1][0] && b[0][0] <= a[1][0]+reach && a[0][1]-reach <= b[1][1] && b[0][1] <= a[1][1]+reach && a[0][2]-reach <= b[1][2] && b[0][2] <= a[1][2]+reach {
				return true
			}
		}
	}
	return false
}

// fitShare is the least of a shell's resolution fitShells lowers it to. Below it the part would no longer look as written, so the limit stays an error.
const fitShare = .5

// PolygonizeFittedShellsCtx is PolygonizeShellsCtx for a sculpt that is built rather than measured: surfaces that sample more than maxTris triangles together do not fail where the largest shells fit at a resolution of at least half their own. Those are sampled at the finest that fits, which LoweredDiagnostics then warns of.
func (f *SculptField) PolygonizeFittedShellsCtx(ctx context.Context, maxTris int) ([]scenesculpt.SculptPiece, scenesculpt.SculptExtraction, error) {
	if f.Draft {
		return f.PolygonizeShellsCtx(ctx, maxTris)
	}
	var counts shellCounts
	pieces, ext, err := f.polygonizeShells(ctx, maxTris, &counts)
	if fe := (*scenesculpt.SculptFieldError)(nil); err == nil || err != errShellsOver && !errors.As(err, &fe) {
		return pieces, ext, err
	}
	over := err == errShellsOver
	was := make([]int, len(f.Shells))
	for k := range f.Shells {
		was[k] = f.Shells[k].Field.Res
	}
	for _, margin := range []float64{.97, .9} {
		ok, ferr := f.fitShells(ctx, was, int(margin*float64(maxTris)), &counts)
		if ferr != nil {
			return nil, ext, ferr
		}
		if !ok {
			break
		}
		pieces, got, perr := f.polygonizeShells(ctx, maxTris, &counts)
		if perr == nil {
			f.noteLowered(was, maxTris)
			return pieces, got, nil
		}
		if ctx.Err() != nil {
			return nil, got, ctx.Err()
		}
	}
	if over {
		// The error names what each surface took as it was written.
		for k := range f.Shells {
			if sh := &f.Shells[k]; sh.Field.Res != was[k] {
				sh.Field.Res = was[k]
				f.sizeShell(sh, f.mirrorAxis(sh.members))
			}
		}
		return f.PolygonizeShellsCtx(ctx, maxTris)
	}
	return nil, ext, err
}

// sweptShell is the surface of the shell tag names and how many triangles its grid would take, when it is a tube that thins out to an end, such as a lock of hair, whose skin is as close to it as a cell of the grid: a shell of a few hundred triangles then costs no grid of a hundred thousand, its end is whole however thin it is, and it looks the same whatever its neighbours are. The count is 0 for any other surface.
func (f *SculptField) sweptShell(tag int32) (render3d.Mesh, int) {
	if tag == 0 || !f.sweepable(tag) {
		return render3d.Mesh{}, 0
	}
	sh := &f.Shells[tag-1]
	p := &f.Prims[sh.Member]
	if p.Detail != nil && p.Detail.Amp > 0 {
		return render3d.Mesh{}, 0
	}
	m, off := p.Skin()
	// Where the skin strays further, or a bend turns it over, the grid is closer.
	if off > sh.Field.InternalVoxel {
		return render3d.Mesh{}, 0
	}
	if across := sh.across(); across >= 0 {
		m = scenesculpt.WithReflection(m, across)
	}
	// Three triangles for the square of a cell is what a grid makes of a surface that lies askew in it.
	return m, max(int(3*scenesculpt.MeshArea(m)/(sh.Field.InternalVoxel*sh.Field.InternalVoxel)), 1)
}

// turned tells of a triangle whether it faces into the surface tag names: whether all its corners say so, for the middle of one may lie deep in a thin rim, where another side is nearer.
func (f *SculptField) turned(tag int32) func(a, b, c math3d.Vec3) bool {
	sf := f.SurfaceField(tag)
	at := func(p math3d.Vec3) float64 { return sf.SDF(float64(p.X), float64(p.Y), float64(p.Z)) }
	return func(a, b, c math3d.Vec3) bool {
		step := b.Sub(a).Cross(c.Sub(a)).Norm().Scale(float32(sf.InternalVoxel / 25))
		for _, p := range [3]math3d.Vec3{a, b, c} {
			if at(p.Add(step)) >= at(p.Sub(step)) {
				return false
			}
		}
		return true
	}
}

// TurnedOver counts the triangles of m, a mesh of the surface tag names, that face into it.
func (f *SculptField) TurnedOver(tag int32, m render3d.Mesh) int {
	turned, n := f.turned(tag), 0
	for i := 0; i < len(m.Indices); i += 3 {
		if turned(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]) {
			n++
			println("DBGT", len(m.Indices)/3, i/3, int(1e5*m.Positions[m.Indices[i]].X), int(1e5*m.Positions[m.Indices[i]].Y), int(1e5*m.Positions[m.Indices[i]].Z), int(1e5*m.Positions[m.Indices[i+1]].Y), int(1e5*m.Positions[m.Indices[i+2]].Y), m.Indices[i], m.Indices[i+1], m.Indices[i+2], len(m.Positions))
		}
	}
	return n
}

// TurnBack turns the triangles of m, a closed mesh of the surface tag names, that face into it: one and a neighbour are replaced by the two the other diagonal makes of them, where both of those face out.
func (f *SculptField) TurnBack(tag int32, m render3d.Mesh) {
	turned := f.turned(tag)
	out := func(a, b, c uint32) bool { return !turned(m.Positions[a], m.Positions[b], m.Positions[c]) }
	// across is the corner that the edge from a to b has on its left, and where its triangle is.
	across := func(a, b uint32) (corner uint32, at int) {
		for i := 0; i < len(m.Indices); i += 3 {
			for k := range 3 {
				if m.Indices[i+k] == a && m.Indices[i+(k+1)%3] == b {
					return m.Indices[i+(k+2)%3], i
				}
			}
		}
		return 0, -1
	}
	for i := 0; i < len(m.Indices); i += 3 {
		if t := m.Indices[i : i+3]; out(t[0], t[1], t[2]) {
			continue
		}
		for k := range 3 {
			a, b, c := m.Indices[i+k], m.Indices[i+(k+1)%3], m.Indices[i+(k+2)%3]
			d, at := across(b, a)
			if at < 0 || d == c || !out(a, d, c) || !out(d, b, c) {
				continue
			}
			// The other diagonal may be an edge of other triangles already.
			if _, there := across(c, d); there >= 0 {
				continue
			}
			if _, there := across(d, c); there >= 0 {
				continue
			}
			copy(m.Indices[i:], []uint32{a, d, c})
			copy(m.Indices[at:], []uint32{d, b, c})
			break
		}
	}
}

// sweepable reports whether the shell tag names is one tube that thins out to an end, with no more to its shape.
func (f *SculptField) sweepable(tag int32) bool {
	sh := &f.Shells[tag-1]
	if g := &f.Groups[sh.Group]; f.Detail != nil || f.deform != nil || sh.Member < 0 || len(sh.members) != 1 || g.Blend || g.Detail != nil || g.Deform != nil {
		return false
	}
	_, ok := f.Prims[sh.Member].Thinnest()
	return ok
}

// across is the axis of the plane the shell has a mirror image beyond, -1 for none.
func (sh *sculptShell) across() int {
	if sh.Mirror >= 0 {
		return sh.Mirror
	}
	return sh.Field.MirAx
}

// BrokenTubesCtx tells which of pieces are tubes that thin out to an end, such as the locks of a head of hair, in a group where the grid was too coarse for one of them: where a tube gets thinner than a cell it has holes or comes apart into crumbs. SweepTube gives such a piece its surface without a grid.
func (f *SculptField) BrokenTubesCtx(ctx context.Context, pieces []scenesculpt.SculptPiece) ([]bool, error) {
	broken := make([]bool, len(pieces))
	if f.Draft || f.Detail != nil || f.deform != nil {
		return broken, nil
	}
	tips, faulty := make([]bool, len(pieces)), make([]bool, len(pieces))
	if err := scenesculpt.ParallelCtx(ctx, len(pieces), func(k int) {
		pc := &pieces[k]
		if pc.Tag == 0 || pc.Fixed || pc.Gridded > 0 || len(pc.Mesh.Indices) == 0 || !f.sweepable(pc.Tag) {
			return
		}
		sh := &f.Shells[pc.Tag-1]
		tips[k] = true
		if least, _ := f.Prims[sh.Member].Thinnest(); least >= sh.Field.InternalVoxel {
			return
		}
		surfaces := 1
		if sh.across() >= 0 {
			surfaces = 2
		}
		faulty[k] = meshFaults(pc.Mesh, surfaces) > 0
	}); err != nil {
		return nil, err
	}
	// The ends of a broken tube's siblings are to look like its own.
	groups := map[int]bool{}
	for k, bad := range faulty {
		if bad {
			groups[f.Shells[pieces[k].Tag-1].Group] = true
		}
	}
	for k := range pieces {
		broken[k] = tips[k] && groups[f.Shells[pieces[k].Tag-1].Group]
	}
	return broken, nil
}

// SweepTube is the surface of the tube of pc, a piece BrokenTubesCtx told of, and of its mirror image, in about tris triangles.
func (f *SculptField) SweepTube(pc *scenesculpt.SculptPiece, tris int) render3d.Mesh {
	sh := &f.Shells[pc.Tag-1]
	across := sh.across()
	if across < 0 {
		return f.Prims[sh.Member].Sweep(tris)
	}
	return scenesculpt.WithReflection(f.Prims[sh.Member].Sweep(tris/2), across)
}

// CoarseSkin is the mesh of pc, a tube laid without a grid, in at most tris triangles.
func (f *SculptField) CoarseSkin(pc *scenesculpt.SculptPiece, tris int) render3d.Mesh {
	sh, m := &f.Shells[pc.Tag-1], pc.Mesh
	p, across := &f.Prims[sh.Member], sh.across()
	if across < 0 {
		return p.Coarse(m, tris)
	}
	n := len(m.Positions) / 2
	return scenesculpt.WithReflection(p.Coarse(render3d.Mesh{Positions: m.Positions[:n], Normals: m.Normals[:n], Indices: m.Indices[:len(m.Indices)/2]}, tris/2), across)
}

// Lowered reports whether extracting f's shells sampled one at less than its resolution.
func (f *SculptField) Lowered() bool { return len(f.lowered) > 0 }

// fitShells lowers the resolution of the shells that sample the most, all to one count, until the surfaces sample at most maxTris triangles together, and reports whether that leaves each at least fitShare of was, its resolution as written. Shells smaller than that count keep theirs. counts are what the surfaces sample now, where they are known.
func (f *SculptField) fitShells(ctx context.Context, was []int, maxTris int, counts *shellCounts) (bool, error) {
	est, fixed := make([]float64, len(f.Shells)), make([]float64, len(f.Shells))
	main := 0.0
	known := counts.shells != nil
	count := func(sf *SculptField, n int) (float64, error) {
		if known {
			return float64(n), nil
		}
		g, err := NewSculptGridCtx(ctx, sf)
		if err != nil {
			return 0, err
		}
		n, err = g.sampledTrianglesCtx(ctx)
		return float64(n), err
	}
	errs := make([]error, len(f.Shells)+1)
	if err := scenesculpt.ParallelCtx(ctx, len(f.Shells)+1, func(k int) {
		if k == len(f.Shells) {
			if !f.NoMain {
				main, errs[k] = count(f, counts.main)
			}
			return
		}
		if own := f.ownMesh(int32(k + 1)); own != nil {
			// An eye or a feather has the triangles it has, whatever the resolution.
			fixed[k] = float64(len(own().Indices) / 3)
			return
		}
		if m, gridded := f.sweptShell(int32(k + 1)); gridded > 0 {
			fixed[k] = float64(len(m.Indices) / 3)
			return
		}
		n := 0
		if known {
			n = counts.shells[k]
		}
		est[k], errs[k] = count(f.Shells[k].Field, n)
		if f.Shells[k].Mirror >= 0 {
			est[k] *= 2
		}
	}); err != nil {
		return false, err
	}
	if err := errors.Join(errs...); err != nil {
		return false, err
	}
	// The count every larger shell comes down to: what the smaller ones leave, shared by the rest.
	left, level := float64(maxTris)-main, 0.0
	for _, n := range fixed {
		left -= n
	}
	sorted := slices.Sorted(slices.Values(est))
	for i, n := range sorted {
		if level = left / float64(len(sorted)-i); n > level {
			break
		}
		left -= n
	}
	if level <= 0 {
		return false, nil
	}
	for k := range f.Shells {
		if est[k] <= level {
			continue
		}
		sf := f.Shells[k].Field
		res := int(float64(sf.Res) * math.Sqrt(level/est[k]))
		if res < scenesculpt.SculptMinResolution || float64(res) < fitShare*float64(was[k]) {
			return false, nil
		}
		sf.Res = res
		f.sizeShell(&f.Shells[k], f.mirrorAxis(f.Shells[k].members))
	}
	return true, nil
}

// mirrorAxis is the axis the primitives ms mirror across, "" when none does.
func (f *SculptField) mirrorAxis(ms []int32) string {
	for _, m := range ms {
		if ax := f.Prims[m].MirrorAxis; ax != "" {
			return ax
		}
	}
	return ""
}

// noteLowered records, one note for each group, the shells whose resolution is no longer was.
func (f *SculptField) noteLowered(was []int, maxTris int) {
	f.lowered = nil
	done := map[int]bool{}
	for k := range f.Shells {
		sh := &f.Shells[k]
		if sh.Field.Res == was[k] || done[sh.Group] {
			continue
		}
		done[sh.Group] = true
		n, least := 0, sh.Field.Res
		for j := range f.Shells {
			if f.Shells[j].Group == sh.Group && f.Shells[j].Field.Res != was[j] {
				n++
				least = min(least, f.Shells[j].Field.Res)
			}
		}
		which := "the group's shell was"
		if sh.Member >= 0 {
			which = fmt.Sprintf("%d of the group's shells were", n)
			if n == 1 {
				which = "one of the group's shells was"
			}
		}
		field, path := sh.Field.ResKey, loaderr.Path("groups", sh.Group)
		if field == "" {
			field = path
		}
		f.lowered = append(f.lowered, scenesculpt.SculptNote{Src: k, Code: diag.CodeSculptResolutionLowered, Field: field, Key: path,
			Why: fmt.Sprintf("%s sampled at resolution %d, not %d: every surface together would take more than the %d triangles kiln sculpt extracts", which, least, was[k], maxTris),
			Fix: fmt.Sprintf("set resolution: %d on the group to say so, or lower the resolution of the sculpt's other surfaces to give it more", least)})
	}
}

// LoweredDiagnostics warns, with sculpt-resolution-lowered, of the groups whose shells were sampled at less than their resolution to fit the triangles all surfaces share. It is empty until the surfaces are extracted.
func LoweredDiagnostics(file string, data []byte, f *SculptField) []diag.Diagnostic {
	return scenesculpt.NoteDiagnostics(file, data, f.lowered, f.groupTag)
}

// ChangedDiagnostics are the warnings of f that say the sculpt was built another way than its file reads: the order of its covers and the resolution of its shells. A build that reports nothing else of a sculpt, as an assembly's, reports these.
func ChangedDiagnostics(file string, data []byte, f *SculptField) []diag.Diagnostic {
	var moved []scenesculpt.SculptNote
	for _, n := range f.notes {
		if n.Code == diag.CodeSculptOrder {
			moved = append(moved, n)
		}
	}
	return append(scenesculpt.NoteDiagnostics(file, data, moved, f.Tag), LoweredDiagnostics(file, data, f)...)
}

// groupTag prints a group's field path with the group's name.
func (f *SculptField) groupTag(path string) string {
	for gi := range f.Groups {
		if p := loaderr.Path("groups", gi); path == p || path == p+".resolution" {
			return p + " (" + f.Groups[gi].Name + ")"
		}
	}
	return path
}
