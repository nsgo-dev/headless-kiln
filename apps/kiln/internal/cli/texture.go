package cli

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var textureCommand = &command{
	name:    "texture",
	args:    "[file.texture.yaml] [model-file]",
	summary: "Synthesize deterministic, tileable procedural PBR maps (BaseColor, Normal, packed ORM, Height and Emissive) and a *.material.yaml from a -preset or a *.texture.yaml layer stack, or apply them onto a 3D model .glb",
	define:  defineTexture,
}

type textureResult struct {
	result
	Preset        string            `json:"preset,omitempty"`
	Texture       string            `json:"texture,omitempty"`
	Input         string            `json:"input,omitempty"`
	Size          int               `json:"size"`
	Seed          int64             `json:"seed"`
	Scale         float64           `json:"scale"`
	File          string            `json:"file,omitempty"`
	Bytes         int               `json:"bytes,omitempty"`
	MaterialFile  string            `json:"materialFile,omitempty"`
	MapFiles      map[string]string `json:"mapFiles,omitempty"`
	MeanRoughness float64           `json:"meanRoughness"`
	MeanMetallic  float64           `json:"meanMetallic"`
	MeanAO        float64           `json:"meanAO"`
	MeanWear      float64           `json:"meanWear,omitempty"`
	MeanGrime     float64           `json:"meanGrime,omitempty"`
	Preview       string            `json:"preview,omitempty"`
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil
}

func parseRoughnessRange(s string) ([2]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) == 1 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return [2]float64{}, fmt.Errorf("-roughness %q must be a float or min,max in [0, 1]", s)
		}
		return [2]float64{v, v}, nil
	}
	if len(parts) != 2 {
		return [2]float64{}, fmt.Errorf("-roughness %q must be a float or min,max in [0, 1]", s)
	}
	v0, err0 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	v1, err1 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err0 != nil || err1 != nil || math.IsNaN(v0) || math.IsInf(v0, 0) || math.IsNaN(v1) || math.IsInf(v1, 0) || v0 < 0 || v0 > 1 || v1 < 0 || v1 > 1 {
		return [2]float64{}, fmt.Errorf("-roughness %q values must be in [0, 1]", s)
	}
	return [2]float64{v0, v1}, nil
}

func defineTexture(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr     string
		out           string
		name          string
		texSize       int
		seed          int64
		scale         float64
		colorHex      string
		wearHex       string
		grimeHex      string
		roughStr      string
		metallic      float64
		bumpStrength  float64
		edgeWear      float64
		creviceGrime  float64
		aoPath        string
		curvaturePath string
		normalPath    string
		baseColorPath string
		mapsDir       string
		preview       string
		asJSON        bool
	)
	presetsHelp := strings.Join(scene.ProcTexPresets(), ", ")
	fs.StringVar(&presetStr, "preset", string(scene.PresetBrushedMetal), "procedural surface `preset` used without a *.texture.yaml: "+presetsHelp)
	fs.StringVar(&out, "o", "", "output `dir` for PNG maps + *.material.yaml (default out/<name>), or output .glb `file` when a model input is given")
	fs.StringVar(&name, "name", "", "base output `name` for map files and material (default preset name or model stem)")
	fs.IntVar(&texSize, "size", 512, "texture size `N` in texels (power of two in 64..2048; a *.texture.yaml's size when not given)")
	fs.Int64Var(&seed, "seed", 0, "deterministic random `seed`")
	fs.Float64Var(&scale, "scale", 1.0, "procedural pattern frequency `multiplier` (> 0)")
	fs.StringVar(&colorHex, "color", "", "optional hex base color override `#rrggbb` for a -preset")
	fs.StringVar(&wearHex, "wear-color", "", "optional hex secondary/wear color override `#rrggbb`")
	fs.StringVar(&grimeHex, "grime-color", "", "optional hex crevice grime color override `#rrggbb`")
	fs.StringVar(&roughStr, "roughness", "", "optional roughness `min,max` range override in [0, 1] for a -preset")
	fs.Float64Var(&metallic, "metallic", -1, "optional base metallic factor override in [0, 1] for a -preset")
	fs.Float64Var(&bumpStrength, "bump", -1, "optional micro-normal bump strength override (>= 0)")
	fs.Float64Var(&edgeWear, "edge-wear", -1, "optional curvature-driven edge wear intensity in [0, 1]")
	fs.Float64Var(&creviceGrime, "crevice-grime", -1, "optional AO/cavity crevice grime intensity in [0, 1]")
	fs.StringVar(&aoPath, "ao", "", "optional input baked AO PNG `file`")
	fs.StringVar(&curvaturePath, "curvature", "", "optional input baked curvature PNG `file`")
	fs.StringVar(&normalPath, "normal", "", "optional input baked tangent-space normal PNG `file` (blended via RNM)")
	fs.StringVar(&baseColorPath, "basecolor", "", "optional input baked basecolor PNG `file`")
	fs.StringVar(&mapsDir, "maps-dir", "", "optional `directory` to also save standalone PNG maps and *.material.yaml when exporting a .glb")
	fs.StringVar(&preview, "preview", "", "optional studio PBR preview PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		var stackPath, inPath string
		for _, arg := range args {
			if isTextureFile(arg) && stackPath == "" {
				stackPath = arg
			} else if inPath == "" && !isTextureFile(arg) {
				inPath = arg
			} else {
				return usagef("texture takes at most one *.texture.yaml and one model file, got %q", args)
			}
		}
		var preset scene.ProcTexPreset
		if stackPath == "" {
			var err error
			if preset, err = scene.ParseProcTexPreset(presetStr); err != nil {
				return usagef("%v", err)
			}
		} else {
			for _, f := range []string{"preset", "color", "roughness", "metallic"} {
				if set[f] {
					return usagef("-%s applies to a -preset; set it in %s instead", f, stackPath)
				}
			}
		}
		if !scene.IsValidBakeSize(texSize) {
			return usagef("-size must be a power of two between 64 and 2048, got %d", texSize)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return usagef("-scale must be positive, got %v", scale)
		}

		opts := scene.ProcTexOptions{
			Preset: preset,
			Size:   texSize,
			Seed:   seed,
			Scale:  scale,
		}
		doc := textureResult{
			result:  result{Version: jsonVersion, Command: "texture", Diagnostics: []diag.Diagnostic{}},
			Preset:  string(preset),
			Texture: stackPath,
			Input:   inPath,
			Scale:   scale,
		}
		// label names the outputs: the preset, or the stack's name or file stem.
		label := string(preset)
		if stackPath != "" {
			raw, rerr := os.ReadFile(stackPath)
			if rerr != nil {
				return rerr
			}
			st, ds := scene.ParseTexture(stackPath, raw)
			if len(ds) > 0 {
				doc.Diagnostics = ds
				return a.finish(asJSON, &doc, &doc.result)
			}
			opts.Stack = st
			if !set["size"] {
				opts.Size = 0
			}
			label = st.Name
			if label == "" {
				label = textureStem(stackPath)
			}
		}
		if colorHex != "" {
			c, cerr := scene.ParseHexColorRGB(colorHex)
			if cerr != nil {
				return usagef("-color: %v", cerr)
			}
			opts.BaseColor = &c
		}
		if wearHex != "" {
			c, cerr := scene.ParseHexColorRGB(wearHex)
			if cerr != nil {
				return usagef("-wear-color: %v", cerr)
			}
			opts.SecondaryColor = &c
		}
		if grimeHex != "" {
			c, cerr := scene.ParseHexColorRGB(grimeHex)
			if cerr != nil {
				return usagef("-grime-color: %v", cerr)
			}
			opts.GrimeColor = &c
		}
		if roughStr != "" {
			rr, rerr := parseRoughnessRange(roughStr)
			if rerr != nil {
				return usagef("%v", rerr)
			}
			opts.Roughness = &rr
		}
		if set["metallic"] {
			if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
				return usagef("-metallic must be in [0, 1], got %v", metallic)
			}
			opts.Metallic = &metallic
		}
		if set["bump"] {
			if math.IsNaN(bumpStrength) || math.IsInf(bumpStrength, 0) || bumpStrength < 0 {
				return usagef("-bump must be non-negative, got %v", bumpStrength)
			}
			opts.BumpStrength = &bumpStrength
		}
		if set["edge-wear"] {
			if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0 || edgeWear > 1 {
				return usagef("-edge-wear must be in [0, 1], got %v", edgeWear)
			}
			opts.EdgeWear = &edgeWear
		}
		if set["crevice-grime"] {
			if math.IsNaN(creviceGrime) || math.IsInf(creviceGrime, 0) || creviceGrime < 0 || creviceGrime > 1 {
				return usagef("-crevice-grime must be in [0, 1], got %v", creviceGrime)
			}
			opts.CreviceGrime = &creviceGrime
		}

		if aoPath != "" {
			img, ierr := decodeImageFile(aoPath)
			if ierr != nil {
				return ierr
			}
			opts.AOMap = img
		}
		if curvaturePath != "" {
			img, ierr := decodeImageFile(curvaturePath)
			if ierr != nil {
				return ierr
			}
			opts.CurvatureMap = img
		}
		if normalPath != "" {
			img, ierr := decodeImageFile(normalPath)
			if ierr != nil {
				return ierr
			}
			opts.BaseNormalMap = img
		}
		if baseColorPath != "" {
			img, ierr := decodeImageFile(baseColorPath)
			if ierr != nil {
				return ierr
			}
			opts.BaseColorMap = img
		}

		res, err := scene.SynthesizeProcTex(opts)
		if err != nil {
			return err
		}

		doc.Size, doc.Seed = res.Size, res.Seed
		doc.MeanRoughness, doc.MeanMetallic, doc.MeanAO = res.MeanRoughness, res.MeanMetallic, res.MeanAO
		doc.MeanWear, doc.MeanGrime = res.MeanWear, res.MeanGrime

		writeMapsDir := func(dir, stem string) error {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			maps := map[string]image.Image{"basecolor": res.BaseColor, "normal": res.Normal, "orm": res.ORM, "height": res.Height}
			if res.Emissive != nil {
				maps["emissive"] = res.Emissive
			}
			doc.MapFiles = map[string]string{}
			for _, k := range []string{"basecolor", "normal", "orm", "height", "emissive"} {
				if img, ok := maps[k]; ok {
					p := filepath.Join(dir, stem+"_"+k+".png")
					if err := writePNGFile(p, img); err != nil {
						return err
					}
					doc.MapFiles[k] = p
				}
			}
			emisFile := ""
			if res.Emissive != nil {
				emisFile = stem + "_emissive.png"
			}
			matPath := filepath.Join(dir, stem+".material.yaml")
			matYAML := scene.FormatProcTexMaterialYAML(stem, stem+"_basecolor.png", stem+"_normal.png", stem+"_orm.png", emisFile, true)
			if err := media.WriteFile(matPath, []byte(matYAML)); err != nil {
				return err
			}
			doc.MaterialFile = matPath
			return nil
		}

		if inPath != "" {
			sc, ds, stem, lerr := loadBakeInput(inPath)
			if lerr != nil && sc == nil {
				return lerr
			}
			doc.Diagnostics = ds
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			if name == "" {
				name = sanitizeFilePart(stem + "_" + label)
			}
			if out == "" {
				out = filepath.Join("out", stem+"-"+label+".glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("-o %q must end with .glb when a model input is given", out)
			}
			if builtNeedsUVs(sc.Built) {
				if _, uerr := scene.ApplyMeshModifiers(sc.Built, scene.MeshProcessOptions{
					UnwrapUV:        true,
					UnwrapAtlasSize: res.Size,
					UnwrapAtlasMax:  max(res.Size, 2048),
				}); uerr != nil {
					return uerr
				}
			}
			hasBakedMasks := opts.AOMap != nil || opts.CurvatureMap != nil || opts.BaseNormalMap != nil || opts.BaseColorMap != nil
			if err := scene.ApplyProcTexToBuilt(sc.Built, res, name, !hasBakedMasks); err != nil {
				return err
			}
			outBytes, eerr := scene.EncodeGLBFull(sc.Built, nil)
			if eerr != nil {
				return eerr
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(out, outBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(outBytes)
			if mapsDir != "" {
				if err := writeMapsDir(mapsDir, name); err != nil {
					return err
				}
			}
			if preview != "" {
				syncBuiltMeshIDs(sc.Built)
				restoreLight := scene.ApplyStudioLighting(sc.Built)
				defer restoreLight()
				if wb, ok, _ := scene.TargetBounds(sc.Built, ""); ok {
					sess, serr := render.NewSession(sc.Built, render.Options{W: 480, H: 480, MSAA: 4})
					if serr != nil {
						return fmt.Errorf("preview session: %w", serr)
					}
					defer sess.Close()
					cam := scene.OrbitCamera(wb, 32, 22, 0, 38, 1.0)
					img, _, rerr := sess.Frame(cam)
					if rerr != nil {
						return fmt.Errorf("preview render: %w", rerr)
					}
					if err := writePNGFile(preview, img); err != nil {
						return err
					}
					doc.Preview = preview
				}
			}
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s (%s, %dx%d, %d bytes)\n", doc.File, label, res.Size, res.Size, doc.Bytes)
				if doc.Preview != "" {
					fmt.Fprintln(a.stdout, doc.Preview)
				}
			}
			return a.finish(asJSON, &doc, &doc.result)
		}

		// Standalone texture + *.material.yaml synthesis mode.
		if name == "" {
			name = sanitizeFilePart(label)
		}
		if out == "" {
			out = filepath.Join("out", name)
		}
		if err := writeMapsDir(out, name); err != nil {
			return err
		}
		if preview != "" {
			if _, perr := renderProcTexPreview(res, name, "sphere", 480, 480, preview); perr != nil {
				return perr
			}
			doc.Preview = preview
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s, %dx%d, rough %.2f, metal %.2f)\n",
				doc.MaterialFile, label, res.Size, res.Size, res.MeanRoughness, res.MeanMetallic)
			if doc.Preview != "" {
				fmt.Fprintln(a.stdout, doc.Preview)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// isTextureFile reports whether path names a *.texture.yaml layer stack.
func isTextureFile(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".texture.yaml") || strings.HasSuffix(lower, ".texture.yml")
}

// textureStem is a *.texture.yaml file's name without its suffix.
func textureStem(path string) string {
	base := filepath.Base(path)
	for _, suffix := range []string{".texture.yaml", ".texture.yml"} {
		if strings.HasSuffix(strings.ToLower(base), suffix) {
			return base[:len(base)-len(suffix)]
		}
	}
	return base
}

func builtNeedsUVs(b *scenemodel.Built) bool {
	if b == nil {
		return false
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) > 0 && len(m.UVs) != len(m.Positions) {
				return true
			}
		}
	}
	return false
}

// renderProcTexPreview renders a deterministic studio shader-ball preview of res on shape to outPath.
func renderProcTexPreview(res *scene.ProcTexResult, name, shape string, w, h int, outPath string) (string, error) {
	stageYAML := buildMaterialStageYAML(shape, "")
	sc, ds, err := scene.LoadBytes("_kiln_proctex_preview.scene.yaml", []byte(stageYAML), scene.LoadOptions{})
	if err != nil && sc == nil {
		return "", err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return "", fmt.Errorf("material preview stage failed to build")
	}
	// Apply procedural PBR textures only to the specimen drawable (leave the plinth neutral).
	applyProcTexToSpecimen(sc.Built, res, name)
	defer scene.ApplyStudioLighting(sc.Built)()
	aspect := float32(w) / float32(h)
	cam, ok := sc.Built.ActiveCamera(aspect)
	if !ok {
		return "", fmt.Errorf("material preview stage missing camera")
	}
	sess, serr := render.NewSession(sc.Built, render.Options{W: w, H: h, MSAA: 4})
	if serr != nil {
		return "", serr
	}
	defer sess.Close()
	img, _, ferr := sess.Frame(cam)
	if ferr != nil {
		return "", ferr
	}
	if err := writePNGFile(outPath, img); err != nil {
		return "", err
	}
	return render.PixelHash(img), nil
}

func applyProcTexToSpecimen(b *scenemodel.Built, res *scene.ProcTexResult, name string) {
	if b == nil || res == nil {
		return
	}
	var specDrawables []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d != nil && d.Object == "specimen" {
			specDrawables = append(specDrawables, d)
		}
	}
	if len(specDrawables) == 0 {
		return
	}
	sub := &scenemodel.Built{Drawables: specDrawables}
	_ = scene.ApplyProcTexToBuilt(sub, res, name, true)
}
