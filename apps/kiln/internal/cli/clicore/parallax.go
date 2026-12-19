package clicore

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/parallax"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	ParallaxSplitObject = "object"
	ParallaxSplitDepth  = "depth"
	ParallaxTileBlend   = "blend"
	ParallaxTileNone    = "none"
)

type ParallaxResult struct {
	JSONResult
	Input    string           `json:"input"`
	Mode     string           `json:"mode"`
	OutDir   string           `json:"outDir"`
	Manifest string           `json:"manifest"`
	Layers   []parallax.Layer `json:"layers"`
	Files    []string         `json:"files"`
	DeviceDoc
	GOARCH string `json:"goarch"`
	MS     int64  `json:"ms"`
}

// parallaxLayerImage is one layer before haze and export: its pixels (overlap columns still on for scene renders) and depth facts.
type ParallaxLayerImage struct {
	Img       *image.RGBA `json:"-" yaml:"-" xml:"-"`
	Band      parallax.Band
	MeanDepth float64  `json:"-" yaml:"-" xml:"-"`
	Objects   []string `json:"-" yaml:"-" xml:"-"`
}

func ParallaxBands(near, far float64, n int, spacing string, inner []float64) ([]parallax.Band, error) {
	if len(inner) == 0 {
		return parallax.Bands(near, far, n, spacing)
	}
	if inner[0] <= near || inner[len(inner)-1] >= far {
		return nil, fmt.Errorf("-bands distances must lie inside the depth range %.4g-%.4g", near, far)
	}
	return parallax.BandsFromEdges(append(append([]float64{near}, inner...), far))
}

// parallaxViewDir is the direction from the scene to the camera for a side view, the same as kiln views'.
func ParallaxViewDir(view string) (math3d.Vec3, bool) {
	switch strings.ToLower(strings.TrimSpace(view)) {
	case "front":
		return math3d.Vec3{Z: 1}, true
	case "back":
		return math3d.Vec3{Z: -1}, true
	case "right":
		return math3d.Vec3{X: 1}, true
	case "left":
		return math3d.Vec3{X: -1}, true
	}
	return math3d.Vec3{}, false
}

// parallaxRig is the side camera and the camera-distance range of the scene's geometry.
type ParallaxRig struct {
	Cam       *scene3d.Camera `json:"-" yaml:"-" xml:"-"`
	Fwd       math3d.Vec3
	Near, Far float64 `json:"-" yaml:"-" xml:"-"`
}

// parallaxCamera frames the visible geometry from dir for a side-scroller: every object fits the frame's height at its own distance, and the width runs wherever the aspect takes it, since the layers wrap. renderW adds the wrap overlap to the right of the same projection.
func ParallaxCamera(b *scenemodel.Built, dir math3d.Vec3, ortho bool, fovDeg, distance float32, outW, renderW, h int) (ParallaxRig, bool) {
	objs := ParallaxObjectBounds(b)
	var box math3d.AABB
	have := false
	for _, bb := range objs {
		if have {
			box = box.Union(bb)
		} else {
			box, have = bb, true
		}
	}
	if !have {
		return ParallaxRig{}, false
	}
	up := math3d.Vec3{Y: 1}
	center := box.Center()
	extent := func(bb math3d.AABB) (vert, toward float32) {
		toward = float32(math.Inf(-1))
		for i := range 8 {
			p := bb.Min
			if i&1 != 0 {
				p.X = bb.Max.X
			}
			if i&2 != 0 {
				p.Y = bb.Max.Y
			}
			if i&4 != 0 {
				p.Z = bb.Max.Z
			}
			d := p.Sub(center)
			vert = max(vert, float32(math.Abs(float64(d.Dot(up)))))
			toward = max(toward, d.Dot(dir))
		}
		return vert, toward
	}
	hh, hd := extent(box)
	hh = max(hh, 1e-3)
	tanHalf := float32(math.Tan(float64(fovDeg) * math.Pi / 360))
	if distance <= 0 {
		// The nearest point of an object is toward closer than the centre, so it fits vertically once distance-toward >= vert/tanHalf.
		for _, bb := range objs {
			vert, toward := extent(bb)
			distance = max(distance, (vert*1.05)/tanHalf+toward)
		}
	}
	if distance-hd <= 1e-3 {
		distance = hd + 1e-3 + 0.05*hh
	}
	renderAspect := float32(renderW) / float32(h)
	// The output is the left outW columns of the render: shift the frame so the scene's centre sits in the output's centre.
	shift := (float32(renderW) - float32(outW)) / 2 / float32(max(renderW, h))
	pos := center.Add(dir.Scale(distance))
	zNear := max(1e-3, (distance-hd)*0.5)
	zFar := distance + hd*2 + 1
	var cam *scene3d.Camera
	if ortho {
		cam = scene3d.NewOrthographicCamera(pos, 2*hh*1.05, renderAspect, zNear, zFar)
	} else {
		cam = scene3d.NewPerspectiveCamera(pos, fovDeg*math.Pi/180, renderAspect, zNear, zFar)
	}
	cam.Projection.ShiftX = shift
	cam.LookAt(center, up)
	return ParallaxRig{Cam: cam, Fwd: dir.Scale(-1), Near: float64(distance - hd), Far: float64(distance + hd)}, true
}

// parallaxObjectBounds is the world bounds of every visible object with geometry: drawables merged by object ID, and terrains.
func ParallaxObjectBounds(b *scenemodel.Built) map[string]math3d.AABB {
	out := map[string]math3d.AABB{}
	add := func(id string, bb math3d.AABB) {
		if bb.Empty() || !bb.IsFinite() {
			return
		}
		if cur, ok := out[id]; ok {
			out[id] = cur.Union(bb)
		} else {
			out[id] = bb
		}
	}
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !parallaxVisible(d.Node) {
			continue
		}
		id := d.Object
		if id == "" {
			id = fmt.Sprintf("#drawable%d", i)
		}
		add(id, d.Node.WorldBounds())
	}
	for i, t := range b.TerrainList {
		if t == nil || t.Node == nil || !parallaxVisible(t.Node) {
			continue
		}
		id := t.Object
		if id == "" {
			id = fmt.Sprintf("#terrain%d", i)
		}
		add(id, t.Node.WorldBounds())
	}
	return out
}

func parallaxVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

// parallaxMeanDepth is the alpha-weighted harmonic mean of the camera distances of the band's visible pixels, from an exact CPU G-buffer of what the band draws, or the band's HarmonicMean when it draws nothing. A G-buffer pixel's depth is the distance along the camera axis, the depth that sets screen motion for a panning camera. With clipped bands only the surfaces inside the band count.
func ParallaxMeanDepth(b *scenemodel.Built, cam *scene3d.Camera, img *image.RGBA, bd parallax.Band, clipped bool) float64 {
	if len(b.Drawables) == 0 && len(b.TerrainList) == 0 {
		return bd.HarmonicMean()
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	gb := renderpasses.RenderGBuffer(b, cam, w, h, image.Rect(0, 0, w, h))
	inv, wsum := 0.0, 0.0
	if gb != nil && gb.W == w && gb.H == h {
		for i, hit := range gb.Hit {
			z := float64(gb.ViewZ[i])
			if !hit || !(z > 0) || math.IsInf(z, 0) {
				continue
			}
			if clipped && (z < bd.Near || z >= bd.Far) {
				continue
			}
			a := float64(img.Pix[i*4+3]) / 255
			inv += a / z
			wsum += a
		}
	}
	if wsum == 0 || inv == 0 {
		return bd.HarmonicMean()
	}
	return wsum / inv
}

// sliceParallaxImage cuts a backdrop into layers by a depth image, gray g (1 brightest) mapping to near + (1-g)*(far-near), or near + g*(far-near) with invert, and returns them with the depth of the nearest covered pixel.
func SliceParallaxImage(imagePath, depthPath string, invert bool, near, far float64, n int, spacing string, inner []float64, bleed int) ([]ParallaxLayerImage, float64, error) {
	src, err := readParallaxImage(imagePath)
	if err != nil {
		return nil, 0, err
	}
	dimg, err := readParallaxImage(depthPath)
	if err != nil {
		return nil, 0, err
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w < 16 || h < 16 || w > MaxEdge || h > MaxEdge {
		return nil, 0, Usagef("-image must be between 16 and %d pixels on each side, got %dx%d", MaxEdge, w, h)
	}
	dw, dh := dimg.Rect.Dx(), dimg.Rect.Dy()
	nearest := far
	depth := parallax.DepthImage{W: w, H: h, Depth: make([]float64, w*h)}
	for y := range h {
		sy := min(dh-1, y*dh/h)
		for x := range w {
			sx := min(dw-1, x*dw/w)
			p := dimg.Pix[sy*dimg.Stride+sx*4:]
			g := (0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])) / 255
			if p[3] > 0 {
				g = g * 255 / float64(p[3])
			}
			t := 1 - g
			if invert {
				t = g
			}
			d := near + min(max(t, 0), 1)*(far-near)
			depth.Depth[y*w+x] = d
			if src.Pix[y*src.Stride+x*4+3] > 0 {
				nearest = min(nearest, d)
			}
		}
	}
	bands, err := ParallaxBands(near, far, n, spacing, inner)
	if err != nil {
		return nil, 0, Usagef("%v", err)
	}
	sliced, err := parallax.Slice(src, depth, bands, bleed)
	if err != nil {
		return nil, 0, err
	}
	out := make([]ParallaxLayerImage, len(sliced))
	for i, s := range sliced {
		out[i] = ParallaxLayerImage{Img: s.Image, Band: bands[i], MeanDepth: s.MeanDepth}
	}
	return out, nearest, nil
}

func readParallaxImage(path string) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Src)
	return out, nil
}
