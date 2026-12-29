package clispatial

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// rigidPlatform carries points from the rest scene into the posed scene. Rest scale is already present in the support triangles.
type rigidPlatform struct {
	node *scene3d.Node
	rest math3d.Transform
	mesh sceneworldmesh.WorldMesh
}

func NewPlatform(sc *sceneclothedit1.Scene, mesh sceneworldmesh.WorldMesh) (rigidPlatform, error) {
	node := sc.Built.Objects[mesh.Object]
	if node == nil {
		return rigidPlatform{}, fmt.Errorf("platform %q needs a scene object", mesh.Object)
	}
	return rigidPlatform{node: node, rest: node.WorldTransform(), mesh: mesh}, nil
}

func (p rigidPlatform) Sampler(sc *sceneclothedit1.Scene, c *animimport.Clip) func(float64) (math3d.Transform, error) {
	return func(seconds float64) (math3d.Transform, error) {
		t := time.Duration(math.Round(seconds * float64(time.Second)))
		if t > c.Length()+time.Microsecond {
			return math3d.Transform{}, fmt.Errorf("-platform-anim is shorter than the gait at %s", t)
		}
		c.Pose(min(t, c.Length()))
		delta, err := p.delta(sceneclothedit3.ObjectWorldMesh(sc, p.mesh.Object))
		if err != nil {
			return delta, fmt.Errorf("-platform-anim at %s: %w", t, err)
		}
		return delta, nil
	}
}

func (p rigidPlatform) delta(current sceneworldmesh.WorldMesh) (math3d.Transform, error) {
	now := p.node.WorldTransform()
	delta := math3d.TransformIdentity()
	delta.Rot = now.Rot.Mul(p.rest.Rot.Inverse()).Norm()
	delta.Pos = now.Pos.Sub(delta.Rot.RotateVec3(p.rest.Pos))
	if !now.Scale.ApproxEqual(p.rest.Scale, 1e-5) || len(current.Verts) != len(p.mesh.Verts) || !slices.Equal(current.Tris, p.mesh.Tris) {
		return delta, fmt.Errorf("platform %q must remain visible and rigid", p.mesh.Object)
	}
	// A constant object scale alone does not rule out skin deformation or shear inherited from a parent.
	for i, v := range p.mesh.Verts {
		at := delta.TransformPoint(platformPoint(v))
		if !at.ApproxEqual(platformPoint(current.Verts[i]), 1e-4) {
			return delta, fmt.Errorf("platform %q must remain rigid (vertex %d)", p.mesh.Object, i)
		}
	}
	return delta, nil
}

func platformPoint(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}
