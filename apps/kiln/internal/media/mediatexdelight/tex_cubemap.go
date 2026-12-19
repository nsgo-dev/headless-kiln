package mediatexdelight

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported cubemap layouts and resampling filters for TexCubemap.
const (
	TexCubemapLayoutHCross   = "hcross"
	TexCubemapLayoutVCross   = "vcross"
	TexCubemapLayoutStrip    = "strip"
	TexCubemapLayoutFaces    = "faces"
	TexCubemapLayoutEquirect = "equirect"

	TexCubemapFilterNearest  = "nearest"
	TexCubemapFilterBilinear = "bilinear"

	MinTexCubemapFaceSize = 16
	MaxTexCubemapFaceSize = 2048
)

const (
	tcbmDefaultLayout = TexCubemapLayoutHCross
	tcbmDefaultFilter = TexCubemapFilterBilinear
	tcbmDefaultPrefix = "sky"
)

var tcbmFaceOrder = []string{"px", "nx", "py", "ny", "pz", "nz"}

// TexCubemapOptions configures equirectangular <-> cubemap skybox conversion.
type TexCubemapOptions struct {
	Layout    string
	FaceSize  int
	Filter    string
	RotateYaw float64
	Prefix    string
}

// DefaultTexCubemapOptions returns cubemap conversion options with defaults
// explicitly populated.
func DefaultTexCubemapOptions() TexCubemapOptions {
	return TexCubemapOptions{
		Layout:    tcbmDefaultLayout,
		FaceSize:  0,
		Filter:    tcbmDefaultFilter,
		RotateYaw: 0,
		Prefix:    tcbmDefaultPrefix,
	}
}

// TexCubemapReport summarizes an equirectangular <-> cubemap conversion pass.
type TexCubemapReport struct {
	Input     string   `json:"input,omitempty"`
	Output    string   `json:"output,omitempty"`
	OutDir    string   `json:"outDir,omitempty"`
	Layout    string   `json:"layout"`
	SrcWidth  int      `json:"srcWidth"`
	SrcHeight int      `json:"srcHeight"`
	OutWidth  int      `json:"outWidth"`
	OutHeight int      `json:"outHeight"`
	FaceSize  int      `json:"faceSize"`
	Filter    string   `json:"filter"`
	Yaw       float64  `json:"yaw"`
	Faces     []string `json:"faces,omitempty"`
}

type tcbmResolved struct {
	layout   string
	faceSize int
	filter   string
	yaw      float64
	prefix   string
}

// ParseTexCubemapLayout validates and normalizes a cubemap layout name.
func ParseTexCubemapLayout(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return tcbmDefaultLayout, nil
	}
	switch m {
	case TexCubemapLayoutHCross, TexCubemapLayoutVCross, TexCubemapLayoutStrip,
		TexCubemapLayoutFaces, TexCubemapLayoutEquirect:
		return m, nil
	default:
		return "", fmt.Errorf("media: layout must be one of hcross, vcross, strip, faces, equirect, got %q", raw)
	}
}

// ParseTexCubemapFilter validates and normalizes a resampling filter name.
func ParseTexCubemapFilter(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return tcbmDefaultFilter, nil
	}
	switch m {
	case TexCubemapFilterNearest, TexCubemapFilterBilinear:
		return m, nil
	default:
		return "", fmt.Errorf("media: filter must be nearest or bilinear, got %q", raw)
	}
}

// TexCubemapFromEquirect converts a 2:1 equirectangular panorama into 6 cubemap
// faces (px, nx, py, ny, pz, nz) and, for composite layouts (hcross, vcross,
// strip), assembles them into a single NRGBA image. For the "faces" layout the
// composite image is nil and report.Faces lists the 6 output filenames.
func TexCubemapFromEquirect(eq image.Image, opts TexCubemapOptions) (*image.NRGBA, map[string]*image.NRGBA, TexCubemapReport, error) {
	if eq == nil {
		return nil, nil, TexCubemapReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := tcbmResolveOptions(opts)
	if err != nil {
		return nil, nil, TexCubemapReport{}, err
	}
	if cfg.layout == TexCubemapLayoutEquirect {
		return nil, nil, TexCubemapReport{}, fmt.Errorf("media: layout %q requires TexCubemapToEquirect", cfg.layout)
	}

	in := mediatexpack.InternalToNRGBA(eq)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, nil, TexCubemapReport{}, fmt.Errorf("media: input image is empty")
	}

	faceSize := cfg.faceSize
	if faceSize == 0 {
		faceSize = tcbmClampInt(srcH/2, MinTexCubemapFaceSize, MaxTexCubemapFaceSize)
	}

	yawRad := cfg.yaw * math.Pi / 180.0
	faces := make(map[string]*image.NRGBA, len(tcbmFaceOrder))
	for _, name := range tcbmFaceOrder {
		faces[name] = tcbmRenderFace(in, name, faceSize, cfg.filter, yawRad)
	}

	var composite *image.NRGBA
	var outW, outH int
	var faceNames []string
	if cfg.layout == TexCubemapLayoutFaces {
		outW, outH = faceSize, faceSize
		faceNames = make([]string, len(tcbmFaceOrder))
		for i, name := range tcbmFaceOrder {
			faceNames[i] = fmt.Sprintf("%s_%s.png", cfg.prefix, name)
		}
	} else {
		composite, err = AssembleCubemap(faces, cfg.layout)
		if err != nil {
			return nil, nil, TexCubemapReport{}, err
		}
		outW, outH = composite.Bounds().Dx(), composite.Bounds().Dy()
	}

	report := TexCubemapReport{
		Layout:    cfg.layout,
		SrcWidth:  srcW,
		SrcHeight: srcH,
		OutWidth:  outW,
		OutHeight: outH,
		FaceSize:  faceSize,
		Filter:    cfg.filter,
		Yaw:       cfg.yaw,
		Faces:     faceNames,
	}
	return composite, faces, report, nil
}

// TexCubemapToEquirect converts an input horizontal cross (4:3), vertical cross
// (3:4), or horizontal strip (6:1) cubemap back into a 2:1 equirectangular
// panorama of size 2*FaceSize x FaceSize.
func TexCubemapToEquirect(crossOrStrip image.Image, opts TexCubemapOptions) (*image.NRGBA, TexCubemapReport, error) {
	if crossOrStrip == nil {
		return nil, TexCubemapReport{}, fmt.Errorf("media: input image is nil")
	}
	opts.Layout = TexCubemapLayoutEquirect
	cfg, err := tcbmResolveOptions(opts)
	if err != nil {
		return nil, TexCubemapReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(crossOrStrip)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexCubemapReport{}, fmt.Errorf("media: input image is empty")
	}

	faces, srcFaceSize, err := tcbmExtractFaces(in)
	if err != nil {
		return nil, TexCubemapReport{}, err
	}

	faceSize := cfg.faceSize
	if faceSize == 0 {
		faceSize = tcbmClampInt(srcFaceSize, MinTexCubemapFaceSize, MaxTexCubemapFaceSize)
	}

	outW, outH := 2*faceSize, faceSize
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	yawRad := cfg.yaw * math.Pi / 180.0

	for y := range outH {
		v := (float64(y) + 0.5) / float64(outH)
		lat := (0.5 - v) * math.Pi
		sinLat := math.Sin(lat)
		cosLat := math.Cos(lat)
		rowOff := y * out.Stride
		for x := range outW {
			u := (float64(x) + 0.5) / float64(outW)
			lon := (u-0.5)*2.0*math.Pi + yawRad
			dx := cosLat * math.Sin(lon)
			dy := sinLat
			dz := cosLat * math.Cos(lon)

			faceName, fu, fv := tcbmDirToFaceUV(dx, dy, dz)
			r, g, b, a := tcbmSampleFace(faces[faceName], fu, fv, cfg.filter)
			off := rowOff + x*4
			out.Pix[off] = r
			out.Pix[off+1] = g
			out.Pix[off+2] = b
			out.Pix[off+3] = a
		}
	}

	report := TexCubemapReport{
		Layout:    TexCubemapLayoutEquirect,
		SrcWidth:  srcW,
		SrcHeight: srcH,
		OutWidth:  outW,
		OutHeight: outH,
		FaceSize:  faceSize,
		Filter:    cfg.filter,
		Yaw:       cfg.yaw,
	}
	return out, report, nil
}

// TexCubemapFile reads an input image from inPath, converts it according to
// opts.Layout, and writes the output PNG (or 6 face PNGs into outPath when
// Layout == "faces") deterministically.
func TexCubemapFile(inPath, outPath string, opts TexCubemapOptions) (TexCubemapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexCubemapReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexCubemapReport{}, fmt.Errorf("media: output path is empty")
	}
	cfg, err := tcbmResolveOptions(opts)
	if err != nil {
		return TexCubemapReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexCubemapReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexCubemapReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	if cfg.layout == TexCubemapLayoutEquirect {
		out, report, err := TexCubemapToEquirect(src, opts)
		if err != nil {
			return TexCubemapReport{}, err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return TexCubemapReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
		}
		if err := mediaexr.WritePNG(outPath, out); err != nil {
			return TexCubemapReport{}, err
		}
		report.Input = inPath
		report.Output = outPath
		return report, nil
	}

	composite, faces, report, err := TexCubemapFromEquirect(src, opts)
	if err != nil {
		return TexCubemapReport{}, err
	}

	if cfg.layout == TexCubemapLayoutFaces {
		if err := os.MkdirAll(outPath, 0o755); err != nil {
			return TexCubemapReport{}, fmt.Errorf("media: mkdir %s: %w", outPath, err)
		}
		for i, name := range tcbmFaceOrder {
			dst := filepath.Join(outPath, report.Faces[i])
			if err := mediaexr.WritePNG(dst, faces[name]); err != nil {
				return TexCubemapReport{}, err
			}
		}
		report.Input = inPath
		report.OutDir = outPath
		return report, nil
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexCubemapReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, composite); err != nil {
		return TexCubemapReport{}, err
	}
	report.Input = inPath
	report.Output = outPath
	return report, nil
}

// CubeFaceNames returns the cubemap faces in the order kiln writes them: px, nx, py, ny, pz, nz.
func CubeFaceNames() []string {
	return append([]string(nil), tcbmFaceOrder...)
}

// CubeFaceDir maps face-local (u, v) in [-1, 1], u left to right and v top to bottom, to the unnormalized direction it shows, in the OpenGL, glTF and Unity right-handed cubemap convention every kiln cubemap uses.
func CubeFaceDir(face string, u, v float64) (x, y, z float64) {
	return tcbmFaceUVToDir(face, u, v)
}

// CubeDirFace is the inverse of CubeFaceDir: the face a direction lands on and its face-local (u, v) in [-1, 1].
func CubeDirFace(x, y, z float64) (face string, u, v float64) {
	return tcbmDirToFaceUV(x, y, z)
}

// AssembleCubemap lays six equal square faces, keyed by CubeFaceNames, out as one image in layout hcross, vcross or strip, the way texcubemap writes them.
func AssembleCubemap(faces map[string]*image.NRGBA, layout string) (*image.NRGBA, error) {
	px := faces["px"]
	if px == nil {
		return nil, fmt.Errorf("media: cubemap face px is missing")
	}
	f := px.Bounds().Dx()
	for _, name := range tcbmFaceOrder {
		face := faces[name]
		if face == nil {
			return nil, fmt.Errorf("media: cubemap face %s is missing", name)
		}
		if face.Bounds().Dx() != f || face.Bounds().Dy() != f {
			return nil, fmt.Errorf("media: cubemap face %s is %dx%d, want %dx%d", name, face.Bounds().Dx(), face.Bounds().Dy(), f, f)
		}
	}
	var out *image.NRGBA
	switch layout {
	case TexCubemapLayoutHCross:
		out = image.NewNRGBA(image.Rect(0, 0, 4*f, 3*f))
		tcbmBlit(out, faces["py"], 1*f, 0*f)
		tcbmBlit(out, faces["nx"], 0*f, 1*f)
		tcbmBlit(out, faces["pz"], 1*f, 1*f)
		tcbmBlit(out, faces["px"], 2*f, 1*f)
		tcbmBlit(out, faces["nz"], 3*f, 1*f)
		tcbmBlit(out, faces["ny"], 1*f, 2*f)
	case TexCubemapLayoutVCross:
		out = image.NewNRGBA(image.Rect(0, 0, 3*f, 4*f))
		tcbmBlit(out, faces["py"], 1*f, 0*f)
		tcbmBlit(out, faces["nx"], 0*f, 1*f)
		tcbmBlit(out, faces["pz"], 1*f, 1*f)
		tcbmBlit(out, faces["px"], 2*f, 1*f)
		tcbmBlit(out, faces["ny"], 1*f, 2*f)
		tcbmBlitRot180(out, faces["nz"], 1*f, 3*f)
	case TexCubemapLayoutStrip:
		out = image.NewNRGBA(image.Rect(0, 0, 6*f, f))
		for i, name := range tcbmFaceOrder {
			tcbmBlit(out, faces[name], i*f, 0)
		}
	default:
		return nil, fmt.Errorf("media: cubemap layout must be hcross, vcross or strip, got %q", layout)
	}
	return out, nil
}

func tcbmResolveOptions(opts TexCubemapOptions) (tcbmResolved, error) {
	layout, err := ParseTexCubemapLayout(opts.Layout)
	if err != nil {
		return tcbmResolved{}, err
	}
	filter, err := ParseTexCubemapFilter(opts.Filter)
	if err != nil {
		return tcbmResolved{}, err
	}
	if opts.FaceSize != 0 && (opts.FaceSize < MinTexCubemapFaceSize || opts.FaceSize > MaxTexCubemapFaceSize) {
		return tcbmResolved{}, fmt.Errorf("media: face-size must be 0 (auto) or in %d..%d, got %d",
			MinTexCubemapFaceSize, MaxTexCubemapFaceSize, opts.FaceSize)
	}
	if math.IsNaN(opts.RotateYaw) || math.IsInf(opts.RotateYaw, 0) {
		return tcbmResolved{}, fmt.Errorf("media: yaw must be finite, got %v", opts.RotateYaw)
	}
	prefix := strings.TrimSpace(opts.Prefix)
	if prefix == "" {
		prefix = tcbmDefaultPrefix
	}
	if strings.ContainsAny(prefix, `/\`) {
		return tcbmResolved{}, fmt.Errorf("media: prefix must not contain path separators, got %q", opts.Prefix)
	}
	return tcbmResolved{
		layout:   layout,
		faceSize: opts.FaceSize,
		filter:   filter,
		yaw:      opts.RotateYaw,
		prefix:   prefix,
	}, nil
}

func tcbmRenderFace(eq *image.NRGBA, face string, size int, filter string, yawRad float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	invSize := 1.0 / float64(size)
	for y := range size {
		v := (float64(y)+0.5)*invSize*2.0 - 1.0
		rowOff := y * out.Stride
		for x := range size {
			u := (float64(x)+0.5)*invSize*2.0 - 1.0
			dx, dy, dz := tcbmFaceUVToDir(face, u, v)
			invLen := 1.0 / math.Sqrt(dx*dx+dy*dy+dz*dz)
			nx, ny, nz := dx*invLen, dy*invLen, dz*invLen

			lon := math.Atan2(nx, nz) + yawRad
			lat := math.Asin(tcbmClampFloat(ny, -1.0, 1.0))

			eu := 0.5 + lon/(2.0*math.Pi)
			ev := 0.5 - lat/math.Pi

			r, g, b, a := tcbmSampleEquirect(eq, eu, ev, filter)
			off := rowOff + x*4
			out.Pix[off] = r
			out.Pix[off+1] = g
			out.Pix[off+2] = b
			out.Pix[off+3] = a
		}
	}
	return out
}

// tcbmFaceUVToDir maps face-local (u, v) in [-1, 1] (u left->right, v top->bottom)
// to an unnormalized 3D direction following the standard OpenGL/glTF/Unity
// right-handed cubemap convention.
func tcbmFaceUVToDir(face string, u, v float64) (float64, float64, float64) {
	switch face {
	case "px":
		return 1.0, -v, -u
	case "nx":
		return -1.0, -v, u
	case "py":
		return u, 1.0, v
	case "ny":
		return u, -1.0, -v
	case "pz":
		return u, -v, 1.0
	case "nz":
		return -u, -v, -1.0
	default:
		return 0, 0, 1
	}
}

// tcbmDirToFaceUV is the exact inverse of tcbmFaceUVToDir.
func tcbmDirToFaceUV(x, y, z float64) (string, float64, float64) {
	ax, ay, az := math.Abs(x), math.Abs(y), math.Abs(z)
	if ax >= ay && ax >= az {
		if x >= 0 {
			return "px", -z / ax, -y / ax
		}
		return "nx", z / ax, -y / ax
	}
	if ay >= ax && ay >= az {
		if y >= 0 {
			return "py", x / ay, z / ay
		}
		return "ny", x / ay, -z / ay
	}
	if z >= 0 {
		return "pz", x / az, -y / az
	}
	return "nz", -x / az, -y / az
}

func tcbmExtractFaces(in *image.NRGBA) (map[string]*image.NRGBA, int, error) {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	switch {
	case w == h*6 && h >= 1:
		f := h
		faces := make(map[string]*image.NRGBA, 6)
		for i, name := range tcbmFaceOrder {
			faces[name] = tcbmCrop(in, i*f, 0, f, f)
		}
		return faces, f, nil

	case w*3 == h*4 && w%4 == 0 && h%3 == 0 && w/4 >= 1:
		f := w / 4
		faces := map[string]*image.NRGBA{
			"py": tcbmCrop(in, 1*f, 0*f, f, f),
			"nx": tcbmCrop(in, 0*f, 1*f, f, f),
			"pz": tcbmCrop(in, 1*f, 1*f, f, f),
			"px": tcbmCrop(in, 2*f, 1*f, f, f),
			"nz": tcbmCrop(in, 3*f, 1*f, f, f),
			"ny": tcbmCrop(in, 1*f, 2*f, f, f),
		}
		return faces, f, nil

	case w*4 == h*3 && w%3 == 0 && h%4 == 0 && w/3 >= 1:
		f := w / 3
		faces := map[string]*image.NRGBA{
			"py": tcbmCrop(in, 1*f, 0*f, f, f),
			"nx": tcbmCrop(in, 0*f, 1*f, f, f),
			"pz": tcbmCrop(in, 1*f, 1*f, f, f),
			"px": tcbmCrop(in, 2*f, 1*f, f, f),
			"ny": tcbmCrop(in, 1*f, 2*f, f, f),
			"nz": tcbmCropRot180(in, 1*f, 3*f, f, f),
		}
		return faces, f, nil

	default:
		return nil, 0, fmt.Errorf("media: equirect input must be 4:3 hcross, 3:4 vcross, or 6:1 strip, got %dx%d", w, h)
	}
}

func tcbmSampleEquirect(src *image.NRGBA, u, v float64, filter string) (uint8, uint8, uint8, uint8) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	u = u - math.Floor(u)
	v = tcbmClampFloat(v, 0.0, 1.0)
	fx := u*float64(w) - 0.5
	fy := v*float64(h) - 0.5

	if filter == TexCubemapFilterNearest {
		ix := tcbmWrapInt(int(math.Round(fx)), w)
		iy := tcbmClampInt(int(math.Round(fy)), 0, h-1)
		off := iy*src.Stride + ix*4
		return src.Pix[off], src.Pix[off+1], src.Pix[off+2], src.Pix[off+3]
	}

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tcbmWrapInt(x0, w)
	ix1 := tcbmWrapInt(x0+1, w)
	iy0 := tcbmClampInt(y0, 0, h-1)
	iy1 := tcbmClampInt(y0+1, 0, h-1)

	return tcbmBilinear(src, ix0, iy0, ix1, iy1, tx, ty)
}

func tcbmSampleFace(face *image.NRGBA, u, v float64, filter string) (uint8, uint8, uint8, uint8) {
	size := face.Bounds().Dx()
	fx := (u+1.0)*0.5*float64(size) - 0.5
	fy := (v+1.0)*0.5*float64(size) - 0.5

	if filter == TexCubemapFilterNearest {
		ix := tcbmClampInt(int(math.Round(fx)), 0, size-1)
		iy := tcbmClampInt(int(math.Round(fy)), 0, size-1)
		off := iy*face.Stride + ix*4
		return face.Pix[off], face.Pix[off+1], face.Pix[off+2], face.Pix[off+3]
	}

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tcbmClampInt(x0, 0, size-1)
	ix1 := tcbmClampInt(x0+1, 0, size-1)
	iy0 := tcbmClampInt(y0, 0, size-1)
	iy1 := tcbmClampInt(y0+1, 0, size-1)

	return tcbmBilinear(face, ix0, iy0, ix1, iy1, tx, ty)
}

func tcbmBilinear(img *image.NRGBA, x0, y0, x1, y1 int, tx, ty float64) (uint8, uint8, uint8, uint8) {
	o00 := y0*img.Stride + x0*4
	o10 := y0*img.Stride + x1*4
	o01 := y1*img.Stride + x0*4
	o11 := y1*img.Stride + x1*4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r := w00*float64(img.Pix[o00]) + w10*float64(img.Pix[o10]) + w01*float64(img.Pix[o01]) + w11*float64(img.Pix[o11])
	g := w00*float64(img.Pix[o00+1]) + w10*float64(img.Pix[o10+1]) + w01*float64(img.Pix[o01+1]) + w11*float64(img.Pix[o11+1])
	b := w00*float64(img.Pix[o00+2]) + w10*float64(img.Pix[o10+2]) + w01*float64(img.Pix[o01+2]) + w11*float64(img.Pix[o11+2])
	a := w00*float64(img.Pix[o00+3]) + w10*float64(img.Pix[o10+3]) + w01*float64(img.Pix[o01+3]) + w11*float64(img.Pix[o11+3])

	return tcbmFloatToU8(r), tcbmFloatToU8(g), tcbmFloatToU8(b), tcbmFloatToU8(a)
}

func tcbmBlit(dst, src *image.NRGBA, dstX, dstY int) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	rowBytes := w * 4
	for y := range h {
		sOff := y * src.Stride
		dOff := (dstY+y)*dst.Stride + dstX*4
		copy(dst.Pix[dOff:dOff+rowBytes], src.Pix[sOff:sOff+rowBytes])
	}
}

func tcbmBlitRot180(dst, src *image.NRGBA, dstX, dstY int) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	for y := range h {
		sRow := (h - 1 - y) * src.Stride
		dRow := (dstY + y) * dst.Stride
		for x := range w {
			sOff := sRow + (w-1-x)*4
			dOff := dRow + (dstX+x)*4
			dst.Pix[dOff] = src.Pix[sOff]
			dst.Pix[dOff+1] = src.Pix[sOff+1]
			dst.Pix[dOff+2] = src.Pix[sOff+2]
			dst.Pix[dOff+3] = src.Pix[sOff+3]
		}
	}
}

func tcbmCrop(src *image.NRGBA, srcX, srcY, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	rowBytes := w * 4
	for y := range h {
		sOff := (srcY+y)*src.Stride + srcX*4
		dOff := y * out.Stride
		copy(out.Pix[dOff:dOff+rowBytes], src.Pix[sOff:sOff+rowBytes])
	}
	return out
}

func tcbmCropRot180(src *image.NRGBA, srcX, srcY, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sRow := (srcY + h - 1 - y) * src.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + (srcX+w-1-x)*4
			dOff := dRow + x*4
			out.Pix[dOff] = src.Pix[sOff]
			out.Pix[dOff+1] = src.Pix[sOff+1]
			out.Pix[dOff+2] = src.Pix[sOff+2]
			out.Pix[dOff+3] = src.Pix[sOff+3]
		}
	}
	return out
}

func tcbmWrapInt(v, n int) int {
	m := v % n
	if m < 0 {
		m += n
	}
	return m
}

func tcbmClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcbmClampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcbmFloatToU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
