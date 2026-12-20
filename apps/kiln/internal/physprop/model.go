package physprop

import (
	"encoding/json"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
)

// DefaultDensity is the density in kg/m³ of geometry with no surface tag when no -density is given: the default surface's.
const DefaultDensity = 1000

// MassRule sets the total mass in kg of the bodies whose node names match a glob, scaling their density to it.
type MassRule struct {
	Glob string  `json:"glob"`
	Mass float64 `json:"mass"`
}

// Options configures Analyze and Write.
type Options struct {
	// Density is the kg/m³ of geometry whose material has no surface tag; zero takes DefaultDensity.
	Density float64
	// Masses override the mass of matching bodies; the first match wins.
	Masses []MassRule
	// Bodies are globs on node names of the dynamic bodies; none takes the jointed nodes when there are joints, else every top-most node that draws a mesh.
	Bodies []string
	Joints []JointSpec
	// Engines are the engines, among Engines, to write files for.
	Engines []string
	// OutDir is where engine files go; empty puts them beside the output model.
	OutDir string
	// Buoyancy, when set, floats each body and lays out its pontoons.
	Buoyancy *BuoyancyOptions
}

// Body is one dynamic rigid body. CenterOfMass is in its node's space, InertiaOrientation turns its principal axes into the node's axes, and the World fields are the same in model space; inertia is in kg·m².
type Body struct {
	Node    string  `json:"node"`
	Index   int     `json:"index"`
	Mass    float64 `json:"mass"`
	Volume  float64 `json:"volume"`
	Density float64 `json:"density"`
	// Source is mesh when the body's triangles close a solid, and hull when they do not and the convex hull stood in for them.
	Source                  string     `json:"source"`
	Surfaces                []string   `json:"surfaces"`
	Triangles               int        `json:"triangles"`
	CenterOfMass            [3]float64 `json:"centerOfMass"`
	InertiaDiagonal         [3]float64 `json:"inertiaDiagonal"`
	InertiaOrientation      [4]float64 `json:"inertiaOrientation"`
	WorldCenterOfMass       [3]float64 `json:"worldCenterOfMass"`
	WorldInertiaOrientation [4]float64 `json:"worldInertiaOrientation"`
	// Position and Rotation are the node's world translation and rotation at rest, scale left out.
	Position [3]float64 `json:"position"`
	Rotation [4]float64 `json:"rotation"`
	Buoyancy *Buoyancy  `json:"buoyancy,omitempty"`

	hull []cadcore.Vec3
	// solid is the closed surface the mass integrated, in model space: the body's triangles or their convex hull.
	solid [][3]cadcore.Vec3
	// draws are the nodes whose meshes make the body and colliders its collision-only nodes, which stand in for the meshes as its colliders when there are any.
	draws, colliders []int
	surface          string
}

// Joint is one authored joint in model space. To is the node it holds Node to, empty for the world. Limits are degrees for a hinge and metres for a slider; a positive hinge angle turns Node right-handedly about Axis.
type Joint struct {
	Name       string      `json:"name"`
	Type       string      `json:"type"`
	Node       string      `json:"node"`
	To         string      `json:"to,omitempty"`
	Pivot      [3]float64  `json:"pivot"`
	Axis       [3]float64  `json:"axis"`
	AxisFrom   string      `json:"axisFrom"`
	Confidence string      `json:"confidence,omitempty"`
	Limits     *[2]float64 `json:"limits,omitempty"`
	Motor      *Motor      `json:"motor,omitempty"`
	Spring     *Spring     `json:"spring,omitempty"`
	Break      *Break      `json:"break,omitempty"`

	node, to int
}

// Static is a node a joint holds a body to that is not a body itself: it gets a static triangle mesh collider.
type Static struct {
	Node  string `json:"node"`
	Index int    `json:"index"`
}

// Analysis is what Analyze found.
type Analysis struct {
	Bodies   []Body   `json:"bodies"`
	Joints   []Joint  `json:"joints"`
	Statics  []Static `json:"statics,omitempty"`
	Warnings []string `json:"warnings,omitempty"`

	doc *gltf.Document
}

// world is a node's world matrix in float64, column-major as glTF stores it.
type world [16]float64

func (w world) point(p cadcore.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{
		X: w[0]*p.X + w[4]*p.Y + w[8]*p.Z + w[12],
		Y: w[1]*p.X + w[5]*p.Y + w[9]*p.Z + w[13],
		Z: w[2]*p.X + w[6]*p.Y + w[10]*p.Z + w[14],
	}
}

func (w world) linear() [3][3]float64 {
	return [3][3]float64{{w[0], w[4], w[8]}, {w[1], w[5], w[9]}, {w[2], w[6], w[10]}}
}

func (w world) translation() cadcore.Vec3 { return cadcore.Vec3{X: w[12], Y: w[13], Z: w[14]} }

// rotation splits the linear part into a rotation and the scale along its columns, a mirror going to the last column's scale.
func (w world) rotation() (r [3][3]float64, s [3]float64) {
	m := w.linear()
	for j := range 3 {
		s[j] = math.Sqrt(m[0][j]*m[0][j] + m[1][j]*m[1][j] + m[2][j]*m[2][j])
	}
	if det3(m) < 0 {
		s[2] = -s[2]
	}
	for j := range 3 {
		for i := range 3 {
			if s[j] != 0 {
				r[i][j] = m[i][j] / s[j]
			}
		}
	}
	return r, s
}

// inverse returns the inverse of an affine w.
func (w world) inverse() (world, bool) {
	m := w.linear()
	d := det3(m)
	if d == 0 {
		return world{}, false
	}
	var inv [3][3]float64
	for i := range 3 {
		for j := range 3 {
			a, b := (j+1)%3, (j+2)%3
			c, e := (i+1)%3, (i+2)%3
			inv[i][j] = (m[a][c]*m[b][e] - m[a][e]*m[b][c]) / d
		}
	}
	t := mulVec(inv, w.translation()).Scale(-1)
	return world{inv[0][0], inv[1][0], inv[2][0], 0, inv[0][1], inv[1][1], inv[2][1], 0, inv[0][2], inv[1][2], inv[2][2], 0, t.X, t.Y, t.Z, 1}, true
}

func nodeWorld(n gltf.Node) world {
	var w world
	for i, v := range n.WorldMatrix {
		w[i] = float64(v)
	}
	if w == (world{}) {
		return world{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	}
	return w
}

// part is the triangles of one primitive in world space and their density.
type part struct {
	tris    [][3]cadcore.Vec3
	density float64
	surface string
	tagged  bool
}

// Analyze computes the bodies, joints and static colliders of doc under opts.
func Analyze(doc *gltf.Document, opts Options) (*Analysis, error) {
	if opts.Density < 0 || !finite(opts.Density) {
		return nil, fmt.Errorf("physprop: density must be > 0, got %v", opts.Density)
	}
	if bo := opts.Buoyancy; bo != nil && (bo.FluidDensity < 0 || !finite(bo.FluidDensity) || bo.Pontoons < 0 || bo.Pontoons > MaxPontoons) {
		return nil, fmt.Errorf("physprop: fluid density must be > 0 and pontoons within 0 to %d, got %v and %d", MaxPontoons, bo.FluidDensity, bo.Pontoons)
	}
	density := opts.Density
	if density == 0 {
		density = DefaultDensity
	}
	surfaces := map[string]float64{}
	for _, s := range authorglb.BuiltinSurfaceTypes() {
		surfaces[s.Name] = s.Density
	}
	an := &Analysis{Bodies: []Body{}, Joints: []Joint{}, doc: doc}
	byName := map[string][]int{}
	for i, n := range doc.Nodes {
		byName[n.Name] = append(byName[n.Name], i)
	}
	match := func(glob string) []int {
		var out []int
		for i, n := range doc.Nodes {
			if ok, _ := path.Match(glob, n.Name); ok {
				out = append(out, i)
			}
		}
		return out
	}
	colliderOnly := make([]bool, len(doc.Nodes))
	for i, n := range doc.Nodes {
		if info, ok, err := gltf.ParseNodeCollider(n); err == nil && ok && !info.Draw {
			colliderOnly[i] = true
		}
	}
	draws := func(i int) bool { return doc.Nodes[i].Mesh >= 0 && !colliderOnly[i] }

	isBody := make([]bool, len(doc.Nodes))
	for _, g := range opts.Bodies {
		m := match(g)
		if len(m) == 0 {
			return nil, fmt.Errorf("physprop: -bodies %q matches no node", g)
		}
		for _, i := range m {
			isBody[i] = true
		}
	}
	type jointAt struct {
		spec JointSpec
		node int
	}
	var jointsAt []jointAt
	for _, s := range opts.Joints {
		m := match(s.Node)
		if len(m) == 0 {
			return nil, fmt.Errorf("physprop: joint node %q matches no node", s.Node)
		}
		for _, i := range m {
			jointsAt = append(jointsAt, jointAt{s, i})
			isBody[i] = true
		}
	}
	if len(opts.Bodies) == 0 && len(opts.Joints) == 0 {
		for i := range doc.Nodes {
			if !draws(i) {
				continue
			}
			top := true
			for p := doc.Nodes[i].Parent; p >= 0; p = doc.Nodes[p].Parent {
				if draws(p) {
					top = false
					break
				}
			}
			isBody[i] = top
		}
	}

	// gather collects the drawn triangles of node i and its descendants, stopping at other bodies, and the drawing and collision-only nodes it met.
	type gathered struct {
		parts            []part
		draws, colliders []int
	}
	var gather func(i int, root bool, g *gathered)
	gather = func(i int, root bool, g *gathered) {
		if !root && isBody[i] {
			return
		}
		n := doc.Nodes[i]
		if colliderOnly[i] {
			g.colliders = append(g.colliders, i)
		}
		if draws(i) && n.Mesh < len(doc.Meshes) {
			g.draws = append(g.draws, i)
			w := nodeWorld(n)
			flip := det3(w.linear()) < 0
			for _, pr := range doc.Meshes[n.Mesh].Primitives {
				if pr.Mode != gltf.ModeTriangles {
					an.Warnings = append(an.Warnings, fmt.Sprintf("node %s: a primitive of mode %d is not triangles and is left out", n.Name, pr.Mode))
					continue
				}
				pt := part{density: density, surface: "untagged"}
				if pr.Material >= 0 && pr.Material < len(doc.Materials) {
					if s := surfaceTag(doc.Materials[pr.Material].Extras); s != "" {
						if d, ok := surfaces[s]; ok {
							pt.density, pt.surface, pt.tagged = d, s, true
						} else {
							an.Warnings = append(an.Warnings, fmt.Sprintf("node %s: surface %q is not built in; its geometry takes %g kg/m³", n.Name, s, density))
						}
					}
				}
				pos := make([]cadcore.Vec3, len(pr.Positions))
				for k, p := range pr.Positions {
					pos[k] = w.point(cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)})
				}
				idx := pr.Indices
				if idx == nil {
					idx = make([]uint32, len(pos))
					for k := range idx {
						idx[k] = uint32(k)
					}
				}
				for k := 0; k+2 < len(idx); k += 3 {
					a, b, c := idx[k], idx[k+1], idx[k+2]
					if int(a) >= len(pos) || int(b) >= len(pos) || int(c) >= len(pos) {
						continue
					}
					if flip {
						b, c = c, b
					}
					pt.tris = append(pt.tris, [3]cadcore.Vec3{pos[a], pos[b], pos[c]})
				}
				if len(pt.tris) > 0 {
					g.parts = append(g.parts, pt)
				}
			}
		}
		for _, ch := range n.Children {
			gather(ch, false, g)
		}
	}

	bodyIndex := map[int]int{}
	for i := range doc.Nodes {
		if !isBody[i] {
			continue
		}
		n := doc.Nodes[i]
		if len(byName[n.Name]) > 1 {
			return nil, fmt.Errorf("physprop: %d nodes are named %q; a body's node needs a unique name for the engine files to find it", len(byName[n.Name]), n.Name)
		}
		var g gathered
		gather(i, true, &g)
		b, warn, err := bodyFrom(n, i, g.parts, opts.Masses)
		b.draws, b.colliders = g.draws, g.colliders
		if warn != "" {
			an.Warnings = append(an.Warnings, warn)
		}
		if err != nil {
			return nil, err
		}
		if opts.Buoyancy != nil {
			bu, warn, err := floatBody(b, nodeWorld(n), *opts.Buoyancy)
			if err != nil {
				return nil, err
			}
			if warn != "" {
				an.Warnings = append(an.Warnings, warn)
			}
			b.Buoyancy = bu
		}
		bodyIndex[i] = len(an.Bodies)
		an.Bodies = append(an.Bodies, b)
	}

	static := map[int]bool{}
	for _, ja := range jointsAt {
		j, err := resolveJoint(doc, ja.spec, ja.node, isBody, byName, an.Bodies[bodyIndex[ja.node]])
		if err != nil {
			return nil, err
		}
		if j.to >= 0 && !isBody[j.to] && !static[j.to] {
			static[j.to] = true
			an.Statics = append(an.Statics, Static{Node: doc.Nodes[j.to].Name, Index: j.to})
		}
		an.Joints = append(an.Joints, j)
	}
	names := map[string]bool{}
	for _, j := range an.Joints {
		if names[j.Name] {
			return nil, fmt.Errorf("physprop: two joints are named %q; name them apart", j.Name)
		}
		names[j.Name] = true
	}
	slices.SortFunc(an.Statics, func(a, b Static) int { return a.Index - b.Index })
	return an, nil
}

func surfaceTag(extras json.RawMessage) string {
	var e map[string]json.RawMessage
	if json.Unmarshal(extras, &e) != nil {
		return ""
	}
	var s string
	_ = json.Unmarshal(e[authorglb.SurfaceExtrasKey], &s)
	return s
}

// bodyFrom integrates a body's parts. Parts that each close a solid integrate with their own densities; parts that close one only together integrate at their area-weighted dominant density, and open geometry falls back to its convex hull, as kiln collision fits one.
func bodyFrom(n gltf.Node, index int, parts []part, masses []MassRule) (Body, string, error) {
	b := Body{Node: n.Name, Index: index, Source: "mesh", Surfaces: []string{}}
	w := nodeWorld(n)
	rot, _ := w.rotation()
	b.Position = r6v(w.translation())
	b.Rotation = r6q(matQuat(rot))
	if len(parts) == 0 {
		return b, "", fmt.Errorf("physprop: body %s draws no triangles", n.Name)
	}
	var all [][3]cadcore.Vec3
	var pts []cadcore.Vec3
	area := map[string]float64{}
	dens := map[string]float64{}
	for _, p := range parts {
		all = append(all, p.tris...)
		for _, t := range p.tris {
			pts = append(pts, t[0], t[1], t[2])
			area[p.surface] += t[1].Sub(t[0]).Cross(t[2].Sub(t[0])).Len() / 2
		}
		dens[p.surface] = p.density
		if !slices.Contains(b.Surfaces, p.surface) {
			b.Surfaces = append(b.Surfaces, p.surface)
		}
	}
	slices.Sort(b.Surfaces)
	b.Triangles = len(all)
	dominant := b.Surfaces[0]
	for _, s := range b.Surfaces {
		if area[s] > area[dominant] {
			dominant = s
		}
	}
	// ref keeps the integration near the body, at its bounding box centre.
	lo, hi := pts[0], pts[0]
	for _, p := range pts {
		lo = cadcore.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
		hi = cadcore.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
	}
	b.surface = dominant
	ref := lo.Add(hi).Scale(0.5)
	var mo moments
	var vol float64
	var warn string
	eachClosed := true
	for _, p := range parts {
		if !isClosed(p.tris) {
			eachClosed = false
			break
		}
	}
	integrate := func(tris [][3]cadcore.Vec3, d float64) {
		m, v := solidMoments(tris, d, ref)
		if v < 0 {
			// Inward winding: the same solid with every sign turned.
			m.m, v = -m.m, -v
			for i := range m.first {
				m.first[i] = -m.first[i]
			}
			for i := range m.second {
				m.second[i] = -m.second[i]
			}
			warn = fmt.Sprintf("body %s: its triangles wind inward; integrated as the solid they enclose", n.Name)
		}
		mo.add(m)
		vol += v
	}
	switch {
	case eachClosed:
		for _, p := range parts {
			integrate(p.tris, p.density)
		}
		b.solid = all
	case isClosed(all):
		integrate(all, dens[dominant])
		b.solid = all
	default:
		h, err := collision.HullShape(pts)
		if err != nil {
			return b, "", fmt.Errorf("physprop: body %s is open and flat, with no volume for a mass: %w", n.Name, err)
		}
		hull := make([][3]cadcore.Vec3, len(h.Tris))
		for i, t := range h.Tris {
			hull[i] = [3]cadcore.Vec3{h.Verts[t[0]], h.Verts[t[1]], h.Verts[t[2]]}
		}
		b.Source = "hull"
		integrate(hull, dens[dominant])
		b.solid = hull
		warn = fmt.Sprintf("body %s: its triangles do not close a solid; mass and inertia come from their convex hull at %s's %g kg/m³", n.Name, dominant, dens[dominant])
	}
	if vol <= 0 || mo.m <= 0 {
		return b, warn, fmt.Errorf("physprop: body %s encloses no volume", n.Name)
	}
	for _, r := range masses {
		if ok, _ := path.Match(r.Glob, n.Name); ok {
			k := r.Mass / mo.m
			mo.m *= k
			for i := range mo.first {
				mo.first[i] *= k
			}
			for i := range mo.second {
				mo.second[i] *= k
			}
			break
		}
	}
	b.Mass, b.Volume, b.Density = r9(mo.m), r9(vol), r9(mo.m/vol)
	com, inertia := mo.central()
	inv, ok := w.inverse()
	if !ok {
		return b, warn, fmt.Errorf("physprop: body %s has a degenerate transform", n.Name)
	}
	b.WorldCenterOfMass = r9v(com)
	b.CenterOfMass = r9v(inv.point(com))
	local := mulMat(mulMat(transpose(rot), inertia), rot)
	d, axes := principal(local)
	b.InertiaDiagonal = [3]float64{r9(d[0]), r9(d[1]), r9(d[2])}
	b.InertiaOrientation = r9q(matQuat(axes))
	b.WorldInertiaOrientation = r9q(matQuat(mulMat(rot, axes)))
	if h, err := collision.HullShape(pts); err == nil {
		b.hull = h.Verts
	}
	return b, warn, nil
}

// resolveJoint places spec's joint on node i, whose body is b.
func resolveJoint(doc *gltf.Document, spec JointSpec, i int, isBody []bool, byName map[string][]int, b Body) (Joint, error) {
	n := doc.Nodes[i]
	j := Joint{Name: spec.Name, Type: spec.Type, Node: n.Name, node: i, to: -1, Limits: spec.Limits, Motor: spec.Motor, Spring: spec.Spring, Break: spec.Break}
	if j.Name == "" {
		j.Name = n.Name + "_" + spec.Type
	} else if strings.ContainsAny(j.Name, "*?[") {
		return j, fmt.Errorf("physprop: joint name %q is not a glob", j.Name)
	}
	if spec.To != "" {
		ids := byName[spec.To]
		if len(ids) != 1 {
			return j, fmt.Errorf("physprop: joint %s: to %q names %d nodes, want exactly one", j.Name, spec.To, len(ids))
		}
		if ids[0] == i {
			return j, fmt.Errorf("physprop: joint %s joins %s to itself", j.Name, n.Name)
		}
		j.to, j.To = ids[0], spec.To
	}
	w := nodeWorld(n)
	rot, _ := w.rotation()
	j.Pivot = r6v(w.translation())
	switch {
	case spec.Axis.Auto:
		frame := [3]cadcore.Vec3{{X: rot[0][0], Y: rot[1][0], Z: rot[2][0]}, {X: rot[0][1], Y: rot[1][1], Z: rot[2][1]}, {X: rot[0][2], Y: rot[1][2], Z: rot[2][2]}}
		pts := b.hull
		if len(pts) == 0 {
			return j, fmt.Errorf("physprop: joint %s: %s has no hull to find a hinge edge on", j.Name, n.Name)
		}
		com := cadcore.Vec3{X: b.WorldCenterOfMass[0], Y: b.WorldCenterOfMass[1], Z: b.WorldCenterOfMass[2]}
		axis, pivot, kind, conf := autoHinge(frame, pts, com)
		j.Axis, j.Pivot, j.AxisFrom, j.Confidence = r6v(axis), r6v(pivot), "auto:"+kind, conf
	case spec.Axis.V != nil:
		a := cadcore.Vec3{X: spec.Axis.V[0], Y: spec.Axis.V[1], Z: spec.Axis.V[2]}.Norm()
		j.Axis, j.AxisFrom = r6v(a), "given"
	case spec.Type == Hinge:
		j.Axis, j.AxisFrom = [3]float64{0, 1, 0}, "default"
	case spec.Type == Slider:
		j.Axis, j.AxisFrom = [3]float64{0, 0, 1}, "default"
	default:
		j.Axis, j.AxisFrom = [3]float64{1, 0, 0}, "default"
	}
	if spec.Pivot != nil {
		j.Pivot = *spec.Pivot
	}
	return j, nil
}

// jointFrame returns a right-handed rotation whose X axis is a, its Y as near world up as a allows (+Z when a runs within about 25 degrees of up).
func jointFrame(a cadcore.Vec3) [3][3]float64 {
	x := a.Norm()
	ref := cadcore.Vec3{Y: 1}
	if math.Abs(x.Y) > 0.9 {
		ref = cadcore.Vec3{Z: 1}
	}
	y := ref.Sub(x.Scale(ref.Dot(x))).Norm()
	z := x.Cross(y)
	return [3][3]float64{{x.X, y.X, z.X}, {x.Y, y.Y, z.Y}, {x.Z, y.Z, z.Z}}
}

func round(v float64, k float64) float64 {
	r := math.Round(v*k) / k
	if r == 0 {
		return 0
	}
	return r
}

func r6(v float64) float64 { return round(v, 1e6) }

// r9 keeps twelve significant digits of a mass or moment, so light parts keep their precision.
func r9(v float64) float64 {
	if v == 0 || !finite(v) {
		return v
	}
	k := math.Pow(10, 11-math.Floor(math.Log10(math.Abs(v))))
	return math.Round(v*k) / k
}

func r6v(v cadcore.Vec3) [3]float64 { return [3]float64{r6(v.X), r6(v.Y), r6(v.Z)} }

// r9v keeps a position to the nanometre.
func r9v(v cadcore.Vec3) [3]float64 {
	return [3]float64{round(v.X, 1e9), round(v.Y, 1e9), round(v.Z, 1e9)}
}

func r6q(q [4]float64) [4]float64 { return [4]float64{r6(q[0]), r6(q[1]), r6(q[2]), r6(q[3])} }

func r9q(q [4]float64) [4]float64 {
	return [4]float64{round(q[0], 1e9), round(q[1], 1e9), round(q[2], 1e9), round(q[3], 1e9)}
}
