package texw

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexwaveCommand = &clikit.Command{
	Name:    "texwave",
	Summary: "Generate 2D-seamless procedural wave textures (wood grain, marble veins, sand dunes, ripples)",
	Define:  twavDefine,
}

type twavResult struct {
	clikit.Result
	mediatexwear.TexWaveReport
}

func twavDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		typeStr         string
		dirStr          string
		profileStr      string
		width           int
		height          int
		sizeStr         string
		scale           int
		distortion      float64
		detail          int
		detailScale     int
		detailRoughness float64
		phase           float64
		seed            int64
		colorA          string
		colorB          string
		invert          bool
		out             string
		asJSON          bool
	)

	fs.StringVar(&typeStr, "type", string(mediatexwear.DefaultTexWaveType), "wave `type` ("+strings.Join(mediatexwear.ListTexWaveTypes(), ", ")+")")
	fs.StringVar(&dirStr, "direction", string(mediatexwear.DefaultTexWaveDirection), "wave orientation `axis` ("+strings.Join(mediatexwear.ListTexWaveDirections(), ", ")+")")
	fs.StringVar(&profileStr, "profile", string(mediatexwear.DefaultTexWaveProfile), "periodic wave `profile` ("+strings.Join(mediatexwear.ListTexWaveProfiles(), ", ")+")")
	fs.IntVar(&width, "width", mediatexwear.DefaultTexWaveWidth, fmt.Sprintf("output width in `pixels` (%d..%d)", mediatexwear.MinTexWaveDim, mediatexwear.MaxTexWaveDim))
	fs.IntVar(&height, "height", mediatexwear.DefaultTexWaveHeight, fmt.Sprintf("output height in `pixels` (%d..%d)", mediatexwear.MinTexWaveDim, mediatexwear.MaxTexWaveDim))
	fs.StringVar(&sizeStr, "size", "", fmt.Sprintf("shorthand output size `N|WxH` in pixels (%d..%d; overridden by -width/-height)", mediatexwear.MinTexWaveDim, mediatexwear.MaxTexWaveDim))
	fs.IntVar(&scale, "scale", mediatexwear.DefaultTexWaveScale, fmt.Sprintf("integer periodic wave `frequency` (%d..%d)", mediatexwear.MinTexWaveScale, mediatexwear.MaxTexWaveScale))
	fs.Float64Var(&distortion, "distortion", mediatexwear.DefaultTexWaveDistortion, fmt.Sprintf("periodic fBM phase warp `amount` (%g..%g)", mediatexwear.MinTexWaveDistortion, mediatexwear.MaxTexWaveDistortion))
	fs.IntVar(&detail, "detail", mediatexwear.DefaultTexWaveDetail, fmt.Sprintf("distortion fBM `octaves` (%d..%d)", mediatexwear.MinTexWaveDetail, mediatexwear.MaxTexWaveDetail))
	fs.IntVar(&detailScale, "detail-scale", mediatexwear.DefaultTexWaveDetailScale, fmt.Sprintf("integer distortion frequency `multiplier` (%d..%d)", mediatexwear.MinTexWaveDetailScale, mediatexwear.MaxTexWaveDetailScale))
	fs.Float64Var(&detailRoughness, "detail-roughness", mediatexwear.DefaultTexWaveDetailRoughness, fmt.Sprintf("distortion octave `roughness` (%g..%g)", mediatexwear.MinTexWaveDetailRoughness, mediatexwear.MaxTexWaveDetailRoughness))
	fs.Float64Var(&phase, "phase", mediatexwear.DefaultTexWavePhase, "wave phase `offset` in radians")
	fs.Int64Var(&seed, "seed", mediatexwear.DefaultTexWaveSeed, "deterministic RNG `seed` for distortion")
	fs.StringVar(&colorA, "color-a", mediatexwear.DefaultTexWaveColorA, "low-value hex `color` (#RRGGBB)")
	fs.StringVar(&colorB, "color-b", mediatexwear.DefaultTexWaveColorB, "high-value hex `color` (#RRGGBB)")
	fs.BoolVar(&invert, "invert", false, "invert output values (1 - x)")
	fs.StringVar(&out, "o", "", "output wave PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex wave takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex wave requires -o <output.png>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if strings.TrimSpace(sizeStr) != "" {
			sw, sh, err := twavParseSize(sizeStr)
			if err != nil {
				return clikit.Usagef("-size: %v", err)
			}
			if !set["width"] {
				width = sw
			}
			if !set["height"] {
				height = sh
			}
		}

		waveType, err := mediatexwear.ParseTexWaveType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		dir, err := mediatexwear.ParseTexWaveDirection(dirStr)
		if err != nil {
			return clikit.Usagef("-direction: %v", err)
		}
		profile, err := mediatexwear.ParseTexWaveProfile(profileStr)
		if err != nil {
			return clikit.Usagef("-profile: %v", err)
		}
		if err := twavCheckIntRange("width", width, mediatexwear.MinTexWaveDim, mediatexwear.MaxTexWaveDim); err != nil {
			return err
		}
		if err := twavCheckIntRange("height", height, mediatexwear.MinTexWaveDim, mediatexwear.MaxTexWaveDim); err != nil {
			return err
		}
		if err := twavCheckIntRange("scale", scale, mediatexwear.MinTexWaveScale, mediatexwear.MaxTexWaveScale); err != nil {
			return err
		}
		if err := twavCheckFloatRange("distortion", distortion, mediatexwear.MinTexWaveDistortion, mediatexwear.MaxTexWaveDistortion); err != nil {
			return err
		}
		if err := twavCheckIntRange("detail", detail, mediatexwear.MinTexWaveDetail, mediatexwear.MaxTexWaveDetail); err != nil {
			return err
		}
		if err := twavCheckIntRange("detail-scale", detailScale, mediatexwear.MinTexWaveDetailScale, mediatexwear.MaxTexWaveDetailScale); err != nil {
			return err
		}
		if err := twavCheckFloatRange("detail-roughness", detailRoughness, mediatexwear.MinTexWaveDetailRoughness, mediatexwear.MaxTexWaveDetailRoughness); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}
		if err := twavCheckHex("color-a", colorA); err != nil {
			return err
		}
		if err := twavCheckHex("color-b", colorB); err != nil {
			return err
		}

		opts := mediatexwear.TexWaveOptions{
			Type:            waveType,
			Direction:       dir,
			Profile:         profile,
			Width:           width,
			Height:          height,
			Scale:           scale,
			Distortion:      distortion,
			Detail:          detail,
			DetailScale:     detailScale,
			DetailRoughness: detailRoughness,
			Phase:           phase,
			Seed:            seed,
			ColorA:          colorA,
			ColorB:          colorB,
			Invert:          invert,
		}

		report, err := mediatexwear.GenerateTexWaveFile(out, opts)
		if err != nil {
			return err
		}

		doc := twavResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texwave"},
			TexWaveReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s/%s/%s %dx%d, scale=%d, distortion=%.2f, seed=%d, luma=%.3f, seam=%.4f)\n",
				report.Output, report.Type, report.Direction, report.Profile,
				report.Width, report.Height, report.Scale, report.Distortion, report.Seed,
				report.MeanLuma, report.SeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twavParseSize(raw string) (int, int, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if ws, hs, ok := strings.Cut(s, "x"); ok {
		w, errW := strconv.Atoi(strings.TrimSpace(ws))
		h, errH := strconv.Atoi(strings.TrimSpace(hs))
		if errW != nil || errH != nil {
			return 0, 0, fmt.Errorf("want N or WxH with whole numbers, got %q", raw)
		}
		return w, h, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, 0, fmt.Errorf("want N or WxH with whole numbers, got %q", raw)
	}
	return n, n, nil
}

func twavCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twavCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func twavCheckHex(name, s string) error {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 3 && len(raw) != 6 {
		return clikit.Usagef("-%s must be a hex color (#RRGGBB), got %q", name, s)
	}
	for i := range len(raw) {
		c := raw[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return clikit.Usagef("-%s must be a hex color (#RRGGBB), got %q", name, s)
		}
	}
	return nil
}
