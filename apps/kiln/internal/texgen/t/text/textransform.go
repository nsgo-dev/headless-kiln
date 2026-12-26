package text

import (
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TextransformCommand = &clikit.Command{
	Name:    "textransform",
	Args:    "<input-image>",
	Summary: "Crop, offset, transpose, flip, rotate, tile or pad a PNG or JPEG texture, in that order, turning the vectors of a normal map with it",
	Define:  clikit.OneInput(txfmDefine),
}

type txfmResult struct {
	clikit.Result
	mediatexwear.TexTransformReport
}

func txfmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		cropStr   string
		offsetStr string
		transpose bool
		flipH     bool
		flipV     bool
		rotateDeg int
		normalMap bool
		directX   bool
		flipY     bool
		tileStr   string
		padStr    string
		padMode   string
		out       string
		asJSON    bool
	)

	fs.StringVar(&cropStr, "crop", "", "crop rectangle `x,y,w,h` in pixels")
	fs.StringVar(&offsetStr, "offset", "", "toroidal offset roll `dx,dy` in pixels (negative allowed)")
	fs.BoolVar(&transpose, "transpose", false, "swap the X and Y axes, before the flips and the rotation")
	fs.BoolVar(&flipH, "flip-h", false, "flip image horizontally, before the rotation")
	fs.BoolVar(&flipV, "flip-v", false, "flip image vertically, before the rotation")
	fs.IntVar(&rotateDeg, "rotate", 0, "clockwise rotation `degrees`, a multiple of 90")
	fs.BoolVar(&normalMap, "normal-map", false, "the image is a tangent-space normal map: turn its vectors as -transpose, -flip-h, -flip-v and -rotate turn the image")
	fs.BoolVar(&directX, "directx", false, "with -normal-map, read green as DirectX's -Y instead of OpenGL's +Y")
	fs.BoolVar(&flipY, "flip-y", false, "invert green, converting a normal map between OpenGL and DirectX")
	fs.StringVar(&tileStr, "tile", "1x1", "tile repeat `NxM` (each 1..16)")
	fs.StringVar(&padStr, "pad", "", "canvas padding `l,t,r,b` or uniform N in pixels (>= 0)")
	fs.StringVar(&padMode, "pad-mode", "transparent", "pad fill `mode` (transparent, clamp, #RRGGBB or #RRGGBBAA)")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("textransform takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("textransform needs -o <output-image>")
		}

		opts := mediatexwear.DefaultTexTransformOptions()
		opts.Transpose = transpose
		opts.NormalMap = normalMap
		opts.DirectX = directX
		opts.FlipY = flipY
		opts.FlipH = flipH
		opts.FlipV = flipV

		if strings.TrimSpace(cropStr) != "" {
			crop, err := txfmParseCrop(cropStr)
			if err != nil {
				return clikit.Usagef("-crop: %v", err)
			}
			opts.Crop = crop
			opts.HasCrop = true
		}

		if strings.TrimSpace(offsetStr) != "" {
			dx, dy, err := txfmParseOffset(offsetStr)
			if err != nil {
				return clikit.Usagef("-offset: %v", err)
			}
			opts.OffsetX = dx
			opts.OffsetY = dy
		}

		if rotateDeg%90 != 0 {
			return clikit.Usagef("-rotate must be a multiple of 90, got %d", rotateDeg)
		}
		opts.RotateDeg = rotateDeg
		if directX && !normalMap {
			return clikit.Usagef("-directx says how to read a normal map: add -normal-map, or use -flip-y to convert one between OpenGL and DirectX")
		}

		if strings.TrimSpace(tileStr) != "" {
			tx, ty, err := txfmParseTile(tileStr)
			if err != nil {
				return clikit.Usagef("-tile: %v", err)
			}
			opts.TileX = tx
			opts.TileY = ty
		}

		if strings.TrimSpace(padStr) != "" {
			pad, err := txfmParsePad(padStr)
			if err != nil {
				return clikit.Usagef("-pad: %v", err)
			}
			opts.Pad = pad
		}

		canonicalPadMode, err := mediatexwear.ParseTexTransformPadMode(padMode)
		if err != nil {
			return clikit.Usagef("-pad-mode: %v", err)
		}
		opts.PadMode = canonicalPadMode

		report, err := mediatexwear.TransformTextureFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := txfmResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "textransform"},
			TexTransformReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, transpose=%t, flipH=%t, flipV=%t, rotate=%d, normalMap=%t, flipY=%t, tile=%dx%d)\n",
				report.Output, report.WidthBefore, report.HeightBefore, report.WidthAfter, report.HeightAfter,
				report.Transpose, report.FlipH, report.FlipV, report.RotateDeg, report.NormalMap, report.FlipY, report.TileX, report.TileY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txfmParseCrop(s string) ([4]int, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 4 {
		return [4]int{}, fmt.Errorf("want x,y,w,h (4 integers), got %q", s)
	}
	var out [4]int
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return [4]int{}, fmt.Errorf("invalid integer %q in %q", p, s)
		}
		out[i] = v
	}
	if out[0] < 0 || out[1] < 0 || out[2] <= 0 || out[3] <= 0 {
		return [4]int{}, fmt.Errorf("x,y must be >= 0 and w,h must be > 0, got %q", s)
	}
	return out, nil
}

func txfmParseOffset(s string) (int, int, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("want dx,dy (2 integers), got %q", s)
	}
	dx, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid dx %q in %q", parts[0], s)
	}
	dy, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid dy %q in %q", parts[1], s)
	}
	return dx, dy, nil
}

func txfmParseTile(s string) (int, int, error) {
	xs, ys, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	if !ok {
		return 0, 0, fmt.Errorf("want NxM (such as 2x2), got %q", s)
	}
	tx, errX := strconv.Atoi(strings.TrimSpace(xs))
	ty, errY := strconv.Atoi(strings.TrimSpace(ys))
	if errX != nil || errY != nil {
		return 0, 0, fmt.Errorf("want NxM with whole numbers, got %q", s)
	}
	if tx < 1 || tx > 16 || ty < 1 || ty > 16 {
		return 0, 0, fmt.Errorf("tile factors must be between 1 and 16, got %dx%d", tx, ty)
	}
	return tx, ty, nil
}

func txfmParsePad(s string) ([4]int, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) == 1 {
		v, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || v < 0 {
			return [4]int{}, fmt.Errorf("want non-negative integer N or l,t,r,b, got %q", s)
		}
		return [4]int{v, v, v, v}, nil
	}
	if len(parts) != 4 {
		return [4]int{}, fmt.Errorf("want N or l,t,r,b (1 or 4 integers), got %q", s)
	}
	var out [4]int
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v < 0 {
			return [4]int{}, fmt.Errorf("pad values must be >= 0, got %q", s)
		}
		out[i] = v
	}
	return out, nil
}
