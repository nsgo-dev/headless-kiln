package scenecore6

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecamsolve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// ReferenceDoc is a *.reference.yaml file: orthographic reference images, each with the scale and anchor that place it in the model's space.
type ReferenceDoc struct {
	Version int                        `yaml:"version"`
	Views   []scenecore5.ReferenceView `yaml:"views"`
}

// ReferenceCamera is the orthographic camera that shows a w x h reference rectangle of the named view: one pixel is mpp metres, and the model point point projects to anchorPx, in rectangle pixels from its top-left corner. Nothing is fitted to the model, so a model 10% too tall shows 10% too tall; bounds only places the camera in front of the model along the view axis, with its near and far planes around it. The image's right and up are the camera's Right and Up: front +x/+y, back -x/+y, right -z/+y, left +z/+y, top +x/-z, bottom +x/+z.
func ReferenceCamera(view string, w, h int, mpp float64, anchorPx [2]float64, point math3d.Vec3, bounds math3d.AABB) (*scene3d.Camera, error) {
	dir, up, ortho, err := scenecore5.ViewBasis(view)
	if err != nil {
		return nil, err
	}
	if !ortho {
		return nil, fmt.Errorf("view %s is not orthographic", view)
	}
	if w <= 0 || h <= 0 || !(mpp > 0) {
		return nil, fmt.Errorf("reference camera needs a positive size and scale, got %dx%d at %v m per pixel", w, h, mpp)
	}
	// The basis LookAt gives a camera on dir looking back at the origin.
	basis := scene3d.NewOrthographicCamera(dir, 1, 1, 0.05, 10)
	basis.LookAt(math3d.Vec3{}, up)
	right, camUp := basis.Right(), basis.Up()
	c := scenecore3.Vec3Add(scenecore3.V64(point), scenecore3.Vec3Scale(scenecore3.V64(right), (float64(w)/2-anchorPx[0])*mpp))
	c = scenecore3.Vec3Add(c, scenecore3.Vec3Scale(scenecore3.V64(camUp), (anchorPx[1]-float64(h)/2)*mpp))
	d64 := scenecore3.V64(dir)
	// The camera stands in front of every corner of bounds, and far reaches past the farthest.
	nearest, farthest := math.Inf(-1), math.Inf(1)
	for i := range 8 {
		corner := [3]float64{float64(bounds.Min.X), float64(bounds.Min.Y), float64(bounds.Min.Z)}
		if i&1 != 0 {
			corner[0] = float64(bounds.Max.X)
		}
		if i&2 != 0 {
			corner[1] = float64(bounds.Max.Y)
		}
		if i&4 != 0 {
			corner[2] = float64(bounds.Max.Z)
		}
		along := scenecore3.Vec3Dot(scenecore3.Vec3Sub(corner, c), d64)
		nearest, farthest = max(nearest, along), min(farthest, along)
	}
	dist := nearest + 1
	far := dist - farthest + 1
	pos := scenecore3.Vec3Add(c, scenecore3.Vec3Scale(d64, dist))
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])}, float32(float64(h)*mpp), float32(w)/float32(h), 0.05, float32(far))
	cam.LookAt(math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])}, up)
	return cam, nil
}

// PerspectiveReferenceCamera is the perspective camera c describes, framing a w x h reference rectangle: its vertical field of view, the rectangle's aspect, and the lens shift that puts the principal point where c says. Like ReferenceCamera it fits nothing to the model; bounds only sets the near and far planes around it.
func PerspectiveReferenceCamera(c *scenecore5.ReferenceCamera, w, h int, bounds math3d.AABB) (*scene3d.Camera, error) {
	if c == nil {
		return nil, fmt.Errorf("the perspective view has no camera")
	}
	if w <= 0 || h <= 0 || !(c.FOV > 0 && c.FOV < 180) || len(c.Position) != 3 {
		return nil, fmt.Errorf("perspective reference camera needs a positive size, a field of view in (0, 180) and a position, got %dx%d at %v degrees", w, h, c.FOV)
	}
	var rot [3]float64
	copy(rot[:], c.Rotation)
	sc := scenecamsolve.Camera{Position: [3]float64{c.Position[0], c.Position[1], c.Position[2]}}
	sc.Right, sc.Up, sc.Forward = scenecamsolve.EulerAxes(rot)
	pp := [2]float64{float64(w) / 2, float64(h) / 2}
	if len(c.PrincipalPoint) == 2 {
		pp = [2]float64{c.PrincipalPoint[0], c.PrincipalPoint[1]}
	}
	aspect := float64(w) / float64(h)
	m := max(aspect, 1)
	// The shift is a fraction of the frame's larger side, positive moving the frame right and up (PerspectiveIntrinsics inverts it).
	shiftX := (float64(w)/2 - pp[0]) * aspect / (m * float64(w))
	shiftY := (pp[1] - float64(h)/2) / (m * float64(h))
	nearest, farthest := math.Inf(1), math.Inf(-1)
	for i := range 8 {
		corner := [3]float64{float64(bounds.Min.X), float64(bounds.Min.Y), float64(bounds.Min.Z)}
		if i&1 != 0 {
			corner[0] = float64(bounds.Max.X)
		}
		if i&2 != 0 {
			corner[1] = float64(bounds.Max.Y)
		}
		if i&4 != 0 {
			corner[2] = float64(bounds.Max.Z)
		}
		d := scenecore3.Vec3Dot(scenecore3.Vec3Sub(corner, sc.Position), sc.Forward)
		nearest, farthest = min(nearest, d), max(farthest, d)
	}
	far := max(2*farthest, 1)
	near := far * 1e-4
	if nearest > 0 {
		near = max(nearest/2, near)
	}
	q := sc.Quat()
	return &scene3d.Camera{
		Pos: math3d.Vec3{X: float32(sc.Position[0]), Y: float32(sc.Position[1]), Z: float32(sc.Position[2])},
		Rot: math3d.Quat{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2]), W: float32(q[3])},
		Projection: scene3d.Projection{
			Kind: scene3d.ProjectionPerspective, FOVY: float32(c.FOV * math.Pi / 180), Aspect: float32(aspect),
			Near: float32(near), Far: float32(far), ShiftX: float32(shiftX), ShiftY: float32(shiftY),
		},
	}, nil
}
