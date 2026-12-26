package clitexpack

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexpackCommand = &cliassemble2.Command{
	Name:    "texpack",
	Summary: "Pack PBR texture channels (ORM, RMA, MRA, Unity mask or metallic-smoothness, albedo and alpha), convert DirectX/OpenGL normal maps and dilate alpha seams",
	Define:  defineTexpack,
}

type TexpackResult struct {
	clicore.JSONResult
	Mode           string            `json:"mode"`
	Preset         string            `json:"preset,omitempty"`
	File           string            `json:"file"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	POT            bool              `json:"pot,omitempty"`
	Dilate         int               `json:"dilate,omitempty"`
	FlipY          bool              `json:"flipY,omitempty"`
	NormalStrength *float64          `json:"normalStrength,omitempty"`
	Renormalize    bool              `json:"renormalize,omitempty"`
	Channels       map[string]string `json:"channels,omitempty"`
}

func defineTexpack(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		rSpec          string
		gSpec          string
		bSpec          string
		aSpec          string
		preset         string
		aoSpec         string
		roughnessSpec  string
		smoothnessSpec string
		metallicSpec   string
		detailSpec     string
		albedoSpec     string
		alphaSpec      string
		normalPath     string
		flipY          bool
		normalStrength float64
		renormalize    bool
		inPath         string
		targetSize     clicore.Size
		pot            bool
		dilate         int
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.StringVar(&rSpec, "r", "", "red channel `source`: <file>[:r|g|b|a|luma], optional ~ prefix to invert, or constant 0..1")
	fs.StringVar(&gSpec, "g", "", "green channel `source`: <file>[:r|g|b|a|luma], optional ~ prefix to invert, or constant 0..1")
	fs.StringVar(&bSpec, "b", "", "blue channel `source`: <file>[:r|g|b|a|luma], optional ~ prefix to invert, or constant 0..1")
	fs.StringVar(&aSpec, "a", "", "alpha channel `source`: <file>[:r|g|b|a|luma], optional ~ prefix to invert, or constant 0..1 (defaults to 1.0)")
	fs.StringVar(&preset, "preset", "", "PBR channel packing `preset`: orm (R=AO, G=Roughness, B=Metallic), rma (R=Roughness, G=Metallic, B=AO), mra (R=Metallic, G=Roughness, B=AO), unity-mask (HDRP: R=Metallic, G=AO, B=Detail, A=~Roughness), unity-urp (RGB=Metallic, A=~Roughness), albedo-alpha (RGB=Albedo, A=Alpha) or hdrp-detail (R=desaturated -albedo, G=-normal Y, B=~-roughness, A=-normal X)")
	fs.StringVar(&aoSpec, "ao", "", "ambient occlusion `source` for -preset (defaults to 1.0)")
	fs.StringVar(&roughnessSpec, "roughness", "", "roughness `source` for -preset (defaults to 1.0)")
	fs.StringVar(&smoothnessSpec, "smoothness", "", "smoothness or gloss `source` for -preset in place of -roughness, which it is the inverse of")
	fs.StringVar(&metallicSpec, "metallic", "", "metallic `source` for -preset (defaults to 0.0)")
	fs.StringVar(&detailSpec, "detail", "", "detail mask `source` for -preset unity-mask (defaults to 1.0)")
	fs.StringVar(&albedoSpec, "albedo", "", "albedo image `file` for -preset albedo-alpha or hdrp-detail")
	fs.StringVar(&alphaSpec, "alpha", "", "alpha/opacity `source` for -preset albedo-alpha (defaults to 1.0)")
	fs.StringVar(&normalPath, "normal", "", "input normal map `file` to convert (excludes channel packing flags and -preset), or the detail normal map of -preset hdrp-detail")
	fs.BoolVar(&flipY, "flip-y", false, "invert green channel to convert between DirectX (-Y) and OpenGL/glTF (+Y) normal maps")
	fs.Float64Var(&normalStrength, "normal-strength", 1.0, "scale normal XY tangent slope by `factor` (>= 0) and re-normalize; 0 flattens to (0,0,1)")
	fs.BoolVar(&renormalize, "renormalize", false, "re-normalize every normal pixel to unit length 1.0")
	fs.StringVar(&inPath, "in", "", "input image `file` for standalone -dilate, -size or -pow2 processing")
	fs.Var(&targetSize, "size", "output size `N|WxH` (defaults to the largest input image size)")
	fs.BoolVar(&pot, "pow2", false, "round output width and height up to the next power of two")
	fs.IntVar(&dilate, "dilate", 0, "extend non-transparent island RGB outward by `N` pixels into transparent background to prevent mipmap seams")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("texpack takes flags only, got unexpected positional argument %q", args[0])
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("texpack needs -o <out.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o %q must end in .png", out)
		}
		if dilate < 0 {
			return clicore.Usagef("-dilate must be >= 0, got %d", dilate)
		}

		strengthSet := false
		sizeSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "normal-strength":
				strengthSet = true
			case "size":
				sizeSet = true
			}
		})
		if strengthSet && (math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength < 0) {
			return clicore.Usagef("-normal-strength must be >= 0, got %v", normalStrength)
		}

		hasPackFlags := preset != "" || rSpec != "" || gSpec != "" || bSpec != "" || aSpec != "" ||
			aoSpec != "" || roughnessSpec != "" || smoothnessSpec != "" || metallicSpec != "" || detailSpec != "" || albedoSpec != "" || alphaSpec != ""
		if smoothnessSpec != "" {
			if roughnessSpec != "" {
				return clicore.Usagef("-roughness and -smoothness are the inverse of each other; give one of them")
			}
			roughnessSpec = invertSpecString(smoothnessSpec)
		}
		detail := strings.EqualFold(strings.TrimSpace(preset), mediatexpack.TexPackPresetHDRPDetail)
		hasNormal := normalPath != "" && !detail
		hasIn := inPath != ""

		modeCount := 0
		if hasPackFlags {
			modeCount++
		}
		if hasNormal {
			modeCount++
		}
		if hasIn {
			modeCount++
		}
		if modeCount == 0 {
			return clicore.Usagef("texpack needs channel sources (-r/-g/-b/-a or -preset), -normal, or -in")
		}
		if modeCount > 1 {
			return clicore.Usagef("-normal, -in, and channel packing flags (-r/-g/-b/-a/-preset) are mutually exclusive")
		}
		if !hasNormal && (flipY || strengthSet || renormalize) {
			return clicore.Usagef("-flip-y, -normal-strength and -renormalize require -normal <in.png>")
		}

		var w, h int
		if sizeSet {
			w, h = targetSize.W, targetSize.H
		}

		doc := TexpackResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texpack"},
			File:       out,
			POT:        pot,
			Dilate:     dilate,
		}

		var resultImg *image.NRGBA
		var err error

		switch {
		case hasNormal:
			img, derr := DecodeTextureImage(normalPath)
			if derr != nil {
				return derr
			}
			opts := mediatexpack.NormalMapOptions{
				FlipY:       flipY,
				Strength:    normalStrength,
				StrengthSet: strengthSet,
				Renormalize: renormalize,
				Width:       w,
				Height:      h,
				POT:         pot,
				Dilate:      dilate,
			}
			resultImg, err = mediatexpack.ConvertNormalMap(img, opts)
			if err != nil {
				return err
			}
			doc.Mode = "normal"
			doc.FlipY = flipY
			doc.Renormalize = renormalize
			if strengthSet {
				v := normalStrength
				doc.NormalStrength = &v
			}

		case hasIn:
			img, derr := DecodeTextureImage(inPath)
			if derr != nil {
				return derr
			}
			tw, th := w, h
			if tw <= 0 {
				tw = img.Bounds().Dx()
			}
			if th <= 0 {
				th = img.Bounds().Dy()
			}
			if pot {
				tw = mediatexpack.NextPowerOfTwo(tw)
				th = mediatexpack.NextPowerOfTwo(th)
			}
			resultImg = mediatexpack.ResizeBilinearNRGBA(img, tw, th)
			if dilate > 0 {
				resultImg = mediatexpack.DilateAlpha(resultImg, dilate, 0)
			}
			doc.Mode = "process"

		default:
			rRaw, gRaw, bRaw, aRaw, presetName, perr := resolveTexpackChannels(
				preset, rSpec, gSpec, bSpec, aSpec,
				aoSpec, roughnessSpec, metallicSpec, detailSpec, albedoSpec, alphaSpec, normalPath,
			)
			if perr != nil {
				return perr
			}
			rawSpecs := [4]string{rRaw, gRaw, bRaw, aRaw}
			var sources [4]mediatexpack.ChannelSource
			imgCache := make(map[string]image.Image)
			for i, raw := range rawSpecs {
				spec, serr := mediatexpack.ParseChannelSpec(raw)
				if serr != nil {
					return clicore.Usagef("channel %s: %v", []string{"r", "g", "b", "a"}[i], serr)
				}
				if spec.Constant != nil {
					sources[i] = mediatexpack.ChannelSource{Constant: *spec.Constant}
					continue
				}
				im, ok := imgCache[spec.Path]
				if !ok {
					im, err = DecodeTextureImage(spec.Path)
					if err != nil {
						return err
					}
					imgCache[spec.Path] = im
				}
				sources[i] = mediatexpack.ChannelSource{
					Image:   im,
					Channel: spec.Channel,
					Invert:  spec.Invert,
				}
			}
			resultImg, err = mediatexpack.PackChannels(sources[0], sources[1], sources[2], sources[3], mediatexpack.TexPackOptions{
				Width:  w,
				Height: h,
				POT:    pot,
				Dilate: dilate,
			})
			if err != nil {
				return err
			}
			doc.Mode = "pack"
			doc.Preset = presetName
			doc.Channels = map[string]string{
				"r": rRaw,
				"g": gRaw,
				"b": bRaw,
				"a": aRaw,
			}
		}

		if err := climesh.WritePNGFile(out, resultImg); err != nil {
			return err
		}
		doc.Width = resultImg.Bounds().Dx()
		doc.Height = resultImg.Bounds().Dy()
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %s)\n", out, doc.Width, doc.Height, doc.Mode)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func resolveTexpackChannels(preset, rSpec, gSpec, bSpec, aSpec, aoSpec, roughnessSpec, metallicSpec, detailSpec, albedoSpec, alphaSpec, normalPath string) (r, g, b, a, presetName string, err error) {
	p := strings.ToLower(strings.TrimSpace(preset))
	switch p {
	case "":
		if aoSpec != "" || roughnessSpec != "" || metallicSpec != "" || detailSpec != "" || albedoSpec != "" || alphaSpec != "" {
			return "", "", "", "", "", clicore.Usagef("-ao, -roughness, -smoothness, -metallic, -detail, -albedo and -alpha require -preset")
		}
		r = firstChannelSpec(rSpec, "0.0")
		g = firstChannelSpec(gSpec, "0.0")
		b = firstChannelSpec(bSpec, "0.0")
		a = firstChannelSpec(aSpec, "1.0")
		return r, g, b, a, "", nil
	case mediatexpack.TexPackPresetORM:
		r = firstChannelSpec(rSpec, aoSpec, "1.0")
		g = firstChannelSpec(gSpec, roughnessSpec, "1.0")
		b = firstChannelSpec(bSpec, metallicSpec, "0.0")
		a = firstChannelSpec(aSpec, "1.0")
		return r, g, b, a, p, nil
	case mediatexpack.TexPackPresetRMA:
		r = firstChannelSpec(rSpec, roughnessSpec, "1.0")
		g = firstChannelSpec(gSpec, metallicSpec, "0.0")
		b = firstChannelSpec(bSpec, aoSpec, "1.0")
		a = firstChannelSpec(aSpec, "1.0")
		return r, g, b, a, p, nil
	case mediatexpack.TexPackPresetMRA:
		r = firstChannelSpec(rSpec, metallicSpec, "0.0")
		g = firstChannelSpec(gSpec, roughnessSpec, "1.0")
		b = firstChannelSpec(bSpec, aoSpec, "1.0")
		a = firstChannelSpec(aSpec, "1.0")
		return r, g, b, a, p, nil
	case mediatexpack.TexPackPresetUnityMask, mediatexpack.TexPackPresetUnityURP:
		r = firstChannelSpec(rSpec, metallicSpec, "0.0")
		if p == mediatexpack.TexPackPresetUnityMask {
			g = firstChannelSpec(gSpec, aoSpec, "1.0")
			b = firstChannelSpec(bSpec, detailSpec, "1.0")
		} else {
			g = firstChannelSpec(gSpec, metallicSpec, "0.0")
			b = firstChannelSpec(bSpec, metallicSpec, "0.0")
		}
		smooth := "0.0"
		if roughnessSpec != "" {
			smooth = invertSpecString(roughnessSpec)
		}
		a = firstChannelSpec(aSpec, smooth)
		return r, g, b, a, p, nil
	case mediatexpack.TexPackPresetAlbedoAlpha:
		albedo := strings.TrimSpace(albedoSpec)
		rDef, gDef, bDef := "1.0", "1.0", "1.0"
		if albedo != "" {
			rDef = albedo + ":r"
			gDef = albedo + ":g"
			bDef = albedo + ":b"
		}
		r = firstChannelSpec(rSpec, rDef)
		g = firstChannelSpec(gSpec, gDef)
		b = firstChannelSpec(bSpec, bDef)
		a = firstChannelSpec(aSpec, alphaSpec, "1.0")
		return r, g, b, a, p, nil
	case mediatexpack.TexPackPresetHDRPDetail:
		albedo, normal := strings.TrimSpace(albedoSpec), strings.TrimSpace(normalPath)
		rDef, gDef, aDef := "0.5", "0.5", "0.5"
		if albedo != "" {
			rDef = albedo + ":luma"
		}
		if normal != "" {
			gDef, aDef = normal+":g", normal+":r"
		}
		smooth := "0.5"
		if roughnessSpec != "" {
			smooth = invertSpecString(roughnessSpec)
		}
		r = firstChannelSpec(rSpec, rDef)
		g = firstChannelSpec(gSpec, gDef)
		b = firstChannelSpec(bSpec, smooth)
		a = firstChannelSpec(aSpec, aDef)
		return r, g, b, a, p, nil
	default:
		return "", "", "", "", "", clicore.Usagef("-preset must be orm, rma, mra, unity-mask, unity-urp, albedo-alpha or hdrp-detail, got %q%s", preset, mediatexpack.LayoutHint(preset))
	}
}

func firstChannelSpec(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func invertSpecString(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "~") {
		return strings.TrimSpace(s[1:])
	}
	return "~" + s
}

func DecodeTextureImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, lfsguard.Explain(path, fmt.Errorf("decode %s: %w", path, err))
	}
	return img, nil
}
