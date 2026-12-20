package mediasprite

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Bevel profiles of TexSpriteLight: the height a pixel takes from its distance to the alpha edge.
const (
	TexSpriteLightProfileRound   = "round"
	TexSpriteLightProfileLinear  = "linear"
	TexSpriteLightProfileFlatTop = "flat-top"
	TexSpriteLightProfilePillow  = "pillow"
)

// Maps TexSpriteLightFile can write, in the order it writes them.
const (
	TexSpriteLightMapNormal    = "normal"
	TexSpriteLightMapSpecular  = "specular"
	TexSpriteLightMapRoughness = "roughness"
	TexSpriteLightMapAO        = "ao"
	TexSpriteLightMapHeight    = "height"
)

// TexSpriteLightMapNames lists every map TexSpriteLightFile can write.
var TexSpriteLightMapNames = []string{TexSpriteLightMapNormal, TexSpriteLightMapSpecular, TexSpriteLightMapRoughness, TexSpriteLightMapAO, TexSpriteLightMapHeight}

// tslAlphaInside is the alpha from which a pixel belongs to the sprite's body.
const tslAlphaInside = 0.5

// TexSpriteLightOptions configures TexSpriteLight. Start from DefaultTexSpriteLightOptions.
type TexSpriteLightOptions struct {
	// Bevel is the width in pixels over which the height rises from the alpha edge; Depth scales the height the bevel reaches, as a fraction of Bevel.
	Bevel   float64
	Profile string
	Depth   float64
	// Relief adds the high-passed luminance (luminance minus its alpha-weighted Gaussian blur of sigma ReliefRadius) times Relief pixels of height inside the sprite.
	Relief       float64
	ReliefRadius float64
	// Mask, when set, is a user height mask the size of the sprite whose luminance times MaskStrength pixels is added inside the sprite (negative carves).
	Mask         image.Image
	MaskStrength float64
	// FlipY writes DirectX normals (green down) instead of OpenGL's (green up).
	FlipY bool
	// Specular is the specular intensity of a lit, unoccluded white pixel; Roughness the roughness of an unoccluded pixel.
	Specular  float64
	Roughness float64
	// AORadius is how far in pixels the occlusion looks for a higher horizon; AOStrength scales the occlusion.
	AORadius   int
	AOStrength float64
	// Frames are the sheet's frame rectangles, each processed alone so no frame sees its neighbours; nil processes the whole image as one frame.
	Frames []image.Rectangle
}

// DefaultTexSpriteLightOptions returns the defaults of kiln texspritelight.
func DefaultTexSpriteLightOptions() TexSpriteLightOptions {
	return TexSpriteLightOptions{
		Bevel:        8,
		Profile:      TexSpriteLightProfileRound,
		Depth:        1,
		ReliefRadius: 2,
		MaskStrength: 4,
		Specular:     0.5,
		Roughness:    0.6,
		AORadius:     4,
		AOStrength:   1,
	}
}

// TexSpriteLightMaps are the lighting maps of a sprite, each the size of the input. Pixels outside the sprite's alpha are flat (normal 0,0,1), unoccluded, not specular and fully rough.
type TexSpriteLightMaps struct {
	// Normal is the tangent-space normal map, OpenGL (green up) unless FlipY.
	Normal *image.NRGBA
	// Specular holds the specular intensity in RGB and the gloss (1 - roughness) in alpha, the layout of Godot's CanvasTexture specular texture.
	Specular  *image.NRGBA
	Roughness *image.NRGBA
	AO        *image.NRGBA
	// Height is the height field normalised to its maximum, white highest, for parallax.
	Height *image.NRGBA
}

// TexSpriteLightReport summarizes TexSpriteLight.
type TexSpriteLightReport struct {
	Input        string            `json:"input,omitempty"`
	Atlas        string            `json:"atlas,omitempty"`
	HeightMask   string            `json:"heightMask,omitempty"`
	Outputs      map[string]string `json:"outputs,omitempty"`
	Width        int               `json:"width"`
	Height       int               `json:"height"`
	Frames       int               `json:"frames"`
	Profile      string            `json:"profile"`
	Bevel        float64           `json:"bevel"`
	Depth        float64           `json:"depth"`
	Relief       float64           `json:"relief"`
	ReliefRadius float64           `json:"reliefRadius"`
	MaskStrength float64           `json:"maskStrength,omitempty"`
	FlipY        bool              `json:"flipY"`
	Specular     float64           `json:"specular"`
	Roughness    float64           `json:"roughness"`
	AORadius     int               `json:"aoRadius"`
	AOStrength   float64           `json:"aoStrength"`
	OpaquePixels int               `json:"opaquePixels"`
	// MaxHeight is the highest point of the height field in pixels, which the height map's white stands for.
	MaxHeight float64 `json:"maxHeight"`
	// MeanNormalZ and MeanAO average the sprite's pixels (alpha at least 0.5).
	MeanNormalZ float64 `json:"meanNormalZ"`
	MeanAO      float64 `json:"meanAO"`
	// TiltedFraction is the fraction of the sprite's pixels whose normal leans more than TexSpriteLightTilt from facing the viewer; near 0, 2D lights shade the sprite almost evenly.
	TiltedFraction float64 `json:"tiltedFraction"`
}

// TexSpriteLightTilt is the lean in degrees from which TiltedFraction counts a pixel's normal as tilted.
const TexSpriteLightTilt = 10

// TexSpriteLight derives lighting maps for a hand-drawn 2D sprite from its alpha: each pixel's distance to the alpha edge, shaped by the bevel profile, is a height field, to which luminance relief and a user height mask add; the normal map is its Sobel gradient (as kiln texheight2normal's), ambient occlusion its horizon-based occlusion above each pixel's tangent plane, and specular and roughness follow the occlusion. Every frame of opts.Frames is processed alone, its border treated as the sprite's edge.
func TexSpriteLight(src image.Image, opts TexSpriteLightOptions) (*TexSpriteLightMaps, TexSpriteLightReport, error) {
	if src == nil {
		return nil, TexSpriteLightReport{}, fmt.Errorf("media: input image is nil")
	}
	if err := tslValidate(opts); err != nil {
		return nil, TexSpriteLightReport{}, err
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSpriteLightReport{}, fmt.Errorf("media: input image is empty")
	}
	var mask *image.NRGBA
	if opts.Mask != nil {
		mask = mediatexpack.InternalToNRGBA(opts.Mask)
		if mw, mh := mask.Bounds().Dx(), mask.Bounds().Dy(); mw != w || mh != h {
			return nil, TexSpriteLightReport{}, fmt.Errorf("media: height mask is %dx%d, the sprite %dx%d", mw, mh, w, h)
		}
	}
	frames := opts.Frames
	if len(frames) == 0 {
		frames = []image.Rectangle{image.Rect(0, 0, w, h)}
	}
	if err := tslCheckFrames(frames, w, h); err != nil {
		return nil, TexSpriteLightReport{}, err
	}

	n := w * h
	heights := make([]float64, n)
	normals := make([][3]float64, n)
	ao := make([]float64, n)
	for i := range n {
		normals[i] = [3]float64{0, 0, 1}
		ao[i] = 1
	}
	for _, r := range frames {
		tslFrame(in, mask, r, opts, heights, normals, ao)
	}

	maps := &TexSpriteLightMaps{
		Normal:    image.NewNRGBA(image.Rect(0, 0, w, h)),
		Specular:  image.NewNRGBA(image.Rect(0, 0, w, h)),
		Roughness: image.NewNRGBA(image.Rect(0, 0, w, h)),
		AO:        image.NewNRGBA(image.Rect(0, 0, w, h)),
		Height:    image.NewNRGBA(image.Rect(0, 0, w, h)),
	}
	maxHeight := 0.0
	for _, v := range heights {
		maxHeight = max(maxHeight, v)
	}
	opaque, tilted := 0, 0
	tiltZ := math.Cos(TexSpriteLightTilt * math.Pi / 180)
	sumZ, sumAO := 0.0, 0.0
	for y := range h {
		for x := range w {
			i := y*w + x
			off := y*in.Stride + x*4
			a := float64(in.Pix[off+3]) / 255
			lum := tslLuma(in.Pix[off:])
			nrm := normals[i]
			spec, rough := 0.0, 1.0
			if a >= tslAlphaInside {
				opaque++
				sumZ += nrm[2]
				sumAO += ao[i]
				if nrm[2] < tiltZ {
					tilted++
				}
				spec = mediatexpack.Clamp01(opts.Specular * ao[i] * (0.5 + 0.5*lum))
				rough = mediatexpack.Clamp01(opts.Roughness + (1-ao[i])*(1-opts.Roughness))
			}
			tslPut(maps.Normal, off, mediatexpack.QuantizeU8(nrm[0]*0.5+0.5), mediatexpack.QuantizeU8(nrm[1]*0.5+0.5), mediatexpack.QuantizeU8(nrm[2]*0.5+0.5), 255)
			s := mediatexpack.QuantizeU8(spec)
			tslPut(maps.Specular, off, s, s, s, mediatexpack.QuantizeU8(1-rough))
			g := mediatexpack.QuantizeU8(rough)
			tslPut(maps.Roughness, off, g, g, g, 255)
			g = mediatexpack.QuantizeU8(ao[i])
			tslPut(maps.AO, off, g, g, g, 255)
			g = 0
			if maxHeight > 0 {
				g = mediatexpack.QuantizeU8(max(heights[i], 0) / maxHeight)
			}
			tslPut(maps.Height, off, g, g, g, 255)
		}
	}

	report := TexSpriteLightReport{
		Width:        w,
		Height:       h,
		Frames:       len(frames),
		Profile:      strings.ToLower(strings.TrimSpace(opts.Profile)),
		Bevel:        opts.Bevel,
		Depth:        opts.Depth,
		Relief:       opts.Relief,
		ReliefRadius: opts.ReliefRadius,
		FlipY:        opts.FlipY,
		Specular:     opts.Specular,
		Roughness:    opts.Roughness,
		AORadius:     opts.AORadius,
		AOStrength:   opts.AOStrength,
		OpaquePixels: opaque,
		MaxHeight:    tsdfRound6(maxHeight),
	}
	if mask != nil {
		report.MaskStrength = opts.MaskStrength
	}
	if opaque > 0 {
		report.MeanNormalZ = tsdfRound6(sumZ / float64(opaque))
		report.MeanAO = tsdfRound6(sumAO / float64(opaque))
		report.TiltedFraction = tsdfRound6(float64(tilted) / float64(opaque))
	}
	return maps, report, nil
}

// tslFrame fills heights, normals and ao inside r from the sprite's pixels in r alone.
func tslFrame(in, mask *image.NRGBA, r image.Rectangle, opts TexSpriteLightOptions, heights []float64, normals [][3]float64, ao []float64) {
	fw, fh := r.Dx(), r.Dy()
	sheetW := in.Bounds().Dx()
	fn := fw * fh
	alpha := make([]float64, fn)
	lum := make([]float64, fn)
	inside := make([]bool, fn)
	for y := range fh {
		for x := range fw {
			off := (r.Min.Y+y)*in.Stride + (r.Min.X+x)*4
			i := y*fw + x
			alpha[i] = float64(in.Pix[off+3]) / 255
			lum[i] = tslLuma(in.Pix[off:])
			inside[i] = alpha[i] >= tslAlphaInside
		}
	}

	// Distance of every inside pixel to the nearest outside one, on a grid padded by one transparent pixel so the frame's border is an edge.
	pw, ph := fw+2, fh+2
	f := make([]float64, pw*ph)
	for y := range fh {
		for x := range fw {
			if inside[y*fw+x] {
				f[(y+1)*pw+x+1] = tsdfInf
			}
		}
	}
	distSq := tsdfEDT2D(f, pw, ph, false)
	dist := make([]float64, fn)
	maxDist := 0.0
	for y := range fh {
		for x := range fw {
			i := y*fw + x
			if inside[i] {
				// The edge lies half a pixel outside the last inside pixel.
				dist[i] = math.Sqrt(distSq[(y+1)*pw+x+1]) - 0.5
				maxDist = max(maxDist, dist[i])
			}
		}
	}

	peak := opts.Bevel * opts.Depth
	profile := strings.ToLower(strings.TrimSpace(opts.Profile))
	hf := make([]float64, fn)
	for i := range fn {
		if !inside[i] {
			continue
		}
		var t float64
		if profile == TexSpriteLightProfilePillow {
			t = dist[i] / maxDist
		} else {
			t = mediatexpack.Clamp01(dist[i] / opts.Bevel)
		}
		hf[i] = peak * tslProfile(profile, t)
	}

	if opts.Relief != 0 {
		kernel := mediatexheight2normal.Th2nGaussianKernel(opts.ReliefRadius)
		weighted := make([]float64, fn)
		for i := range fn {
			weighted[i] = lum[i] * alpha[i]
		}
		tmp := make([]float64, fn)
		num := make([]float64, fn)
		den := make([]float64, fn)
		mediatexheight2normal.Th2nBlurSeparable(weighted, tmp, num, fw, fh, kernel, false)
		mediatexheight2normal.Th2nBlurSeparable(alpha, tmp, den, fw, fh, kernel, false)
		for i := range fn {
			if inside[i] && den[i] > 1e-9 {
				// A flat region's high pass is zero up to rounding (about 1e-16, and it differs between amd64 and arm64's fused multiply-add); dropping that noise keeps flat pixels' normals identical with and without relief on every platform.
				if d := lum[i] - num[i]/den[i]; math.Abs(d) > 1e-9 {
					hf[i] += opts.Relief * d
				}
			}
		}
	}

	if mask != nil {
		for y := range fh {
			for x := range fw {
				i := y*fw + x
				if inside[i] {
					off := (r.Min.Y+y)*mask.Stride + (r.Min.X+x)*4
					hf[i] += opts.MaskStrength * tslLuma(mask.Pix[off:]) * float64(mask.Pix[off+3]) / 255
				}
			}
		}
	}

	ySign := 1.0
	if opts.FlipY {
		ySign = -1
	}
	gx := make([]float64, fn)
	gy := make([]float64, fn)
	for y := range fh {
		for x := range fw {
			i := y*fw + x
			gx[i], gy[i] = mediatexheight2normal.Th2nGradient(hf, fw, fh, x, y, mediatexheight2normal.TexHeight2NormalFilterSobel, false)
			nx, ny, nz := -gx[i], gy[i]*ySign, 1.0
			inv := 1 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			normals[(r.Min.Y+y)*sheetW+r.Min.X+x] = [3]float64{nx * inv, ny * inv, nz * inv}
		}
	}

	dirs := tslAODirs
	for y := range fh {
		for x := range fw {
			i := y*fw + x
			heights[(r.Min.Y+y)*sheetW+r.Min.X+x] = hf[i]
			if !inside[i] || opts.AORadius <= 0 || opts.AOStrength == 0 {
				continue
			}
			occ := 0.0
			for _, d := range dirs {
				// Occlusion is how far the horizon rises above the tangent plane along d, so a convex bevel occludes nothing and a crease does.
				tangent := math.Atan(gx[i]*d[0] + gy[i]*d[1])
				horizon := tangent
				for s := 1; s <= opts.AORadius; s++ {
					step := float64(s)
					hs := mediatexpack.TxaoSampleHeight(hf, fw, fh, float64(x)+d[0]*step, float64(y)+d[1]*step, false)
					horizon = max(horizon, math.Atan((hs-hf[i])/step))
				}
				occ += math.Sin(horizon) - math.Sin(tangent)
			}
			ao[(r.Min.Y+y)*sheetW+r.Min.X+x] = mediatexpack.Clamp01(1 - opts.AOStrength*occ/float64(len(dirs)))
		}
	}
}

// tslAODirs are the eight directions the occlusion looks along.
var tslAODirs = func() [][2]float64 {
	d := make([][2]float64, 8)
	for k := range d {
		a := 2 * math.Pi * float64(k) / float64(len(d))
		d[k] = [2]float64{math.Cos(a), math.Sin(a)}
	}
	return d
}()

// tslProfile maps t, the distance to the edge as a fraction of the bevel (of the deepest pixel for pillow), to a height in [0, 1].
func tslProfile(profile string, t float64) float64 {
	switch profile {
	case TexSpriteLightProfileLinear:
		return t
	case TexSpriteLightProfileFlatTop:
		// Smoothstep: a soft shoulder at the edge and at the plateau.
		return t * t * (3 - 2*t)
	default:
		// Quarter circle: steep at the edge, flat at the top.
		u := 1 - t
		return math.Sqrt(max(0, 1-u*u))
	}
}

func tslLuma(p []uint8) float64 {
	return (0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])) / 255
}

func tslPut(img *image.NRGBA, off int, r, g, b, a uint8) {
	img.Pix[off+0] = r
	img.Pix[off+1] = g
	img.Pix[off+2] = b
	img.Pix[off+3] = a
}

func tslValidate(o TexSpriteLightOptions) error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch strings.ToLower(strings.TrimSpace(o.Profile)) {
	case TexSpriteLightProfileRound, TexSpriteLightProfileLinear, TexSpriteLightProfileFlatTop, TexSpriteLightProfilePillow:
	default:
		return fmt.Errorf("media: profile must be %q, %q, %q or %q, got %q", TexSpriteLightProfileRound, TexSpriteLightProfileLinear, TexSpriteLightProfileFlatTop, TexSpriteLightProfilePillow, o.Profile)
	}
	switch {
	case !finite(o.Bevel) || o.Bevel <= 0:
		return fmt.Errorf("media: bevel must be > 0, got %v", o.Bevel)
	case !finite(o.Depth) || o.Depth <= 0:
		return fmt.Errorf("media: depth must be > 0, got %v", o.Depth)
	case !finite(o.Relief):
		return fmt.Errorf("media: relief must be finite, got %v", o.Relief)
	case !finite(o.ReliefRadius) || o.ReliefRadius <= 0:
		return fmt.Errorf("media: relief radius must be > 0, got %v", o.ReliefRadius)
	case !finite(o.MaskStrength):
		return fmt.Errorf("media: mask strength must be finite, got %v", o.MaskStrength)
	case !finite(o.Specular) || o.Specular < 0 || o.Specular > 1:
		return fmt.Errorf("media: specular must be between 0 and 1, got %v", o.Specular)
	case !finite(o.Roughness) || o.Roughness < 0 || o.Roughness > 1:
		return fmt.Errorf("media: roughness must be between 0 and 1, got %v", o.Roughness)
	case o.AORadius < 0 || o.AORadius > 64:
		return fmt.Errorf("media: ao radius must be between 0 and 64, got %d", o.AORadius)
	case !finite(o.AOStrength) || o.AOStrength < 0:
		return fmt.Errorf("media: ao strength must be >= 0, got %v", o.AOStrength)
	}
	return nil
}

func tslCheckFrames(frames []image.Rectangle, w, h int) error {
	bounds := image.Rect(0, 0, w, h)
	for i, r := range frames {
		if r.Empty() || !r.In(bounds) {
			return fmt.Errorf("media: frame %d %v is empty or outside the %dx%d sheet", i, r, w, h)
		}
		for j := range i {
			if frames[j].Overlaps(r) {
				return fmt.Errorf("media: frames %d %v and %d %v overlap", j, frames[j], i, r)
			}
		}
	}
	return nil
}

// SpriteFrameRects reads the frame rectangles, top-left origin, of a sprite sheet of sheetW x sheetH pixels from its atlas JSON: kiln sprite's Kiln and TexturePacker (JSON Hash or Array) atlases and kiln texatlas's json, phaser and unity metadata. Frames that share a rectangle, such as kiln sprite's -mirror frames, are listed once; rotated frames are refused, since their pixels' axes are not the sheet's.
func SpriteFrameRects(data []byte, sheetW, sheetH int) ([]image.Rectangle, error) {
	frames, err := SpriteAtlasFrames(data, sheetW, sheetH)
	if err != nil {
		return nil, err
	}
	rects := make([]image.Rectangle, len(frames))
	for i, f := range frames {
		if f.Rotated {
			return nil, fmt.Errorf("media: atlas frame %q is rotated; pack the sheet without rotation", f.Name)
		}
		rects[i] = f.Rect
	}
	return rects, nil
}

// SpriteAtlasFrame is one frame SpriteAtlasFrames read: its name ("" when the atlas gives none), its rectangle on the sheet, where that rectangle sits in the untrimmed frame (OffsetX, OffsetY in a SourceW x SourceH frame; the rectangle itself when the atlas records no trim), and the pivot as a fraction of the untrimmed frame from its top left, y down, when HasPivot. A Rotated frame is stored turned 90 degrees clockwise, as TexturePacker's JSON and kiln texatlas -rotate store it: Rect is what it covers on the sheet, and the frame itself is Rect.Dy() wide and Rect.Dx() tall (UprightSize).
type SpriteAtlasFrame struct {
	Name             string
	Rect             image.Rectangle
	Rotated          bool
	OffsetX, OffsetY int
	SourceW, SourceH int
	PivotX, PivotY   float64
	HasPivot         bool
}

// UprightSize is the frame's own trimmed size: Rect's, swapped when Rotated.
func (f SpriteAtlasFrame) UprightSize() (int, int) {
	if f.Rotated {
		return f.Rect.Dy(), f.Rect.Dx()
	}
	return f.Rect.Dx(), f.Rect.Dy()
}

// SpriteAtlasFrames reads the frames SpriteFrameRects does, in the same order and rotated ones too, with their names, trim and pivots: TexturePacker's spriteSourceSize, sourceSize and pivot, Kiln's trim, cellWidth, cellHeight, pivotX and pivotY, and kiln texatlas unity's pivot, which is relative to the rectangle and y up.
func SpriteAtlasFrames(data []byte, sheetW, sheetH int) ([]SpriteAtlasFrame, error) {
	type xywh struct {
		X, Y, W, H *int
	}
	type xy struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	type entry struct {
		Name     string `json:"name"`
		Filename string `json:"filename"`
		X        *int   `json:"x"`
		Y        *int   `json:"y"`
		W        *int   `json:"w"`
		H        *int   `json:"h"`
		// Frame is TexturePacker's packed rectangle; Kiln's atlas uses the key for the frame's number.
		Frame            json.RawMessage `json:"frame"`
		Rotated          bool            `json:"rotated"`
		SpriteSourceSize *struct {
			X, Y, W, H int
		} `json:"spriteSourceSize"`
		SourceSize *struct {
			W int `json:"w"`
			H int `json:"h"`
		} `json:"sourceSize"`
		Pivot  *xy      `json:"pivot"`
		PivotX *float64 `json:"pivotX"`
		PivotY *float64 `json:"pivotY"`
		Trim   []int    `json:"trim"`
		Rect   *struct {
			X      int `json:"x"`
			Y      int `json:"y"`
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"rect"`
	}
	var doc struct {
		Frames     json.RawMessage `json:"frames"`
		Sprites    []entry         `json:"sprites"`
		Origin     string          `json:"origin"`
		Trimmed    bool            `json:"trimmed"`
		CellWidth  int             `json:"cellWidth"`
		CellHeight int             `json:"cellHeight"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("media: atlas: %w", err)
	}
	var entries []entry
	if trimmed := strings.TrimSpace(string(doc.Frames)); strings.HasPrefix(trimmed, "{") {
		var hash map[string]entry
		if err := json.Unmarshal(doc.Frames, &hash); err != nil {
			return nil, fmt.Errorf("media: atlas frames: %w", err)
		}
		// A JSON Hash's order is not kept; sort by name so the frames are listed the same way every run.
		names := make([]string, 0, len(hash))
		for name := range hash {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			e := hash[name]
			e.Name = name
			entries = append(entries, e)
		}
	} else if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(doc.Frames, &entries); err != nil {
			return nil, fmt.Errorf("media: atlas frames: %w", err)
		}
	}
	entries = append(entries, doc.Sprites...)
	if len(entries) == 0 {
		return nil, fmt.Errorf("media: atlas lists no frames (want frames or sprites)")
	}

	var frames []SpriteAtlasFrame
	for i, e := range entries {
		var fr xywh
		if strings.HasPrefix(strings.TrimSpace(string(e.Frame)), "{") {
			if err := json.Unmarshal(e.Frame, &fr); err != nil {
				return nil, fmt.Errorf("media: atlas frame %d: %w", i, err)
			}
		}
		var r image.Rectangle
		var unityPivot bool
		switch {
		case fr.X != nil && fr.Y != nil && fr.W != nil && fr.H != nil:
			// A rotated frame's w and h are its own; it covers h x w pixels of the sheet.
			w, h := *fr.W, *fr.H
			if e.Rotated {
				w, h = h, w
			}
			r = image.Rect(*fr.X, *fr.Y, *fr.X+w, *fr.Y+h)
		case e.Rect != nil:
			if e.Rotated {
				return nil, fmt.Errorf("media: atlas frame %d is rotated but gives a Unity rect", i)
			}
			y := e.Rect.Y
			if strings.EqualFold(doc.Origin, "bottom-left") {
				y = sheetH - e.Rect.Y - e.Rect.Height
			}
			r = image.Rect(e.Rect.X, y, e.Rect.X+e.Rect.Width, y+e.Rect.Height)
			unityPivot = true
		case e.X != nil && e.Y != nil && e.W != nil && e.H != nil:
			w, h := *e.W, *e.H
			if e.Rotated {
				w, h = h, w
			}
			r = image.Rect(*e.X, *e.Y, *e.X+w, *e.Y+h)
		default:
			return nil, fmt.Errorf("media: atlas frame %d has no rectangle", i)
		}
		if slices.ContainsFunc(frames, func(f SpriteAtlasFrame) bool { return f.Rect == r }) {
			continue
		}
		f := SpriteAtlasFrame{Name: e.Name, Rect: r, Rotated: e.Rotated}
		uw, uh := f.UprightSize()
		f.SourceW, f.SourceH = uw, uh
		if f.Name == "" {
			f.Name = e.Filename
		}
		switch {
		case unityPivot:
			// Unity's sprite is the rectangle itself, its pivot a fraction of it from the bottom left.
			if e.Pivot != nil {
				f.PivotX, f.PivotY, f.HasPivot = e.Pivot.X, 1-e.Pivot.Y, true
			}
		case e.SpriteSourceSize != nil && e.SourceSize != nil:
			f.OffsetX, f.OffsetY, f.SourceW, f.SourceH = e.SpriteSourceSize.X, e.SpriteSourceSize.Y, e.SourceSize.W, e.SourceSize.H
		case doc.Trimmed && len(e.Trim) == 4 && doc.CellWidth > 0 && doc.CellHeight > 0:
			f.OffsetX, f.OffsetY, f.SourceW, f.SourceH = e.Trim[0], e.Trim[1], doc.CellWidth, doc.CellHeight
		}
		if f.OffsetX < 0 || f.OffsetY < 0 || f.OffsetX+uw > f.SourceW || f.OffsetY+uh > f.SourceH {
			f.OffsetX, f.OffsetY, f.SourceW, f.SourceH = 0, 0, uw, uh
		}
		switch {
		case unityPivot:
		case e.Pivot != nil:
			f.PivotX, f.PivotY, f.HasPivot = e.Pivot.X, e.Pivot.Y, true
		case e.PivotX != nil && e.PivotY != nil:
			f.PivotX, f.PivotY, f.HasPivot = *e.PivotX, *e.PivotY, true
		}
		frames = append(frames, f)
	}
	rects := make([]image.Rectangle, len(frames))
	for i, f := range frames {
		rects[i] = f.Rect
	}
	if err := tslCheckFrames(rects, sheetW, sheetH); err != nil {
		return nil, err
	}
	return frames, nil
}

// TexSpriteLightFiles names TexSpriteLightFile's inputs and outputs.
type TexSpriteLightFiles struct {
	// Input is the sprite or sheet PNG; Atlas, when set, its atlas JSON; HeightMask an optional height mask image the size of Input.
	Input      string
	Atlas      string
	HeightMask string
	// OutDir receives <Name>_<map>.png for every map of Maps.
	OutDir string
	Name   string
	Maps   []string
}

// TexSpriteLightInputs is what TexSpriteLightFile read: the decoded sprite, and opts with the height mask and the atlas's frames filled in, so a caller can run TexSpriteLight again on the same inputs.
type TexSpriteLightInputs struct {
	Source  image.Image
	Options TexSpriteLightOptions
}

// TexSpriteLightFile reads files.Input (with its atlas and height mask), runs TexSpriteLight and atomically writes the requested maps as PNGs.
func TexSpriteLightFile(files TexSpriteLightFiles, opts TexSpriteLightOptions) (TexSpriteLightReport, TexSpriteLightInputs, error) {
	if strings.TrimSpace(files.Input) == "" {
		return TexSpriteLightReport{}, TexSpriteLightInputs{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(files.OutDir) == "" || strings.TrimSpace(files.Name) == "" {
		return TexSpriteLightReport{}, TexSpriteLightInputs{}, fmt.Errorf("media: output directory and name are required")
	}
	if len(files.Maps) == 0 {
		return TexSpriteLightReport{}, TexSpriteLightInputs{}, fmt.Errorf("media: no maps requested")
	}
	for _, m := range files.Maps {
		if !slices.Contains(TexSpriteLightMapNames, m) {
			return TexSpriteLightReport{}, TexSpriteLightInputs{}, fmt.Errorf("media: unknown map %q (want %s)", m, strings.Join(TexSpriteLightMapNames, ", "))
		}
	}
	if err := tslValidate(opts); err != nil {
		return TexSpriteLightReport{}, TexSpriteLightInputs{}, err
	}
	src, err := tslDecode(files.Input)
	if err != nil {
		return TexSpriteLightReport{}, TexSpriteLightInputs{}, err
	}
	if files.HeightMask != "" {
		if opts.Mask, err = tslDecode(files.HeightMask); err != nil {
			return TexSpriteLightReport{}, TexSpriteLightInputs{}, err
		}
	}
	if files.Atlas != "" {
		data, err := os.ReadFile(files.Atlas)
		if err != nil {
			return TexSpriteLightReport{}, TexSpriteLightInputs{}, fmt.Errorf("media: read %s: %w", files.Atlas, err)
		}
		b := src.Bounds()
		if opts.Frames, err = SpriteFrameRects(data, b.Dx(), b.Dy()); err != nil {
			return TexSpriteLightReport{}, TexSpriteLightInputs{}, fmt.Errorf("%s: %w", files.Atlas, err)
		}
	}
	maps, report, err := TexSpriteLight(src, opts)
	if err != nil {
		return TexSpriteLightReport{}, TexSpriteLightInputs{}, err
	}
	if err := os.MkdirAll(files.OutDir, 0o755); err != nil {
		return TexSpriteLightReport{}, TexSpriteLightInputs{}, fmt.Errorf("media: mkdir %s: %w", files.OutDir, err)
	}
	report.Outputs = map[string]string{}
	for _, m := range TexSpriteLightMapNames {
		if !slices.Contains(files.Maps, m) {
			continue
		}
		img := map[string]*image.NRGBA{
			TexSpriteLightMapNormal:    maps.Normal,
			TexSpriteLightMapSpecular:  maps.Specular,
			TexSpriteLightMapRoughness: maps.Roughness,
			TexSpriteLightMapAO:        maps.AO,
			TexSpriteLightMapHeight:    maps.Height,
		}[m]
		path := filepath.Join(files.OutDir, files.Name+"_"+m+".png")
		if err := mediaexr.WritePNG(path, img); err != nil {
			return TexSpriteLightReport{}, TexSpriteLightInputs{}, err
		}
		report.Outputs[m] = path
	}
	report.Input = files.Input
	report.Atlas = files.Atlas
	report.HeightMask = files.HeightMask
	return report, TexSpriteLightInputs{Source: src, Options: opts}, nil
}

func tslDecode(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("media: open %s: %w", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("media: decode %s: %w", path, err)
	}
	return img, nil
}
