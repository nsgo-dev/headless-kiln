package cli

import (
	"errors"
	"fmt"
	"image/color"
	"io"

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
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

type colliderInfo = author.ColliderInfo
type collisionReport = author.CollisionReport
type namedShape = author.NamedShape

func visualTriangles(sc *scene.Scene) [][3]cad.Vec3 {
	return author.VisualTriangles(sc)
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
		out.shapes = append(out.shapes, namedShape{Name: name, Shape: s})
	}
	out.report = measureColliders(tris, out.shapes)
	out.report.Mode = mode.String()
	return out, nil
}

// apply adds the colliders to glb as collision-only root nodes.
func (c *collisionOutput) apply(glb []byte) ([]byte, error) {
	nodes := make([]scene.GLBColliderNode, 0, len(c.shapes))
	for _, ns := range c.shapes {
		s := ns.Shape
		verts, tris := s.LocalMesh()
		n := scene.GLBColliderNode{Name: ns.Name, Rotation: s.Rotation()}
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

func measureColliders(tris [][3]cad.Vec3, shapes []namedShape) collisionReport {
	return author.MeasureColliders(tris, shapes)
}

func modelColliderShapes(sc *scene.Scene) []namedShape {
	return author.ModelColliderShapes(sc)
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
		if ns.Trigger {
			col, hid = triggerColor, triggerHiddenColor
		}
		for _, e := range ns.Shape.Edges() {
			out = append(out, render.Segment{
				A:     math3d.Vec3{X: float32(e[0].X), Y: float32(e[0].Y), Z: float32(e[0].Z)},
				B:     math3d.Vec3{X: float32(e[1].X), Y: float32(e[1].Y), Z: float32(e[1].Z)},
				Color: col, Hidden: hid,
			})
		}
	}
	return out
}

func colliderFindings(file string, sc *scene.Scene, tol float64) ([]diag.Diagnostic, *collisionReport) {
	return author.ColliderFindings(file, sc, tol)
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
