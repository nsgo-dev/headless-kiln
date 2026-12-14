package scene

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// A blend group with surface: separate is left out of the sculpt's main fold and polygonized as shells of its own: one of the whole group's field (shells: group) or one of each member (shells: member), each over its own bounds at its own resolution. Overlapping thin parts, such as feathers, scales or layered cloth, then stay distinct closed surfaces however close they lie, where one field always welds them into one slab once they are closer than about two voxels.
//
// A shell is a SculptField sharing the sculpt's primitives, materials and bones, whose fold visits only its members and then every paint, and whose grid covers its members alone. A blend shell's fold also visits the main solid's primitives, as the fused group's would, and is cut to where its group's field is within the group's k (clipTo), so it is the fused surface around the group, meshed at the group's resolution, and meets the main solid where the fillet ends rather than along a crease. Everything that reads a field (Polygonize, Blend, the bone weights and the colour bake) works on it unchanged, and each vertex of the final mesh carries the tag of the surface it came from, so its colour, material and bone weights come from that surface's members.

// sculptMaxSmooth is the most Taubin iterations a group's smooth may ask for, -smooth's limit.
const sculptMaxSmooth = 50

// sculptShell is one separate shell: the group it belongs to, the member it is made of (-1 for a shell of the whole group), its field, the axis it is sampled on one side of and reflected across (-1 for none), its Taubin iterations, and the field path its diagnostics go on.
type sculptShell struct {
	group  int
	member int32
	field  *SculptField
	mirror int
	smooth int
	path   string
}

// compileGroupSurface validates the surface, shells, resolution and smooth of the group g into cg; field names g's keys.
func compileGroupSurface(cg *compiledGroup, g *SculptGroup, field func(string) string) error {
	switch strings.ToLower(strings.TrimSpace(g.Surface)) {
	case "", "fused":
	case "separate":
		cg.separate = true
	default:
		return sculptFieldErr(field("surface"), "unknown surface %q (want fused or separate)", g.Surface)
	}
	if cg.separate && cg.op != "union" {
		return sculptFieldErrFix(field("surface"), "drop surface: separate, or make the group a union", "a %s group cuts the sculpt's surface, so it cannot be a separate surface of its own", cg.op)
	}
	needs := func(key string) error {
		return sculptFieldErrFix(field(key), "set surface: separate on the group, or drop "+key, "%s applies to a group's own shells, so it needs surface: separate", key)
	}
	switch strings.ToLower(strings.TrimSpace(g.Shells)) {
	case "", "group":
		if strings.TrimSpace(g.Shells) != "" && !cg.separate {
			return needs("shells")
		}
	case "member":
		if !cg.separate {
			return needs("shells")
		}
		cg.perMember = true
	default:
		return sculptFieldErr(field("shells"), "unknown shells %q (want group or member)", g.Shells)
	}
	if g.Resolution != nil {
		if !cg.separate {
			return needs("resolution")
		}
		if r := *g.Resolution; r < SculptMinResolution || r > SculptMaxResolution {
			return sculptFieldErr(field("resolution"), "must be between %d and %d, got %d", SculptMinResolution, SculptMaxResolution, r)
		}
		cg.res, cg.resKey = *g.Resolution, field("resolution")
	}
	if g.Blend {
		if !cg.separate {
			return needs("blend")
		}
		cg.blend = true
	}
	if g.Smooth != nil {
		if !cg.separate {
			return needs("smooth")
		}
		if s := *g.Smooth; s < 0 || s > sculptMaxSmooth {
			return sculptFieldErr(field("smooth"), "must be between 0 and %d, got %d", sculptMaxSmooth, s)
		}
		cg.smooth = *g.Smooth
	}
	return nil
}

// checkMainStart checks that the main solid, the primitives order visits, starts with a union, as the first primitive starts the sculpt: when the first primitive is in a separate group, the first one outside such groups starts it. noMain reports that order holds no solid primitive at all.
func checkMainStart(prims []compiledPrim, groups []compiledGroup, order []int32, paths []string) (noMain bool, err error) {
	for _, i := range order {
		cp := &prims[i]
		switch {
		case cp.op == "paint":
			continue
		case i == 0:
			// CompileSculpt has checked the first primitive and its group already.
		case cp.group >= 0 && groups[cp.group].op != "union":
			g := &groups[cp.group]
			return false, sculptFieldErr(loaderr.Path("groups", int(cp.group), "op"), "group %q starts the main solid, as the primitives before it are in separate groups, so it must be a union, got %q", g.name, g.op)
		case cp.group < 0 && cp.op != "union":
			return false, sculptFieldErr(subPath(paths[i], "op"), "the primitive starts the main solid, as the primitives before it are in separate groups, so it must be a union, got %q", cp.op)
		}
		return false, nil
	}
	return true, nil
}

// shellBounds is the bounding box of the union primitives include accepts, and of their reflections when reflect is set and they mirror, each grown by its group's and the document's detail, which move the surface.
func shellBounds(prims []compiledPrim, groups []compiledGroup, docDetail *compiledDetail, include func(int32) bool, reflect bool) (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range prims {
		cp := &prims[i]
		if cp.op != "union" || !include(int32(i)) {
			continue
		}
		plo, phi := primBounds(cp)
		if cp.group >= 0 {
			if gd := groups[cp.group].detail; gd != nil {
				for c := range 3 {
					plo[c] -= gd.amp
					phi[c] += gd.amp
				}
			}
			if gdef := groups[cp.group].deform; gdef != nil {
				plo, phi = gdef.bounds(plo, phi)
			}
		}
		if docDetail != nil && docDetail.amp > 0 {
			for c := range 3 {
				plo[c] -= docDetail.amp
				phi[c] += docDetail.amp
			}
		}
		for c := range 3 {
			lo[c], hi[c] = math.Min(lo[c], plo[c]), math.Max(hi[c], phi[c])
		}
		if reflect && cp.mirrorAxis != "" {
			ax := axisIdx(cp.mirrorAxis)
			lo[ax], hi[ax] = math.Min(lo[ax], -phi[ax]), math.Max(hi[ax], -plo[ax])
		}
	}
	return lo, hi
}

// compileShells makes the shells of every separate group, in group declaration order and then member order, each sampled at its group's resolution or res.
func (f *SculptField) compileShells(res int, docMirror string) {
	for gi := range f.groups {
		g := &f.groups[gi]
		if !g.separate || len(g.members) == 0 {
			continue
		}
		sets := [][]int32{g.members}
		if g.perMember {
			sets = sets[:0]
			for _, m := range g.members {
				sets = append(sets, []int32{m})
			}
		}
		if f.primShell == nil {
			f.primShell = make([]int32, len(f.prims))
		}
		for _, ms := range sets {
			sh := f.newShell(gi, ms, res, docMirror)
			for _, m := range ms {
				f.primShell[m] = int32(len(f.shells) + 1)
			}
			f.shells = append(f.shells, sh)
		}
	}
}

// newShell is the shell of group gi made of the members ms.
func (f *SculptField) newShell(gi int, ms []int32, res int, docMirror string) sculptShell {
	g := &f.groups[gi]
	sh := sculptShell{group: gi, member: -1, mirror: -1, smooth: g.smooth, path: loaderr.Path("groups", gi)}
	sub := *f
	sub.shells, sub.primShell, sub.noMain = nil, nil, false
	sub.res, sub.resKey = res, ""
	if g.res > 0 {
		sub.res, sub.resKey = g.res, g.resKey
	}
	if g.perMember {
		// The member is the only one its shell's fold visits, so it is the group's only member there.
		sub.groups = slices.Clone(f.groups)
		sub.groups[gi].members = ms
		sh.member, sh.path = ms[0], f.paths[ms[0]]
	}
	// The shell's own members and every paint, in the order the fused fold would visit them: the members together at the group's first member, so a paint declared before the group is painted over by it and a later one paints over it, as when the group is fused. A blend shell's fold also visits the main solid's primitives, as the fused fold does.
	first := f.groups[gi].members[0]
	sub.order = make([]int32, 0, len(ms))
	placed := false
	for i := range f.prims {
		if !placed && int32(i) >= first {
			sub.order = append(sub.order, ms...)
			placed = true
		}
		if f.prims[i].op == "paint" || (g.blend && f.prims[i].group < 0) {
			sub.order = append(sub.order, int32(i))
		}
		if g.blend && f.prims[i].group >= 0 && !f.groups[f.prims[i].group].separate && int32(i) == f.groups[f.prims[i].group].members[0] {
			sub.order = append(sub.order, f.groups[f.prims[i].group].members...)
		}
	}
	in := func(i int32) bool { return slices.Contains(ms, i) }
	maxK, allMirror, anyMirror := 0.0, true, false
	for _, m := range ms {
		maxK = math.Max(maxK, f.prims[m].k)
		mirrors := f.prims[m].mirrorAxis != ""
		allMirror, anyMirror = allMirror && mirrors, anyMirror || mirrors
	}
	if g.blend {
		// The fillet reaches k beyond the group's field, and the sculpt's other primitives need not mirror, so the shell is never sampled on one side and reflected.
		sub.clip = gi + 1
		maxK += g.k
		allMirror = false
	}
	lo, hi := shellBounds(f.prims, f.groups, f.detail, in, false)
	sub.mirAx = -1
	if anyMirror {
		ax := axisIdx(docMirror)
		if allMirror {
			// A shell whose box lies wholly on one side of the mirror plane is sampled there alone, at the voxel its own size gives, and its reflection is the mirror image of that surface.
			d := sizeSculptGrid(lo, hi, maxK, sub.res, -1)
			top := d.minB[ax] + float64([3]int{d.nx, d.ny, d.nz}[ax])*d.voxel
			if d.minB[ax] > 0 || top < 0 {
				sub.setGrid(d)
				sh.mirror = ax
				sh.field = &sub
				return sh
			}
		}
		lo, hi = shellBounds(f.prims, f.groups, f.detail, in, true)
		sub.mirAx = ax
	}
	sub.setGrid(sizeSculptGrid(lo, hi, maxK, sub.res, sub.mirAx))
	sh.field = &sub
	return sh
}

// surfaceField is the field of the surface tag names: the main solid for 0, shell k-1 for k.
func (f *SculptField) surfaceField(tag int32) *SculptField {
	if tag <= 0 {
		return f
	}
	return f.shells[tag-1].field
}

// HasShells reports whether the sculpt has separate shells, which kiln sculpt then extracts, smooths and decimates one by one with BuildSculptShellScene.
func (f *SculptField) HasShells() bool { return len(f.shells) > 0 }

// sculptPiece is one extracted surface: the main solid (tag 0) or a shell (tag k for shell k-1), with an empty mesh when the shell extracted no surface.
type sculptPiece struct {
	tag  int32
	mesh render3d.Mesh
}

// polygonizeShells extracts the main solid and then every shell, each on its own grid, refusing them once they sample more than maxTris triangles together, and adds up what dual contouring did across them; a reflected shell's feature vertices count twice, as its mirror image carries them too. A shell that extracts no surface gives an empty piece; when no surface extracts anything it is errSculptEmpty.
//
// The surfaces are extracted in parallel, each capped at what it could take alone, and then taken in order, each held to what the ones before it left, so the meshes, the counts and the first error are those of extracting them one after another.
func (f *SculptField) polygonizeShells(maxTris int) ([]sculptPiece, SculptExtraction, error) {
	return f.polygonizeShellsCtx(context.Background(), maxTris)
}

func (f *SculptField) polygonizeShellsCtx(ctx context.Context, maxTris int) ([]sculptPiece, SculptExtraction, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, SculptExtraction{}, err
	}
	type job struct {
		field  *SculptField
		tag    int32
		mirror int
		// est is the triangles the grid would sample, and mesh, ext and err the extraction when est fit the cap.
		est  int
		mesh render3d.Mesh
		ext  SculptExtraction
		err  error
	}
	var jobs []job
	if !f.noMain {
		jobs = append(jobs, job{field: f, tag: 0, mirror: -1})
	}
	for k := range f.shells {
		jobs = append(jobs, job{field: f.shells[k].field, tag: int32(k + 1), mirror: f.shells[k].mirror})
	}
	// limit is the most a surface may sample with left triangles to go, half for a shell whose mirror image doubles it.
	limit := func(j *job, left int) int {
		if j.mirror >= 0 {
			return left / 2
		}
		return left
	}
	if err := parallelCtx(ctx, len(jobs), func(i int) {
		j := &jobs[i]
		g, gerr := newSculptGridCtx(ctx, j.field)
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
		return nil, SculptExtraction{}, err
	}

	var out []sculptPiece
	ext := SculptExtraction{SharpFeatures: make([]int, len(f.sharp))}
	used := 0
	for i := range jobs {
		j := &jobs[i]
		if budget := limit(j, maxTris-used); j.est > budget {
			if used == 0 {
				return nil, ext, j.field.sampledLimitErr(j.est, budget)
			}
			return nil, ext, f.sharedLimitErr(j.tag, j.est, j.mirror >= 0, maxTris, out)
		}
		m, e, err := j.mesh, j.ext, j.err
		if j.tag > 0 && (errors.Is(err, errSculptEmpty) || errors.Is(err, errSculptNoTriangles)) {
			m, e, err = render3d.Mesh{}, SculptExtraction{}, nil
		}
		if err != nil {
			return nil, ext, err
		}
		if j.mirror >= 0 && len(m.Indices) > 0 {
			m = withReflection(m, j.mirror)
			ext.add(e)
		}
		ext.add(e)
		out = append(out, sculptPiece{tag: j.tag, mesh: m})
		used += len(m.Indices) / 3
	}
	if used == 0 {
		return nil, ext, errSculptEmpty
	}
	return out, ext, nil
}

// surfaceName is how an error names the surface tag names: the main solid, or a shell by its group and, with shells: member, its member.
func (f *SculptField) surfaceName(tag int32) string {
	if tag <= 0 {
		return "the main solid"
	}
	sh := &f.shells[tag-1]
	name := fmt.Sprintf("%s (%s)", loaderr.Path("groups", sh.group), f.groups[sh.group].name)
	if sh.member >= 0 {
		name += " member " + f.label(sh.path)
	}
	return name
}

// sharedLimitErr is the error of the surface tag names when it would sample est triangles (twice that with its mirror image when mirrored), more than what the surfaces extracted before it, done, left of the maxTris they share. It names the shared limit and every earlier surface's triangles, so it holds while only later surfaces change, and the resolution it suggests fits what is left.
func (f *SculptField) sharedLimitErr(tag int32, est int, mirrored bool, maxTris int, done []sculptPiece) error {
	sf := f.surfaceField(tag)
	used, largest, most := 0, int32(0), -1
	var took []string
	for _, pc := range done {
		n := len(pc.mesh.Indices) / 3
		used += n
		if n == 0 {
			continue
		}
		took = append(took, fmt.Sprintf("%s %d", f.surfaceName(pc.tag), n))
		if n > most {
			largest, most = pc.tag, n
		}
	}
	left, tris, twice := maxTris-used, est, ""
	if mirrored {
		tris, twice = 2*est, " with its mirror image"
	}
	fit := max(SculptMinResolution, int(float64(sf.res)*math.Sqrt(float64(left)/float64(tris))*0.97))
	key := sf.resKey
	if key == "" {
		key = "resolution"
	}
	return sculptFieldErr(key, "%s at resolution %d samples about %d triangles%s, more than the %d left of the %d kiln sculpt extracts across every surface after the surfaces before it took theirs (%s): the triangles budget decimates only after extraction, so memory grows with the sampled triangles, about 1 GB per million; set resolution to about %d or less, or lower the resolution of %s, which took the most", f.surfaceName(tag), sf.res, tris, twice, left, maxTris, strings.Join(took, ", "), fit, f.surfaceName(largest))
}

// withReflection is m followed by its mirror image across the plane through the origin normal to axis ax, wound outwards.
func withReflection(m render3d.Mesh, ax int) render3d.Mesh {
	n := len(m.Positions)
	flip := func(v math3d.Vec3) math3d.Vec3 {
		switch ax {
		case 0:
			v.X = -v.X
		case 1:
			v.Y = -v.Y
		default:
			v.Z = -v.Z
		}
		return v
	}
	out := render3d.Mesh{Positions: slices.Grow(slices.Clone(m.Positions), n), Indices: slices.Grow(slices.Clone(m.Indices), len(m.Indices))}
	for _, p := range m.Positions {
		out.Positions = append(out.Positions, flip(p))
	}
	if len(m.Normals) == n {
		out.Normals = slices.Grow(slices.Clone(m.Normals), n)
		for _, nv := range m.Normals {
			out.Normals = append(out.Normals, flip(nv))
		}
	}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		out.Indices = append(out.Indices, a+uint32(n), c+uint32(n), b+uint32(n))
	}
	return out
}

// mergePieces appends the pieces' meshes in order into one mesh, and returns each vertex's surface tag.
func mergePieces(pieces []sculptPiece) (render3d.Mesh, []int32) {
	var out render3d.Mesh
	var tags []int32
	for _, pc := range pieces {
		base := uint32(len(out.Positions))
		out.Positions = append(out.Positions, pc.mesh.Positions...)
		out.Normals = append(out.Normals, pc.mesh.Normals...)
		for _, i := range pc.mesh.Indices {
			out.Indices = append(out.Indices, base+i)
		}
		for range pc.mesh.Positions {
			tags = append(tags, pc.tag)
		}
	}
	if len(out.Normals) != len(out.Positions) {
		out.Normals = nil
	}
	return out, tags
}

// SculptShellInfo reports one separate shell kiln sculpt extracted.
type SculptShellInfo struct {
	// Group names the separate group, and Member, for a group with shells: member, the field path of the member the shell is made of, with its name after its index when it has one.
	Group  string `json:"group"`
	Member string `json:"member,omitempty"`
	// Resolution and Voxel are the shell's own grid, SampledTriangles the triangles it extracted (0 when it extracted no surface), Triangles those it kept after decimation, and Area its extracted surface area in square metres, by which it shares the triangles budget.
	Resolution       int     `json:"resolution"`
	Voxel            float64 `json:"voxel"`
	SampledTriangles int     `json:"sampledTriangles"`
	Triangles        int     `json:"triangles"`
	Area             float64 `json:"area"`
	// field is the path sculpt-shell-empty goes on.
	field string
}

// SculptSurfaceOptions are the smoothing and decimation kiln sculpt applies to the surfaces it extracts.
type SculptSurfaceOptions struct {
	// Smooth is the main solid's Taubin iterations (-smooth); a shell takes its group's smooth instead.
	Smooth int
	// DecimateRatio and TargetTriangles are the QEM budget of the whole mesh (-decimate, or -target-tris and the file's triangles); TargetTriangles is shared by the surfaces in proportion to their areas (shareTriangles).
	DecimateRatio   float32
	TargetTriangles int
}

// SculptSurfaces reports the surfaces BuildSculptShellScene extracted.
type SculptSurfaces struct {
	// SampledTriangles is the triangles every surface extracted together, Main the main solid's own counts (nil when every solid primitive is in a separate group), and Shells the separate shells in order.
	SampledTriangles int
	Main             *SculptSurfaceInfo
	Shells           []SculptShellInfo
	// Extraction is what dual contouring did across every surface, for kiln sculpt's featureVertices and SculptSharpDiagnostics.
	Extraction SculptExtraction
}

// BuildSculptShellScene extracts the main solid and every shell of f, a sculpt with separate shells, smooths and decimates each on its own with opts so no two surfaces ever weld, and wraps them, appended in order, as the one part of a scene that kiln sculpt's other steps then take as they take WrapSculptAsScene's: ApplyMeshModifiers without smoothing or decimation, then PaintSculpt, BakeSculptColors and SkinSculpt, which evaluate each vertex on the field of the surface it came from.
func BuildSculptShellScene(name string, f *SculptField, opts SculptSurfaceOptions) (*Scene, SculptSurfaces, error) {
	return BuildSculptShellSceneCtx(context.Background(), name, f, opts)
}

// BuildSculptShellSceneCtx is BuildSculptShellScene that stops promptly when ctx is cancelled.
func BuildSculptShellSceneCtx(ctx context.Context, name string, f *SculptField, opts SculptSurfaceOptions) (*Scene, SculptSurfaces, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, SculptSurfaces{}, err
	}
	var rep SculptSurfaces
	pieces, ext, err := f.polygonizeShellsCtx(ctx, SculptMaxSampledTriangles)
	rep.Extraction = ext
	if err != nil {
		return nil, rep, err
	}
	tris := make([]int, len(pieces))
	areas := make([]float64, len(pieces))
	for k, pc := range pieces {
		if err := ctx.Err(); err != nil {
			return nil, rep, err
		}
		tris[k] = len(pc.mesh.Indices) / 3
		areas[k] = meshArea(pc.mesh)
		rep.SampledTriangles += tris[k]
	}
	targets := shareTriangles(opts.TargetTriangles, tris, areas)
	for k := range pieces {
		if err := ctx.Err(); err != nil {
			return nil, rep, err
		}
		pc := &pieces[k]
		tris := tris[k]
		area := roundSig(areas[k])
		iters := opts.Smooth
		if pc.tag == 0 {
			rep.Main = &SculptSurfaceInfo{SampledTriangles: tris, Area: area}
		} else {
			sh := &f.shells[pc.tag-1]
			iters = sh.smooth
			info := SculptShellInfo{Group: f.groups[sh.group].name, Resolution: sh.field.res, SampledTriangles: tris, Area: area, field: sh.path}
			if sh.member >= 0 {
				info.Member = f.label(f.paths[sh.member])
			}
			// Six significant digits, as kiln sculpt reports the main voxel.
			info.Voxel, _ = strconv.ParseFloat(strconv.FormatFloat(sh.field.voxel, 'g', 6, 64), 64)
			rep.Shells = append(rep.Shells, info)
		}
		if tris == 0 {
			continue
		}
		target := targets[k]
		if iters > 0 || target > 0 || opts.DecimateRatio > 0 {
			ws := WrapSculptAsScene(name, []scenemodel.Part{{Mesh: pc.mesh}})
			// A surface with a sharp primitive in its fold carries split normals along its creases, which smoothing keeps, as kiln sculpt's smoothing of a sculpt without shells does.
			organic := OrganicDeformOptions{SmoothIterations: iters, KeepCreases: f.surfaceField(pc.tag).HasSharp()}
			if _, err := ApplyMeshModifiersCtx(ctx, ws.Built, MeshProcessOptions{DecimateRatio: opts.DecimateRatio, TargetTriangles: target, Organic: organic}); err != nil {
				return nil, rep, err
			}
			pc.mesh = ws.Built.Drawables[0].Parts[0].Mesh
		}
		if pc.tag > 0 {
			rep.Shells[len(rep.Shells)-1].Triangles = len(pc.mesh.Indices) / 3
		} else {
			rep.Main.Triangles = len(pc.mesh.Indices) / 3
		}
	}
	mesh, tags := mergePieces(pieces)
	// The tags ride through ApplyMeshModifiers in the vertex colours, which every modifier carries with its vertex (unwrapping copies a seam vertex's to each copy, and the similarity leaves them alone); PaintSculpt takes them back out before it colours anything.
	carrier := make([]math3d.Vec4, len(tags))
	for v, t := range tags {
		carrier[v] = math3d.Vec4{X: float32(t)}
	}
	sc := WrapSculptAsScene(name, []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial(), VertexColors: carrier}})
	sc.sculptShellCarrier = true
	return sc, rep, nil
}

// SculptSurfaceInfo reports the main solid's surface of a sculpt with separate shells: the triangles it extracted and kept, and its extracted area in square metres.
type SculptSurfaceInfo struct {
	SampledTriangles int     `json:"sampledTriangles"`
	Triangles        int     `json:"triangles"`
	Area             float64 `json:"area"`
}

// sculptMinShellTriangles is the fewest triangles shareTriangles decimates a surface to, so a small shell keeps a recognisable closed shape however small its share.
const sculptMinShellTriangles = 32

// shareTriangles splits a triangles budget over surfaces that extracted tris triangles with the given areas: each takes the budget in proportion to its area, so every surface ends up with about the same triangle density whatever grid it was sampled at, a surface whose share is at least what it has keeps all of it and hands the rest to the others, and none is cut below sculptMinShellTriangles. A target of 0 keeps a surface as extracted, as does a budget of 0.
func shareTriangles(budget int, tris []int, areas []float64) []int {
	targets := make([]int, len(tris))
	if budget <= 0 {
		return targets
	}
	active := make([]bool, len(tris))
	left := budget
	for k := range tris {
		active[k] = tris[k] > 0
	}
	for {
		var area float64
		for k := range tris {
			if active[k] {
				area += areas[k]
			}
		}
		// A surface whose share would keep it whole keeps it, and the budget it leaves goes round the others again.
		kept := false
		for k := range tris {
			if active[k] && (area <= 0 || float64(left)*areas[k]/area >= float64(tris[k])) {
				active[k], kept = false, true
				left -= tris[k]
			}
		}
		if !kept {
			for k := range tris {
				if active[k] {
					targets[k] = min(tris[k], max(sculptMinShellTriangles, int(float64(left)*areas[k]/area)))
					if targets[k] >= tris[k] {
						targets[k] = 0
					}
				}
			}
			return targets
		}
	}
}

// meshArea is the surface area of m's triangles, summed in float64 in index order.
func meshArea(m render3d.Mesh) float64 {
	var a float64
	for t := 0; t+2 < len(m.Indices); t += 3 {
		p0, p1, p2 := m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]
		u := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		v := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		a += 0.5 * norm3(cross3(u, v))
	}
	return a
}

// roundSig rounds v to six significant digits, as kiln sculpt reports a voxel.
func roundSig(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	return r
}

// takeShellTags moves the surface tags BuildSculptShellScene put in the vertex colours of sc's one part into sc.sculptShellTags. A sculpt with shells must come from BuildSculptShellScene.
func takeShellTags(sc *Scene, f *SculptField) error {
	if !f.HasShells() {
		return nil
	}
	if sc.sculptShellTags != nil {
		return nil
	}
	if !sc.sculptShellCarrier {
		return errors.New("sculpt paint: a sculpt with separate shells must be built by BuildSculptShellScene")
	}
	p := &sc.Built.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(p.Mesh.Positions) {
		return errors.New("sculpt paint: the shell tags did not survive the mesh modifiers")
	}
	tags := make([]int32, len(p.VertexColors))
	for v, c := range p.VertexColors {
		tags[v] = int32(c.X)
	}
	p.VertexColors = nil
	sc.sculptShellTags, sc.sculptShellCarrier = [][]int32{tags}, false
	return nil
}

// shellTag is the surface tag of vertex v of part pi of sc, 0 without shells.
func (sc *Scene) shellTag(pi, v int) int32 {
	if sc.sculptShellTags == nil {
		return 0
	}
	return sc.sculptShellTags[pi][v]
}

// SculptShellDiagnostics warns, with sculpt-shell-empty on the group's line (or the member's, with shells: member), about every shell that extracted no surface: its members are cut away entirely or lie nowhere.
func SculptShellDiagnostics(file string, data []byte, shells []SculptShellInfo) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, s := range shells {
		if s.SampledTriangles > 0 {
			continue
		}
		line, col := sculptFindField(data, s.field)
		what := fmt.Sprintf("the shell of group %q", s.Group)
		if s.Member != "" {
			what = fmt.Sprintf("the shell of %s in group %q", s.Member, s.Group)
		}
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptShellEmpty,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    s.field,
			Message:  fmt.Sprintf("%s extracts no surface at resolution %d, so the mesh has nothing of it", what, s.Resolution),
			Fix:      "check that the group's cuts do not remove its members entirely, or drop the group",
		})
	}
	return out
}
