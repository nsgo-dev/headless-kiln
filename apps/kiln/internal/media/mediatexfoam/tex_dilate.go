package mediatexfoam

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// DilateMode selects how valid foreground pixels are identified before dilation.
type DilateMode string

const (
	DilateModeAlpha DilateMode = "alpha"
	DilateModeColor DilateMode = "color"
	DilateModeMask  DilateMode = "mask"
)

func lumaRec709(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// ParseDilateMode parses a dilation foreground-detection mode name.
func ParseDilateMode(s string) (DilateMode, error) {
	m := DilateMode(strings.ToLower(strings.TrimSpace(s)))
	switch m {
	case DilateModeAlpha, DilateModeColor, DilateModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want alpha, color or mask)", s)
	}
}

// DilateMethod selects how foreground colors are propagated into empty background pixels.
type DilateMethod string

const (
	DilateMethodDiffusion DilateMethod = "diffusion"
	DilateMethodNearest   DilateMethod = "nearest"
)

// ParseDilateMethod parses a dilation propagation method name.
func ParseDilateMethod(s string) (DilateMethod, error) {
	m := DilateMethod(strings.ToLower(strings.TrimSpace(s)))
	switch m {
	case DilateMethodDiffusion, DilateMethodNearest:
		return m, nil
	default:
		return "", fmt.Errorf("unknown method %q (want diffusion or nearest)", s)
	}
}

// DefaultDilateMargin is the default UV island edge padding distance in pixels.
const DefaultDilateMargin = 16

// DefaultDilateBGTolerance is the default RGB Euclidean distance tolerance in color mode.
const DefaultDilateBGTolerance = 8.0

const tdilDiagWeight = 0.7071

// DilateOptions configures DilateTexture. Zero values select defaults unless the
// corresponding *Set flag is true.
type DilateOptions struct {
	Mode      DilateMode
	Method    DilateMethod
	Margin    int
	MarginSet bool
	// AlphaThreshold is the lowest alpha a pixel needs to count as foreground in alpha mode (1..255); 0 means 1.
	AlphaThreshold int
	BGColor        color.NRGBA
	BGTolerance    float64
	BGToleranceSet bool
	Mask           image.Image
	KeepAlpha      bool
	KeepAlphaSet   bool
	Wrap           bool
}

// DilateReport summarizes the outcome of DilateTexture.
type DilateReport struct {
	Width                int          `json:"width"`
	Height               int          `json:"height"`
	Mode                 DilateMode   `json:"mode"`
	Method               DilateMethod `json:"method"`
	Margin               int          `json:"margin"`
	KeepAlpha            bool         `json:"keepAlpha"`
	ForegroundPixels     int          `json:"foregroundPixels"`
	PixelsFilled         int          `json:"pixelsFilled"`
	PixelsRemainingEmpty int          `json:"pixelsRemainingEmpty"`
	PassesRun            int          `json:"passesRun"`
}

// DilateTexture extends foreground island RGB colors outward into empty background
// pixels by a configurable margin, eliminating dark mipmap halos and UV seam bleeding
// without modifying any original foreground pixel.
func DilateTexture(img image.Image, opts DilateOptions) (*image.NRGBA, DilateReport, error) {
	if img == nil {
		return nil, DilateReport{}, fmt.Errorf("media: input image is nil")
	}
	src := mediatexpack.InternalToNRGBA(img)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, DilateReport{}, fmt.Errorf("media: input image is empty")
	}

	mode := opts.Mode
	if mode == "" {
		mode = DilateModeAlpha
	}
	var err error
	if mode, err = ParseDilateMode(string(mode)); err != nil {
		return nil, DilateReport{}, fmt.Errorf("media: %w", err)
	}

	method := opts.Method
	if method == "" {
		method = DilateMethodDiffusion
	}
	if method, err = ParseDilateMethod(string(method)); err != nil {
		return nil, DilateReport{}, fmt.Errorf("media: %w", err)
	}

	margin := opts.Margin
	if !opts.MarginSet && margin == 0 {
		margin = DefaultDilateMargin
	}
	if margin < 0 {
		return nil, DilateReport{}, fmt.Errorf("media: margin must be >= 0, got %d", margin)
	}

	alphaThreshold := opts.AlphaThreshold
	if alphaThreshold == 0 {
		alphaThreshold = 1
	}
	if alphaThreshold < 1 || alphaThreshold > 255 {
		return nil, DilateReport{}, fmt.Errorf("media: alpha threshold must be between 1 and 255, got %d", opts.AlphaThreshold)
	}

	bgTol := opts.BGTolerance
	if !opts.BGToleranceSet && bgTol == 0 {
		bgTol = DefaultDilateBGTolerance
	}
	if math.IsNaN(bgTol) || math.IsInf(bgTol, 0) || bgTol < 0 {
		return nil, DilateReport{}, fmt.Errorf("media: bg tolerance must be >= 0, got %v", bgTol)
	}

	keepAlpha := mode == DilateModeAlpha
	if opts.KeepAlphaSet {
		keepAlpha = opts.KeepAlpha
	}

	valid, fgCount, err := tdilBuildMask(src, mode, uint8(alphaThreshold), opts.BGColor, bgTol, opts.Mask)
	if err != nil {
		return nil, DilateReport{}, err
	}

	total := w * h
	emptyCount := total - fgCount
	rep := DilateReport{
		Width:                w,
		Height:               h,
		Mode:                 mode,
		Method:               method,
		Margin:               margin,
		KeepAlpha:            keepAlpha,
		ForegroundPixels:     fgCount,
		PixelsRemainingEmpty: emptyCount,
	}

	if fgCount == 0 || emptyCount == 0 {
		return mediatexpack.CloneNRGBA(src), rep, nil
	}

	var out *image.NRGBA
	var filled, passes int
	switch method {
	case DilateMethodDiffusion:
		out, filled, passes = tdilRunDiffusion(src, valid, margin, keepAlpha, opts.Wrap)
	case DilateMethodNearest:
		out, filled, passes = tdilRunNearest(src, valid, margin, keepAlpha, opts.Wrap)
	}

	rep.PixelsFilled = filled
	rep.PixelsRemainingEmpty = emptyCount - filled
	rep.PassesRun = passes
	return out, rep, nil
}

func tdilBuildMask(src *image.NRGBA, mode DilateMode, alphaThreshold uint8, bg color.NRGBA, bgTol float64, maskImg image.Image) ([]bool, int, error) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	valid := make([]bool, w*h)
	fgCount := 0

	switch mode {
	case DilateModeAlpha:
		for y := range h {
			rowOff := y * src.Stride
			dstRow := y * w
			for x := range w {
				if src.Pix[rowOff+x*4+3] >= alphaThreshold {
					valid[dstRow+x] = true
					fgCount++
				}
			}
		}

	case DilateModeColor:
		tolSq := bgTol * bgTol
		br, bgG, bb := float64(bg.R), float64(bg.G), float64(bg.B)
		for y := range h {
			rowOff := y * src.Stride
			dstRow := y * w
			for x := range w {
				o := rowOff + x*4
				dr := float64(src.Pix[o+0]) - br
				dg := float64(src.Pix[o+1]) - bgG
				db := float64(src.Pix[o+2]) - bb
				if dr*dr+dg*dg+db*db > tolSq {
					valid[dstRow+x] = true
					fgCount++
				}
			}
		}

	case DilateModeMask:
		if maskImg == nil {
			return nil, 0, fmt.Errorf("media: mask image is required in mask mode")
		}
		mask := mediatexpack.InternalToNRGBA(maskImg)
		mw, mh := mask.Bounds().Dx(), mask.Bounds().Dy()
		if mw != w || mh != h {
			return nil, 0, fmt.Errorf("media: mask dimensions %dx%d do not match input %dx%d", mw, mh, w, h)
		}
		for y := range h {
			rowOff := y * mask.Stride
			dstRow := y * w
			for x := range w {
				o := rowOff + x*4
				r := float64(mask.Pix[o+0]) / 255.0
				g := float64(mask.Pix[o+1]) / 255.0
				b := float64(mask.Pix[o+2]) / 255.0
				if lumaRec709(r, g, b) > 0.5 {
					valid[dstRow+x] = true
					fgCount++
				}
			}
		}
	}

	return valid, fgCount, nil
}

type tdilNeighbor struct {
	dx, dy int
	weight float64
}

var tdilNeighbors = [8]tdilNeighbor{
	{-1, -1, tdilDiagWeight},
	{0, -1, 1.0},
	{1, -1, tdilDiagWeight},
	{-1, 0, 1.0},
	{1, 0, 1.0},
	{-1, 1, tdilDiagWeight},
	{0, 1, 1.0},
	{1, 1, tdilDiagWeight},
}

func tdilStepCoord(v, n int, wrap bool) (int, bool) {
	if v >= 0 && v < n {
		return v, true
	}
	if !wrap {
		return 0, false
	}
	r := v % n
	if r < 0 {
		r += n
	}
	return r, true
}

func tdilRunDiffusion(src *image.NRGBA, initValid []bool, margin int, keepAlpha, wrap bool) (*image.NRGBA, int, int) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := mediatexpack.CloneNRGBA(src)

	valid := make([]bool, len(initValid))
	copy(valid, initValid)
	inQueue := make([]bool, len(initValid))

	var frontier []int
	for y := range h {
		for x := range w {
			idx := y*w + x
			if valid[idx] {
				continue
			}
			for _, nb := range tdilNeighbors {
				nx, okX := tdilStepCoord(x+nb.dx, w, wrap)
				ny, okY := tdilStepCoord(y+nb.dy, h, wrap)
				if okX && okY && valid[ny*w+nx] {
					inQueue[idx] = true
					frontier = append(frontier, idx)
					break
				}
			}
		}
	}

	type tdilPixelUpdate struct {
		idx     int
		r, g, b uint8
	}

	filled := 0
	passes := 0
	var updates []tdilPixelUpdate
	var nextFrontier []int

	for len(frontier) > 0 && (margin == 0 || passes < margin) {
		updates = updates[:0]
		for _, idx := range frontier {
			x := idx % w
			y := idx / w
			var sr, sg, sb, sw float64
			for _, nb := range tdilNeighbors {
				nx, okX := tdilStepCoord(x+nb.dx, w, wrap)
				ny, okY := tdilStepCoord(y+nb.dy, h, wrap)
				if !okX || !okY {
					continue
				}
				if !valid[ny*w+nx] {
					continue
				}
				no := ny*out.Stride + nx*4
				sr += float64(out.Pix[no+0]) * nb.weight
				sg += float64(out.Pix[no+1]) * nb.weight
				sb += float64(out.Pix[no+2]) * nb.weight
				sw += nb.weight
			}
			if sw > 0 {
				updates = append(updates, tdilPixelUpdate{
					idx: idx,
					r:   tdilRoundU8(sr / sw),
					g:   tdilRoundU8(sg / sw),
					b:   tdilRoundU8(sb / sw),
				})
			}
		}

		if len(updates) == 0 {
			break
		}

		for _, u := range updates {
			x := u.idx % w
			y := u.idx / w
			o := y*out.Stride + x*4
			out.Pix[o+0] = u.r
			out.Pix[o+1] = u.g
			out.Pix[o+2] = u.b
			if !keepAlpha {
				out.Pix[o+3] = 255
			}
			valid[u.idx] = true
		}

		filled += len(updates)
		passes++

		if margin > 0 && passes >= margin {
			break
		}

		nextFrontier = nextFrontier[:0]
		for _, u := range updates {
			x := u.idx % w
			y := u.idx / w
			for _, nb := range tdilNeighbors {
				nx, okX := tdilStepCoord(x+nb.dx, w, wrap)
				ny, okY := tdilStepCoord(y+nb.dy, h, wrap)
				if !okX || !okY {
					continue
				}
				nIdx := ny*w + nx
				if !valid[nIdx] && !inQueue[nIdx] {
					inQueue[nIdx] = true
					nextFrontier = append(nextFrontier, nIdx)
				}
			}
		}
		frontier, nextFrontier = nextFrontier, frontier
	}

	return out, filled, passes
}

func tdilRunNearest(src *image.NRGBA, initValid []bool, margin int, keepAlpha, wrap bool) (*image.NRGBA, int, int) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	n := w * h

	curX := make([]int32, n)
	curY := make([]int32, n)
	nextX := make([]int32, n)
	nextY := make([]int32, n)

	for y := range h {
		row := y * w
		for x := range w {
			idx := row + x
			if initValid[idx] {
				curX[idx] = int32(x)
				curY[idx] = int32(y)
			} else {
				curX[idx] = -1
				curY[idx] = -1
			}
		}
	}

	maxDim := max(w, h)
	var steps []int
	if maxDim > 1 {
		step := 1
		for step*2 < maxDim {
			step *= 2
		}
		for s := step; s >= 1; s /= 2 {
			steps = append(steps, s)
		}
		// JFA+1 refinement pass eliminates Voronoi boundary errors.
		steps = append(steps, 1)
	}

	passes := 0
	for _, step := range steps {
		passes++
		for y := range h {
			row := y * w
			for x := range w {
				idx := row + x
				if initValid[idx] {
					nextX[idx] = curX[idx]
					nextY[idx] = curY[idx]
					continue
				}

				bestX := curX[idx]
				bestY := curY[idx]
				bestD2 := math.MaxInt
				if bestX >= 0 {
					bestD2 = tdilDistSq(x, y, int(bestX), int(bestY), w, h, wrap)
				}

				for dy := -1; dy <= 1; dy++ {
					ny, okY := tdilStepCoord(y+dy*step, h, wrap)
					if !okY {
						continue
					}
					nRow := ny * w
					for dx := -1; dx <= 1; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						nx, okX := tdilStepCoord(x+dx*step, w, wrap)
						if !okX {
							continue
						}
						nIdx := nRow + nx
						sx := curX[nIdx]
						if sx < 0 {
							continue
						}
						sy := curY[nIdx]
						d2 := tdilDistSq(x, y, int(sx), int(sy), w, h, wrap)
						if d2 < bestD2 || (d2 == bestD2 && (sy < bestY || (sy == bestY && sx < bestX))) {
							bestD2 = d2
							bestX = sx
							bestY = sy
						}
					}
				}

				nextX[idx] = bestX
				nextY[idx] = bestY
			}
		}
		curX, nextX = nextX, curX
		curY, nextY = nextY, curY
	}

	out := mediatexpack.CloneNRGBA(src)
	maxD2 := margin * margin
	filled := 0

	for y := range h {
		row := y * w
		rowOff := y * out.Stride
		for x := range w {
			idx := row + x
			if initValid[idx] {
				continue
			}
			sx := int(curX[idx])
			sy := int(curY[idx])
			if sx < 0 || sy < 0 {
				continue
			}
			if margin > 0 && tdilDistSq(x, y, sx, sy, w, h, wrap) > maxD2 {
				continue
			}
			so := sy*src.Stride + sx*4
			do := rowOff + x*4
			out.Pix[do+0] = src.Pix[so+0]
			out.Pix[do+1] = src.Pix[so+1]
			out.Pix[do+2] = src.Pix[so+2]
			if !keepAlpha {
				out.Pix[do+3] = 255
			}
			filled++
		}
	}

	return out, filled, passes
}

func tdilDistSq(x, y, sx, sy, w, h int, wrap bool) int {
	dx := x - sx
	if dx < 0 {
		dx = -dx
	}
	dy := y - sy
	if dy < 0 {
		dy = -dy
	}
	if wrap {
		if w-dx < dx {
			dx = w - dx
		}
		if h-dy < dy {
			dy = h - dy
		}
	}
	return dx*dx + dy*dy
}

func tdilRoundU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
