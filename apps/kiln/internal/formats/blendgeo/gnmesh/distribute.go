package gnmesh

import (
	"fmt"
	"math"

	bf "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Distribute Points on Faces, written from the Blender manual and from the points Blender 5.2 evaluates, dumped with bpy for single triangles, random triangles, quads, n-gons, planes and testdata/gen/mesh/make_distribute_fixtures.py, without reference to Blender's source code. What was observed, and how:
//
// Each triangle of the mesh's tessellation (tessellate), numbered t across the mesh, draws from its own generator, so adding a triangle leaves the points of the others alone. Its points, read as weights of the triangle's corners through a point attribute set to (1,0,0), (0,1,0) and (0,0,1) on its vertices, came out as pairs of a 48-bit linear congruential generator's outputs (x' = 0x5DEECE66D x + 0xB mod 2^48): brute-forcing the hidden low bits of two weights recovered a state that predicted the rest, and stepping it back reached a seed state of the form s<<16 | 0x330E. Inverting the hash over every 32-bit key gave s = hash_uint2(t, Seed × 5383843), the lookup3 hash of blendfunc, the multiplier checked against seeds 0 to 3 and -1. A draw is the state's top 31 bits as a float32 divided by 2^31, the only rounding that reproduced every weight bit for bit.
//
// The first draw decides the count: the triangle's area times its density, plus one more point when the draw falls under the fraction (a fraction of 0.25 gave the extra point only to seeds whose draw was over 0.75 of floor(x + draw), which rules out rounding up). Each point then takes two draws a and b, both replaced by 1 - a and 1 - b when they add up to more than 1, and lies at weights (a, b, 1 - a - b) of the triangle's first, second and third corners. A triangle's density is the mean over its corners of Density, clamped at 0, where Selection holds and 0 where it does not: corners of 10, 20 and 60 gave a count of 15 on a triangle of area 0.5, a corner of -30 counted as 0, and one unselected corner of three took a third of the points.
//
// Each point's id is hash_uint2(hash_uint3 of the bits of its three weights, t), found by searching hash combinations of the weights, the triangle, the seed and the point's place; it does not change with the triangle's size, place or density, and replaces the mesh's own id. The radius is the mesh's radius attribute interpolated, or 0.05 without one. Other attributes, but the built-in ones and those on edges, which Blender leaves out, are interpolated by the weights from the triangle's corners: numbers linearly, integers rounded, booleans true past a half, rotations by their exponential maps (gn.MixWeighted), and face attributes copied. Normal is the corner normals mixed by the weights and normalized, so the face's normal on flat faces and a smooth blend on smooth ones.
//
// Rotation turns Z onto Normal, around the X axis by acos(N.z) and then the Z axis by atan2(N.x, -N.y), so that X stays level: Euler (θ, 0, φ), seen as Euler angles of Y always 0 and X columns with no Z. Straight up gives a half turn about Z and straight down a half turn about X. Normals whose float32 Z is exactly ±1 but whose X or Y is not 0, which Blender evaluates with its tilt lost, give a half turn about the normal when N.x is not negative and no turn otherwise for up, and a half turn about X for down. Between about 1e-4 and 3e-4 radians from vertical Blender's rotations follow neither rule, depending on float rounding inside its conversion, and kiln's may differ there by a half turn about the normal. Near vertical the turn about Z also rests on the last bits of N.x and N.y, so a smooth normal kiln rounds differently from Blender turns the point by about 1e-7 over the tilt radians (1.6e-4 at a tilt of 3.4e-4 on a smooth grid).
//
// Poisson Disk scatters the points Random mode would at Density Max on every face, Selection aside, and keeps them in order, dropping each point closer than Distance Min to a point already kept, as a greedy pass over the whole list reproduced for every case tried. It then drops each point whose hash, hash_uint3 of its weights' bits mapped to [0, 1] (bisected from the Density Factor at which each point appears), is not under Density Factor times Selection, both mixed from the corners by its weights. The dropped points are removed from the highest index down, each replaced by the list's last point, which is the order Blender lists the rest in. Blender crashes on a negative Density Max, which here gives no points.

// The modes of Distribute Points on Faces, as its custom1 setting numbers them.
const (
	distributeRandom  = 0
	distributePoisson = 1
)

// maxScatter is the most points one mesh may scatter.
const maxScatter = 1 << 24

// seedFactor is what Seed is multiplied by before it is hashed with a triangle's index.
const seedFactor = 5383843

// scatterRNG is the 48-bit linear congruential generator each triangle draws from.
type scatterRNG uint64

func newScatterRNG(seed uint32) scatterRNG { return scatterRNG(uint64(seed)<<16 | 0x330E) }

// next steps the generator and returns its top 31 bits as a float in [0, 1).
func (r *scatterRNG) next() float32 {
	*r = scatterRNG((uint64(*r)*0x5DEECE66D + 0xB) & (1<<48 - 1))
	return float32(uint32(uint64(*r)>>17)) / (1 << 31)
}

// scatterPoint is a point on triangle tri of the tessellation, at weights w of its corners.
type scatterPoint struct {
	tri int
	w   [3]float32
	pos gn.Vec3
}

// distributeSettings are the node's inputs.
type distributeSettings struct {
	mode       int64
	sel        *gn.Field
	density    *gn.Field // Density in Random mode, Density Factor in Poisson Disk mode
	seed       int32
	distMin    float32
	densityMax float32
	normal     string
	rotation   string
}

func distributePointsOnFaces(x *gn.Exec) error {
	g, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	s := distributeSettings{mode: x.Prop("custom1"), normal: gn.NewAnonymous("Normal"), rotation: gn.NewAnonymous("Rotation")}
	if s.sel, err = x.Field("Selection", gn.TBool); err != nil {
		return err
	}
	seed, err := x.Single("Seed", gn.TInt)
	if err != nil {
		return err
	}
	s.seed = seed.I[0]
	switch s.mode {
	case distributeRandom:
		if s.density, err = x.Field("Density", gn.TFloat); err != nil {
			return err
		}
	case distributePoisson:
		if s.density, err = x.Field("Density Factor", gn.TFloat); err != nil {
			return err
		}
		dmin, err := x.Single("Distance Min", gn.TFloat)
		if err != nil {
			return err
		}
		dmax, err := x.Single("Density Max", gn.TFloat)
		if err != nil {
			return err
		}
		s.distMin, s.densityMax = dmin.F[0], dmax.F[0]
	default:
		return fmt.Errorf("Distribute Points on Faces mode %d is not evaluated", s.mode)
	}
	out, err := gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
		out := &gn.Geometry{Instances: g.Instances, Name: g.Name}
		if g.Mesh == nil || g.Mesh.Faces() == 0 {
			return out, nil
		}
		p, err := s.distribute(g.Mesh)
		if err != nil {
			return nil, err
		}
		out.Points = p
		return out, nil
	})
	if err != nil {
		return err
	}
	x.Set("Points", gn.GeometryValue(out))
	x.SetField("Normal", gn.FromInput(gn.TVector, gn.NamedInput{Name: s.normal, Type: gn.TVector}))
	x.SetField("Rotation", gn.FromInput(gn.TRotation, gn.NamedInput{Name: s.rotation, Type: gn.TRotation}))
	return nil
}

// distribute returns the points the settings scatter on mesh m, nil when there are none.
func (s distributeSettings) distribute(m *gn.Mesh) (*gn.PointCloud, error) {
	pos := m.Positions()
	tris := tessellate(m, positions(m))
	ctx := gn.NewContext(m, gn.Corner)
	sel, err := ctx.EvalFull(s.sel)
	if err != nil {
		return nil, err
	}
	dens, err := ctx.EvalFull(s.density)
	if err != nil {
		return nil, err
	}
	// The density, or density factor, of each corner, 0 where Selection does not hold.
	corner := make([]float32, ctx.N)
	for c := range corner {
		if sel.Bool(c) {
			corner[c] = dens.Float(c)
			if s.mode == distributeRandom {
				corner[c] = max(corner[c], 0)
			}
		}
	}
	var pts []scatterPoint
	for t, tr := range tris {
		var v [3]gn.Vec3
		for k := range 3 {
			v[k] = pos.Vec(int(m.CornerVerts[tr.c[k]]))
		}
		density := s.densityMax
		if s.mode == distributeRandom {
			density = (corner[tr.c[0]] + corner[tr.c[1]] + corner[tr.c[2]]) / 3
		}
		amount := triangleArea(v) * density
		if !(amount > 0) {
			continue
		}
		if float64(len(pts))+float64(amount) > maxScatter {
			return nil, fmt.Errorf("the mesh scatters more than %d points", maxScatter)
		}
		r := newScatterRNG(bf.HashUint2(uint32(t), uint32(s.seed)*seedFactor))
		whole := float32(math.Floor(float64(amount)))
		n := int(whole)
		if r.next() < amount-whole {
			n++
		}
		for range n {
			a, b := r.next(), r.next()
			if a+b > 1 {
				a, b = 1-a, 1-b
			}
			w := [3]float32{a, b, 1 - a - b}
			p := gn.Vec3{
				X: v[0].X*w[0] + v[1].X*w[1] + v[2].X*w[2],
				Y: v[0].Y*w[0] + v[1].Y*w[1] + v[2].Y*w[2],
				Z: v[0].Z*w[0] + v[1].Z*w[1] + v[2].Z*w[2],
			}
			pts = append(pts, scatterPoint{tri: t, w: w, pos: p})
		}
	}
	if s.mode == distributePoisson {
		pts = s.thin(pts, tris, corner)
	}
	if len(pts) == 0 {
		return nil, nil
	}
	return s.pointCloud(m, tris, pts)
}

// triangleArea returns the area of triangle v in float32.
func triangleArea(v [3]gn.Vec3) float32 {
	e1 := gn.Vec3{X: v[1].X - v[0].X, Y: v[1].Y - v[0].Y, Z: v[1].Z - v[0].Z}
	e2 := gn.Vec3{X: v[2].X - v[0].X, Y: v[2].Y - v[0].Y, Z: v[2].Z - v[0].Z}
	cx, cy, cz := e1.Y*e2.Z-e1.Z*e2.Y, e1.Z*e2.X-e1.X*e2.Z, e1.X*e2.Y-e1.Y*e2.X
	return 0.5 * float32(math.Sqrt(float64(cx*cx+cy*cy+cz*cz)))
}

// weightsHash is the hash of a point's weights its id and its Poisson Disk density test start from.
func weightsHash(w [3]float32) uint32 {
	return bf.HashUint3(math.Float32bits(w[0]), math.Float32bits(w[1]), math.Float32bits(w[2]))
}

// thin keeps, of points pts, those farther than Distance Min from every earlier point kept and whose weights' hash falls under their density factor, factor holding it on each corner, and lists them as Blender does.
func (s distributeSettings) thin(pts []scatterPoint, tris []tri, factor []float32) []scatterPoint {
	drop := make([]bool, len(pts))
	if d := float64(s.distMin); d > 0 {
		cells := map[[3]int64][]int{}
		cell := func(p gn.Vec3) [3]int64 {
			return [3]int64{int64(math.Floor(float64(p.X) / d)), int64(math.Floor(float64(p.Y) / d)), int64(math.Floor(float64(p.Z) / d))}
		}
		for i, p := range pts {
			c := cell(p.pos)
		search:
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						for _, j := range cells[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
							q := pts[j].pos
							ex, ey, ez := float64(p.pos.X-q.X), float64(p.pos.Y-q.Y), float64(p.pos.Z-q.Z)
							if ex*ex+ey*ey+ez*ez < d*d {
								drop[i] = true
								break search
							}
						}
					}
				}
			}
			if !drop[i] {
				cells[c] = append(cells[c], i)
			}
		}
	}
	for i, p := range pts {
		if drop[i] {
			continue
		}
		tr := tris[p.tri]
		f := float64(p.w[0])*float64(factor[tr.c[0]]) + float64(p.w[1])*float64(factor[tr.c[1]]) + float64(p.w[2])*float64(factor[tr.c[2]])
		if !(float32(weightsHash(p.w))/float32(0xFFFFFFFF) < float32(f)) {
			drop[i] = true
		}
	}
	// Remove the dropped points from the highest index down, each replaced by the current last point.
	order := make([]int, len(pts))
	at := make([]int, len(pts))
	for i := range order {
		order[i], at[i] = i, i
	}
	for i := len(pts) - 1; i >= 0; i-- {
		if !drop[i] {
			continue
		}
		k, last := at[i], order[len(order)-1]
		order[k], at[last] = last, k
		order = order[:len(order)-1]
	}
	out := make([]scatterPoint, len(order))
	for k, i := range order {
		out[k] = pts[i]
	}
	return out
}

// pointCloud builds the point cloud of points pts on mesh m: their positions, ids, radii, the mesh's attributes there, and their normals and rotations under the settings' anonymous names.
func (s distributeSettings) pointCloud(m *gn.Mesh, tris []tri, pts []scatterPoint) (*gn.PointCloud, error) {
	n := len(pts)
	pc := &gn.PointCloud{}
	pos := gn.NewArray(gn.TVector, n)
	ids := gn.NewArray(gn.TInt, n)
	for i, p := range pts {
		pos.SetVec(i, p.pos)
		ids.I[i] = int32(bf.HashUint2(weightsHash(p.w), uint32(p.tri)))
	}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	weights := func(p scatterPoint) ([]int, []float64) {
		tr := tris[p.tri]
		return []int{int(tr.c[0]), int(tr.c[1]), int(tr.c[2])}, []float64{float64(p.w[0]), float64(p.w[1]), float64(p.w[2])}
	}
	radius := false
	for _, a := range m.Attrs().List {
		if _, ok := gn.Builtin(m, a.Name); ok || a.Domain == gn.Edge || a.Name == "position" {
			continue
		}
		data := gn.NewArray(a.Data.Type, n)
		if a.Domain == gn.Face {
			src := a.Data.Expand(m.Faces())
			for i, p := range pts {
				data.Copy(i, src, int(tris[p.tri].f))
			}
		} else {
			src, _, err := gn.Read(m, a.Name, gn.Corner)
			if err != nil {
				return nil, err
			}
			for i, p := range pts {
				idx, w := weights(p)
				gn.MixWeighted(data, i, src, idx, w)
			}
		}
		radius = radius || a.Name == "radius"
		pc.Set(&gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: data})
	}
	if !radius {
		r := gn.NewArray(gn.TFloat, n)
		for i := range r.F {
			r.F[i] = 0.05
		}
		pc.Set(&gn.Attribute{Name: "radius", Domain: gn.Point, DataType: gn.DFloat, Data: r})
	}
	pc.Set(&gn.Attribute{Name: "id", Domain: gn.Point, DataType: gn.DInt, Data: ids})
	cn, err := gn.NormalInput{}.Eval(gn.NewContext(m, gn.Corner))
	if err != nil {
		return nil, err
	}
	nrm := gn.NewArray(gn.TVector, n)
	rot := gn.NewArray(gn.TRotation, n)
	for i, p := range pts {
		idx, w := weights(p)
		var sum [3]float32
		for k, c := range idx {
			v := cn.Vec(c)
			sum[0] += float32(w[k]) * v.X
			sum[1] += float32(w[k]) * v.Y
			sum[2] += float32(w[k]) * v.Z
		}
		v := gn.Vec3{X: sum[0], Y: sum[1], Z: sum[2]}
		if l := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))); l > 0 {
			v = gn.Vec3{X: v.X / l, Y: v.Y / l, Z: v.Z / l}
		}
		nrm.SetVec(i, v)
		rot.SetQuat(i, normalRotation(v))
	}
	pc.Set(&gn.Attribute{Name: s.normal, Domain: gn.Point, DataType: gn.DFloat3, Data: nrm})
	pc.Set(&gn.Attribute{Name: s.rotation, Domain: gn.Point, DataType: gn.DQuat, Data: rot})
	return pc, nil
}

// normalRotation returns the rotation that turns Z onto unit normal v with X level, as Blender 5.2 gives it (see the notes at the top of the file).
func normalRotation(v gn.Vec3) gn.Quat {
	switch v.Z {
	case 1:
		if v.X >= 0 {
			return gn.Quat{0, v.X, v.Y, v.Z}
		}
		return gn.QuatIdentity
	case -1:
		return gn.Quat{0, 1, 0, 0}
	}
	theta := math.Acos(max(-1, min(1, float64(v.Z))))
	phi := math.Atan2(float64(v.X), -float64(v.Y))
	return gn.EulerToQuat(gn.Vec3{X: float32(theta), Z: float32(phi)})
}
