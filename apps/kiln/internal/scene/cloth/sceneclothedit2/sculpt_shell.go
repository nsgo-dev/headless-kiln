package sceneclothedit2

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneeyes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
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
}

// compileShells makes the shells of every separate group, in group declaration order and then member order, each sampled at its group's resolution or res.
func (f *SculptField) compileShells(res int, docMirror string) {
	for gi := range f.Groups {
		g := &f.Groups[gi]
		if !g.Separate || len(g.Members) == 0 {
			continue
		}
		sets := [][]int32{g.Members}
		if g.PerMember {
			sets = sets[:0]
			for _, m := range g.Members {
				sets = append(sets, []int32{m})
			}
		}
		if f.primShell == nil {
			f.primShell = make([]int32, len(f.Prims))
		}
		for _, ms := range sets {
			sh := f.newShell(gi, ms, res, docMirror)
			for _, m := range ms {
				f.primShell[m] = int32(len(f.Shells) + 1)
			}
			f.Shells = append(f.Shells, sh)
		}
	}
}

// newShell is the shell of group gi made of the members ms.
func (f *SculptField) newShell(gi int, ms []int32, res int, docMirror string) sculptShell {
	g := &f.Groups[gi]
	sh := sculptShell{Group: gi, Member: -1, Mirror: -1, Smooth: g.Smooth, Path: loaderr.Path("groups", gi)}
	sub := *f
	sub.Shells, sub.primShell, sub.NoMain = nil, nil, false
	sub.Res, sub.ResKey = res, ""
	if g.Res > 0 {
		sub.Res, sub.ResKey = g.Res, g.ResKey
	}
	if g.PerMember {
		// The member is the only one its shell's fold visits, so it is the group's only member there.
		sub.Groups = slices.Clone(f.Groups)
		sub.Groups[gi].Members = ms
		sh.Member, sh.Path = ms[0], f.Paths[ms[0]]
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
	in := func(i int32) bool { return slices.Contains(ms, i) }
	maxK, allMirror, anyMirror := 0.0, true, false
	for _, m := range ms {
		maxK = math.Max(maxK, f.Prims[m].K)
		mirrors := f.Prims[m].MirrorAxis != ""
		allMirror, anyMirror = allMirror && mirrors, anyMirror || mirrors
	}
	if g.Blend {
		// The fillet reaches k beyond the group's field, and the sculpt's other primitives need not mirror, so the shell is never sampled on one side and reflected.
		sub.Clip = gi + 1
		maxK += g.K
		allMirror = false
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
				sh.Field = &sub
				return sh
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
	sh.Field = &sub
	return sh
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
		// lens is the eye the surface is, whose mesh needs no grid.
		lens *sceneeyes.Lens
	}
	var jobs []job
	if !f.NoMain {
		jobs = append(jobs, job{field: f, tag: 0, mirror: -1})
	}
	for k := range f.Shells {
		jobs = append(jobs, job{field: f.Shells[k].Field, tag: int32(k + 1), mirror: f.Shells[k].Mirror, lens: f.Lens(int32(k + 1))})
	}
	// limit is the most a surface may sample with left triangles to go, half for a shell whose mirror image doubles it.
	limit := func(j *job, left int) int {
		if j.mirror >= 0 {
			return left / 2
		}
		return left
	}
	if err := scenesculpt.ParallelCtx(ctx, len(jobs), func(i int) {
		j := &jobs[i]
		if j.lens != nil {
			j.mesh, j.mirror = j.lens.Mesh(f.Draft), -1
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
		if j.est = est; j.est > limit(j, maxTris) {
			return
		}
		j.mesh, _, j.ext, j.err = j.field.extractGridCtx(ctx, g, maxTris)
	}); err != nil {
		return nil, scenesculpt.SculptExtraction{}, err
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
		out = append(out, scenesculpt.SculptPiece{Tag: j.tag, Mesh: m, Fixed: j.lens != nil})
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
