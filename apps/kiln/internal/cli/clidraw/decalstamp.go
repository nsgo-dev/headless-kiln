package clidraw

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
)

var DecalstampCommand = &cliassemble2.Command{
	Name:    "decalstamp",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Project 3D world-space decals directly onto a mesh's UV texture maps",
	Define:  defineDecalStamp,
}

type DecalstampResult struct {
	clicore.JSONResult
	Input      string `json:"input"`
	File       string `json:"file,omitempty"`
	OutGLB     string `json:"outGlb,omitempty"`
	NormalFile string `json:"normalFile,omitempty"`
	ORMFile    string `json:"ormFile,omitempty"`
	Bytes      int    `json:"bytes,omitempty"`
	authormeshcolorbake.DecalStampReport
}

type decalStampFlagList []string

func (l *decalStampFlagList) String() string { return strings.Join(*l, " | ") }

func (l *decalStampFlagList) Set(v string) error {
	*l = append(*l, v)
	return nil
}

type stampSourceDefaults struct {
	decalPath string
	preset    string
	seed      int64
	colorHex  string
	origin    [3]float64
	hasOrigin bool
	dir       [3]float64
	up        [3]float64
	size      float64
	depth     float64
	rollDeg   float64
	opacity   float64
	cutoffDeg float64
	blend     authormeshcolorbake.DecalBlendMode
}

func defineDecalStamp(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		outGLB    string
		outNormal string
		outORM    string
		basePath  string
		decalPath string
		preset    string
		seed      int64
		colorHex  string
		originStr string
		dirStr    string
		upStr     string
		projSize  float64
		depth     float64
		rollDeg   float64
		opacity   float64
		cutoffDeg float64
		blendStr  string
		stampsRaw decalStampFlagList
		texSize   int
		dilate    int
		asJSON    bool
	)

	fs.StringVar(&out, "o", "", "output stamped albedo PNG `file` (default out/<name>-decalstamp.png)")
	fs.StringVar(&outGLB, "out-glb", "", "optional output `.glb` file with the stamped texture embedded")
	fs.StringVar(&outNormal, "out-normal", "", "optional output stamped tangent-space normal PNG `file`")
	fs.StringVar(&outORM, "out-orm", "", "optional output stamped ORM PNG `file`")
	fs.StringVar(&basePath, "base", "", "optional base albedo PNG `file` (defaults to the GLB's embedded baseColor texture or baseColorFactor)")
	fs.StringVar(&decalPath, "texture", "", "custom RGBA decal PNG `file` to project")
	fs.StringVar(&preset, "preset", "", fmt.Sprintf("procedural decal `preset` (%s)", strings.Join(mediatrimsheet.DecalTypes(), ", ")))
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultDecalSeed, "deterministic integer `seed` for -preset")
	fs.StringVar(&colorHex, "color", "", "optional sRGB hex tint `#rrggbb` for -preset")
	fs.StringVar(&originStr, "pos", "", "3D world-space projector center `x,y,z` (default: mesh front surface center)")
	fs.StringVar(&dirStr, "dir", "0,0,-1", "projection ray direction `x,y,z`")
	fs.StringVar(&upStr, "up", "0,1,0", "projector up hint vector `x,y,z`")
	fs.Float64Var(&projSize, "size", authormeshcolorbake.DefaultDecalStampSize, "projector width and height in world `metres` (> 0)")
	fs.Float64Var(&depth, "depth", authormeshcolorbake.DefaultDecalStampDepth, "projection box depth thickness in world `metres` (> 0)")
	fs.Float64Var(&rollDeg, "rot", 0, "in-plane rotation in `degrees` counter-clockwise around the view axis")
	fs.Float64Var(&opacity, "opacity", authormeshcolorbake.DefaultDecalStampOpacity, "decal opacity multiplier `0..1`")
	fs.Float64Var(&cutoffDeg, "max-angle", authormeshcolorbake.DefaultDecalStampBackfaceCutoffDeg, "maximum surface normal angle from -dir in `degrees` (0..180)")
	fs.StringVar(&blendStr, "blend", string(authormeshcolorbake.DecalBlendOver), "compositing blend `mode` (over, multiply, or add)")
	fs.Var(&stampsRaw, "stamp", "repeatable stamp `spec` as semicolon-separated key=value pairs (texture, preset, pos, dir, up, size, depth, rot, opacity, max-angle, blend, seed, color); omitted keys inherit top-level flags")
	fs.IntVar(&texSize, "tex-size", authormeshcolorbake.DefaultDecalStampTexSize, fmt.Sprintf("square output UV texture resolution in `pixels` (%d..%d)", authormeshcolorbake.MinDecalStampTexSize, authormeshcolorbake.MaxDecalStampTexSize))
	fs.IntVar(&dilate, "dilate", authormeshcolorbake.DefaultDecalStampDilate, fmt.Sprintf("UV gutter dilation radius in `pixels` (0..%d)", authormeshcolorbake.MaxDecalStampDilate))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("decalstamp takes one input mesh or scene file, got %d arguments", len(args))
		}
		inPath := args[0]

		if texSize < authormeshcolorbake.MinDecalStampTexSize || texSize > authormeshcolorbake.MaxDecalStampTexSize {
			return clicore.Usagef("-tex-size must be between %d and %d, got %d", authormeshcolorbake.MinDecalStampTexSize, authormeshcolorbake.MaxDecalStampTexSize, texSize)
		}
		if dilate < 0 || dilate > authormeshcolorbake.MaxDecalStampDilate {
			return clicore.Usagef("-dilate must be between 0 and %d, got %d", authormeshcolorbake.MaxDecalStampDilate, dilate)
		}
		if math.IsNaN(projSize) || math.IsInf(projSize, 0) || projSize <= 0 {
			return clicore.Usagef("-size must be > 0, got %v", projSize)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clicore.Usagef("-depth must be > 0, got %v", depth)
		}
		if math.IsNaN(rollDeg) || math.IsInf(rollDeg, 0) {
			return clicore.Usagef("-rot must be finite, got %v", rollDeg)
		}
		if math.IsNaN(opacity) || math.IsInf(opacity, 0) || opacity < 0 || opacity > 1 {
			return clicore.Usagef("-opacity must be in [0, 1], got %v", opacity)
		}
		if math.IsNaN(cutoffDeg) || math.IsInf(cutoffDeg, 0) || cutoffDeg < 0 || cutoffDeg > 180 {
			return clicore.Usagef("-max-angle must be in [0, 180], got %v", cutoffDeg)
		}
		blendMode, err := authormeshcolorbake.ParseDecalBlendMode(blendStr)
		if err != nil {
			return clicore.Usagef("-blend: %v", err)
		}

		dir, err := clispatial.ParseVec3CSV(dirStr)
		if err != nil {
			return clicore.Usagef("-dir: %v", err)
		}
		if dir[0]*dir[0]+dir[1]*dir[1]+dir[2]*dir[2] <= 1e-12 {
			return clicore.Usagef("-dir must be a non-zero vector")
		}
		up, err := clispatial.ParseVec3CSV(upStr)
		if err != nil {
			return clicore.Usagef("-up: %v", err)
		}
		if up[0]*up[0]+up[1]*up[1]+up[2]*up[2] <= 1e-12 {
			return clicore.Usagef("-up must be a non-zero vector")
		}

		var origin [3]float64
		hasOrigin := false
		if strings.TrimSpace(originStr) != "" {
			origin, err = clispatial.ParseVec3CSV(originStr)
			if err != nil {
				return clicore.Usagef("-pos: %v", err)
			}
			hasOrigin = true
		}

		decalPath = strings.TrimSpace(decalPath)
		preset = strings.TrimSpace(preset)
		if decalPath != "" && preset != "" {
			return clicore.Usagef("-texture and -preset are mutually exclusive")
		}
		if preset != "" {
			if _, err := mediatrimsheet.ParseDecalType(preset); err != nil {
				return clicore.Usagef("-preset: %v", err)
			}
		}

		defaults := stampSourceDefaults{
			decalPath: decalPath,
			preset:    preset,
			seed:      seed,
			colorHex:  strings.TrimSpace(colorHex),
			origin:    origin,
			hasOrigin: hasOrigin,
			dir:       dir,
			up:        up,
			size:      projSize,
			depth:     depth,
			rollDeg:   rollDeg,
			opacity:   opacity,
			cutoffDeg: cutoffDeg,
			blend:     blendMode,
		}

		var stampSpecs []authormeshcolorbake.DecalStampSpec
		if len(stampsRaw) == 0 {
			if decalPath == "" && preset == "" {
				return clicore.Usagef("decalstamp requires -texture <png>, -preset <name>, or -stamp <spec>")
			}
			sp, err := buildDecalStampFromDefaults(defaults)
			if err != nil {
				return err
			}
			stampSpecs = append(stampSpecs, sp)
		} else {
			for i, raw := range stampsRaw {
				sp, err := parseDecalStampSpec(raw, defaults)
				if err != nil {
					return clicore.Usagef("-stamp #%d: %v", i+1, err)
				}
				stampSpecs = append(stampSpecs, sp)
			}
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-decalstamp.png")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o %q must end with .png", out)
		}
		if outGLB != "" && !strings.EqualFold(filepath.Ext(outGLB), ".glb") {
			return clicore.Usagef("-out-glb %q must end with .glb", outGLB)
		}
		if outNormal != "" && !strings.EqualFold(filepath.Ext(outNormal), ".png") {
			return clicore.Usagef("-out-normal %q must end with .png", outNormal)
		}
		if outORM != "" && !strings.EqualFold(filepath.Ext(outORM), ".png") {
			return clicore.Usagef("-out-orm %q must end with .png", outORM)
		}

		var baseImg image.Image
		if strings.TrimSpace(basePath) != "" {
			baseImg, err = readDecalImage(strings.TrimSpace(basePath))
			if err != nil {
				return fmt.Errorf("-base: %w", err)
			}
		}

		doc := DecalstampResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "decalstamp"},
			Input:      inPath,
		}

		inScene, ids, err := climesh.LoadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		res, err := authormeshcolorbake.StampDecals(inScene.Built, authormeshcolorbake.DecalStampOptions{
			TexSize:    texSize,
			Dilate:     dilate,
			HasDilate:  true,
			BaseAlbedo: baseImg,
			WantNormal: outNormal != "",
			WantORM:    outORM != "",
			Stamps:     stampSpecs,
		})
		if err != nil {
			return err
		}

		if err := climesh.WritePNGFile(out, res.Albedo); err != nil {
			return err
		}
		doc.File = out

		if outNormal != "" && res.Normal != nil {
			if err := climesh.WritePNGFile(outNormal, res.Normal); err != nil {
				return err
			}
			doc.NormalFile = outNormal
		}
		if outORM != "" && res.ORM != nil {
			if err := climesh.WritePNGFile(outORM, res.ORM); err != nil {
				return err
			}
			doc.ORMFile = outORM
		}

		if outGLB != "" {
			authormeshcolorbake.EmbedStampedTextures(inScene.Built, res)
			glbBytes, _, err := sceneexportglb.ExportGLB(inScene.Built, scenefbx.ModelAnimations(inScene.Built))
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(outGLB), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(outGLB, glbBytes); err != nil {
				return err
			}
			doc.OutGLB = outGLB
			doc.Diagnostics = append(doc.Diagnostics, sceneuvsets.Diagnostics(inPath, res.Left)...)
			doc.Bytes = len(glbBytes)
		}

		rep := res.Report
		rep.CoveragePercent = clispatial.Sig6(rep.CoveragePercent)
		for i := range rep.UVBounds {
			rep.UVBounds[i] = clispatial.Sig6(rep.UVBounds[i])
		}
		doc.DecalStampReport = rep

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s (%dx%d, %d stamp(s), %d stamped px, %d/%d tris hit, %.2f%% coverage, %d dilated)\n",
				doc.File, rep.TexSize, rep.TexSize, rep.StampCount,
				rep.StampedPixels, rep.HitTriangles, rep.TriangleCount,
				rep.CoveragePercent, rep.DilatedPixels)
			if doc.OutGLB != "" {
				fmt.Fprintf(w, "  glb:    %s (%d bytes)\n", doc.OutGLB, doc.Bytes)
			}
			if doc.NormalFile != "" {
				fmt.Fprintf(w, "  normal: %s\n", doc.NormalFile)
			}
			if doc.ORMFile != "" {
				fmt.Fprintf(w, "  orm:    %s\n", doc.ORMFile)
			}
		})
	}
}

func parseDecalStampSpec(raw string, def stampSourceDefaults) (authormeshcolorbake.DecalStampSpec, error) {
	cfg := def
	decalSet := false
	presetSet := false
	parts := strings.Split(raw, ";")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("expected key=value, got %q", part)
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "texture":
			cfg.decalPath = v
			cfg.preset = ""
			decalSet = true
		case "preset":
			if _, err := mediatrimsheet.ParseDecalType(v); err != nil {
				return authormeshcolorbake.DecalStampSpec{}, err
			}
			cfg.preset = v
			cfg.decalPath = ""
			presetSet = true
		case "seed":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("seed: %w", err)
			}
			cfg.seed = n
		case "color":
			cfg.colorHex = v
		case "pos":
			vec, err := clispatial.ParseVec3CSV(v)
			if err != nil {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("pos: %w", err)
			}
			cfg.origin = vec
			cfg.hasOrigin = true
		case "dir":
			vec, err := clispatial.ParseVec3CSV(v)
			if err != nil {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("dir: %w", err)
			}
			cfg.dir = vec
		case "up":
			vec, err := clispatial.ParseVec3CSV(v)
			if err != nil {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("up: %w", err)
			}
			cfg.up = vec
		case "size":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("size must be > 0, got %q", v)
			}
			cfg.size = f
		case "depth":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("depth must be > 0, got %q", v)
			}
			cfg.depth = f
		case "rot":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("rot must be finite, got %q", v)
			}
			cfg.rollDeg = f
		case "opacity":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 1 {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("opacity must be in [0, 1], got %q", v)
			}
			cfg.opacity = f
		case "max-angle":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 180 {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("max-angle must be in [0, 180], got %q", v)
			}
			cfg.cutoffDeg = f
		case "blend":
			bm, err := authormeshcolorbake.ParseDecalBlendMode(v)
			if err != nil {
				return authormeshcolorbake.DecalStampSpec{}, err
			}
			cfg.blend = bm
		default:
			if renamed, ok := decalStampRenamedKeys[k]; ok {
				return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("stamp key %s is now %s, as the -%s flag is", k, renamed, renamed)
			}
			return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("unknown stamp key %q", k)
		}
	}
	if decalSet && presetSet {
		return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("texture and preset are mutually exclusive")
	}
	if cfg.decalPath == "" && cfg.preset == "" {
		return authormeshcolorbake.DecalStampSpec{}, fmt.Errorf("stamp requires texture=<png> or preset=<name>")
	}
	return buildDecalStampFromDefaults(cfg)
}

func buildDecalStampFromDefaults(cfg stampSourceDefaults) (authormeshcolorbake.DecalStampSpec, error) {
	var albedo, normal, orm image.Image
	if cfg.preset != "" {
		dt, err := mediatrimsheet.ParseDecalType(cfg.preset)
		if err != nil {
			return authormeshcolorbake.DecalStampSpec{}, err
		}
		res, err := mediatrimsheet.GenerateDecal(mediatrimsheet.DecalOptions{
			Type:     dt,
			CellSize: mediatrimsheet.DefaultDecalCellSize,
			Seed:     cfg.seed,
			Color:    cfg.colorHex,
		})
		if err != nil {
			return authormeshcolorbake.DecalStampSpec{}, err
		}
		albedo = res.Albedo
		normal = res.Normal
		orm = res.ORM
	} else {
		var err error
		albedo, err = readDecalImage(cfg.decalPath)
		if err != nil {
			return authormeshcolorbake.DecalStampSpec{}, err
		}
	}

	return authormeshcolorbake.DecalStampSpec{
		Albedo:            albedo,
		Normal:            normal,
		ORM:               orm,
		Origin:            cfg.origin,
		HasOrigin:         cfg.hasOrigin,
		Dir:               cfg.dir,
		HasDir:            true,
		Up:                cfg.up,
		HasUp:             true,
		Size:              cfg.size,
		Depth:             cfg.depth,
		RollDeg:           cfg.rollDeg,
		Opacity:           cfg.opacity,
		HasOpacity:        true,
		BackfaceCutoffDeg: cfg.cutoffDeg,
		HasBackfaceCutoff: true,
		Blend:             cfg.blend,
	}, nil
}

func readDecalImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode image %s: %w", path, err)
	}
	return img, nil
}

// decalStampRenamedKeys maps each -stamp key renamed to match kiln decal's flags to its new name.
var decalStampRenamedKeys = map[string]string{"decal": "texture", "origin": "pos", "roll": "rot", "backface-cutoff": "max-angle"}
