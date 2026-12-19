package interiormap

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

// CellUV is the interior shader's lookup, the Go reference the engine snippets spell: the point of a room cell, from 0 to 1 with v down, that a window's pixel at window UV (u, v) sees along dir, a view direction in window space (x along +u, y along +v, z into the room) of any length, for a room depth times as deep as it is wide. It casts the ray into the box behind the window and projects the wall it hits the way the bake camera, BackWallRatio(depth) from the back wall, saw it.
func CellUV(u, v float64, dir [3]float64, depth float64) (float64, float64) {
	dx, dy, dz := dir[0], dir[1], dir[2]/depth
	t := 1 / dz
	if dx > 0 {
		t = min(t, (1-u)/dx)
	} else if dx < 0 {
		t = min(t, -u/dx)
	}
	if dy > 0 {
		t = min(t, (1-v)/dy)
	} else if dy < 0 {
		t = min(t, -v/dy)
	}
	hx, hy, hz := u+t*dx, v+t*dy, t*dz
	s := 1 / (1 + 2*depth*hz)
	return 0.5 + (hx-0.5)*s, 0.5 + (hy-0.5)*s
}

// PreviewOptions configures RenderPreview.
type PreviewOptions struct {
	W, H   int
	Device string
}

// RenderPreview renders b, tagged by TagFacade, from its front right under studio lights, then fills every pixel of an interior face with what CellUV finds in atlas for it, so the rooms show with their parallax without an engine.
func RenderPreview(b *scenemodel.Built, rep FacadeReport, atlas image.Image, ar AtlasReport, opts PreviewOptions) (*image.RGBA, error) {
	if opts.W < 1 || opts.H < 1 {
		return nil, fmt.Errorf("preview size must be positive, got %dx%d", opts.W, opts.H)
	}
	bounds := math3d.AABB{Min: math3d.Vec3{X: float32(math.Inf(1)), Y: float32(math.Inf(1)), Z: float32(math.Inf(1))}, Max: math3d.Vec3{X: float32(math.Inf(-1)), Y: float32(math.Inf(-1)), Z: float32(math.Inf(-1))}}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !chainVisible(d) {
			continue
		}
		m := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, pos := range p.Mesh.Positions {
				w := m.TransformPoint(pos)
				bounds.Min = math3d.Vec3{X: min(bounds.Min.X, w.X), Y: min(bounds.Min.Y, w.Y), Z: min(bounds.Min.Z, w.Z)}
				bounds.Max = math3d.Vec3{X: max(bounds.Max.X, w.X), Y: max(bounds.Max.Y, w.Y), Z: max(bounds.Max.Z, w.Z)}
			}
		}
	}
	aspect := float32(opts.W) / float32(opts.H)
	cam := scenecore7.OrbitCamera(bounds, 32, 6, 0, 35, aspect)

	restore := scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{})
	defer restore()
	sess, err := renderanime.NewSession(b, rendercore.Options{W: opts.W, H: opts.H, MSAA: 4, Device: opts.Device})
	if err != nil {
		return nil, err
	}
	shaded, _, err := sess.Frame(cam)
	device := sess.DeviceInfo().Device
	sess.Close()
	if err != nil {
		return nil, err
	}

	// The mask render draws the interior faces white and everything else black, unlit, so the pixels to fill are exactly the visible interior ones.
	type saved struct {
		d, p int
		m    scenemodel.Material
	}
	var keep []saved
	for di, d := range b.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			keep = append(keep, saved{di, pi, p.Material})
			c := float32(0)
			if p.Material.Name == InteriorMaterial {
				c = 1
			}
			p.Material = scenemodel.Material{Name: p.Material.Name, BaseColor: math3d.Vec4{X: c, Y: c, Z: c, W: 1}, Unlit: true, DoubleSided: p.Material.DoubleSided}
		}
	}
	defer func() {
		for _, s := range keep {
			b.Drawables[s.d].Parts[s.p].Material = s.m
		}
	}()
	msess, err := renderanime.NewSession(b, rendercore.Options{W: opts.W, H: opts.H, MSAA: 1, FXAA: rendercore.FXAAOff, ToneMap: "none", ExposureSet: true, Transparent: true, Device: device})
	if err != nil {
		return nil, err
	}
	mask, _, err := msess.Frame(cam)
	msess.Close()
	if err != nil {
		return nil, err
	}

	fwd := fromVec(cam.Rot.RotateVec3(math3d.Vec3{Z: -1}))
	camR := fromVec(cam.Rot.RotateVec3(math3d.Vec3{X: 1}))
	camU := fromVec(cam.Rot.RotateVec3(math3d.Vec3{Y: 1}))
	eye := fromVec(cam.Pos)
	th := math.Tan(float64(cam.Projection.FOVY) / 2)
	out := image.NewRGBA(shaded.Bounds())
	for y := range opts.H {
		for x := range opts.W {
			sc := shaded.RGBAAt(x, y)
			// Dusk: the facade dims and the windows carry the light.
			px := color.RGBA{uint8(float64(sc.R) * 0.55), uint8(float64(sc.G) * 0.55), uint8(float64(sc.B) * 0.6), 255}
			if mask.RGBAAt(x, y).R > 127 {
				nx := (2*(float64(x)+0.5)/float64(opts.W) - 1) * th * float64(aspect)
				ny := (1 - 2*(float64(y)+0.5)/float64(opts.H)) * th
				d := fwd.add(camR.scale(nx)).add(camU.scale(ny)).norm()
				if c, ok := interiorAt(eye, d, rep.Windows, atlas, ar); ok {
					px = color.RGBA{blend(c.R, sc.R), blend(c.G, sc.G), blend(c.B, sc.B), 255}
				}
			}
			out.SetRGBA(x, y, px)
		}
	}
	return out, nil
}

// blend keeps a faint reflection of the shaded glass over the room.
func blend(room, glass uint8) uint8 { return uint8(0.88*float64(room) + 0.12*float64(glass)) }

// interiorAt finds the nearest window the ray from eye along d crosses and samples its room.
func interiorAt(eye, d vec3, wins []Window, atlas image.Image, ar AtlasReport) (color.RGBA, bool) {
	best := math.Inf(1)
	var bu, bv float64
	var bw *Window
	for i := range wins {
		w := &wins[i]
		n := vec3(w.Normal)
		den := d.dot(n)
		if den >= 0 {
			continue
		}
		t := w.corner.sub(eye).dot(n) / den
		if t <= 0 || t >= best {
			continue
		}
		hit := eye.add(d.scale(t)).sub(w.corner)
		u := hit.dot(w.right) / w.Width
		v := -hit.dot(w.up) / w.Height
		if u < -0.02 || u > 1.02 || v < -0.02 || v > 1.02 {
			continue
		}
		best, bu, bv, bw = t, clamp01(u), clamp01(v), w
	}
	if bw == nil {
		return color.RGBA{}, false
	}
	n := vec3(bw.Normal)
	cu, cv := CellUV(bu, bv, [3]float64{d.dot(bw.right), -d.dot(bw.up), -d.dot(n)}, ar.Depth)
	col, row := bw.Cell%ar.Cols, bw.Cell/ar.Cols
	sx := min(ar.Cell-1, max(0, int(cu*float64(ar.Cell))))
	sy := min(ar.Cell-1, max(0, int(cv*float64(ar.Cell))))
	r, g, b, _ := atlas.At(col*ar.Cell+sx, row*ar.Cell+sy).RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}, true
}
