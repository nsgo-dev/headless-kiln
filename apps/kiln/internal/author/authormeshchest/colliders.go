package authormeshchest

import (
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// ColliderCoverageMin is the fraction of visual mesh volume below which check warns.
	ColliderCoverageMin = 0.95
	// DefaultColliderTolerance is the fraction of longest side a collider may reach past the mesh.
	DefaultColliderTolerance = 0.05
)

// ColliderInfo is one collider of a CollisionReport.
type ColliderInfo struct {
	Name      string  `json:"name"`
	Shape     string  `json:"shape"`
	Vertices  int     `json:"vertices,omitempty"`
	Volume    float64 `json:"volume"`
	Inside    float64 `json:"inside"`
	Overshoot float64 `json:"overshoot"`
}

// CollisionReport compares a model's colliders with its visual mesh.
type CollisionReport struct {
	Mode         string         `json:"mode,omitempty"`
	Colliders    []ColliderInfo `json:"colliders"`
	MeshVolume   float64        `json:"meshVolume"`
	Coverage     float64        `json:"coverage"`
	ExcessVolume float64        `json:"excessVolume"`
	Overshoot    float64        `json:"overshoot"`
	Voxel        float64        `json:"voxel"`
	Tolerance    float64        `json:"tolerance,omitempty"`
	// SkippedBones are the bones -collision bones fitted no collider to, since the vertices they dominate span no volume.
	SkippedBones []string `json:"skippedBones,omitempty"`
}

// NamedShape is a collider with its object and glTF node name.
type NamedShape struct {
	Object, Name string
	Trigger      bool
	Shape        collision.Shape
}

// VisualTriangles returns the triangles every visible drawable of sc draws, in world space.
func VisualTriangles(sc *sceneclothedit1.Scene) [][3]cadcore.Vec3 {
	var out [][3]cadcore.Vec3
	for _, m := range sceneclothedit3.WorldMeshes(sc) {
		for _, t := range m.Tris {
			var tri [3]cadcore.Vec3
			for e, i := range t {
				v := m.Verts[i]
				tri[e] = cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]}
			}
			out = append(out, tri)
		}
	}
	return out
}

// MeasureColliders samples how shapes cover tris.
func MeasureColliders(tris [][3]cadcore.Vec3, shapes []NamedShape) CollisionReport {
	ss := make([]collision.Shape, len(shapes))
	for i, s := range shapes {
		ss[i] = s.Shape
	}
	cov := collision.Measure(tris, ss, collision.MeasureResolution)
	r := CollisionReport{
		MeshVolume:   Sig6(cov.MeshVolume),
		Coverage:     math.Round(cov.Covered*1e4) / 1e4,
		ExcessVolume: Sig6(cov.Excess),
		Overshoot:    R6(cov.Overshoot),
		Voxel:        R6(cov.Voxel),
		Colliders:    make([]ColliderInfo, len(shapes)),
	}
	for i, s := range shapes {
		ci := ColliderInfo{
			Name:      s.Name,
			Shape:     string(s.Shape.Kind),
			Volume:    Sig6(cov.Shapes[i].Volume),
			Inside:    math.Round(cov.Shapes[i].Inside*1e4) / 1e4,
			Overshoot: R6(cov.Shapes[i].Overshoot),
		}
		if s.Shape.Kind == collision.Convex {
			ci.Vertices = len(s.Shape.Verts)
		}
		r.Colliders[i] = ci
	}
	return r
}

// ModelColliderShapes returns the colliders NSGo Game builds from the collision nodes of sc's models.
func ModelColliderShapes(sc *sceneclothedit1.Scene) []NamedShape {
	var out []NamedShape
	for _, c := range sc.Colliders() {
		ns := NamedShape{Object: c.Object, Name: c.Node, Trigger: c.Trigger}
		var pts []cadcore.Vec3
		for _, t := range c.Tris {
			for _, v := range t {
				pts = append(pts, cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
			}
		}
		switch c.Kind {
		case gltf.ColliderBox, gltf.ColliderSphere, gltf.ColliderCapsule:
			if c.LocalBounds.Empty() {
				continue
			}
			ns.Shape = boundsCollider(c.Kind, c.World, c.LocalBounds)
		case gltf.ColliderConvex:
			s, err := collision.HullShape(pts)
			if err != nil {
				continue
			}
			ns.Shape = s
		default:
			if len(pts) == 0 {
				continue
			}
			s := collision.Shape{Kind: collision.Trimesh, Verts: pts}
			for i := 0; i+2 < len(pts); i += 3 {
				s.Tris = append(s.Tris, [3]int{i, i + 1, i + 2})
			}
			ns.Shape = s
		}
		out = append(out, ns)
	}
	return out
}

func boundsCollider(kind gltf.ColliderKind, w math3d.Mat4, lb math3d.AABB) collision.Shape {
	col := func(i int) cadcore.Vec3 {
		return cadcore.Vec3{X: float64(w[4*i]), Y: float64(w[4*i+1]), Z: float64(w[4*i+2])}
	}
	axes := [3]cadcore.Vec3{col(0).Norm(), col(1).Norm(), col(2).Norm()}
	scale := [3]float64{col(0).Len(), col(1).Len(), col(2).Len()}
	lc, lh := lb.Center(), lb.HalfExtents()
	wc := w.TransformPoint(lc)
	center := cadcore.Vec3{X: float64(wc.X), Y: float64(wc.Y), Z: float64(wc.Z)}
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
		return collision.Shape{Kind: collision.Capsule, Center: center, Axes: [3]cadcore.Vec3{axes[u], axes[long], axes[v]}, Radius: r, HalfHeight: max(0, half[long]-r)}
	}
	return collision.Shape{Kind: collision.Box, Center: center, Axes: axes, Half: cadcore.Vec3{X: half[0], Y: half[1], Z: half[2]}}
}

// ColliderFindings checks the collision nodes of sc's models against what sc draws.
func ColliderFindings(file string, sc *sceneclothedit1.Scene, tol float64) ([]diag.Diagnostic, *CollisionReport) {
	shapes := ModelColliderShapes(sc)
	if len(shapes) == 0 {
		return nil, nil
	}
	tris := VisualTriangles(sc)
	r := MeasureColliders(tris, shapes)
	if tol <= 0 {
		bb := cadcore.EmptyBBox()
		for _, t := range tris {
			for _, v := range t {
				bb.Expand(v)
			}
		}
		if !bb.IsEmpty() {
			e := bb.Max.Sub(bb.Min)
			tol = DefaultColliderTolerance * max(e.X, e.Y, e.Z)
		}
	}
	r.Tolerance = R6(tol)
	if r.MeshVolume == 0 {
		return nil, &r
	}
	var ds []diag.Diagnostic
	for i, c := range r.Colliders {
		ns := shapes[i]
		switch {
		case c.Inside == 0:
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeColliderMissesMesh, Stage: diag.StageScene, File: file, Object: ns.Object,
				Message: fmt.Sprintf("collider %s (%s) lies entirely outside the visual mesh", c.Name, c.Shape),
				Fix:     "move the collision node onto the mesh, or refit the colliders with kiln mesh -collision",
			})
		case c.Overshoot > tol:
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeColliderOvershoots, Stage: diag.StageScene, File: file, Object: ns.Object,
				Message: fmt.Sprintf("collider %s (%s) reaches %.3g m past the visual mesh, more than the %.3g m tolerance, and %.0f%% of it is outside the mesh", c.Name, c.Shape, c.Overshoot, tol, 100*(1-c.Inside)),
				Fix:     "fit a tighter collider with kiln mesh -collision hull or decompose, or raise -collider-tolerance",
			})
		}
	}
	if r.Coverage < ColliderCoverageMin {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeColliderCoverageLow, Stage: diag.StageScene, File: file,
			Message: fmt.Sprintf("the colliders cover %.1f%% of the visual mesh's volume", 100*r.Coverage),
			Fix:     "add colliders for the uncovered parts, or refit them with kiln mesh -collision decompose",
		})
	}
	return ds, &r
}

func R6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func Sig6(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	if r == 0 {
		return 0
	}
	return r
}

func v6(v cadcore.Vec3) scenecore2.Vec { return scenecore2.Vec{R6(v.X), R6(v.Y), R6(v.Z)} }
