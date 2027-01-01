package rendercore

import (
	"bytes"
	"math"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// TestTracerKeepsNoOldPicture takes a run of pictures with one Tracer, in and out of a studio, from two sides and after the model moved, and compares each with the one a run of its own gives.
func TestTracerKeepsNoOldPicture(t *testing.T) {
	fsys := fstest.MapFS{"quad.glb": {Data: cullQuadGLB(t, false)}}
	b, err := scenemodel.Build(&sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: "run", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{{ID: "quad", Model: "quad.glb"}}}}}, scene3d.NewScene().Root(), scenemodel.NewAssets(fsys))
	if err != nil {
		t.Fatal(err)
	}
	room, err := render3d.NewHDRCubemap(4)
	if err != nil {
		t.Fatal(err)
	}
	for face := range room.Faces {
		for i := range room.Faces[face] {
			room.Set(gpu.CubeFace(face), i%4, i/4, [3]float32{0.1 * float32(face), 0.3, 0.02 * float32(i)})
		}
	}
	lit := *b
	lit.Environment.Present, lit.Environment.IBLIntensity = true, 1
	run := new(Tracer)
	defer run.Close()
	opts := lightbake.CameraRenderOptions{Width: 16, Height: 12, Samples: 2, Bounces: 1, Seed: 1}
	var last []byte
	take := func(what string, x float32) {
		t.Helper()
		cam := &scene3d.Camera{Pos: math3d.Vec3{X: x, Z: -3}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi), Projection: scene3d.Projection{Kind: scene3d.ProjectionPerspective, FOVY: math.Pi / 6, Aspect: 4. / 3, Near: 0.1, Far: 20}}
		for name, trace := range map[string]func(tr *Tracer) (*lightbake.CameraImage, []byte, error){
			"studio": func(tr *Tracer) (*lightbake.CameraImage, []byte, error) {
				ci, alpha, err := TraceStudio(tr, &lit, cam, opts, Studio{Room: room}, nil)
				if err != nil {
					return nil, nil, err
				}
				return ci, alpha.Pix, nil
			},
			"bare": func(tr *Tracer) (*lightbake.CameraImage, []byte, error) {
				ci, alpha, err := TraceTransparent(tr, b, cam, opts, nil)
				if err != nil {
					return nil, nil, err
				}
				return ci, alpha.Pix, nil
			},
		} {
			want, wantAlpha, err := trace(nil)
			if err != nil {
				t.Fatal(err)
			}
			got, gotAlpha, err := trace(run)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Pix, want.Pix) || !bytes.Equal(gotAlpha, wantAlpha) {
				t.Errorf("%s, %s: a picture of a run differs from the same picture alone", what, name)
			}
			if name == "bare" {
				if bytes.Equal(wantAlpha, last) {
					t.Errorf("%s: the picture before looks the same, so this one proves nothing", what)
				}
				last = wantAlpha
			}
		}
	}
	take("first view", 0)
	take("another side", 0.4)
	b.Drawables[0].Node.SetPosition(math3d.Vec3{Y: 0.3})
	take("moved model", 0.4)
}
