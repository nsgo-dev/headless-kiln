package render

import (
	"errors"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
)

// PanoramaEquirect is the -panorama value for a 360x180 equirectangular projection.
const PanoramaEquirect = "equirect"

// Cube face indices in camera space.
const (
	FaceFront = iota // -Z
	FaceBack         // +Z
	FaceRight        // +X
	FaceLeft         // -X
	FaceUp           // +Y
	FaceDown         // -Y
)

type cubeFaceSpec struct {
	right, up, forward math3d.Vec3
	rot                math3d.Quat
}

// cubeFaces defines the six 90-degree cube faces in camera space, each right-handed (right x up == -forward).
var cubeFaces = [6]cubeFaceSpec{
	FaceFront: {
		right: math3d.Vec3{X: 1}, up: math3d.Vec3{Y: 1}, forward: math3d.Vec3{Z: -1},
		rot: math3d.QuatIdentity(),
	},
	FaceBack: {
		right: math3d.Vec3{X: -1}, up: math3d.Vec3{Y: 1}, forward: math3d.Vec3{Z: 1},
		rot: math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi),
	},
	FaceRight: {
		right: math3d.Vec3{Z: 1}, up: math3d.Vec3{Y: 1}, forward: math3d.Vec3{X: 1},
		rot: math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, -math.Pi/2),
	},
	FaceLeft: {
		right: math3d.Vec3{Z: -1}, up: math3d.Vec3{Y: 1}, forward: math3d.Vec3{X: -1},
		rot: math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/2),
	},
	FaceUp: {
		right: math3d.Vec3{X: 1}, up: math3d.Vec3{Z: 1}, forward: math3d.Vec3{Y: 1},
		rot: math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, math.Pi/2),
	},
	FaceDown: {
		right: math3d.Vec3{X: 1}, up: math3d.Vec3{Z: -1}, forward: math3d.Vec3{Y: -1},
		rot: math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, -math.Pi/2),
	},
}

// PanoramaFaceSize returns the square cube-face edge F = ceil(W / pi) for an equirectangular output width W.
func PanoramaFaceSize(w int) int {
	if w <= 0 {
		return 1
	}
	return max(1, int(math.Ceil(float64(w)/math.Pi)))
}

// PanoramaFaceCameras builds six 90-degree perspective cameras at cam's eye position oriented to cam's rotation composed with each cube face.
func PanoramaFaceCameras(cam *scene3d.Camera) [6]*scene3d.Camera {
	near := cam.Projection.Near
	far := cam.Projection.Far
	if near <= 0 {
		near = 0.05
	}
	if far <= near {
		far = near + 100
	}
	baseRot := cam.Rot.Norm()
	var out [6]*scene3d.Camera
	for i := range 6 {
		fc := scene3d.NewPerspectiveCamera(cam.Pos, math.Pi/2, 1, near, far)
		fc.Rot = baseRot.Mul(cubeFaces[i].rot).Norm()
		out[i] = fc
	}
	return out
}

// EquirectDirection returns the camera-space unit direction for output pixel (x, y) in a W x H equirectangular image.
// Longitude runs left to right from -pi to +pi (camera forward -Z at the horizontal center); latitude runs top to bottom from +pi/2 to -pi/2 (camera up +Y at the top).
func EquirectDirection(x, y, w, h int) math3d.Vec3 {
	lon := ((float32(x)+0.5)/float32(w) - 0.5) * (2 * math.Pi)
	lat := (0.5 - (float32(y)+0.5)/float32(h)) * math.Pi
	cosLat := float32(math.Cos(float64(lat)))
	sinLat := float32(math.Sin(float64(lat)))
	sinLon := float32(math.Sin(float64(lon)))
	cosLon := float32(math.Cos(float64(lon)))
	return math3d.Vec3{
		X: cosLat * sinLon,
		Y: sinLat,
		Z: -cosLat * cosLon,
	}
}

// DirectionToCubeFace maps a camera-space direction dir to the dominant cube face index and normalized top-down UV coordinates in [0, 1].
func DirectionToCubeFace(dir math3d.Vec3) (face int, u, v float32) {
	ax := float32(math.Abs(float64(dir.X)))
	ay := float32(math.Abs(float64(dir.Y)))
	az := float32(math.Abs(float64(dir.Z)))
	switch {
	case az >= ax && az >= ay:
		if dir.Z <= 0 {
			face = FaceFront
		} else {
			face = FaceBack
		}
	case ax >= ay && ax >= az:
		if dir.X >= 0 {
			face = FaceRight
		} else {
			face = FaceLeft
		}
	default:
		if dir.Y >= 0 {
			face = FaceUp
		} else {
			face = FaceDown
		}
	}
	f := cubeFaces[face]
	zf := dir.Dot(f.forward)
	if zf <= 0 {
		zf = 1e-6
	}
	ndcX := dir.Dot(f.right) / zf
	ndcY := dir.Dot(f.up) / zf
	u = (ndcX + 1) * 0.5
	v = (1 - ndcY) * 0.5
	return face, u, v
}

// PanoramaFrame renders six 90-degree faces through s (which must be opened at size F x F) from cam and resamples them into an outW x outH equirectangular image.
// ErrEmptyRender is returned only when all six faces were empty.
func (s *Session) PanoramaFrame(cam *scene3d.Camera, outW, outH int) (image.Image, *image.RGBA, Stats, error) {
	if s.closed {
		return nil, nil, Stats{}, errors.New("render: PanoramaFrame on a closed session")
	}
	if cam == nil {
		return nil, nil, Stats{}, errors.New("render: nil camera")
	}
	if cam.Projection.Kind == scene3d.ProjectionOrthographic {
		return nil, nil, Stats{}, errors.New("render: panorama requires a perspective camera")
	}
	start := time.Now()
	faceCams := PanoramaFaceCameras(cam)

	var (
		faces8  [6]*image.RGBA
		faces16 [6]*image.RGBA64
		totalSt = Stats{
			Width:            outW,
			Height:           outH,
			SS:               s.opts.SS,
			MSAA:             s.opts.MSAA,
			FXAA:             s.opts.FXAA == FXAAOn,
			FogShadowSamples: s.opts.FogShadowSamples,
		}
		emptyCount int
	)

	for i := range 6 {
		img, preview, st, err := s.FrameImage(faceCams[i])
		if errors.Is(err, ErrEmptyRender) {
			emptyCount++
		} else if err != nil {
			return nil, nil, Stats{}, err
		}
		totalSt.TotalItems = max(totalSt.TotalItems, st.TotalItems)
		totalSt.VisibleItems += st.VisibleItems
		totalSt.CulledItems += st.CulledItems
		totalSt.DrawCalls += st.DrawCalls
		totalSt.Triangles += st.Triangles
		totalSt.Particles += st.Particles
		totalSt.Emitters = max(totalSt.Emitters, st.Emitters)

		// Always copy each face because the software renderer's surface buffer is reused on the next face.
		cp8 := image.NewRGBA(preview.Bounds())
		copy(cp8.Pix, preview.Pix)
		faces8[i] = cp8
		if img16, ok := img.(*image.RGBA64); ok {
			cp16 := image.NewRGBA64(img16.Bounds())
			copy(cp16.Pix, img16.Pix)
			faces16[i] = cp16
		}
	}

	preview := ResampleEquirectRGBA(faces8, outW, outH)
	var out image.Image = preview
	if s.opts.Format == FormatPNG16 {
		out = ResampleEquirectRGBA64(faces16, outW, outH)
	}
	totalSt.Elapsed = time.Since(start)
	if emptyCount == 6 {
		return out, preview, totalSt, ErrEmptyRender
	}
	return out, preview, totalSt, nil
}

// ResampleEquirectRGBA resamples six F x F RGBA cube faces into a W x H equirectangular RGBA image using fixed-order float32 bilinear sampling.
func ResampleEquirectRGBA(faces [6]*image.RGBA, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	fSize := faces[0].Bounds().Dx()
	maxCoord := float32(fSize - 1)
	fSizeF := float32(fSize)
	for y := range h {
		for x := range w {
			dir := EquirectDirection(x, y, w, h)
			fi, u, v := DirectionToCubeFace(dir)
			fx := clampF32(u*fSizeF-0.5, 0, maxCoord)
			fy := clampF32(v*fSizeF-0.5, 0, maxCoord)
			x0 := int(fx)
			y0 := int(fy)
			x1 := min(x0+1, fSize-1)
			y1 := min(y0+1, fSize-1)
			tx := fx - float32(x0)
			ty := fy - float32(y0)
			face := faces[fi]
			c00 := face.RGBAAt(x0, y0)
			c10 := face.RGBAAt(x1, y0)
			c01 := face.RGBAAt(x0, y1)
			c11 := face.RGBAAt(x1, y1)
			dst.SetRGBA(x, y, color.RGBA{
				R: bilerp8(c00.R, c10.R, c01.R, c11.R, tx, ty),
				G: bilerp8(c00.G, c10.G, c01.G, c11.G, tx, ty),
				B: bilerp8(c00.B, c10.B, c01.B, c11.B, tx, ty),
				A: bilerp8(c00.A, c10.A, c01.A, c11.A, tx, ty),
			})
		}
	}
	return dst
}

// ResampleEquirectRGBA64 resamples six F x F RGBA64 cube faces into a W x H equirectangular RGBA64 image using fixed-order float32 bilinear sampling.
func ResampleEquirectRGBA64(faces [6]*image.RGBA64, w, h int) *image.RGBA64 {
	dst := image.NewRGBA64(image.Rect(0, 0, w, h))
	fSize := faces[0].Bounds().Dx()
	maxCoord := float32(fSize - 1)
	fSizeF := float32(fSize)
	for y := range h {
		for x := range w {
			dir := EquirectDirection(x, y, w, h)
			fi, u, v := DirectionToCubeFace(dir)
			fx := clampF32(u*fSizeF-0.5, 0, maxCoord)
			fy := clampF32(v*fSizeF-0.5, 0, maxCoord)
			x0 := int(fx)
			y0 := int(fy)
			x1 := min(x0+1, fSize-1)
			y1 := min(y0+1, fSize-1)
			tx := fx - float32(x0)
			ty := fy - float32(y0)
			face := faces[fi]
			c00 := face.RGBA64At(x0, y0)
			c10 := face.RGBA64At(x1, y0)
			c01 := face.RGBA64At(x0, y1)
			c11 := face.RGBA64At(x1, y1)
			dst.SetRGBA64(x, y, color.RGBA64{
				R: bilerp16(c00.R, c10.R, c01.R, c11.R, tx, ty),
				G: bilerp16(c00.G, c10.G, c01.G, c11.G, tx, ty),
				B: bilerp16(c00.B, c10.B, c01.B, c11.B, tx, ty),
				A: bilerp16(c00.A, c10.A, c01.A, c11.A, tx, ty),
			})
		}
	}
	return dst
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bilerp8(c00, c10, c01, c11 uint8, tx, ty float32) uint8 {
	top := float32(c00)*(1-tx) + float32(c10)*tx
	bot := float32(c01)*(1-tx) + float32(c11)*tx
	v := top*(1-ty) + bot*ty
	return uint8(clampF32(float32(math.Round(float64(v))), 0, 255))
}

func bilerp16(c00, c10, c01, c11 uint16, tx, ty float32) uint16 {
	top := float32(c00)*(1-tx) + float32(c10)*tx
	bot := float32(c01)*(1-tx) + float32(c11)*tx
	v := top*(1-ty) + bot*ty
	return uint16(clampF32(float32(math.Round(float64(v))), 0, 65535))
}
