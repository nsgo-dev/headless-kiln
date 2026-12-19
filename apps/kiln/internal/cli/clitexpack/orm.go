package clitexpack

import (
	"flag"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var OrmCommand = &cliassemble2.Command{
	Name:    "orm",
	Summary: "Pack or unpack game-engine PBR channel maps (glTF ORM, Unity HDRP/URP, MRAO, albedo-alpha, custom)",
	Define:  defineORM,
}

type OrmResult struct {
	clicore.JSONResult
	mediasprite.ORMPackReport
}

func defineORM(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr     string
		aoPath        string
		roughPath     string
		metalPath     string
		smoothPath    string
		heightPath    string
		detailPath    string
		albedoPath    string
		alphaPath     string
		rExpr         string
		gExpr         string
		bExpr         string
		aExpr         string
		sizeStr       string
		out           string
		unpackPath    string
		outDir        string
		emitRoughness bool
		asJSON        bool
	)

	fs.StringVar(&presetStr, "preset", string(mediasprite.ORMPresetGLTF), "packing `preset`: gltf, unity-hdrp, unity-urp, mrao, albedo-alpha or custom")
	fs.StringVar(&aoPath, "ao", "", "ambient occlusion grayscale PNG `file`")
	fs.StringVar(&roughPath, "roughness", "", "roughness grayscale PNG `file` (auto-inverted to smoothness for unity-hdrp/unity-urp)")
	fs.StringVar(&metalPath, "metallic", "", "metallic grayscale PNG `file`")
	fs.StringVar(&smoothPath, "smoothness", "", "smoothness grayscale PNG `file` (auto-inverted to roughness for gltf/mrao)")
	fs.StringVar(&heightPath, "height", "", "height grayscale PNG `file` (fallback for unity-hdrp B channel when -detail is unset)")
	fs.StringVar(&detailPath, "detail", "", "detail mask grayscale PNG `file` (unity-hdrp B channel)")
	fs.StringVar(&albedoPath, "albedo", "", "albedo RGB PNG `file` (albedo-alpha preset)")
	fs.StringVar(&alphaPath, "alpha", "", "alpha grayscale PNG `file` (albedo-alpha preset)")
	fs.StringVar(&rExpr, "r", "", "red channel `expr` for -preset custom: path, inv:<path> or constant 0..1")
	fs.StringVar(&gExpr, "g", "", "green channel `expr` for -preset custom: path, inv:<path> or constant 0..1")
	fs.StringVar(&bExpr, "b", "", "blue channel `expr` for -preset custom: path, inv:<path> or constant 0..1")
	fs.StringVar(&aExpr, "a", "", "alpha channel `expr` for -preset custom: path, inv:<path> or constant 0..1")
	fs.StringVar(&sizeStr, "size", "", "target output `WxH` or square `N` in pixels (defaults to largest input map)")
	fs.StringVar(&out, "o", "", "output packed RGBA PNG `file` (pack mode)")
	fs.StringVar(&unpackPath, "unpack", "", "packed RGBA PNG `file` to split into individual maps (unpack mode)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for unpacked PNG maps (unpack mode)")
	fs.BoolVar(&emitRoughness, "emit-roughness", false, "also write roughness.png (inverted smoothness) when unpacking unity-hdrp or unity-urp")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("orm takes no positional arguments, got %d", len(args))
		}
		preset, err := mediasprite.ParseORMPreset(presetStr)
		if err != nil {
			return clicore.Usagef("-preset: %v", err)
		}

		unpackMode := strings.TrimSpace(unpackPath) != ""
		if unpackMode {
			if strings.TrimSpace(outDir) == "" {
				return clicore.Usagef("orm -unpack requires -out-dir <dir>")
			}
			if strings.TrimSpace(out) != "" {
				return clicore.Usagef("-o cannot be combined with -unpack")
			}
			if strings.TrimSpace(sizeStr) != "" {
				return clicore.Usagef("-size cannot be combined with -unpack")
			}
			if anyNonEmpty(aoPath, roughPath, metalPath, smoothPath, heightPath, detailPath, albedoPath, alphaPath, rExpr, gExpr, bExpr, aExpr) {
				return clicore.Usagef("pack input flags cannot be combined with -unpack")
			}
			return runORMUnpack(a, unpackPath, outDir, preset, emitRoughness, asJSON)
		}

		if strings.TrimSpace(outDir) != "" {
			return clicore.Usagef("-out-dir requires -unpack <packed.png>")
		}
		if emitRoughness {
			return clicore.Usagef("-emit-roughness requires -unpack <packed.png>")
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("orm pack requires -o <out.png> (or use -unpack <packed.png> -out-dir <dir>)")
		}
		if strings.TrimSpace(roughPath) != "" && strings.TrimSpace(smoothPath) != "" {
			return clicore.Usagef("-roughness and -smoothness are mutually exclusive")
		}

		var targetW, targetH int
		if strings.TrimSpace(sizeStr) != "" {
			targetW, targetH, err = parseORMSize(sizeStr)
			if err != nil {
				return clicore.Usagef("-size: %v", err)
			}
		}

		opts := mediasprite.ORMPackOptions{
			Preset: preset,
			Width:  targetW,
			Height: targetH,
		}

		hasImage := false
		if preset == mediasprite.ORMPresetCustom {
			if !anyNonEmpty(rExpr, gExpr, bExpr, aExpr) {
				return clicore.Usagef("-preset custom requires at least one of -r, -g, -b or -a")
			}
			if opts.CustomR, err = loadORMCustomChannel(rExpr); err != nil {
				return fmt.Errorf("-r: %w", err)
			}
			if opts.CustomG, err = loadORMCustomChannel(gExpr); err != nil {
				return fmt.Errorf("-g: %w", err)
			}
			if opts.CustomB, err = loadORMCustomChannel(bExpr); err != nil {
				return fmt.Errorf("-b: %w", err)
			}
			if opts.CustomA, err = loadORMCustomChannel(aExpr); err != nil {
				return fmt.Errorf("-a: %w", err)
			}
			for _, cc := range []*mediasprite.ORMCustomChannel{opts.CustomR, opts.CustomG, opts.CustomB, opts.CustomA} {
				if cc != nil && cc.Image != nil {
					hasImage = true
				}
			}
		} else {
			if anyNonEmpty(rExpr, gExpr, bExpr, aExpr) {
				return clicore.Usagef("-r/-g/-b/-a require -preset custom")
			}
			loadOpt := func(path string, dst *image.Image, label *string) error {
				if strings.TrimSpace(path) == "" {
					return nil
				}
				img, err := DecodeTextureImage(path)
				if err != nil {
					return err
				}
				*dst = img
				*label = path
				hasImage = true
				return nil
			}
			if err := loadOpt(aoPath, &opts.AO, &opts.AOSource); err != nil {
				return err
			}
			if err := loadOpt(roughPath, &opts.Roughness, &opts.RoughnessSource); err != nil {
				return err
			}
			if err := loadOpt(metalPath, &opts.Metallic, &opts.MetallicSource); err != nil {
				return err
			}
			if err := loadOpt(smoothPath, &opts.Smoothness, &opts.SmoothnessSource); err != nil {
				return err
			}
			if err := loadOpt(heightPath, &opts.HeightMap, &opts.HeightSource); err != nil {
				return err
			}
			if err := loadOpt(detailPath, &opts.Detail, &opts.DetailSource); err != nil {
				return err
			}
			if err := loadOpt(albedoPath, &opts.Albedo, &opts.AlbedoSource); err != nil {
				return err
			}
			if err := loadOpt(alphaPath, &opts.Alpha, &opts.AlphaSource); err != nil {
				return err
			}
		}

		if !hasImage && targetW == 0 {
			return clicore.Usagef("orm pack requires at least one input map or -size")
		}

		packed, rep, err := mediasprite.PackORM(opts)
		if err != nil {
			return err
		}
		if err := climesh.WritePNGFile(out, packed); err != nil {
			return err
		}
		rep.Outputs = []string{out}

		doc := OrmResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "orm",
				Diagnostics: []diag.Diagnostic{},
			},
			ORMPackReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "packed %s (%dx%d, preset %s)\n", out, rep.Width, rep.Height, rep.Preset)
		})
	}
}

func runORMUnpack(a *cliassemble2.App, unpackPath, outDir string, preset mediasprite.ORMPreset, emitRoughness, asJSON bool) error {
	img, err := DecodeTextureImage(unpackPath)
	if err != nil {
		return err
	}
	images, order, rep, err := mediasprite.UnpackORM(img, mediasprite.ORMUnpackOptions{
		Preset:        preset,
		EmitRoughness: emitRoughness,
	})
	if err != nil {
		return err
	}

	outputs := make([]string, 0, len(order))
	for _, name := range order {
		dst := filepath.Join(outDir, name)
		if err := climesh.WritePNGFile(dst, images[name]); err != nil {
			return err
		}
		outputs = append(outputs, dst)
	}
	for k, name := range rep.Channels {
		rep.Channels[k] = filepath.Join(outDir, name)
	}
	rep.Outputs = outputs

	doc := OrmResult{
		JSONResult: clicore.JSONResult{
			Version:     clicore.JsonVersion,
			Command:     "orm",
			Diagnostics: []diag.Diagnostic{},
		},
		ORMPackReport: rep,
	}
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "unpacked %s -> %s (%dx%d, preset %s, %d files)\n",
			unpackPath, outDir, rep.Width, rep.Height, rep.Preset, len(rep.Outputs))
	})
}

func loadORMCustomChannel(expr string) (*mediasprite.ORMCustomChannel, error) {
	if strings.TrimSpace(expr) == "" {
		return nil, nil
	}
	path, constant, isConst, invert, err := mediasprite.ParseORMCustomExpr(expr)
	if err != nil {
		return nil, clicore.Usagef("%v", err)
	}
	if isConst {
		return &mediasprite.ORMCustomChannel{
			Source:   strings.TrimSpace(expr),
			Constant: constant,
			Invert:   invert,
		}, nil
	}
	img, err := DecodeTextureImage(path)
	if err != nil {
		return nil, err
	}
	return &mediasprite.ORMCustomChannel{
		Source: strings.TrimSpace(expr),
		Image:  img,
		Invert: invert,
	}, nil
}

func parseORMSize(v string) (int, int, error) {
	s := strings.ToLower(strings.TrimSpace(v))
	if ws, hs, ok := strings.Cut(s, "x"); ok {
		w, errW := strconv.Atoi(strings.TrimSpace(ws))
		h, errH := strconv.Atoi(strings.TrimSpace(hs))
		if errW != nil || errH != nil {
			return 0, 0, fmt.Errorf("want WxH or N with whole numbers, got %q", v)
		}
		if w < 1 || h < 1 || w > clicore.MaxEdge || h > clicore.MaxEdge {
			return 0, 0, fmt.Errorf("width and height must be between 1 and %d", clicore.MaxEdge)
		}
		return w, h, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, 0, fmt.Errorf("want WxH or N with whole numbers, got %q", v)
	}
	if n < 1 || n > clicore.MaxEdge {
		return 0, 0, fmt.Errorf("size must be between 1 and %d", clicore.MaxEdge)
	}
	return n, n, nil
}

func anyNonEmpty(vals ...string) bool {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}
