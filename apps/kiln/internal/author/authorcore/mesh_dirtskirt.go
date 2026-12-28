package authorcore

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
)

// A dirt skirt is a thin strip lying on the ground around where an object meets it, opaque at the object and fading out, so an alpha-blended dirt or grass material hides the hard line where a rock, wall or prop enters the terrain (SideFX Labs' Dirt Skirt). The footprint is the object's cross-section a little above the ground; the strip grows outward from it along the distance to the footprint, so concave corners, holes and nearby islands meet along their medial axis instead of crossing.

const (
	dskrDefaultWidth    = 0.5
	dskrDefaultSegments = 4
	dskrDefaultContact  = 0.02
	dskrDefaultLift     = 0.005
	dskrDefaultColor    = "#5c4a37"
	dskrMaxSegments     = 64
	dskrMaxFanStep      = math.Pi / 12
	dskrBisectIters     = 30
	dskrMarchSteps      = 16
	dskrMinRate         = 0.1
	// dskrSimplifyTol, a fraction of the width, is how far the contact line the skirt starts from may stray from the cut: the cut's millimetre zigzags, where it crosses the mesh near its vertices, would each start rays that cross a little way out.
	dskrSimplifyTol = 0.01
	// DirtSkirtNodeName names the node and material that carry the skirt in the .glb.
	DirtSkirtNodeName = "dirt_skirt"
)

// DirtSkirtOptions configures BuildDirtSkirt and DirtSkirtFile.
type DirtSkirtOptions struct {
	// Width is how far the skirt reaches out from the contact line, in metres.
	Width float64
	// Segments is the number of rows across the skirt; columns along it are spaced Width/Segments apart.
	Segments int
	// Contact is the height above the ground at which the object is cut to find where it meets the ground: an object whose lowest point is higher than this gets no skirt.
	Contact float64
	// Lift raises every skirt vertex above the ground so it does not z-fight with it.
	Lift float64
	// GroundY is the height of the flat ground used when Ground is empty.
	GroundY float64
	// Ground is the ground: a model file, or, for a scene input, the id of one of its objects (a mesh or a heightmap terrain); empty for a flat plane at GroundY.
	Ground string
	// UV is "strip" (u along the contact line, v across the skirt, both in metres) or "world" (world X and Z in metres).
	UV string
	// Color is the material's sRGB base colour as #RRGGBB.
	Color string
	// Only writes the skirt alone instead of the input model with the skirt added. A scene input always writes the skirt alone.
	Only bool
}

// DefaultDirtSkirtOptions returns the defaults of kiln meshdirtskirt.
func DefaultDirtSkirtOptions() DirtSkirtOptions {
	return DirtSkirtOptions{
		Width:    dskrDefaultWidth,
		Segments: dskrDefaultSegments,
		Contact:  dskrDefaultContact,
		Lift:     dskrDefaultLift,
		UV:       "strip",
		Color:    dskrDefaultColor,
	}
}

// DirtSkirtReport summarizes a BuildDirtSkirt or DirtSkirtFile run.
type DirtSkirtReport struct {
	Input  string `json:"input,omitempty"`
	Output string `json:"output,omitempty"`
	// GroundKind is plane, mesh or terrain.
	GroundKind string  `json:"groundKind"`
	Width      float64 `json:"width"`
	Segments   int     `json:"segments"`
	UV         string  `json:"uv"`
	// Objects counts the meshes cut against the ground.
	Objects int `json:"objects"`
	// Contours counts the closed contact loops, Holes those that bound a hole of the footprint (a courtyard), and OpenContours the cuts through open meshes that had to be closed with a straight edge.
	Contours     int `json:"contours"`
	Holes        int `json:"holes"`
	OpenContours int `json:"openContours"`
	// Strips counts the skirt's strips; a contour another object's footprint covers in part leaves open strips, the rest are closed rings (ClosedStrips).
	Strips       int `json:"strips"`
	ClosedStrips int `json:"closedStrips"`
	// ContactLength is the length of exposed contact line the skirt starts from, in metres.
	ContactLength float64 `json:"contactLength"`
	Vertices      int     `json:"vertices"`
	Triangles     int     `json:"triangles"`
	// ClampedVertices stopped short of Width where the skirts of two sides of the footprint meet.
	ClampedVertices int `json:"clampedVertices"`
	// OffGroundVertices fell outside the ground and were left out with their triangles.
	OffGroundVertices int `json:"offGroundVertices"`
	// RaisedVertices were lifted further so the skirt clears ground that rises between its vertices.
	RaisedVertices int        `json:"raisedVertices"`
	BoundsMin      [3]float64 `json:"boundsMin"`
	BoundsMax      [3]float64 `json:"boundsMax"`
}

// DirtSkirtGround is the ground a skirt lies on.
type DirtSkirtGround struct {
	// Height returns the ground height under (x, z), and false where there is no ground.
	Height func(x, z float64) (float64, bool)
	// tris returns the ground's triangles over a rectangle of (x, z), so the skirt can rise over ridges that pass between its vertices; nil for a plane.
	tris func(minX, minZ, maxX, maxZ float64) []mgndTerrainTri
}

// FlatDirtSkirtGround is an endless horizontal plane at height y.
func FlatDirtSkirtGround(y float64) DirtSkirtGround {
	return DirtSkirtGround{Height: func(float64, float64) (float64, bool) { return y, true }}
}

// MeshDirtSkirtGround is the highest of the world-space triangles straight above or below (x, z).
func MeshDirtSkirtGround(verts [][3]float64, tris [][3]int32) (DirtSkirtGround, error) {
	out := make([]mgndTerrainTri, 0, len(tris))
	for _, t := range tris {
		v0, v1, v2 := verts[t[0]], verts[t[1]], verts[t[2]]
		nrm, area := mgndTriangleNormalArea(v0, v1, v2)
		if area <= 0 {
			continue
		}
		if nrm[1] < 0 {
			nrm = [3]float64{-nrm[0], -nrm[1], -nrm[2]}
		}
		out = append(out, mgndTerrainTri{
			v0: v0, v1: v1, v2: v2, normal: nrm,
			minX: min(v0[0], v1[0], v2[0]), maxX: max(v0[0], v1[0], v2[0]),
			minZ: min(v0[2], v1[2], v2[2]), maxZ: max(v0[2], v1[2], v2[2]),
		})
	}
	if len(out) == 0 {
		return DirtSkirtGround{}, errors.New("the ground has no triangles")
	}
	grid := mgndBuildTerrainGrid(out)
	seen := make([]int, len(out))
	query := 0
	return DirtSkirtGround{
		Height: func(x, z float64) (float64, bool) {
			y, _, ok := grid.Raycast(x, z)
			return y, ok
		},
		tris: func(minX, minZ, maxX, maxZ float64) []mgndTerrainTri {
			query++
			var hits []mgndTerrainTri
			for iz := grid.cellZ(minZ); iz <= grid.cellZ(maxZ); iz++ {
				for ix := grid.cellX(minX); ix <= grid.cellX(maxX); ix++ {
					for _, ti := range grid.cells[iz*grid.nx+ix] {
						t := &grid.tris[ti]
						if seen[ti] == query || t.maxX < minX || t.minX > maxX || t.maxZ < minZ || t.minZ > maxZ {
							continue
						}
						seen[ti] = query
						hits = append(hits, *t)
					}
				}
			}
			return hits
		},
	}, nil
}

// heightmapDirtSkirtGround samples a scene's heightmap terrain through its node's transform, which may move, scale and turn it about Y.
func heightmapDirtSkirtGround(t *scenemodel.Terrain) DirtSkirtGround {
	hm := t.Heightmap
	wm := t.Node.WorldMatrix()
	inv, ok := wm.Inverse()
	if !ok {
		inv = math3d.Mat4Identity()
	}
	world := func(c, r int) [3]float64 {
		p := wm.TransformPoint(math3d.Vec3{X: hm.Origin.X + float32(c)*hm.CellSize, Y: hm.SampleHeight(c, r), Z: hm.Origin.Z + float32(r)*hm.CellSize})
		return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	return DirtSkirtGround{
		Height: func(x, z float64) (float64, bool) {
			l := inv.TransformPoint(math3d.Vec3{X: float32(x), Z: float32(z)})
			h, ok := hm.HeightAt(l.X, l.Z)
			if !ok {
				return 0, false
			}
			return float64(wm.TransformPoint(math3d.Vec3{X: l.X, Y: h, Z: l.Z}).Y), true
		},
		tris: func(minX, minZ, maxX, maxZ float64) []mgndTerrainTri {
			if hm.Cols < 2 || hm.Rows < 2 || hm.CellSize <= 0 {
				return nil
			}
			c0, c1, r0, r1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
			for _, q := range [4][2]float64{{minX, minZ}, {maxX, minZ}, {minX, maxZ}, {maxX, maxZ}} {
				l := inv.TransformPoint(math3d.Vec3{X: float32(q[0]), Z: float32(q[1])})
				c := float64((l.X - hm.Origin.X) / hm.CellSize)
				r := float64((l.Z - hm.Origin.Z) / hm.CellSize)
				c0, c1, r0, r1 = min(c0, c), max(c1, c), min(r0, r), max(r1, r)
			}
			cell := func(v float64, n int) int { return int(mgndClamp(math.Floor(v), 0, float64(n-2))) }
			var out []mgndTerrainTri
			for r := cell(r0, hm.Rows); r <= cell(r1, hm.Rows); r++ {
				for c := cell(c0, hm.Cols); c <= cell(c1, hm.Cols); c++ {
					p00, p10, p01, p11 := world(c, r), world(c+1, r), world(c, r+1), world(c+1, r+1)
					// The cell splits as HeightAt interpolates it.
					for _, v := range [2][3][3]float64{{p00, p10, p01}, {p10, p11, p01}} {
						out = append(out, mgndTerrainTri{
							v0: v[0], v1: v[1], v2: v[2],
							minX: min(v[0][0], v[1][0], v[2][0]), maxX: max(v[0][0], v[1][0], v[2][0]),
							minZ: min(v[0][2], v[1][2], v[2][2]), maxZ: max(v[0][2], v[1][2], v[2][2]),
						})
					}
				}
			}
			return out
		},
	}
}

func dskrNormalizeOptions(o *DirtSkirtOptions) error {
	if !mgndIsFiniteFloat(o.Width) || o.Width <= 0 {
		return fmt.Errorf("meshdirtskirt: width must be > 0 metres, got %v", o.Width)
	}
	if o.Segments < 1 || o.Segments > dskrMaxSegments {
		return fmt.Errorf("meshdirtskirt: segments must be in [1, %d], got %d", dskrMaxSegments, o.Segments)
	}
	if !mgndIsFiniteFloat(o.Contact) || o.Contact <= 0 {
		return fmt.Errorf("meshdirtskirt: contact must be > 0 metres, got %v", o.Contact)
	}
	if !mgndIsFiniteFloat(o.Lift) || o.Lift < 0 {
		return fmt.Errorf("meshdirtskirt: lift must be >= 0 metres, got %v", o.Lift)
	}
	if !mgndIsFiniteFloat(o.GroundY) {
		return fmt.Errorf("meshdirtskirt: ground y must be finite, got %v", o.GroundY)
	}
	switch strings.ToLower(strings.TrimSpace(o.UV)) {
	case "", "strip":
		o.UV = "strip"
	case "world":
		o.UV = "world"
	default:
		return fmt.Errorf("meshdirtskirt: unknown uv %q (want strip or world)", o.UV)
	}
	if strings.TrimSpace(o.Color) == "" {
		o.Color = dskrDefaultColor
	}
	if _, err := ParseDirtSkirtColor(o.Color); err != nil {
		return fmt.Errorf("meshdirtskirt: color must be '#RRGGBB', got %q", o.Color)
	}
	return nil
}

// ---- 2D footprint (x, z) ----

type dskrVec2 struct{ x, z float64 }

func (a dskrVec2) add(b dskrVec2) dskrVec2             { return dskrVec2{a.x + b.x, a.z + b.z} }
func (a dskrVec2) sub(b dskrVec2) dskrVec2             { return dskrVec2{a.x - b.x, a.z - b.z} }
func (a dskrVec2) scale(s float64) dskrVec2            { return dskrVec2{a.x * s, a.z * s} }
func (a dskrVec2) dot(b dskrVec2) float64              { return a.x*b.x + a.z*b.z }
func (a dskrVec2) cross(b dskrVec2) float64            { return a.x*b.z - a.z*b.x }
func (a dskrVec2) length() float64                     { return math.Hypot(a.x, a.z) }
func (a dskrVec2) right() dskrVec2                     { return dskrVec2{a.z, -a.x} }
func (a dskrVec2) lerp(b dskrVec2, t float64) dskrVec2 { return a.add(b.sub(a).scale(t)) }

func (a dskrVec2) unit() dskrVec2 {
	l := a.length()
	if l <= mgndEps {
		return dskrVec2{}
	}
	return a.scale(1 / l)
}

// dskrKey names a cut point by the welded mesh edge it lies on, so the two triangles sharing the edge produce the same point.
type dskrKey struct {
	mesh int
	u, v int32
}

type dskrSeg struct {
	ka, kb dskrKey
	a, b   dskrVec2
	// vote is 1 when the footprint lies left of a->b, 0 when the triangle could not tell.
	vote float64
}

// dskrSlice cuts every object at Contact above the ground and returns the cut's segments, each oriented with the inside of the object on its left where the triangle shows it.
func dskrSlice(objects []sceneworldmesh.WorldMesh, ground DirtSkirtGround, contact float64) []dskrSeg {
	var segs []dskrSeg
	for mi, m := range objects {
		f := make([]float64, len(m.Verts))
		cut := make([]float64, len(m.Verts))
		has := make([]bool, len(m.Verts))
		for i, v := range m.Verts {
			h, ok := ground.Height(v[0], v[2])
			if !ok {
				f[i] = 1
				continue
			}
			has[i] = true
			cut[i] = h + contact
			f[i] = v[1] - cut[i]
		}
		point := func(i, j int32) (dskrVec2, dskrKey) {
			if i > j {
				i, j = j, i
			}
			t := f[i] / (f[i] - f[j])
			a, b := m.Verts[i], m.Verts[j]
			return dskrVec2{a[0] + t*(b[0]-a[0]), a[2] + t*(b[2]-a[2])}, dskrKey{mi, i, j}
		}
		for _, t := range m.Tris {
			above := [3]bool{f[t[0]] >= 0, f[t[1]] >= 0, f[t[2]] >= 0}
			if above[0] == above[1] && above[1] == above[2] {
				continue
			}
			var pts [2]dskrVec2
			var keys [2]dskrKey
			n := 0
			for e := range 3 {
				i, j := t[e], t[(e+1)%3]
				if above[e] != above[(e+1)%3] && n < 2 {
					pts[n], keys[n] = point(i, j)
					n++
				}
			}
			if n != 2 || keys[0] == keys[1] {
				continue
			}
			seg := dskrSeg{ka: keys[0], kb: keys[1], a: pts[0], b: pts[1]}
			// The solid lies behind the triangle's normal N; moving by u along the cut surface y = s(x, z) stays inside it when (N_h + N_y grad s) . u < 0.
			v0, v1, v2 := m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]
			e1 := [3]float64{v1[0] - v0[0], v1[1] - v0[1], v1[2] - v0[2]}
			e2 := [3]float64{v2[0] - v0[0], v2[1] - v0[1], v2[2] - v0[2]}
			nx := e1[1]*e2[2] - e1[2]*e2[1]
			ny := e1[2]*e2[0] - e1[0]*e2[2]
			nz := e1[0]*e2[1] - e1[1]*e2[0]
			gx, gz := 0.0, 0.0
			if has[t[0]] && has[t[1]] && has[t[2]] {
				dh1, dh2 := cut[t[1]]-cut[t[0]], cut[t[2]]-cut[t[0]]
				if det := e1[0]*e2[2] - e1[2]*e2[0]; math.Abs(det) > mgndEps {
					gx = (dh1*e2[2] - e1[2]*dh2) / det
					gz = (e1[0]*dh2 - dh1*e2[0]) / det
				}
			}
			inside := dskrVec2{-(nx + ny*gx), -(nz + ny*gz)}
			d := seg.b.sub(seg.a)
			side := dskrVec2{-d.z, d.x}.dot(inside)
			if math.Abs(side) > 1e-12*d.length()*inside.length() {
				seg.vote = 1
				if side < 0 {
					seg.ka, seg.kb, seg.a, seg.b = seg.kb, seg.ka, seg.b, seg.a
				}
			}
			segs = append(segs, seg)
		}
	}
	return segs
}

type dskrLoop struct {
	pts  []dskrVec2
	open bool
}

// dskrChain joins the segments into loops through their shared edge keys and turns each loop so the footprint lies on its left.
func dskrChain(segs []dskrSeg) []dskrLoop {
	adj := make(map[dskrKey][]int, 2*len(segs))
	for i, s := range segs {
		adj[s.ka] = append(adj[s.ka], i)
		adj[s.kb] = append(adj[s.kb], i)
	}
	used := make([]bool, len(segs))
	// next takes an unused segment at key k, preferring one that leaves k forward (or, walking backward, arrives at it).
	next := func(k dskrKey, forward bool) int {
		pick := -1
		for _, si := range adj[k] {
			if used[si] {
				continue
			}
			if (forward && segs[si].ka == k) || (!forward && segs[si].kb == k) {
				return si
			}
			if pick < 0 {
				pick = si
			}
		}
		return pick
	}
	var loops []dskrLoop
	for si := range segs {
		if used[si] {
			continue
		}
		used[si] = true
		s := segs[si]
		start, cur := s.ka, s.kb
		pts := []dskrVec2{s.a, s.b}
		vote := s.vote * s.b.sub(s.a).length()
		closed := false
		for {
			if cur == start {
				closed = true
				pts = pts[:len(pts)-1]
				break
			}
			ni := next(cur, true)
			if ni < 0 {
				break
			}
			used[ni] = true
			n := segs[ni]
			l := n.b.sub(n.a).length() * n.vote
			if n.ka == cur {
				pts, cur, vote = append(pts, n.b), n.kb, vote+l
			} else {
				pts, cur, vote = append(pts, n.a), n.ka, vote-l
			}
		}
		if !closed {
			head := start
			var pre []dskrVec2
			for {
				ni := next(head, false)
				if ni < 0 {
					break
				}
				used[ni] = true
				n := segs[ni]
				l := n.b.sub(n.a).length() * n.vote
				if n.kb == head {
					pre, head, vote = append(pre, n.a), n.ka, vote+l
				} else {
					pre, head, vote = append(pre, n.b), n.kb, vote-l
				}
			}
			for i, j := 0, len(pre)-1; i < j; i, j = i+1, j-1 {
				pre[i], pre[j] = pre[j], pre[i]
			}
			pts = append(pre, pts...)
		}
		pts = dskrDedupe(pts)
		if len(pts) < 3 {
			continue
		}
		if vote < 0 || (vote == 0 && dskrArea(pts) < 0) {
			for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
				pts[i], pts[j] = pts[j], pts[i]
			}
		}
		loops = append(loops, dskrLoop{pts: pts, open: !closed})
	}
	return loops
}

func dskrDedupe(pts []dskrVec2) []dskrVec2 {
	out := pts[:0]
	for _, p := range pts {
		if len(out) > 0 && p.sub(out[len(out)-1]).length() <= 1e-9 {
			continue
		}
		out = append(out, p)
	}
	for len(out) > 1 && out[0].sub(out[len(out)-1]).length() <= 1e-9 {
		out = out[:len(out)-1]
	}
	return out
}

// dskrArea is the signed area of a closed polygon, positive when it turns counter-clockwise in (x, z).
func dskrArea(pts []dskrVec2) float64 {
	a := 0.0
	for i, p := range pts {
		a += p.cross(pts[(i+1)%len(pts)])
	}
	return a / 2
}

type dskrFootprint struct {
	loops      [][]dskrVec2
	minX, maxX float64
	minZ, maxZ float64
}

func newDskrFootprint(loops []dskrLoop) *dskrFootprint {
	fp := &dskrFootprint{minX: math.Inf(1), maxX: math.Inf(-1), minZ: math.Inf(1), maxZ: math.Inf(-1)}
	for _, l := range loops {
		fp.loops = append(fp.loops, l.pts)
		for _, p := range l.pts {
			fp.minX, fp.maxX = min(fp.minX, p.x), max(fp.maxX, p.x)
			fp.minZ, fp.maxZ = min(fp.minZ, p.z), max(fp.maxZ, p.z)
		}
	}
	return fp
}

// inside reports whether q lies in the union of the objects' footprints: a positive winding number over loops that each keep their solid on the left.
func (fp *dskrFootprint) inside(q dskrVec2) bool {
	if q.x < fp.minX || q.x > fp.maxX || q.z < fp.minZ || q.z > fp.maxZ {
		return false
	}
	w := 0
	for _, l := range fp.loops {
		for i, a := range l {
			b := l[(i+1)%len(l)]
			if a.z <= q.z {
				if b.z > q.z && b.sub(a).cross(q.sub(a)) > 0 {
					w++
				}
			} else if b.z <= q.z && b.sub(a).cross(q.sub(a)) < 0 {
				w--
			}
		}
	}
	return w > 0
}

// dist is the distance from q to the footprint, 0 inside it.
func (fp *dskrFootprint) dist(q dskrVec2) float64 {
	if fp.inside(q) {
		return 0
	}
	best := math.Inf(1)
	for _, l := range fp.loops {
		for i, a := range l {
			b := l[(i+1)%len(l)]
			ab := b.sub(a)
			t := 0.0
			if ll := ab.dot(ab); ll > 0 {
				t = mgndClamp(q.sub(a).dot(ab)/ll, 0, 1)
			}
			best = min(best, q.sub(a.add(ab.scale(t))).length())
		}
	}
	return best
}

// reach is how far the ray from p along dir may go while the footprint's distance keeps growing at rate per metre, so it stays closer to its own stretch of contact line than to any other: past that, on the medial axis, the skirts of two sides would cross.
func (fp *dskrFootprint) reach(p, dir dskrVec2, rate, smax, tol float64) float64 {
	ok := func(s float64) bool { return fp.dist(p.add(dir.scale(s))) >= rate*s-tol }
	lo, hi := 0.0, smax
	if rate >= 1-1e-12 {
		// At rate 1 the test fails for good once it fails, since distance grows at most one metre per metre.
		if ok(smax) {
			return smax
		}
	} else {
		found := false
		for i := 1; i <= dskrMarchSteps; i++ {
			s := smax * float64(i) / dskrMarchSteps
			if !ok(s) {
				hi, found = s, true
				break
			}
			lo = s
		}
		if !found {
			return smax
		}
	}
	for range dskrBisectIters {
		mid := 0.5 * (lo + hi)
		if ok(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

type dskrSample struct {
	p, dir dskrVec2
	rate   float64
	buried bool
}

// dskrSamples walks a loop, placing a sample every step along its edges with the edge's outward normal, a fan of them round each convex corner and one mitred sample in each concave corner.
func dskrSamples(pts []dskrVec2, step, fanStep float64) []dskrSample {
	n := len(pts)
	normal := func(i int) dskrVec2 {
		return pts[(i+1)%n].sub(pts[i]).unit().right()
	}
	var out []dskrSample
	for i := range n {
		nPrev, nNext := normal((i+n-1)%n), normal(i)
		ang := math.Atan2(nPrev.cross(nNext), nPrev.dot(nNext))
		if math.Abs(nPrev.cross(nNext)) <= 1e-12 && nPrev.dot(nNext) < 0 {
			ang = math.Pi
		}
		switch {
		case ang >= 0:
			k := int(math.Ceil(ang/fanStep - 1e-9))
			if k <= 1 {
				out = append(out, dskrSample{p: pts[i], dir: nPrev.add(nNext).unit(), rate: 1})
				break
			}
			for s := 0; s <= k; s++ {
				a := ang * float64(s) / float64(k)
				c, sn := math.Cos(a), math.Sin(a)
				dir := dskrVec2{nPrev.x*c - nPrev.z*sn, nPrev.x*sn + nPrev.z*c}
				out = append(out, dskrSample{p: pts[i], dir: dir, rate: 1})
			}
		default:
			dir := nPrev.add(nNext).unit()
			out = append(out, dskrSample{p: pts[i], dir: dir, rate: max(dir.dot(nPrev), dskrMinRate)})
		}
		a, b := pts[i], pts[(i+1)%n]
		cnt := int(math.Ceil(b.sub(a).length()/step - 1e-9))
		for s := 1; s < cnt; s++ {
			out = append(out, dskrSample{p: a.lerp(b, float64(s)/float64(cnt)), dir: nNext, rate: 1})
		}
	}
	return out
}

// dskrStrip is a run of samples the skirt is built from, closed when it goes all the way round its loop.
type dskrStrip struct {
	samples []dskrSample
	closed  bool
}

// nearEarlier reports whether q lies on the outline of a loop listed before loop li, which owns the contact line where two objects' walls are flush.
func (fp *dskrFootprint) nearEarlier(li int, q dskrVec2, eps float64) bool {
	for _, l := range fp.loops[:li] {
		for i, a := range l {
			b := l[(i+1)%len(l)]
			ab := b.sub(a)
			t := 0.0
			if ll := ab.dot(ab); ll > 0 {
				t = mgndClamp(q.sub(a).dot(ab)/ll, 0, 1)
			}
			if q.sub(a.add(ab.scale(t))).length() <= eps {
				return true
			}
		}
	}
	return false
}

// dskrStrips splits the samples of loop li where another object's footprint covers them, or an earlier loop's flush wall already owns the contact line, ending each open strip exactly where its contact line goes under.
func dskrStrips(fp *dskrFootprint, li int, samples []dskrSample, probe float64) []dskrStrip {
	n := len(samples)
	buried := func(p, dir dskrVec2) bool {
		return fp.inside(p.add(dir.scale(probe))) || fp.nearEarlier(li, p, probe)
	}
	first := -1
	for i := range samples {
		samples[i].buried = buried(samples[i].p, samples[i].dir)
		if samples[i].buried && first < 0 {
			first = i
		}
	}
	if first < 0 {
		return []dskrStrip{{samples: samples, closed: true}}
	}
	// junction finds where the contact line between an exposed sample u and a buried neighbour b goes under, keeping the exposed side.
	junction := func(u, b dskrSample, uFirst bool) (dskrSample, bool) {
		d := b.p.sub(u.p)
		if d.length() <= 1e-9 {
			return dskrSample{}, false
		}
		along := d
		if !uFirst {
			along = d.scale(-1)
		}
		dir := along.unit().right()
		lo, hi := 0.0, 1.0
		for range dskrBisectIters {
			mid := 0.5 * (lo + hi)
			if buried(u.p.lerp(b.p, mid), dir) {
				hi = mid
			} else {
				lo = mid
			}
		}
		if lo <= 1e-9 {
			return dskrSample{}, false
		}
		return dskrSample{p: u.p.lerp(b.p, lo), dir: dir, rate: 1}, true
	}
	var strips []dskrStrip
	var cur []dskrSample
	for k := 1; k <= n; k++ {
		i := (first + k) % n
		s := samples[i]
		prev := samples[(i+n-1)%n]
		if s.buried {
			if len(cur) > 0 {
				if j, ok := junction(prev, s, true); ok {
					cur = append(cur, j)
				}
				strips = append(strips, dskrStrip{samples: cur})
				cur = nil
			}
			continue
		}
		if len(cur) == 0 && prev.buried {
			if j, ok := junction(s, prev, false); ok {
				cur = append(cur, j)
			}
		}
		cur = append(cur, s)
	}
	if len(cur) > 0 {
		strips = append(strips, dskrStrip{samples: cur})
	}
	return strips
}

// BuildDirtSkirt cuts objects (world-space meshes) against ground and returns the skirt mesh in world space: COLOR_0 alpha 1 on the contact line falling to 0 at Width, smooth normals and UVs as opts.UV asks. A mesh with no triangles comes back when nothing meets the ground, with a skirt-no-contact warning.
func BuildDirtSkirt(objects []sceneworldmesh.WorldMesh, ground DirtSkirtGround, opts DirtSkirtOptions) (render3d.Mesh, DirtSkirtReport, []diag.Diagnostic, error) {
	if err := dskrNormalizeOptions(&opts); err != nil {
		return render3d.Mesh{}, DirtSkirtReport{}, nil, err
	}
	if ground.Height == nil {
		ground = FlatDirtSkirtGround(opts.GroundY)
	}
	rep := DirtSkirtReport{Width: opts.Width, Segments: opts.Segments, UV: opts.UV, Objects: len(objects)}
	var ds []diag.Diagnostic

	loops := dskrChain(dskrSlice(objects, ground, opts.Contact))
	for i := range loops {
		loops[i].pts = dskrSimplify(loops[i].pts, dskrSimplifyTol*opts.Width)
	}
	total := 0.0
	for _, l := range loops {
		total += dskrArea(l.pts)
	}
	if total < 0 {
		// An inside-out mesh: every loop came out turned the wrong way.
		for _, l := range loops {
			for i, j := 0, len(l.pts)-1; i < j; i, j = i+1, j-1 {
				l.pts[i], l.pts[j] = l.pts[j], l.pts[i]
			}
		}
	}
	for _, l := range loops {
		rep.Contours++
		if l.open {
			rep.OpenContours++
		}
		if dskrArea(l.pts) < 0 {
			rep.Holes++
		}
	}
	if len(loops) == 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeSkirtNoContact, Stage: diag.StageMesh,
			Message: fmt.Sprintf("no object reaches within %g m of the ground, so there is no skirt", opts.Contact),
			Fix:     "lower the object onto the ground (kiln meshground), raise -contact, or check -ground and -y",
		})
		return render3d.Mesh{}, rep, ds, nil
	}

	fp := newDskrFootprint(loops)
	w := opts.Width
	step := w / float64(opts.Segments)
	fanStep := min(step/w, dskrMaxFanStep)
	tol := 1e-9*w + 1e-12
	probe := 1e-4*w + 1e-7

	var strips []dskrStrip
	for li, l := range loops {
		strips = append(strips, dskrStrips(fp, li, dskrSamples(l.pts, step, fanStep), probe)...)
	}

	var (
		pos    []math3d.Vec3
		flat   []dskrVec2
		lifted []float64
		uvs    []math3d.Vec2
		colors []math3d.Vec4
		valid  []bool
		idx    []uint32
	)
	rows := opts.Segments + 1
	areaEps := 1e-10 * w * w
	for _, st := range strips {
		cols := st.samples
		if len(cols) < 2 {
			continue
		}
		rep.Strips++
		reach := make([]float64, len(cols))
		for j, s := range cols {
			reach[j] = fp.reach(s.p, s.dir, s.rate, w/s.rate, tol)
		}
		// u follows the strip's middle line, between where the contact line squeezes it and where the outer edge stretches it.
		us := make([]float64, len(cols)+1)
		var prevMid [3]float64
		for j, s := range cols {
			m := s.p.add(s.dir.scale(min(0.5*w/s.rate, reach[j])))
			h, ok := ground.Height(m.x, m.z)
			mid := [3]float64{m.x, h, m.z}
			if j > 0 {
				dy := 0.0
				if ok && !math.IsNaN(prevMid[1]) {
					dy = mid[1] - prevMid[1]
				}
				us[j] = us[j-1] + math.Sqrt((mid[0]-prevMid[0])*(mid[0]-prevMid[0])+dy*dy+(mid[2]-prevMid[2])*(mid[2]-prevMid[2]))
			}
			if !ok {
				mid[1] = math.NaN()
			}
			prevMid = mid
		}
		n := len(cols)
		if st.closed {
			rep.ClosedStrips++
			m := cols[0].p.add(cols[0].dir.scale(min(0.5*w/cols[0].rate, reach[0])))
			us[n] = us[n-1] + m.sub(dskrVec2{prevMid[0], prevMid[2]}).length()
			// A closed ring spans a whole number of metres, so a texture tiling every metre meets itself at the seam.
			if us[n] > 0 {
				scale := max(1, math.Round(us[n])) / us[n]
				for j := range us {
					us[j] *= scale
				}
			}
			cols = append(cols, cols[0])
			reach = append(reach, reach[0])
			n++
		}
		for j := 0; j+1 < n; j++ {
			rep.ContactLength += cols[j+1].p.sub(cols[j].p).length()
		}
		base := len(pos)
		for j, s := range cols {
			for k := range rows {
				t := w * float64(k) / float64(opts.Segments)
				sk := min(t/s.rate, reach[j])
				if t/s.rate > reach[j]+tol {
					rep.ClampedVertices++
				}
				q := s.p.add(s.dir.scale(sk))
				dist := min(s.rate*sk, w)
				h, ok := ground.Height(q.x, q.z)
				if !ok {
					rep.OffGroundVertices++
				}
				valid = append(valid, ok)
				pos = append(pos, math3d.Vec3{X: float32(q.x), Y: float32(h + opts.Lift), Z: float32(q.z)})
				flat = append(flat, q)
				lifted = append(lifted, h+opts.Lift)
				if opts.UV == "world" {
					uvs = append(uvs, math3d.Vec2{X: float32(q.x), Y: float32(q.z)})
				} else {
					uvs = append(uvs, math3d.Vec2{X: float32(us[n-1] - us[j]), Y: float32(dist)}) // against the contact line, so that the skirt reads unmirrored from above
				}
				colors = append(colors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: float32(mgndClamp(1-dist/w, 0, 1))})
			}
		}
		at := func(j, k int) int { return base + j*rows + k }
		// turn is a triangle's turn in (x, z): -1 clockwise, as a quad running along the contact line with the outside on its right turns (that winding faces +Y), 1 folded over, 0 flat within a hundred-thousandth of its edges' size.
		turn := func(a, b, c int) int {
			ab, ac := flat[b].sub(flat[a]), flat[c].sub(flat[a])
			cr := ab.cross(ac)
			eps := max(1e-5*ab.length()*ac.length(), areaEps)
			switch {
			case cr < -eps:
				return -1
			case cr > eps:
				return 1
			}
			return 0
		}
		emit := func(a, b, c int) {
			if valid[a] && valid[b] && valid[c] && turn(a, b, c) < 0 {
				idx = append(idx, uint32(a), uint32(b), uint32(c))
			}
		}
		quad := func(j0, j1, k int) {
			a, b, c, d := at(j0, k), at(j1, k), at(j1, k+1), at(j0, k+1)
			// Where clamping folds a quad onto the medial axis only one diagonal leaves both halves unfolded.
			if (turn(a, b, c) > 0 || turn(a, c, d) > 0) && turn(a, b, d) <= 0 && turn(b, c, d) <= 0 {
				emit(a, b, d)
				emit(b, c, d)
			} else {
				emit(a, b, c)
				emit(a, c, d)
			}
		}
		alive := func(j, k int) bool { return w*float64(k)/float64(opts.Segments)/cols[j].rate <= reach[j]+tol }
		// Rows are stitched band by band. A column that stops on the medial axis drops out of the rows past it when the row can run straight on between its neighbours without leaving the band (the inside of a gently concave stretch, whose rays converge); otherwise, where it meets another part of the footprint's skirt, it stays as a stuck vertex the triangles collapse onto.
		bottom := make([]int, n)
		for j := range bottom {
			bottom[j] = j
		}
		for k := 0; k+1 < rows; k++ {
			top := make([]int, 0, len(bottom))
			top = append(top, bottom[0])
			for i := 0; i+1 < len(bottom); {
				i2 := i + 1
				for i2 < len(bottom)-1 && !alive(bottom[i2], k+1) {
					i2++
				}
				c1, c2 := bottom[i], bottom[i2]
				if i2 > i+1 && alive(c1, k+1) && alive(c2, k+1) && dskrBridge(fp, flat, at, bottom[i:i2+1], k, w*float64(k)/float64(opts.Segments), tol, turn) {
					for m := i; m < i2; m++ {
						emit(at(bottom[m], k), at(bottom[m+1], k), at(c2, k+1))
					}
					emit(at(c1, k), at(c2, k+1), at(c1, k+1))
					top = append(top, c2)
				} else {
					for m := i; m < i2; m++ {
						quad(bottom[m], bottom[m+1], k)
						top = append(top, bottom[m+1])
					}
				}
				i = i2
			}
			bottom = top
		}
	}
	if rep.OffGroundVertices > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeSkirtOffGround, Stage: diag.StageMesh,
			Message: fmt.Sprintf("%d skirt vertices fall outside the ground and are left out with their triangles", rep.OffGroundVertices),
			Fix:     "extend the ground under the object, or move the object away from its edge",
		})
	}

	if ground.tris != nil {
		rep.RaisedVertices = dskrClearRidges(ground, flat, lifted, idx, opts.Lift)
		for i, y := range lifted {
			pos[i].Y = float32(y)
		}
	}

	// Keep only the vertices the triangles use.
	remap := make([]int, len(pos))
	for i := range remap {
		remap[i] = -1
	}
	var mesh render3d.Mesh
	var bMin, bMax [3]float64
	hasB := false
	for i, v := range idx {
		r := remap[v]
		if r < 0 {
			r = len(mesh.Positions)
			remap[v] = r
			mesh.Positions = append(mesh.Positions, pos[v])
			mesh.UVs = append(mesh.UVs, uvs[v])
			mesh.LinearColors = append(mesh.LinearColors, colors[v])
			mgndIncludeBounds([3]float64{float64(pos[v].X), float64(pos[v].Y), float64(pos[v].Z)}, &bMin, &bMax, &hasB)
		}
		idx[i] = uint32(r)
	}
	mesh.Indices = idx
	rep.Vertices = len(mesh.Positions)
	rep.Triangles = len(idx) / 3
	if rep.Triangles == 0 {
		return render3d.Mesh{}, rep, ds, nil
	}
	mgndRecalcSmoothNormals(&mesh)
	rep.BoundsMin, rep.BoundsMax = mgndCleanVec3_64(bMin), mgndCleanVec3_64(bMax)
	rep.ContactLength = math.Round(rep.ContactLength*1e6) / 1e6
	return mesh, rep, ds, nil
}

// dirtSkirtPart is the skirt as a glTF primitive: alpha-blended, its alpha in COLOR_0.
func dirtSkirtPart(mesh render3d.Mesh, color string, meshID, matID uint32) (scenemodel.Part, error) {
	base, err := ParseDirtSkirtColor(color)
	if err != nil {
		return scenemodel.Part{}, err
	}
	return scenemodel.Part{
		Mesh:         mesh,
		VertexColors: mesh.LinearColors,
		MeshID:       meshID,
		MaterialID:   matID,
		Material: scenemodel.Material{
			Name:      DirtSkirtNodeName,
			BaseColor: base,
			Roughness: 1,
			AlphaMode: render3d.AlphaBlend,
		},
	}, nil
}

// DirtSkirtFile builds the dirt skirt of the model or scene at inPath and writes it to outPath as a .glb: the model with a dirt_skirt node added, or with opts.Only or a scene input, the skirt alone in world space. Nothing is written when there is no skirt.
func DirtSkirtFile(inPath, outPath string, opts DirtSkirtOptions) (DirtSkirtReport, []diag.Diagnostic, error) {
	if strings.TrimSpace(inPath) == "" {
		return DirtSkirtReport{}, nil, errors.New("meshdirtskirt: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return DirtSkirtReport{}, nil, errors.New("meshdirtskirt: output path is required")
	}
	if err := dskrNormalizeOptions(&opts); err != nil {
		return DirtSkirtReport{}, nil, err
	}
	ext := strings.ToLower(filepath.Ext(inPath))
	isScene := ext == ".yaml" || ext == ".yml"
	var sc *sceneclothedit1.Scene
	if isScene {
		s, ds, err := sceneclothedit1.Load(inPath, scenecore2.LoadOptions{})
		if err != nil {
			return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: load %s: %w", inPath, err)
		}
		for _, d := range ds {
			if d.Severity == diag.Error {
				return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: load %s: %s", inPath, d.Message)
			}
		}
		if s == nil || s.Built == nil {
			return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: load %s: empty scene", inPath)
		}
		sc = s
	} else {
		abs, err := filepath.Abs(inPath)
		if err != nil {
			return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: %w", err)
		}
		s, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
		if err != nil {
			return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: load %s: %w", inPath, err)
		}
		for _, d := range ds {
			if d.Severity == diag.Error {
				return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: load %s: %s", inPath, d.Message)
			}
		}
		if s == nil || s.Built == nil {
			return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: load %s: empty model", inPath)
		}
		sc = s
	}

	ground := FlatDirtSkirtGround(opts.GroundY)
	kind := "plane"
	var groundRoot *scene3d.Node
	if g := strings.TrimSpace(opts.Ground); g != "" {
		if isScene && sc.Built.Objects[g] != nil {
			groundRoot = sc.Built.Objects[g]
			if t := sc.Built.Terrains[g]; t != nil && t.Heightmap != nil && t.Node != nil {
				ground, kind = heightmapDirtSkirtGround(t), "terrain"
			} else {
				m, _, err := sceneclothedit3.SubtreeMesh(sc, g)
				if err != nil {
					return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: ground %q: %w", g, err)
				}
				gr, err := MeshDirtSkirtGround(m.Verts, m.Tris)
				if err != nil {
					return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: ground %q: %w", g, err)
				}
				ground, kind = gr, "mesh"
			}
		} else {
			if _, err := os.Stat(g); err != nil {
				if isScene {
					return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: -ground %q is neither an object of the scene nor a model file", g)
				}
				return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: ground: %w", err)
			}
			verts, tris, err := sceneclothedit3.LoadMeshTriangles(g)
			if err != nil {
				return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: load ground %s: %w", g, err)
			}
			gr, err := MeshDirtSkirtGround(verts, tris)
			if err != nil {
				return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: ground %s: %w", g, err)
			}
			ground, kind = gr, "mesh"
		}
	}

	var objects []sceneworldmesh.WorldMesh
	for _, m := range sceneclothedit3.WorldMeshes(sc) {
		if groundRoot != nil {
			if n := sc.Built.Objects[m.Object]; n != nil && dskrUnder(n, groundRoot) {
				continue
			}
		}
		objects = append(objects, m)
	}

	mesh, rep, ds, err := BuildDirtSkirt(objects, ground, opts)
	if err != nil {
		return DirtSkirtReport{}, nil, err
	}
	rep.GroundKind = kind
	rep.Input = inPath
	if rep.Triangles == 0 {
		return rep, ds, nil
	}

	var anims []scenemodel.GLBAnimation
	out := sc.Built
	if isScene || opts.Only {
		root := scene3d.NewNode("main")
		node := scene3d.NewNode(DirtSkirtNodeName)
		if err := root.AddChild(node); err != nil {
			return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: build scene graph: %w", err)
		}
		part, err := dirtSkirtPart(mesh, opts.Color, 0, 0)
		if err != nil {
			return DirtSkirtReport{}, nil, err
		}
		out = &scenemodel.Built{
			Layers:    map[string]*scene3d.Node{"main": root},
			Objects:   map[string]*scene3d.Node{DirtSkirtNodeName: node},
			Drawables: []*scenemodel.Drawable{{Node: node, Object: DirtSkirtNodeName, Parts: []scenemodel.Part{part}, Shadow: render3d.ShadowOff}},
			Meshes:    1,
			Materials: 1,
		}
	} else {
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		root := out.Layers["main"]
		if root == nil {
			for _, l := range out.Layers {
				if l != nil {
					root = l
					break
				}
			}
		}
		if root == nil {
			return DirtSkirtReport{}, nil, errors.New("meshdirtskirt: the model has no layer to add the skirt to")
		}
		// The skirt is in world space; the layer root is placed at the origin, but undo its transform in case it is not.
		if inv, ok := root.WorldMatrix().Inverse(); ok && root.WorldMatrix() != math3d.Mat4Identity() {
			for i, p := range mesh.Positions {
				mesh.Positions[i] = inv.TransformPoint(p)
			}
		}
		var nextMesh, nextMat uint32
		for _, d := range out.Drawables {
			if d == nil {
				continue
			}
			for _, p := range d.Parts {
				nextMesh = max(nextMesh, p.MeshID+1)
				nextMat = max(nextMat, p.MaterialID+1)
			}
		}
		if out.Objects == nil {
			out.Objects = map[string]*scene3d.Node{}
		}
		name := dskrUniqueName(DirtSkirtNodeName, out.Objects)
		node := scene3d.NewNode(name)
		if err := root.AddChild(node); err != nil {
			return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: attach skirt node: %w", err)
		}
		part, err := dirtSkirtPart(mesh, opts.Color, nextMesh, nextMat)
		if err != nil {
			return DirtSkirtReport{}, nil, err
		}
		out.Objects[name] = node
		out.Drawables = append(out.Drawables, &scenemodel.Drawable{Node: node, Object: name, Parts: []scenemodel.Part{part}, Shadow: render3d.ShadowOff})
		out.Meshes++
		out.Materials++
	}

	glb, _, err := sceneexportglb.ExportGLB(out, anims)
	if err != nil {
		return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: export glb: %w", err)
	}
	if dir := filepath.Dir(outPath); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: mkdir: %w", err)
		}
	}
	if err := mgndWriteFileAtomic(outPath, glb); err != nil {
		return DirtSkirtReport{}, nil, fmt.Errorf("meshdirtskirt: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, ds, nil
}

func dskrUnder(n, root *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if cur == root {
			return true
		}
	}
	return false
}

// dskrClearRidges raises skirt vertices so no part of the ground comes within lift of the skirt's underside: the gap between two planar pieces is linear over their overlap, so it is checked at the corners of each skirt triangle clipped to each ground triangle under it, and each triangle's three vertices rise by its worst shortfall. It returns how many vertices rose.
func dskrClearRidges(ground DirtSkirtGround, flat []dskrVec2, lifted []float64, idx []uint32, lift float64) int {
	raise := make([]float64, len(lifted))
	for t := 0; t+2 < len(idx); t += 3 {
		a, b, c := int(idx[t]), int(idx[t+1]), int(idx[t+2])
		pa, pb, pc := flat[a], flat[b], flat[c]
		skirtAt := dskrPlane(pa, pb, pc, lifted[a], lifted[b], lifted[c])
		if skirtAt == nil {
			continue
		}
		need := 0.0
		for _, g := range ground.tris(min(pa.x, pb.x, pc.x), min(pa.z, pb.z, pc.z), max(pa.x, pb.x, pc.x), max(pa.z, pb.z, pc.z)) {
			ga, gb, gc := dskrVec2{g.v0[0], g.v0[2]}, dskrVec2{g.v1[0], g.v1[2]}, dskrVec2{g.v2[0], g.v2[2]}
			groundAt := dskrPlane(ga, gb, gc, g.v0[1], g.v1[1], g.v2[1])
			if groundAt == nil {
				continue
			}
			for _, q := range dskrClip([]dskrVec2{pa, pb, pc}, [3]dskrVec2{ga, gb, gc}) {
				need = max(need, groundAt(q)+lift-skirtAt(q))
			}
		}
		if need > 1e-9 {
			for _, v := range [3]int{a, b, c} {
				raise[v] = max(raise[v], need)
			}
		}
	}
	n := 0
	for i, r := range raise {
		if r > 0 {
			lifted[i] += r
			n++
		}
	}
	return n
}

// dskrPlane is the linear function through heights ha, hb, hc at a, b, c, or nil when the triangle is flat in (x, z).
func dskrPlane(a, b, c dskrVec2, ha, hb, hc float64) func(dskrVec2) float64 {
	ab, ac := b.sub(a), c.sub(a)
	det := ab.cross(ac)
	if math.Abs(det) <= 1e-14 {
		return nil
	}
	return func(q dskrVec2) float64 {
		aq := q.sub(a)
		v := aq.cross(ac) / det
		w := ab.cross(aq) / det
		return ha + v*(hb-ha) + w*(hc-ha)
	}
}

// dskrClip clips the convex polygon poly to triangle tri in (x, z).
func dskrClip(poly []dskrVec2, tri [3]dskrVec2) []dskrVec2 {
	sign := 1.0
	if tri[1].sub(tri[0]).cross(tri[2].sub(tri[0])) < 0 {
		sign = -1
	}
	for e := range 3 {
		a, b := tri[e], tri[(e+1)%3]
		side := func(q dskrVec2) float64 { return sign * b.sub(a).cross(q.sub(a)) }
		var out []dskrVec2
		for i, p := range poly {
			q := poly[(i+1)%len(poly)]
			sp, sq := side(p), side(q)
			if sp >= 0 {
				out = append(out, p)
			}
			if (sp >= 0) != (sq >= 0) {
				out = append(out, p.lerp(q, sp/(sp-sq)))
			}
		}
		poly = out
		if len(poly) == 0 {
			return nil
		}
	}
	return poly
}

// dskrBridge reports whether band k may run straight from the first to the last of span's columns at row k+1, skipping the columns between, which stop short of it: the straight edge must stay at least row k's distance from the footprint, so it does not cut into another part's skirt, and every triangle of the fan must turn the band's way.
func dskrBridge(fp *dskrFootprint, flat []dskrVec2, at func(j, k int) int, span []int, k int, tk, tol float64, turn func(a, b, c int) int) bool {
	c1, c2 := span[0], span[len(span)-1]
	a, b := flat[at(c1, k+1)], flat[at(c2, k+1)]
	for _, f := range [3]float64{0.25, 0.5, 0.75} {
		if fp.dist(a.lerp(b, f)) < tk-tol {
			return false
		}
	}
	for m := 0; m+1 < len(span); m++ {
		if turn(at(span[m], k), at(span[m+1], k), at(c2, k+1)) > 0 {
			return false
		}
	}
	return turn(at(c1, k), at(c2, k+1), at(c1, k+1)) <= 0
}

// dskrSimplify drops the vertices of a closed polygon that lie within tol of the line through their neighbours, smallest deviation first, keeping at least a triangle.
func dskrSimplify(pts []dskrVec2, tol float64) []dskrVec2 {
	out := append([]dskrVec2(nil), pts...)
	dev := func(i int) float64 {
		n := len(out)
		a, p, b := out[(i+n-1)%n], out[i], out[(i+1)%n]
		ab := b.sub(a)
		t := 0.0
		if ll := ab.dot(ab); ll > 0 {
			t = mgndClamp(p.sub(a).dot(ab)/ll, 0, 1)
		}
		return p.sub(a.add(ab.scale(t))).length()
	}
	for len(out) > 3 {
		best, bi := tol, -1
		for i := range out {
			if d := dev(i); d < best {
				best, bi = d, i
			}
		}
		if bi < 0 {
			break
		}
		out = append(out[:bi], out[bi+1:]...)
	}
	return out
}

// ParseDirtSkirtColor parses an sRGB "#RRGGBB" hex string into linear RGBA.
func ParseDirtSkirtColor(s string) (math3d.Vec4, error) {
	t := strings.TrimSpace(s)
	v, err := strconv.ParseUint(strings.TrimPrefix(t, "#"), 16, 32)
	if len(t) != 7 || t[0] != '#' || err != nil {
		return math3d.Vec4{}, fmt.Errorf("meshdirtskirt: color must be '#RRGGBB', got %q", s)
	}
	lin := func(c uint64) float32 {
		x := float64(c&0xff) / 255
		if x <= 0.04045 {
			return float32(x / 12.92)
		}
		return float32(math.Pow((x+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: lin(v >> 16), Y: lin(v >> 8), Z: lin(v), W: 1}, nil
}

// dskrUniqueName returns base, or base_2, base_3 and so on, whichever no object of the scene uses yet.
func dskrUniqueName(base string, existing map[string]*scene3d.Node) string {
	name := base
	for i := 2; ; i++ {
		if _, taken := existing[name]; !taken {
			return name
		}
		name = fmt.Sprintf("%s_%d", base, i)
	}
}
