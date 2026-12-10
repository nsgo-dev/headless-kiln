package cli

import (
	"errors"
	"fmt"
	"image/color"
	"io"
	"math"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/collision"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

const collisionUsage = "add game collision to the .glb as collision-only nodes NSGo Game's glTF loader reads: `shape` hull (one convex hull), box (an oriented box), capsule, or decompose[:N] (an approximate convex decomposition into at most N hulls, default 32, at most 64); every hull keeps at most 256 corners"

// colliderSuffix is the glTF node-name suffix by which NSGo Game's gltf.ParseNodeCollider knows a collision-only node of each shape.
var colliderSuffix = map[collision.Kind]string{
	collision.Box:     "-boxcolonly",
	collision.Capsule: "-capsulecolonly",
	collision.Convex:  "-convcolonly",
}

// colliderInfo is one collider of a collision report.
type colliderInfo struct {
	Name  string `json:"name"`
	Shape string `json:"shape"`
	// Vertices is a hull's number of corners.
	Vertices int `json:"vertices,omitempty"`
	// Volume is the collider's sampled volume; Inside the fraction of it inside the visual mesh; Overshoot how far it reaches past the mesh's surface.
	Volume    float64 `json:"volume"`
	Inside    float64 `json:"inside"`
	Overshoot float64 `json:"overshoot"`
}

// collisionReport compares a model's colliders with its visual mesh, sampled on voxels of edge Voxel.
type collisionReport struct {
	Mode      string         `json:"mode,omitempty"`
	Colliders []colliderInfo `json:"colliders"`
	// MeshVolume is the visual mesh's volume; Coverage the fraction of it inside some collider; ExcessVolume the volume inside some collider and outside the mesh.
	MeshVolume   float64 `json:"meshVolume"`
	Coverage     float64 `json:"coverage"`
	ExcessVolume float64 `json:"excessVolume"`
	Overshoot    float64 `json:"overshoot"`
	Voxel        float64 `json:"voxel"`
	// Tolerance is how far kiln check lets a collider reach past the mesh before it warns.
	Tolerance float64 `json:"tolerance,omitempty"`
}

// namedShape is a collider with the glTF node name it has or will have.
type namedShape struct {
	object, name string
	trigger      bool
	shape        collision.Shape
}

// visualTriangles returns the triangles every visible drawable of sc draws, in world space.
func visualTriangles(sc *scene.Scene) [][3]cad.Vec3 {
	var out [][3]cad.Vec3
	for _, m := range scene.WorldMeshes(sc) {
		for _, t := range m.Tris {
			var tri [3]cad.Vec3
			for e, i := range t {
				v := m.Verts[i]
				tri[e] = cad.Vec3{X: v[0], Y: v[1], Z: v[2]}
			}
			out = append(out, tri)
		}
	}
	return out
}

// collisionOutput is the colliders -collision fitted to a model, ready to add to its .glb.
type collisionOutput struct {
	shapes []namedShape
	report collisionReport
}

// fitCollision fits mode's colliders to what sc draws, naming them after base.
func fitCollision(sc *scene.Scene, mode collision.Mode, base string) (*collisionOutput, error) {
	tris := visualTriangles(sc)
	shapes, err := collision.Fit(tris, mode)
	if errors.Is(err, collision.ErrNoVolume) {
		return nil, fmt.Errorf("-collision %s: the model's triangles span no volume", mode)
	}
	if err != nil {
		return nil, err
	}
	out := &collisionOutput{}
	for i, s := range shapes {
		name := base + colliderSuffix[s.Kind]
		if len(shapes) > 1 {
			// The ".NNN" duplicate numbering keeps the suffix readable to gltf.ParseNodeCollider and gives every piece the same tag.
			name = fmt.Sprintf("%s.%03d", name, i)
		}
		out.shapes = append(out.shapes, namedShape{name: name, shape: s})
	}
	out.report = measureColliders(tris, out.shapes)
	out.report.Mode = mode.String()
	return out, nil
}

// apply adds the colliders to glb as collision-only root nodes.
func (c *collisionOutput) apply(glb []byte) ([]byte, error) {
	nodes := make([]scene.GLBColliderNode, 0, len(c.shapes))
	for _, ns := range c.shapes {
		s := ns.shape
		verts, tris := s.LocalMesh()
		n := scene.GLBColliderNode{Name: ns.name, Rotation: s.Rotation()}
		if s.Kind != collision.Convex {
			n.Translation = [3]float64{s.Center.X, s.Center.Y, s.Center.Z}
		}
		for _, v := range verts {
			n.Positions = append(n.Positions, [3]float32{float32(v.X), float32(v.Y), float32(v.Z)})
		}
		for _, t := range tris {
			n.Indices = append(n.Indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
		}
		nodes = append(nodes, n)
	}
	return scene.AppendGLBColliders(glb, nodes)
}

// summary is the text line kiln mesh and kiln cad print for the colliders.
func (c *collisionOutput) summary(w io.Writer) {
	r := c.report
	fmt.Fprintf(w, "collision %s: %d collider(s), cover %.1f%% of the mesh, %.4g m^3 outside it\n", r.Mode, len(r.Colliders), 100*r.Coverage, r.ExcessVolume)
}

// measureColliders samples how shapes cover tris.
func measureColliders(tris [][3]cad.Vec3, shapes []namedShape) collisionReport {
	ss := make([]collision.Shape, len(shapes))
	for i, s := range shapes {
		ss[i] = s.shape
	}
	cov := collision.Measure(tris, ss, collision.MeasureResolution)
	r := collisionReport{
		MeshVolume:   sig6(cov.MeshVolume),
		Coverage:     math.Round(cov.Covered*1e4) / 1e4,
		ExcessVolume: sig6(cov.Excess),
		Overshoot:    r6(cov.Overshoot),
		Voxel:        r6(cov.Voxel),
		Colliders:    make([]colliderInfo, len(shapes)),
	}
	for i, s := range shapes {
		ci := colliderInfo{Name: s.name, Shape: string(s.shape.Kind), Volume: sig6(cov.Shapes[i].Volume), Inside: math.Round(cov.Shapes[i].Inside*1e4) / 1e4, Overshoot: r6(cov.Shapes[i].Overshoot)}
		if s.shape.Kind == collision.Convex {
			ci.Vertices = len(s.shape.Verts)
		}
		r.Colliders[i] = ci
	}
	return r
}

// modelColliderShapes returns the colliders NSGo Game builds from the collision nodes of sc's models, shaped by the rules of physics3d.BuildGLTFColliders: a box, sphere or capsule fitted to the node mesh's bounds in the node's frame, a convex hull of the mesh, or the mesh itself.
func modelColliderShapes(sc *scene.Scene) []namedShape {
	var out []namedShape
	for _, c := range sc.Colliders() {
		ns := namedShape{object: c.Object, name: c.Node, trigger: c.Trigger}
		var pts []cad.Vec3
		for _, t := range c.Tris {
			for _, v := range t {
				pts = append(pts, cad.Vec3{X: v[0], Y: v[1], Z: v[2]})
			}
		}
		switch c.Kind {
		case gltf.ColliderBox, gltf.ColliderSphere, gltf.ColliderCapsule:
			if c.LocalBounds.Empty() {
				continue
			}
			ns.shape = boundsCollider(c.Kind, c.World, c.LocalBounds)
		case gltf.ColliderConvex:
			s, err := collision.HullShape(pts)
			if err != nil {
				continue
			}
			ns.shape = s
		default:
			if len(pts) == 0 {
				continue
			}
			s := collision.Shape{Kind: collision.Trimesh, Verts: pts}
			for i := 0; i+2 < len(pts); i += 3 {
				s.Tris = append(s.Tris, [3]int{i, i + 1, i + 2})
			}
			ns.shape = s
		}
		out = append(out, ns)
	}
	return out
}

// boundsCollider fits a box, sphere or capsule to the local bounds lb of a node with world matrix w, as physics3d.BuildGLTFColliders does: a capsule runs along the longest scaled local axis, preferring Y on ties.
func boundsCollider(kind gltf.ColliderKind, w math3d.Mat4, lb math3d.AABB) collision.Shape {
	col := func(i int) cad.Vec3 { return cad.Vec3{X: float64(w[4*i]), Y: float64(w[4*i+1]), Z: float64(w[4*i+2])} }
	axes := [3]cad.Vec3{col(0).Norm(), col(1).Norm(), col(2).Norm()}
	scale := [3]float64{col(0).Len(), col(1).Len(), col(2).Len()}
	lc, lh := lb.Center(), lb.HalfExtents()
	wc := w.TransformPoint(lc)
	center := cad.Vec3{X: float64(wc.X), Y: float64(wc.Y), Z: float64(wc.Z)}
	half := [3]float64{float64(lh.X) * scale[0], float64(lh.Y) * scale[1], float64(lh.Z) * scale[2]}
	switch kind {
	case gltf.ColliderSphere:
		r := float64(max(lh.X, lh.Y, lh.Z)) * max(scale[0], scale[1], scale[2])
		return collision.Shape{Kind: collision.Sphere, Center: center, Axes: axes, Radius: r}
	case gltf.ColliderCapsule:
		long := 1
		if half[0] > half[1] && half[0] >= half[2] {
			long = 0
		} else if half[2] > half[1] && half[2] > half[0] {
			long = 2
		}
		u, v := (long+1)%3, (long+2)%3
		r := max(half[u], half[v])
		return collision.Shape{Kind: collision.Capsule, Center: center, Axes: [3]cad.Vec3{axes[u], axes[long], axes[v]}, Radius: r, HalfHeight: max(0, half[long]-r)}
	}
	return collision.Shape{Kind: collision.Box, Center: center, Axes: axes, Half: cad.Vec3{X: half[0], Y: half[1], Z: half[2]}}
}

// Overlay colours: green for solid colliders and amber for triggers, each darker where the model hides it.
var (
	colliderColor       = color.RGBA{R: 64, G: 230, B: 120, A: 255}
	colliderHiddenColor = color.RGBA{R: 30, G: 110, B: 60, A: 255}
	triggerColor        = color.RGBA{R: 255, G: 185, B: 45, A: 255}
	triggerHiddenColor  = color.RGBA{R: 130, G: 92, B: 20, A: 255}
)

// colliderSegments returns the wireframes of the colliders of sc's models for render -colliders.
func colliderSegments(sc *scene.Scene) []render.Segment {
	var out []render.Segment
	for _, ns := range modelColliderShapes(sc) {
		col, hid := colliderColor, colliderHiddenColor
		if ns.trigger {
			col, hid = triggerColor, triggerHiddenColor
		}
		for _, e := range ns.shape.Edges() {
			out = append(out, render.Segment{
				A:     math3d.Vec3{X: float32(e[0].X), Y: float32(e[0].Y), Z: float32(e[0].Z)},
				B:     math3d.Vec3{X: float32(e[1].X), Y: float32(e[1].Y), Z: float32(e[1].Z)},
				Color: col, Hidden: hid,
			})
		}
	}
	return out
}

// colliderCoverageMin is the fraction of the visual mesh's volume below which kiln check warns that the colliders leave the mesh uncovered.
const colliderCoverageMin = 0.95

// defaultColliderTolerance is the fraction of the model's longest side a collider may reach past its mesh before kiln check warns, when -collider-tolerance is 0.
const defaultColliderTolerance = 0.05

// colliderFindings checks the collision nodes of sc's models against what sc draws: a collider that misses the mesh is an error, one that reaches past it by more than tol metres (0 for defaultColliderTolerance of the model's size) and colliders that leave much of it uncovered are warnings. It returns nil when the models have no collision nodes.
func colliderFindings(file string, sc *scene.Scene, tol float64) ([]diag.Diagnostic, *collisionReport) {
	shapes := modelColliderShapes(sc)
	if len(shapes) == 0 {
		return nil, nil
	}
	tris := visualTriangles(sc)
	r := measureColliders(tris, shapes)
	if tol <= 0 {
		bb := cad.EmptyBBox()
		for _, t := range tris {
			for _, v := range t {
				bb.Expand(v)
			}
		}
		if !bb.IsEmpty() {
			e := bb.Max.Sub(bb.Min)
			tol = defaultColliderTolerance * max(e.X, e.Y, e.Z)
		}
	}
	r.Tolerance = r6(tol)
	if r.MeshVolume == 0 {
		// A mesh that encloses nothing gives no inside to compare against.
		return nil, &r
	}
	var ds []diag.Diagnostic
	for i, c := range r.Colliders {
		ns := shapes[i]
		switch {
		case c.Inside == 0:
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeColliderMissesMesh, Stage: diag.StageScene, File: file, Object: ns.object,
				Message: fmt.Sprintf("collider %s (%s) lies entirely outside the visual mesh", c.Name, c.Shape),
				Fix:     "move the collision node onto the mesh, or refit the colliders with kiln mesh -collision",
			})
		case c.Overshoot > tol:
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeColliderOvershoots, Stage: diag.StageScene, File: file, Object: ns.object,
				Message: fmt.Sprintf("collider %s (%s) reaches %.3g m past the visual mesh, more than the %.3g m tolerance, and %.0f%% of it is outside the mesh", c.Name, c.Shape, c.Overshoot, tol, 100*(1-c.Inside)),
				Fix:     "fit a tighter collider with kiln mesh -collision hull or decompose, or raise -collider-tolerance",
			})
		}
	}
	if r.Coverage < colliderCoverageMin {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeColliderCoverageLow, Stage: diag.StageScene, File: file,
			Message: fmt.Sprintf("the colliders cover %.1f%% of the visual mesh's volume", 100*r.Coverage),
			Fix:     "add colliders for the uncovered parts, or refit them with kiln mesh -collision decompose",
		})
	}
	return ds, &r
}

// writeCollisionSummary writes the text form of kiln check's collision report.
func writeCollisionSummary(w io.Writer, r *collisionReport) {
	if r == nil {
		return
	}
	fmt.Fprintf(w, "collision: %d collider(s) cover %.1f%% of the mesh's %.4g m^3, %.4g m^3 outside it, reaching up to %.3g m past it\n", len(r.Colliders), 100*r.Coverage, r.MeshVolume, r.ExcessVolume, r.Overshoot)
}

// parseCollisionFlag parses a -collision value, nil when it is empty.
func parseCollisionFlag(s string) (*collision.Mode, error) {
	if s == "" {
		return nil, nil
	}
	m, err := collision.ParseMode(s)
	if err != nil {
		return nil, usagef("-collision: %v", err)
	}
	return &m, nil
}
