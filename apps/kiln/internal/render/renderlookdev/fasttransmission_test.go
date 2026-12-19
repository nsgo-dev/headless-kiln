package renderlookdev

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

func TestTransmissionDeflection(t *testing.T) {
	const size = 128
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 3}, 4, 1, .1, 20)
	f := NewTransmissionFrame(cam, size, size)
	f.Background = image.NewRGBA(image.Rect(0, 0, size, size))
	z := f.Proj.TransformPoint(math3d.Vec3{Z: -3}).Z
	bg := f.Proj.TransformPoint(math3d.Vec3{Z: -4}).Z
	idx := 64*size + 64
	f.Depth[idx] = bg
	normal := math3d.Vec3{X: .5, Z: .8660254}
	first := f.Refract(64, 64, z, normal, 1.5, -1, nil)
	u, v := first.U, first.V
	// A 30 degree incidence angle in air bends to asin(1/3) in glass. At one metre this moves the sample 0.186 metres left.
	if u < 57.95 || u > 58.1 || v != 64 {
		t.Fatalf("unexpected refraction %g,%g", u, v)
	}
	// The ray crosses a 0.2 m slab at cos(theta_t)=sqrt(8/9), then resumes its original direction.
	slab := f.Refract(64, 64, z, normal, 1.5, .2, nil)
	u, v, path := slab.U, slab.V, slab.Path
	if math.Abs(float64(path)-.2/math.Sqrt(8./9)) > 1e-5 || math.Abs(float64(u)-62.758) > 0.02 || v != 64 {
		t.Fatalf("slab sample %g,%g over %g m", u, v, path)
	}
	if hit := f.Refract(64, 64, z, normal, 1.5, 0, nil); hit.U != 64 || hit.Path != 0 {
		t.Fatal("zero thickness displaced the ray")
	}
	f.Depth[idx] = 2
	if hit := f.Refract(64, 64, z, normal, 1.5, -1, nil); hit.U != 64 || hit.V != 64 {
		t.Fatal("invented depth for sky")
	}
	f.Background.SetRGBA(64, 64, color.RGBA{B: 255, A: 255})
	f.Background.SetRGBA(58, 64, color.RGBA{R: 255, A: 255})
	f.Depth[idx-6] = z - .01
	if c := f.Sample(58, 64, z, 64, 64, 0, -1); c.Z != 1 || c.X != 0 {
		t.Fatalf("foreground leaked through glass: %v", c)
	}
}
