package authormeshdecimate

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A level's collision mesh: the static geometry merged in world space, small pieces dropped, narrow gaps in the walkable floor bridged, and the rest simplified by the QEM decimator with the walkable surface held to the tighter tolerance and its outline locked, so stairs, ledges and doorways keep their shape while walls and props lose detail.

const (
	// NavCollideGroup tags the scene object navcollide writes, so a later run finds and replaces it.
	NavCollideGroup = "kiln-navcollide"
	// NavCollideObject is the id of the object navcollide adds to a scene that has none.
	NavCollideObject = "navcollide"

	DefaultNavCollideAgentRadius     = 0.4
	DefaultNavCollideAgentHeight     = 1.8
	DefaultNavCollideMaxStep         = 0.4
	DefaultNavCollideMaxSlopeDeg     = 45.0
	DefaultNavCollideDropSmallerThan = 0.3
	DefaultNavCollideMaxError        = 0.05

	// ncolSteepTolerance is how many times -max-error the surfaces an agent cannot walk on may move: walkable vertices pay ncolSteepTolerance^2 times the cost for the same displacement.
	ncolSteepTolerance = 2.0
	// ncolMaxGapCells caps the cells of one gap-closing layer; a larger level gets coarser cells.
	ncolMaxGapCells = 1 << 22
	// ncolWeldScale quantizes positions to 10 µm when pieces are joined into connected components.
	ncolWeldScale = 1e5
)

// NavCollideOptions configures BuildNavCollide.
type NavCollideOptions struct {
	AgentRadius float64
	AgentHeight float64
	// MaxStep is the tallest step an agent climbs; gap bridges are not laid where a surface is already within it.
	MaxStep float64
	// MaxSlopeDeg is the steepest walkable slope, from +Y.
	MaxSlopeDeg float64
	// DropSmallerThan drops every connected piece whose bounding box is smaller than this on all three axes.
	DropSmallerThan float64
	// MaxError is how far simplification may move the walkable surface, in metres.
	MaxError float64
	// CloseGaps bridges gaps in the walkable floor narrower than 2*AgentRadius.
	CloseGaps bool
}

// DefaultNavCollideOptions returns the options of a 0.4 m radius, 1.8 m tall agent.
func DefaultNavCollideOptions() NavCollideOptions {
	return NavCollideOptions{
		AgentRadius:     DefaultNavCollideAgentRadius,
		AgentHeight:     DefaultNavCollideAgentHeight,
		MaxStep:         DefaultNavCollideMaxStep,
		MaxSlopeDeg:     DefaultNavCollideMaxSlopeDeg,
		DropSmallerThan: DefaultNavCollideDropSmallerThan,
		MaxError:        DefaultNavCollideMaxError,
	}
}

// NormalizeNavCollideOptions reports the first option out of range.
func NormalizeNavCollideOptions(o NavCollideOptions) error {
	pos := func(name string, v float64) error {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return fmt.Errorf("navcollide: %s must be a finite number above 0, got %v", name, v)
		}
		return nil
	}
	for _, c := range []struct {
		name string
		v    float64
	}{{"agent-radius", o.AgentRadius}, {"agent-height", o.AgentHeight}, {"max-step", o.MaxStep}, {"max-error", o.MaxError}} {
		if err := pos(c.name, c.v); err != nil {
			return err
		}
	}
	if math.IsNaN(o.DropSmallerThan) || math.IsInf(o.DropSmallerThan, 0) || o.DropSmallerThan < 0 {
		return fmt.Errorf("navcollide: drop-smaller-than must be a finite number of at least 0, got %v", o.DropSmallerThan)
	}
	if !(o.MaxSlopeDeg > 0 && o.MaxSlopeDeg < 90) {
		return fmt.Errorf("navcollide: max-slope must be above 0 and below 90 degrees, got %v", o.MaxSlopeDeg)
	}
	return nil
}

// NavCollideSkip is an object left out of the collision mesh and why.
type NavCollideSkip struct {
	Object string `json:"object"`
	Reason string `json:"reason"`
}

// NavCollideReport summarizes a BuildNavCollide run. Areas are in square metres.
type NavCollideReport struct {
	// Objects counts the objects whose geometry was gathered.
	Objects            int              `json:"objects"`
	Skipped            []NavCollideSkip `json:"skipped"`
	TrianglesBefore    int              `json:"trianglesBefore"`
	TrianglesAfter     int              `json:"trianglesAfter"`
	WalkableAreaBefore float64          `json:"walkableAreaBefore"`
	WalkableAreaAfter  float64          `json:"walkableAreaAfter"`
	PiecesDropped      int              `json:"piecesDropped"`
	TrianglesDropped   int              `json:"trianglesDropped"`
	// GapCellSize is the cell edge the gaps were closed at, which a large level coarsens past AgentRadius/2.
	GapCellSize float64 `json:"gapCellSize,omitempty"`
	// GapArea is the walkable area laid across gaps.
	GapArea float64         `json:"gapArea,omitempty"`
	Bounds  scenecore4.Box  `json:"bounds"`
	Mesh    *NavCollideMesh `json:"-"`
}

// NavCollideMesh is the simplified collision mesh in world space.
type NavCollideMesh struct {
	Positions [][3]float64
	Indices   []uint32
}

type ncolTri struct {
	p        [3][3]float64
	walkable bool
	piece    int
	// tag is carried through for callers that sort the triangles into groups of their own, such as BuildAcousticMesh's materials.
	tag int
}

// NavCollideSkips returns why each object of doc stays out of a level's collision mesh: it moves (a dynamic or kinematic body3d, an animator, skin or motion component), it does not collide (a trigger), or it is the collision mesh navcollide wrote. A reason passes down to the object's descendants. Objects not in the map are gathered.
func NavCollideSkips(doc *sceneformat.SceneDoc) map[string]string {
	out := map[string]string{}
	if doc == nil {
		return out
	}
	// parent is the nearest skipped ancestor, empty when there is none.
	var walk func(objs []sceneformat.ObjectDoc, parent string)
	walk = func(objs []sceneformat.ObjectDoc, parent string) {
		for i := range objs {
			o := &objs[i]
			reason := ""
			if parent != "" {
				reason = "inside " + parent
			} else {
				reason = ncolSkipReason(o)
			}
			if reason != "" {
				out[o.ID] = reason
			}
			next := parent
			if next == "" && reason != "" {
				next = o.ID
			}
			walk(o.Children, next)
		}
	}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		walk(l.Objects, "")
	}
	return out
}

// ncolMovers are the components that move their object at run time.
var ncolMovers = []string{
	sceneformat.AnimatorComponentName, sceneformat.SkeletalComponentName, sceneformat.Cloth3DComponentName,
	sceneformat.Ragdoll3DComponentName, sceneformat.RagdollBone3DComponentName,
	sceneformat.SineComponentName, sceneformat.RotateComponentName, sceneformat.OrbitComponentName,
	sceneformat.MoveToComponentName, sceneformat.WrapComponentName, sceneformat.BulletComponentName,
	sceneformat.PlatformComponentName, sceneformat.CarComponentName, sceneformat.EightDirectionComponentName,
	sceneformat.TileMovementComponentName, sceneformat.PathAgentComponentName, sceneformat.DragDropComponentName,
	sceneformat.TurretComponentName,
}

func ncolSkipReason(o *sceneformat.ObjectDoc) string {
	if slices.Contains(o.Groups, NavCollideGroup) {
		return "navcollide output"
	}
	if o.Skin != nil {
		return "skinned"
	}
	if body, ok := o.Components[sceneformat.Body3DComponentName].(map[string]any); ok {
		// As navbake3d reads body3d: the kind defaults to dynamic, and a dynamic body with a mass of 0 does not move.
		kind, _ := body["kind"].(string)
		if kind == "" {
			kind = "dynamic"
		}
		switch kind {
		case "kinematic":
			return "kinematic body"
		case "trigger":
			return "trigger"
		case "dynamic":
			if m, ok := body["mass"]; !ok || ncolNumber(m) > 0 {
				return "dynamic body"
			}
		}
	}
	if _, ok := o.Components[sceneformat.Trigger3DComponentName]; ok {
		return "trigger"
	}
	if col, ok := o.Components[sceneformat.Collider3DComponentName].(map[string]any); ok {
		if t, _ := col["isTrigger"].(bool); t {
			return "trigger"
		}
	}
	for _, c := range ncolMovers {
		if _, ok := o.Components[c]; ok {
			return "animated (" + c + ")"
		}
	}
	return ""
}

func ncolNumber(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case uint64:
		return float64(n)
	case float32:
		return float64(n)
	case float64:
		return n
	}
	return 1
}

// BuildNavCollide merges the visible static geometry of sc into one simplified collision mesh; skips names the objects to leave out (see NavCollideSkips).
func BuildNavCollide(sc *sceneclothedit1.Scene, skips map[string]string, opts NavCollideOptions) (NavCollideReport, error) {
	if sc == nil || sc.Built == nil {
		return NavCollideReport{}, errors.New("navcollide: nil scene")
	}
	if err := NormalizeNavCollideOptions(opts); err != nil {
		return NavCollideReport{}, err
	}
	rep := NavCollideReport{Skipped: []NavCollideSkip{}}
	reported := map[string]bool{}
	for _, id := range sc.Order {
		if r, ok := skips[id]; ok {
			rep.Skipped = append(rep.Skipped, NavCollideSkip{Object: id, Reason: r})
			reported[id] = true
		}
	}
	cosSlope := math.Cos(opts.MaxSlopeDeg * math.Pi / 180)

	var tris []ncolTri
	for oi, m := range sceneclothedit3.WorldMeshes(sc) {
		if _, skip := skips[m.Object]; skip {
			if !reported[m.Object] {
				rep.Skipped = append(rep.Skipped, NavCollideSkip{Object: m.Object, Reason: skips[m.Object]})
				reported[m.Object] = true
			}
			continue
		}
		added := false
		for _, t := range m.Tris {
			nt := ncolTri{p: [3][3]float64{m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]}, piece: oi}
			n, area := mdcmTriangleNormalArea(nt.p[0], nt.p[1], nt.p[2])
			if !(area > 0) {
				continue
			}
			nt.walkable = n[1] >= cosSlope
			if nt.walkable {
				rep.WalkableAreaBefore += area
			}
			tris = append(tris, nt)
			added = true
		}
		if added {
			rep.Objects++
		}
	}
	rep.TrianglesBefore = len(tris)
	if len(tris) == 0 {
		return rep, errors.New("navcollide: the scene has no static visible triangles")
	}

	tris, rep.PiecesDropped = ncolDropClutter(tris, opts.DropSmallerThan)
	rep.TrianglesDropped = rep.TrianglesBefore - len(tris)
	if len(tris) == 0 {
		return rep, fmt.Errorf("navcollide: every piece is smaller than drop-smaller-than %v", opts.DropSmallerThan)
	}
	if opts.CloseGaps {
		var bridges []ncolTri
		bridges, rep.GapCellSize, rep.GapArea = ncolCloseGaps(tris, opts)
		tris = append(tris, bridges...)
	}

	mesh, err := ncolSimplify(tris, opts)
	if err != nil {
		return rep, err
	}
	rep.Mesh = mesh
	rep.TrianglesAfter = len(mesh.Indices) / 3
	rep.WalkableAreaAfter = NavCollideWalkableArea(mesh, opts.MaxSlopeDeg)
	var lo, hi [3]float64
	has := false
	for _, p := range mesh.Positions {
		mdcmIncludeBounds(p, &lo, &hi, &has)
	}
	rep.Bounds = scenecore4.Box{Min: lo, Max: hi}
	rep.WalkableAreaBefore = mdcmCleanZero64(rep.WalkableAreaBefore)
	rep.WalkableAreaAfter = mdcmCleanZero64(rep.WalkableAreaAfter)
	return rep, nil
}

// NavCollideWalkableArea sums the area of m's triangles no steeper than maxSlopeDeg.
func NavCollideWalkableArea(m *NavCollideMesh, maxSlopeDeg float64) float64 {
	cosSlope := math.Cos(maxSlopeDeg * math.Pi / 180)
	var sum float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		n, area := mdcmTriangleNormalArea(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
		if n[1] >= cosSlope {
			sum += area
		}
	}
	return sum
}

// ncolDropClutter removes the connected pieces of each object whose bounds are under size on every axis.
func ncolDropClutter(tris []ncolTri, size float64) ([]ncolTri, int) {
	if size <= 0 {
		return tris, 0
	}
	type key struct {
		piece   int
		x, y, z int64
	}
	parent := make([]int, len(tris))
	for i := range parent {
		parent[i] = i
	}
	var find func(i int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	owner := map[key]int{}
	for ti, t := range tris {
		for _, p := range t.p {
			k := key{t.piece, int64(math.Round(p[0] * ncolWeldScale)), int64(math.Round(p[1] * ncolWeldScale)), int64(math.Round(p[2] * ncolWeldScale))}
			if o, ok := owner[k]; ok {
				a, b := find(o), find(ti)
				if a != b {
					parent[max(a, b)] = min(a, b)
				}
			} else {
				owner[k] = ti
			}
		}
	}
	type bounds struct{ lo, hi [3]float64 }
	box := map[int]*bounds{}
	for ti, t := range tris {
		r := find(ti)
		b := box[r]
		if b == nil {
			b = &bounds{lo: t.p[0], hi: t.p[0]}
			box[r] = b
		}
		for _, p := range t.p {
			for a := range 3 {
				b.lo[a], b.hi[a] = min(b.lo[a], p[a]), max(b.hi[a], p[a])
			}
		}
	}
	small := map[int]bool{}
	for r, b := range box {
		if b.hi[0]-b.lo[0] < size && b.hi[1]-b.lo[1] < size && b.hi[2]-b.lo[2] < size {
			small[r] = true
		}
	}
	out := tris[:0:0]
	for ti, t := range tris {
		if !small[find(ti)] {
			out = append(out, t)
		}
	}
	return out, len(small)
}

// ncolCloseGaps lays walkable cells across the gaps of the walkable floor narrower than 2*AgentRadius. The floor is sampled at cell centres into layers MaxStep tall, each layer closed by a disc of AgentRadius (collision.Close), and a new cell is kept only where nothing already lies within MaxStep below or AgentHeight above it. It returns the bridge triangles, the cell edge and the area laid.
func ncolCloseGaps(tris []ncolTri, opts NavCollideOptions) ([]ncolTri, float64, float64) {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, t := range tris {
		if !t.walkable {
			continue
		}
		found = true
		for _, p := range t.p {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	if !found {
		return nil, 0, 0
	}
	cell := opts.AgentRadius / 2
	var nx, nz, pad int
	for {
		pad = int(math.Ceil(opts.AgentRadius/cell)) + 2
		nx = int(math.Ceil((hi[0]-lo[0])/cell)) + 1 + 2*pad
		nz = int(math.Ceil((hi[2]-lo[2])/cell)) + 1 + 2*pad
		if nx*nz <= ncolMaxGapCells {
			break
		}
		cell *= math.Sqrt(float64(nx*nz)/ncolMaxGapCells) * 1.01
	}
	ox, oz := lo[0]-float64(pad)*cell, lo[2]-float64(pad)*cell
	radius := opts.AgentRadius / cell
	layerH := opts.MaxStep
	layerOf := func(y float64) int { return int(math.Floor((y - lo[1]) / layerH)) }

	// cover calls f with the cell and height of every cell centre t covers, seen from above.
	cover := func(t [3][3]float64, f func(c int, y float64)) {
		a, b, c := t[0], t[1], t[2]
		d := (b[0]-a[0])*(c[2]-a[2]) - (b[2]-a[2])*(c[0]-a[0])
		if math.Abs(d) < 1e-12 {
			return
		}
		i0 := max(0, int(math.Ceil((min(a[0], b[0], c[0])-ox)/cell-0.5)))
		i1 := min(nx-1, int(math.Floor((max(a[0], b[0], c[0])-ox)/cell-0.5)))
		k0 := max(0, int(math.Ceil((min(a[2], b[2], c[2])-oz)/cell-0.5)))
		k1 := min(nz-1, int(math.Floor((max(a[2], b[2], c[2])-oz)/cell-0.5)))
		for k := k0; k <= k1; k++ {
			z := oz + (float64(k)+0.5)*cell
			for i := i0; i <= i1; i++ {
				x := ox + (float64(i)+0.5)*cell
				w1 := ((x-a[0])*(c[2]-a[2]) - (z-a[2])*(c[0]-a[0])) / d
				w2 := ((b[0]-a[0])*(z-a[2]) - (b[2]-a[2])*(x-a[0])) / d
				w0 := 1 - w1 - w2
				const eps = -1e-9
				if w0 < eps || w1 < eps || w2 < eps {
					continue
				}
				f(i+nx*k, w0*a[1]+w1*b[1]+w2*c[1])
			}
		}
	}

	type layer struct {
		occ    []bool
		height []float64
	}
	layers := map[int]*layer{}
	for _, t := range tris {
		if !t.walkable {
			continue
		}
		cover(t.p, func(c int, y float64) {
			li := layerOf(y)
			l := layers[li]
			if l == nil {
				l = &layer{occ: make([]bool, nx*nz), height: make([]float64, nx*nz)}
				layers[li] = l
			}
			if !l.occ[c] || y > l.height[c] {
				l.height[c] = y
			}
			l.occ[c] = true
		})
	}
	ids := make([]int, 0, len(layers))
	for li := range layers {
		ids = append(ids, li)
	}
	slices.Sort(ids)

	type candidate struct {
		layer, cell int
		h           float64
		ok          bool
	}
	var cands []candidate
	r := int(math.Ceil(radius))
	for _, li := range ids {
		l := layers[li]
		closed := collision.Close(l.occ, [3]int{nx, nz, 1}, radius)
		for c, on := range closed {
			if !on || l.occ[c] {
				continue
			}
			ci, ck := c%nx, c/nx
			var sum float64
			n := 0
			for dk := -r; dk <= r; dk++ {
				for di := -r; di <= r; di++ {
					i, k := ci+di, ck+dk
					if i < 0 || k < 0 || i >= nx || k >= nz || float64(di*di+dk*dk) > radius*radius {
						continue
					}
					if j := i + nx*k; l.occ[j] {
						sum += l.height[j]
						n++
					}
				}
			}
			if n > 0 {
				cands = append(cands, candidate{layer: li, cell: c, h: sum / float64(n), ok: true})
			}
		}
	}
	if len(cands) == 0 {
		return nil, cell, 0
	}
	byCell := map[int][]int{}
	for i, cd := range cands {
		byCell[cd.cell] = append(byCell[cd.cell], i)
	}
	for _, t := range tris {
		cover(t.p, func(c int, y float64) {
			for _, i := range byCell[c] {
				if y >= cands[i].h-opts.MaxStep && y <= cands[i].h+opts.AgentHeight {
					cands[i].ok = false
				}
			}
		})
	}

	// Each corner takes the mean height of the kept cells around it, so neighbouring bridge cells share their edges.
	type corner struct{ layer, i, k int }
	sum := map[corner]float64{}
	cnt := map[corner]int{}
	var kept []candidate
	for _, cd := range cands {
		if !cd.ok {
			continue
		}
		kept = append(kept, cd)
		ci, ck := cd.cell%nx, cd.cell/nx
		for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			k := corner{cd.layer, ci + d[0], ck + d[1]}
			sum[k] += cd.h
			cnt[k]++
		}
	}
	// A cell centre is the last sample on either side of the gap, so a side facing no other bridge cell reaches half a cell further, to the neighbouring floor's sample.
	isKept := map[[2]int]bool{}
	for _, cd := range kept {
		isKept[[2]int{cd.layer, cd.cell}] = true
	}
	var out []ncolTri
	var area float64
	for _, cd := range kept {
		ci, ck := cd.cell%nx, cd.cell/nx
		grow := func(di, dk int) float64 {
			i, k := ci+di, ck+dk
			if i < 0 || k < 0 || i >= nx || k >= nz || !isKept[[2]int{cd.layer, i + nx*k}] {
				return cell / 2
			}
			return 0
		}
		x0, x1 := ox+float64(ci)*cell-grow(-1, 0), ox+float64(ci+1)*cell+grow(1, 0)
		z0, z1 := oz+float64(ck)*cell-grow(0, -1), oz+float64(ck+1)*cell+grow(0, 1)
		at := func(di, dk int, x, z float64) [3]float64 {
			k := corner{cd.layer, ci + di, ck + dk}
			return [3]float64{x, sum[k] / float64(cnt[k]), z}
		}
		a, b, c, d := at(0, 0, x0, z0), at(0, 1, x0, z1), at(1, 1, x1, z1), at(1, 0, x1, z0)
		out = append(out,
			ncolTri{p: [3][3]float64{a, b, c}, walkable: true, piece: -1},
			ncolTri{p: [3][3]float64{a, c, d}, walkable: true, piece: -1})
		area += (x1 - x0) * (z1 - z0)
	}
	return out, cell, area
}

// ncolSimplify decimates tris with the QEM decimator: walkable and other triangles go in two parts whose shared border is locked, and the walkable part's vertices weigh ncolSteepTolerance^2 times as much, so it moves at most MaxError and the rest ncolSteepTolerance*MaxError.
func ncolSimplify(tris []ncolTri, opts NavCollideOptions) (*NavCollideMesh, error) {
	part := func(walkable bool, id uint32) (scenemodel.Part, bool) {
		var p scenemodel.Part
		idx := map[[3]float32]uint32{}
		for _, t := range tris {
			if t.walkable != walkable {
				continue
			}
			for _, v := range t.p {
				q := [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
				i, ok := idx[q]
				if !ok {
					i = uint32(len(p.Mesh.Positions))
					idx[q] = i
					p.Mesh.Positions = append(p.Mesh.Positions, math3d.Vec3{X: q[0], Y: q[1], Z: q[2]})
				}
				p.Mesh.Indices = append(p.Mesh.Indices, i)
			}
		}
		if len(p.Mesh.Indices) == 0 {
			return p, false
		}
		w := float32(0)
		if walkable {
			w = 1
		}
		p.VertexColors = make([]math3d.Vec4, len(p.Mesh.Positions))
		for i := range p.VertexColors {
			p.VertexColors[i] = math3d.Vec4{X: w, W: 1}
		}
		p.MeshID, p.MaterialID = id, 1
		return p, true
	}
	var parts []scenemodel.Part
	for i, w := range []bool{true, false} {
		if p, ok := part(w, uint32(i+1)); ok {
			parts = append(parts, p)
		}
	}
	node := scene3d.NewNode(NavCollideObject)
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: node, Object: NavCollideObject, Parts: parts}}}
	steep := ncolSteepTolerance * opts.MaxError
	dopts := DefaultMeshDecimateOptions()
	dopts.Ratio = mdcmMinRatio
	dopts.MaxError = steep * steep
	dopts.VGroup = "color:r"
	// Both corners walkable: 1 + 2f = ncolSteepTolerance^2.
	dopts.VGroupFactor = (ncolSteepTolerance*ncolSteepTolerance - 1) / 2
	dopts.LockPartBorders = true
	dopts.RecomputeNormals = false
	if _, err := DecimateMeshBuilt(b, dopts); err != nil {
		return nil, err
	}

	out := &NavCollideMesh{}
	idx := map[math3d.Vec3]uint32{}
	for _, p := range b.Drawables[0].Parts {
		for _, t := range mdcmExtractTriangles(&p.Mesh) {
			var tri [3]uint32
			for c, vi := range t {
				v := p.Mesh.Positions[vi]
				i, ok := idx[v]
				if !ok {
					i = uint32(len(out.Positions))
					idx[v] = i
					out.Positions = append(out.Positions, [3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
				}
				tri[c] = i
			}
			if tri[0] == tri[1] || tri[1] == tri[2] || tri[2] == tri[0] {
				continue
			}
			out.Indices = append(out.Indices, tri[:]...)
		}
	}
	if len(out.Indices) == 0 {
		return nil, errors.New("navcollide: simplification left no triangles")
	}
	return out, nil
}

// EncodeNavCollideGLB encodes m as a binary glTF whose one node, NavCollideObject, holds it at the origin.
func EncodeNavCollideGLB(m *NavCollideMesh) ([]byte, error) {
	if m == nil || len(m.Indices) == 0 {
		return nil, errors.New("navcollide: empty mesh")
	}
	mesh := render3d.Mesh{Positions: make([]math3d.Vec3, len(m.Positions)), Indices: slices.Clone(m.Indices)}
	for i, p := range m.Positions {
		mesh.Positions[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	mdcmRecalcSmoothNormals(&mesh)
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(NavCollideObject)
	if err := root.AddChild(n); err != nil {
		return nil, err
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{NavCollideObject: n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: NavCollideObject, Parts: []scenemodel.Part{{
			Mesh:       mesh,
			MeshID:     1,
			MaterialID: 1,
			Material:   scenemodel.Material{Name: "collision", BaseColor: math3d.Vec4{X: 0.45, Y: 0.6, Z: 0.5, W: 1}, Roughness: 0.9},
		}}}},
		Meshes:    1,
		Materials: 1,
	}
	return sceneexportglb.EncodeGLBFull(b, nil)
}

// ApplyNavCollide declares the collision mesh model in doc as one invisible object with a static body3d and a trimesh collider3d, tagged NavCollideGroup. An object a previous run tagged is replaced where it stands, keeping its id; otherwise the object joins the first world-space layer as NavCollideObject. It returns the object's id.
func ApplyNavCollide(doc *sceneformat.SceneDoc, model string) (string, error) {
	if doc == nil {
		return "", errors.New("navcollide: nil scene document")
	}
	hidden := false
	obj := sceneformat.ObjectDoc{
		Groups:     []string{NavCollideGroup},
		Model:      model,
		Visible:    &hidden,
		CastShadow: sceneformat.CastShadowOff,
		Components: map[string]any{
			sceneformat.Body3DComponentName:     map[string]any{"kind": "static"},
			sceneformat.Collider3DComponentName: map[string]any{"shape": "trimesh"},
		},
	}
	tagged := func(o *sceneformat.ObjectDoc) bool { return slices.Contains(o.Groups, NavCollideGroup) }
	// Replace the first tagged object and drop any others.
	placed := ""
	var prune func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc
	prune = func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
		out := objs[:0]
		for _, o := range objs {
			if tagged(&o) {
				if placed != "" {
					continue
				}
				placed = o.ID
				obj.ID = o.ID
				o = obj
			} else {
				o.Children = prune(o.Children)
			}
			out = append(out, o)
		}
		return out
	}
	for li := range doc.Layers {
		doc.Layers[li].Objects = prune(doc.Layers[li].Objects)
	}
	if placed != "" {
		return placed, nil
	}
	var taken func(objs []sceneformat.ObjectDoc) bool
	taken = func(objs []sceneformat.ObjectDoc) bool {
		for i := range objs {
			if objs[i].ID == NavCollideObject || taken(objs[i].Children) {
				return true
			}
		}
		return false
	}
	for li := range doc.Layers {
		if taken(doc.Layers[li].Objects) {
			return "", fmt.Errorf("navcollide: the scene already has an object %q that is not tagged %s", NavCollideObject, NavCollideGroup)
		}
	}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		obj.ID = NavCollideObject
		l.Objects = append(l.Objects, obj)
		return obj.ID, nil
	}
	return "", errors.New("navcollide: the scene has no world-space layer to add the collision object to")
}
