package cliuv

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenebillboardcloud"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodpop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshvisible"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var LodgenCommand = &cliassemble2.Command{
	Name:    "lodgen",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Generate a calibrated, GPU-optimized game-engine LOD chain with surface deviation error and screen-size transition thresholds; to ship the levels with a collider, an icon and a manifest, use kiln lodpack, and to decimate one .glb of every level across UV seams or with protected regions, kiln mesh -lods",
	Define:  defineLODGen,
}

type LodgenResult struct {
	clicore.JSONResult
	Input                string                       `json:"input"`
	Preset               string                       `json:"preset,omitempty"`
	OutDir               string                       `json:"outDir,omitempty"`
	Manifest             string                       `json:"manifest,omitempty"`
	CombinedFile         string                       `json:"combinedFile,omitempty"`
	CombinedBytes        int                          `json:"combinedBytes,omitempty"`
	BoundingSphereRadius float64                      `json:"boundingSphereRadius"`
	BoundingDiagonal     float64                      `json:"boundingDiagonal"`
	Levels               []scenelod.LODGenLevelReport `json:"levels"`
	VertexAO             *scenelod.LODVertexAOReport  `json:"vertexAO,omitempty"`
	FarCloud             *scenebillboardcloud.Report  `json:"farCloud,omitempty"`
	// Visible reports what -visible-from removed from the model before LOD0.
	Visible *scenemeshvisible.Report `json:"visible,omitempty"`
	// PixelPop is what -pixel-pop measured the levels' switch screen sizes with.
	PixelPop *scenelodpop.Settings `json:"pixelPop,omitempty"`
	// ReliefBaked is the first level -material-lod auto baked LOD0's relief into maps for, as it and every coarser one do.
	ReliefBaked int `json:"reliefBaked,omitempty"`
}

type LodgenManifest struct {
	Version              int                          `json:"version"`
	Input                string                       `json:"input"`
	Preset               string                       `json:"preset,omitempty"`
	BoundingSphereRadius float64                      `json:"boundingSphereRadius"`
	BoundingDiagonal     float64                      `json:"boundingDiagonal"`
	Levels               []scenelod.LODGenLevelReport `json:"levels"`
}

func defineLODGen(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir     string
		outFile    string
		preset     string
		ratiosSpec string
		maxError   float64
		cacheSize  int
		pixelError float64
		pixelPop   int
		popViews   int
		popSteps   int
		farLOD     string
		farScreen  float64
		farSize    int
		cloudPlns  int
		cloudErr   float64
		boneLOD    string
		minWeight  float64
		vertexAO   bool
		aoSamples  int
		aoSource   string
		aoAttr     string
		aoDistance float64
		matLOD     string
		prefix     string
		minTris    int
		borders    bool
		keepHidden bool
		asJSON     bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for per-level <stem>_LOD<n>.glb files and lods.json manifest (default out/<stem>-lods when -o is unset)")
	fs.StringVar(&outFile, "o", "", "combined multi-LOD output `file` ending in .glb containing <name>_LOD0, <name>_LOD1, ...")
	fs.StringVar(&preset, "preset", scenelod.LODPresetProp, "LOD ratio preset `name` (hero, prop, foliage or mobile); ignored when -ratios is set")
	fs.StringVar(&ratiosSpec, "ratios", "", "explicit comma-separated decreasing triangle `ratios` in (0, 1], such as 1.0,0.5,0.25,0.1")
	fs.Float64Var(&maxError, "max-error", 0, "optional QEM simplification error `bound` (0 disables)")
	fs.IntVar(&minTris, "min-tris", 0, "fewest `triangles` a decimated level keeps (0 sets no floor)")
	fs.BoolVar(&borders, "pin-boundaries", false, "lock the open border vertices of unskinned parts so modular and terrain tiles never crack at coarser levels")
	fs.BoolVar(&keepHidden, "keep-hidden", false, "keep the separate shells nothing outside the model sees, such as washers under bolt heads, which the coarser levels leave out; a scene whose camera goes inside may need them")
	fs.StringVar(&prefix, "prefix", "", "file name `prefix` of the -out-dir level files, <prefix>_LOD<n>.glb (default the input's stem)")
	fs.IntVar(&cacheSize, "cache-size", scenemesh.DefaultOptimizeCacheSize, fmt.Sprintf("FIFO post-transform vertex cache size `N` for ACMR/ATVR reporting (1-%d)", scenemesh.MaxOptimizeCacheSize))
	fs.Float64Var(&pixelError, "pixel-error", scenelod.DefaultLODPixelError, "screen-space geometric error `pixels` at 1080p used to calibrate screenSize thresholds")
	fs.IntVar(&pixelPop, "pixel-pop", 0, "set each level's screenSize from rendered pops instead of surface deviation: render it against the level before it, clay-shaded on the CPU, from -pixel-views turntable views at -pixel-steps screen sizes, and switch at the largest size where fewer than `N` pixels change at 1080p (0 disables)")
	fs.IntVar(&popViews, "pixel-views", scenelodpop.DefaultViews, fmt.Sprintf("-pixel-pop turntable views `N` (1-%d)", scenelodpop.MaxViews))
	fs.IntVar(&popSteps, "pixel-steps", scenelodpop.DefaultSteps, fmt.Sprintf("-pixel-pop screen sizes `N` measured, spaced evenly in log scale from 1/64 of the screen height to all of it (2-%d)", scenelodpop.MaxSteps))
	fs.StringVar(&farLOD, "far-lod", "", "append a billboard card as the far LOD level, baked as kiln billboard -mode bakes it: `layout` cross (2 crossed quads), tri (3 star-crossed quads), quad (1 card) or cloud (a billboard cloud of cards fitted to the model's surfaces), with an alpha-cutout material")
	fs.Float64Var(&farScreen, "far-screen", 0.02, "screen-height `fraction` below which the -far-lod card replaces the coarsest decimated level; must be below that level's screenSize; when not given and that level switches in at 0.02 or less, half of its screenSize")
	fs.IntVar(&farSize, "far-size", 512, fmt.Sprintf("-far-lod card atlas width in `pixels` (%d-%d)", mediatexdelight.ImpostorMinAtlasSize, mediatexdelight.ImpostorMaxAtlasSize))
	fs.IntVar(&cloudPlns, "cloud-planes", scenebillboardcloud.DefaultMaxPlanes, fmt.Sprintf("most cards `N` of -far-lod cloud (1-%d)", scenebillboardcloud.MaxPlanesLimit))
	fs.Float64Var(&cloudErr, "cloud-error", scenebillboardcloud.DefaultError, fmt.Sprintf("distance a triangle may lie from its -far-lod cloud card, as a `fraction` of the bounding diagonal (above 0, at most %g)", scenebillboardcloud.MaxError))
	fs.StringVar(&boneLOD, "bone-lod", "", "skeleton LOD `spec` level:groups;...: the joints each coarser level drops from its skin, such as 2:fingers,face,twist;3:helpers; a group is "+strings.Join(animimport.BoneGroups, ", ")+" or a glob on joint names such as *_twist*, and a level also drops what finer levels drop; a dropped joint's weights move to its nearest kept ancestor")
	fs.Float64Var(&minWeight, "bone-lod-min-weight", 0, "drop from each coarser level's skin the joints whose largest influence on that level is below `weight` (0 keeps them), folding their weights into their nearest kept ancestor")
	fs.BoolVar(&vertexAO, "vertex-ao", false, "bake ambient occlusion into every geometry level's vertices, consistent across the chain so the shading does not pop where levels switch")
	fs.IntVar(&aoSamples, "ao-samples", 32, fmt.Sprintf("-vertex-ao hemisphere rays per vertex `N` (1-%d)", scenevertex.MaxVertexBakeSamples))
	fs.StringVar(&aoSource, "ao-source", scenelod.LODAOSourceLOD0, "-vertex-ao `source`: lod0 bakes LOD0 once and gives each coarser vertex the AO of the closest point on LOD0; self bakes every level's vertices against LOD0's geometry as the occluder")
	fs.StringVar(&aoAttr, "ao-attr", "COLOR_0", "-vertex-ao target `attribute`: COLOR_0 multiplies into existing vertex colors or creates them; another name (COLOR_1 and up, or a leading underscore such as _AO) writes a VEC4 attribute and keeps COLOR_0")
	fs.Float64Var(&aoDistance, "ao-distance", 0, "-vertex-ao ray `length` in metres (0 = a quarter of LOD0's bounding diagonal)")
	fs.StringVar(&matLOD, "material-lod", lodgenMaterialAuto, fmt.Sprintf("material LOD `spec` auto, none or level[:size],...: from the first level named on, bake each decimated level's materials into one material with one atlas set (base color, normal, and ORM and emissive where LOD0 has them), rebaked from LOD0's surface so the normal atlas keeps the relief the decimation lost, such as 2 or 2:1024,3:512; a level's atlas is the power-of-two width it names (64-%d), else half the previous level's, %d for the first; auto does so for the levels of an unskinned model without textures that lose its relief, from the one lit about %d degrees off LOD0 on", scenecore3.MaxTextureSize, scenelod.DefaultMaterialAtlasSize, lodgenReliefDegrees))
	visibleFrom := climesh.DefineVisibleFrom(fs, "from the model, before LOD0 and so from every level, the triangles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("lodgen takes one model or scene file, got %d arguments", len(args))
		}
		if cacheSize < 1 || cacheSize > scenemesh.MaxOptimizeCacheSize {
			return clicore.Usagef("-cache-size must be between 1 and %d, got %d", scenemesh.MaxOptimizeCacheSize, cacheSize)
		}
		if math.IsNaN(maxError) || math.IsInf(maxError, 0) || maxError < 0 {
			return clicore.Usagef("-max-error must be >= 0, got %v", maxError)
		}
		if minTris < 0 {
			return clicore.Usagef("-min-tris must be at least 0, got %d", minTris)
		}
		prefix = strings.TrimSpace(prefix)
		if strings.ContainsAny(prefix, `/\`) {
			return clicore.Usagef("-prefix %q must be a file name, not a path", prefix)
		}
		if math.IsNaN(pixelError) || math.IsInf(pixelError, 0) || pixelError <= 0 {
			return clicore.Usagef("-pixel-error must be > 0, got %v", pixelError)
		}

		if pixelPop < 0 {
			return clicore.Usagef("-pixel-pop must be at least 0, got %d", pixelPop)
		}
		if popViews < 1 || popViews > scenelodpop.MaxViews {
			return clicore.Usagef("-pixel-views must be between 1 and %d, got %d", scenelodpop.MaxViews, popViews)
		}
		if popSteps < 2 || popSteps > scenelodpop.MaxSteps {
			return clicore.Usagef("-pixel-steps must be between 2 and %d, got %d", scenelodpop.MaxSteps, popSteps)
		}
		if pixelPop == 0 {
			var stray []string
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "pixel-views" || f.Name == "pixel-steps" {
					stray = append(stray, "-"+f.Name)
				}
			})
			if len(stray) > 0 {
				return clicore.Usagef("%s needs -pixel-pop", strings.Join(stray, " and "))
			}
		}

		farLOD = strings.ToLower(strings.TrimSpace(farLOD))
		switch farLOD {
		case "", climesh.BillboardModeCross, climesh.BillboardModeTri, climesh.BillboardModeQuad, climesh.BillboardModeCloud:
		case climesh.BillboardModeOctahedral:
			return clicore.Usagef("-far-lod octahedral is not supported: an octahedral impostor needs its runtime shader; use kiln billboard -mode octahedral -shader")
		default:
			return clicore.Usagef("-far-lod must be cross, tri, quad or cloud, got %q", farLOD)
		}
		var farStray, cloudStray []string
		farScreenSet := false
		fs.Visit(func(f *flag.Flag) {
			farScreenSet = farScreenSet || f.Name == "far-screen"
			switch f.Name {
			case "far-screen", "far-size":
				farStray = append(farStray, "-"+f.Name)
			case "cloud-planes", "cloud-error":
				cloudStray = append(cloudStray, "-"+f.Name)
			}
		})
		if farLOD == "" && len(farStray) > 0 {
			return clicore.Usagef("%s needs -far-lod", strings.Join(farStray, " and "))
		}
		if farLOD != climesh.BillboardModeCloud && len(cloudStray) > 0 {
			return clicore.Usagef("%s needs -far-lod cloud", strings.Join(cloudStray, " and "))
		}
		cloudOpts, err := cliassemble2.ParseCloudOptions(cloudPlns, cloudErr)
		if err != nil {
			return err
		}
		if math.IsNaN(farScreen) || farScreen <= 0 || farScreen >= 1 {
			return clicore.Usagef("-far-screen must be between 0 and 1, got %v", farScreen)
		}
		if farSize < mediatexdelight.ImpostorMinAtlasSize || farSize > mediatexdelight.ImpostorMaxAtlasSize {
			return clicore.Usagef("-far-size must be between %d and %d, got %d", mediatexdelight.ImpostorMinAtlasSize, mediatexdelight.ImpostorMaxAtlasSize, farSize)
		}

		var ratios []float64
		nLevels := 0
		if strings.TrimSpace(ratiosSpec) != "" {
			var err error
			ratios, err = parseLODGenRatios(ratiosSpec)
			if err != nil {
				return err
			}
			nLevels = len(ratios)
		} else {
			r, err := scenelod.LODGenPresetRatios(preset)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			nLevels = len(r)
		}
		if math.IsNaN(minWeight) || minWeight < 0 || minWeight >= 1 {
			return clicore.Usagef("-bone-lod-min-weight must be at least 0 and below 1, got %v", minWeight)
		}
		var matSizes []int
		matLOD = strings.TrimSpace(matLOD)
		if matLOD != "" && matLOD != lodgenMaterialAuto && matLOD != lodgenMaterialNone {
			var err error
			if matSizes, err = parseMaterialLOD(matLOD, nLevels); err != nil {
				return err
			}
		}
		var dropJoint func(level int, name string) bool
		if strings.TrimSpace(boneLOD) != "" {
			var err error
			if dropJoint, err = parseBoneLOD(boneLOD, nLevels); err != nil {
				return err
			}
		}

		aoSource = strings.ToLower(strings.TrimSpace(aoSource))
		aoAttr = strings.TrimSpace(aoAttr)
		if !vertexAO {
			var stray []string
			fs.Visit(func(f *flag.Flag) {
				if strings.HasPrefix(f.Name, "ao-") {
					stray = append(stray, "-"+f.Name)
				}
			})
			if len(stray) > 0 {
				return clicore.Usagef("%s needs -vertex-ao", strings.Join(stray, " and "))
			}
		}
		switch {
		case aoSamples < 1 || aoSamples > scenevertex.MaxVertexBakeSamples:
			return clicore.Usagef("-ao-samples must be between 1 and %d, got %d", scenevertex.MaxVertexBakeSamples, aoSamples)
		case aoSource != scenelod.LODAOSourceLOD0 && aoSource != scenelod.LODAOSourceSelf:
			return clicore.Usagef("-ao-source must be lod0 or self, got %q", aoSource)
		case math.IsNaN(aoDistance) || math.IsInf(aoDistance, 0) || aoDistance < 0:
			return clicore.Usagef("-ao-distance must be a non-negative number, got %v", aoDistance)
		}
		if aoAttr != "COLOR_0" {
			if err := scenecore4.ValidateVertexColorAttribute(aoAttr); err != nil {
				return clicore.Usagef("-ao-attr: %v", err)
			}
		}

		if err := visibleFrom.Validate(fs); err != nil {
			return err
		}
		if outFile != "" && !strings.EqualFold(filepath.Ext(outFile), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", outFile)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if outDir == "" && outFile == "" {
			outDir = filepath.Join("out", stem+"-lods")
		}
		if prefix != "" && outDir == "" {
			return clicore.Usagef("-prefix names the -out-dir level files, so it needs -out-dir with -o")
		}

		doc := LodgenResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lodgen"},
			Input:      inPath,
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		visible, err := visibleFrom.Options(sc)
		if err != nil {
			return err
		}
		if visible != nil {
			rep, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{Cleanup: scenemesh.CleanupOptions{Visible: visible}})
			if err != nil {
				return err
			}
			doc.Visible = rep.Cleanup.Visible
			doc.Diagnostics = append(doc.Diagnostics, climesh.VisibleDiagnostics(inPath, "the model", doc.Visible)...)
		}

		lodOpts := scenelod.LODGenOptions{
			Preset:              preset,
			Ratios:              ratios,
			MaxError:            float32(maxError),
			CacheSize:           cacheSize,
			PixelErrorTolerance: pixelError,
			MinTriangles:        minTris,
			KeepHidden:          keepHidden,
		}
		if borders {
			lodOpts.Simplify = func(m render3d.Mesh, o render3d.SimplifyOptions) (render3d.Mesh, error) {
				o.LockBorder = true
				return render3d.SimplifyMesh(m, o)
			}
			if lodgenSkinned(sc.Built) {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLODSkipped, Stage: diag.StageMesh, File: inPath, Message: "-pin-boundaries locks the borders of unskinned parts only; the skinned parts decimate with their borders free"})
			}
		}
		chain, err := scenemeshops.BuildLODChain(context.Background(), sc.Built, lodOpts)
		if err != nil {
			return err
		}
		if pixelPop > 0 {
			popOpts := scenelodpop.Options{Pixels: pixelPop, Views: popViews, Steps: popSteps, ReferenceHeight: scenelod.DefaultLODReferenceHeight}
			measured, err := scenelodpop.Measure(context.Background(), sc.Built, chain, popOpts)
			if err != nil {
				return err
			}
			scenelodpop.Apply(chain, measured, scenelodpop.ScreenSizes(popSteps))
			settings := popOpts.Settings()
			doc.PixelPop = &settings
		}
		scenemeshops.MeasureLODThinning(sc.Built, chain, pixelError, scenelod.DefaultLODReferenceHeight)
		if dropJoint != nil || minWeight > 0 {
			scenelod.ApplyBoneLOD(sc.Built, chain, scenelod.BoneLODOptions{Drop: dropJoint, MinWeight: float32(minWeight)})
			if chain.Reports[0].Joints == 0 {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLODSkipped, Stage: diag.StageMesh, File: inPath, Message: "the model has no skin for -bone-lod or -bone-lod-min-weight to drop joints from"})
			}
		}

		lodgenShading(sc.Built, chain, matSizes)
		if matLOD == lodgenMaterialAuto {
			matSizes, doc.ReliefBaked = lodgenReliefSizes(sc.Built, chain)
		}
		if matSizes != nil {
			mds, err := sceneperf.BakeLODMaterials(sc.Built, chain, matSizes)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, mds...)
		}

		var ao *scenevertex.LODVertexAO
		if vertexAO {
			if ao, err = scenevertex.BakeLODVertexAO(sc.Built, chain, scenelod.LODVertexAOOptions{
				Samples:  aoSamples,
				Source:   aoSource,
				Attr:     aoAttr,
				Distance: aoDistance,
				Seed:     scenevertex.DefaultVertexBakeOptions().Seed,
			}); err != nil {
				return err
			}
			doc.VertexAO = &ao.Report
		}

		var card *sceneclothedit1.Scene
		if farLOD != "" {
			if card, doc.FarCloud, err = a.LodgenFarCard(sc.Built, stem, farLOD, farSize, cloudOpts, asJSON); err != nil {
				return err
			}
			// A coarse last level can already switch in below the default size, so the card then takes over at half that level's size.
			if last := chain.Levels[len(chain.Levels)-1].Report.ScreenSize; !farScreenSet && farScreen >= last {
				farScreen = last / 2
			}
			if err := chain.AppendCard(card.Built.Drawables[0], farLOD, farScreen); err != nil {
				return clicore.Usagef("-far-screen: %v", err)
			}
		}

		scenelod.MeasureLODMaterials(sc.Built, chain)
		for _, lv := range chain.Levels {
			if d := lodgenMissed(inPath, lv.Report, maxError); d != nil {
				doc.Diagnostics = append(doc.Diagnostics, *d)
			}
			if d := lodgenThin(inPath, lv.Report); d != nil {
				doc.Diagnostics = append(doc.Diagnostics, *d)
			}
		}
		doc.Diagnostics = append(doc.Diagnostics, lodgenClose(inPath, chain.Reports)...)

		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}

		doc.Preset = chain.Preset
		doc.BoundingSphereRadius = chain.BoundingSphereRadius
		doc.BoundingDiagonal = chain.BoundingDiagonal
		doc.Levels = make([]scenelod.LODGenLevelReport, len(chain.Reports))
		copy(doc.Levels, chain.Reports)

		fileStem := stem
		if prefix != "" {
			fileStem = prefix
		}
		if outDir != "" {
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			manifestLevels := make([]scenelod.LODGenLevelReport, len(chain.Levels))
			for i, lv := range chain.Levels {
				glbBytes, err := scenelodgen.ExportLODLevelGLB(sc.Built, lv, modelAnims)
				if err != nil {
					return fmt.Errorf("export LOD%d: %w", i, err)
				}
				baseName := fmt.Sprintf("%s_LOD%d.glb", fileStem, i)
				levelPath := filepath.Join(outDir, baseName)
				if err := mediaexr.WriteFile(levelPath, glbBytes); err != nil {
					return err
				}
				doc.Levels[i].File = levelPath
				manifestLevels[i] = doc.Levels[i]
				manifestLevels[i].File = filepath.ToSlash(baseName)
			}
			if card != nil {
				n := len(chain.Levels)
				glbBytes, _, err := sceneexportglb.ExportGLB(card.Built, nil)
				if err != nil {
					return fmt.Errorf("export LOD%d: %w", n, err)
				}
				baseName := fmt.Sprintf("%s_LOD%d.glb", fileStem, n)
				levelPath := filepath.Join(outDir, baseName)
				if err := mediaexr.WriteFile(levelPath, glbBytes); err != nil {
					return err
				}
				doc.Levels[n].File = levelPath
				manifestLevels = append(manifestLevels, doc.Levels[n])
				manifestLevels[n].File = filepath.ToSlash(baseName)
			}

			manifest := LodgenManifest{
				Version:              clicore.JsonVersion,
				Input:                inPath,
				Preset:               chain.Preset,
				BoundingSphereRadius: chain.BoundingSphereRadius,
				BoundingDiagonal:     chain.BoundingDiagonal,
				Levels:               manifestLevels,
			}
			manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				return err
			}
			manifestPath := filepath.Join(outDir, "lods.json")
			if err := mediaexr.WriteFile(manifestPath, append(manifestBytes, '\n')); err != nil {
				return err
			}
			doc.OutDir = outDir
			doc.Manifest = manifestPath
		}

		if outFile != "" {
			combinedBytes, levels, err := scenelodgen.ExportCombinedLODGLB(sc.Built, chain, modelAnims)
			if err != nil {
				return fmt.Errorf("export combined LODs: %w", err)
			}
			doc.Diagnostics = append(doc.Diagnostics, climesh.LODLevelDiagnostics(outFile, levels)...)
			if err := os.MkdirAll(filepath.Dir(outFile), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(outFile, combinedBytes); err != nil {
				return err
			}
			doc.CombinedFile = outFile
			doc.CombinedBytes = len(combinedBytes)
			if outDir == "" {
				for i := range doc.Levels {
					doc.Levels[i].File = outFile
				}
			}
		}

		if !asJSON {
			for _, lv := range doc.Levels {
				if lv.Billboard != "" {
					fmt.Fprintf(a.Stdout, "LOD%d (%s billboard): %d tris, %d verts, screenSize %.4f%s\n", lv.Level, lv.Billboard, lv.Triangles, lv.Vertices, lv.ScreenSize, lodMaterialText(lv))
					continue
				}
				joints := ""
				if lv.Joints > 0 {
					joints = fmt.Sprintf(", %d joints", lv.Joints)
				}
				aoText := ""
				if lv.AOMean != nil {
					aoText = fmt.Sprintf(", ao %.3f", *lv.AOMean)
				}
				reached := ""
				if climesh.MissedTarget(lv.Triangles, lv.TargetTriangles) {
					reached = fmt.Sprintf(", reached %.2f", lv.RatioReached)
				}
				fmt.Fprintf(a.Stdout, "LOD%d (ratio %.2f%s): %d tris, %d verts%s, acmr %.4f, maxErr %.6f, meanErr %.6f, screenSize %.4f%s%s%s%s\n",
					lv.Level, lv.Ratio, reached, lv.Triangles, lv.Vertices, joints, lv.ACMR, lv.MaxError, lv.MeanError, lv.ScreenSize, lodPopText(lv), aoText, lodMaterialText(lv), climesh.ShellText(lv.Shells))
			}
			if lv := doc.ReliefBaked; lv > 0 {
				fmt.Fprintf(a.Stdout, "from LOD%d on LOD0's relief and colour are baked into maps, without which those levels would look smoother or more crumpled; -material-lod none leaves them plain\n", lv)
			} else if hint := lodgenReliefHint(doc.Levels); hint != "" {
				fmt.Fprintln(a.Stdout, hint)
			}
			if r := doc.VertexAO; r != nil {
				how := "written as a VEC4 attribute, COLOR_0 kept"
				if r.Attr == "COLOR_0" {
					how = "created"
					if r.MultipliedParts > 0 {
						how = fmt.Sprintf("multiplied into the existing vertex colors of %d parts", r.MultipliedParts)
					}
				}
				fmt.Fprintf(a.Stdout, "vertex AO from %s, %d samples, distance %.4f: %s %s\n", r.Source, r.Samples, r.Distance, r.Attr, how)
			}
			if r := doc.Visible; r != nil {
				fmt.Fprintf(a.Stdout, "visible from %d viewpoints: removed %d of %d triangles, %.2f m2\n", r.Viewpoints, r.RemovedTriangles, r.KeptTriangles+r.RemovedTriangles, r.RemovedArea)
			}
			if doc.Manifest != "" {
				fmt.Fprintf(a.Stdout, "%s\n", doc.Manifest)
			}
			if doc.CombinedFile != "" {
				fmt.Fprintf(a.Stdout, "%s (%d bytes)\n", doc.CombinedFile, doc.CombinedBytes)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// lodgenSkinned reports whether a visible part of b is skinned, which -pin-boundaries leaves to the default simplifier.
func lodgenSkinned(b *scenemodel.Built) bool {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if scenecore2.PartSkinned(d, &d.Parts[pi]) {
				return true
			}
		}
	}
	return false
}

// parseBoneLOD parses the -bone-lod spec of a chain of levels levels and returns whether a level drops a joint by name: when a group or glob of that level or a finer one names it.
func parseBoneLOD(spec string, levels int) (func(level int, name string) bool, error) {
	type rule struct {
		level int
		match func(name string) bool
	}
	var rules []rule
	seen := map[int]bool{}
	for _, entry := range strings.Split(spec, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		lvText, list, ok := strings.Cut(entry, ":")
		lv, err := strconv.Atoi(strings.TrimSpace(lvText))
		if !ok || err != nil {
			return nil, clicore.Usagef("-bone-lod entry %q must be level:groups, such as 2:fingers,face", entry)
		}
		if lv < 1 || lv >= levels {
			return nil, clicore.Usagef("-bone-lod level %d must name a coarser level of the %d-level chain, 1 to %d", lv, levels, levels-1)
		}
		if seen[lv] {
			return nil, clicore.Usagef("-bone-lod names level %d twice", lv)
		}
		seen[lv] = true
		n := len(rules)
		for _, raw := range strings.Split(list, ",") {
			g := strings.TrimSpace(raw)
			switch {
			case g == "":
				continue
			case slices.Contains(animimport.BoneGroups, strings.ToLower(g)):
				group := strings.ToLower(g)
				rules = append(rules, rule{lv, func(name string) bool { return animimport.BoneInGroup(name, group) }})
			case strings.ContainsAny(g, "*?["):
				pat := strings.ToLower(g)
				if _, err := path.Match(pat, ""); err != nil {
					return nil, clicore.Usagef("-bone-lod pattern %q: %v", g, err)
				}
				rules = append(rules, rule{lv, func(name string) bool {
					ok, _ := path.Match(pat, strings.ToLower(name))
					return ok
				}})
			default:
				return nil, clicore.Usagef("-bone-lod group %q must be %s, or a glob on joint names such as *_twist*", g, strings.Join(animimport.BoneGroups, ", "))
			}
		}
		if len(rules) == n {
			return nil, clicore.Usagef("-bone-lod level %d lists no groups", lv)
		}
	}
	if len(rules) == 0 {
		return nil, clicore.Usagef("-bone-lod must list level:groups, such as 2:fingers,face")
	}
	return func(level int, name string) bool {
		for _, r := range rules {
			if r.level <= level && r.match(name) {
				return true
			}
		}
		return false
	}, nil
}

// lodgenMissed is climesh.DecimationMissed for a level of the chain, with the ways around it kiln lodgen has.
func lodgenMissed(file string, lv scenelod.LODGenLevelReport, maxError float64) *diag.Diagnostic {
	d := climesh.DecimationMissed(file, fmt.Sprintf("LOD%d", lv.Level), lv.Triangles, lv.TargetTriangles, false, 0)
	if d == nil {
		return nil
	}
	d.Fix = fmt.Sprintf("merge or drop small pieces, try kiln meshdecimate -target-tris %d for the level, which takes some models of hard-edged pieces further, or end the chain at a finer ratio and draw what lies beyond it as cards with -far-lod cross", lv.TargetTriangles)
	if maxError > 0 {
		d.Fix = fmt.Sprintf("raise -max-error %g if it is what stopped the decimation; else ", maxError) + d.Fix
	}
	return d
}

// lodgenThin warns that parts of the level lv, named worst first, lost most of their thickness, or returns nil.
func lodgenThin(file string, lv scenelod.LODGenLevelReport) *diag.Diagnostic {
	if len(lv.ThinParts) == 0 {
		return nil
	}
	var names []string
	for i, p := range lv.ThinParts {
		if i == lodgenThinNamed {
			names = append(names, fmt.Sprintf("%d more", len(lv.ThinParts)-i))
			break
		}
		names = append(names, fmt.Sprintf("%s of %s over %.0f%% of its surface", p.Part, p.Object, 100*p.Share))
	}
	return &diag.Diagnostic{
		Severity: diag.Warning, Code: diag.CodeLODThinPart, Stage: diag.StageMesh, File: file,
		Message: fmt.Sprintf("LOD%d keeps less than half of the thickness LOD0 has in %s", lv.Level, strings.Join(names, ", ")),
		Fix:     fmt.Sprintf("give the level more triangles than ratio %g in -ratios, or end the chain before it and draw what lies beyond as cards with -far-lod cross", lv.Ratio),
	}
}

// lodgenThinNamed is how many of a level's thinned parts its warning names.
const lodgenThinNamed = 3

// lodgenCloseSwitch is how much smaller than the level before it, as a share of that level's screen size, a level must switch in at for that level to be worth its memory.
const lodgenCloseSwitch = 0.15

// lodgenClose warns of the levels that switch in so soon after the level before them that it is hardly ever drawn. LOD0 is drawn at every size above LOD1's, however near the full screen that is, so it never counts as such a level.
func lodgenClose(file string, levels []scenelod.LODGenLevelReport) []diag.Diagnostic {
	var out []diag.Diagnostic
	for i := 2; i < len(levels); i++ {
		prev, lv := levels[i-1], levels[i]
		if lv.ScreenSize < prev.ScreenSize*(1-lodgenCloseSwitch) {
			continue
		}
		fix := fmt.Sprintf("drop LOD%d or LOD%d from -ratios, or set their ratios further apart than %g and %g", prev.Level, lv.Level, prev.Ratio, lv.Ratio)
		if lv.Billboard != "" {
			fix = fmt.Sprintf("drop LOD%d from -ratios, or lower -far-screen %g", prev.Level, lv.ScreenSize)
		}
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeLODLevelsClose, Stage: diag.StageMesh, File: file,
			Message: fmt.Sprintf("LOD%d switches in at %.4f of the screen height and LOD%d already at %.4f, so LOD%d is hardly ever drawn", prev.Level, prev.ScreenSize, lv.Level, lv.ScreenSize, prev.Level),
			Fix:     fix,
		})
	}
	return out
}

// The values of -material-lod besides a list of levels: auto bakes where lodgenReliefSizes finds relief lost, none bakes nothing.
const (
	lodgenMaterialAuto = "auto"
	lodgenMaterialNone = "none"
)

// lodgenReliefDegrees is the shading error from which on a level visibly looks smoother, or more crumpled, than LOD0: a rock at a twentieth of its triangles comes to about twice that, turned and boxy parts to a few degrees.
const lodgenReliefDegrees = 10

// lodgenShading measures the ShadingError of the levels of chain, built from b, that could have lost LOD0's relief and get no atlas in matSizes, whose normal map would carry it.
func lodgenShading(b *scenemodel.Built, chain *scenelod.LODGenChain, matSizes []int) {
	base := chain.Levels[0]
	for i := 1; i < len(chain.Levels); i++ {
		lv := &chain.Levels[i]
		if 3*lv.Report.Triangles > base.Report.Triangles || i < len(matSizes) && matSizes[i] > 0 {
			continue
		}
		var sum, area float64
		for _, d := range b.Drawables {
			parts := lv.Parts[d]
			for pi := range parts {
				if pi >= len(base.Parts[d]) {
					break
				}
				deg, a := scenemesh.ShadingError(base.Parts[d][pi].Mesh, parts[pi].Mesh)
				sum, area = sum+deg*a, area+a
			}
		}
		if area > 0 {
			lv.Report.ShadingError = scenelod.RoundTo(sum/area, 1)
			chain.Reports[i].ShadingError = lv.Report.ShadingError
		}
	}
}

// lodgenReliefSizes returns the atlas widths, as parseMaterialLOD does, that -material-lod auto bakes the levels of chain with, and the first level it bakes, or nil and 0 when no level lost enough of LOD0's relief or a bake would cost more than it gives: a skinned model, or one that has textures, vertex colours or transparency, keeps its materials.
// The bake starts at the first level half as far off as the one that calls for it, so no plain level lies between two that look like LOD0.
func lodgenReliefSizes(b *scenemodel.Built, chain *scenelod.LODGenChain) ([]int, int) {
	if lodgenReliefHint(chain.Reports) == "" || lodgenSkinned(b) {
		return nil, 0
	}
	for _, d := range b.Drawables {
		for _, p := range chain.Levels[0].Parts[d] {
			if len(p.Mesh.Colors) > 0 || len(p.VertexColors) > 0 || p.Material.AlphaMode != render3d.AlphaOpaque {
				return nil, 0
			}
		}
	}
	scenelod.MeasureLODMaterials(b, chain)
	if len(chain.Reports[0].Textures) > 0 {
		return nil, 0
	}
	sizes := make([]int, len(chain.Levels))
	first, width := 0, scenelod.DefaultMaterialAtlasSize
	for i := range chain.Levels {
		if first == 0 && chain.Reports[i].ShadingError < lodgenReliefDegrees/2 {
			continue
		}
		if first == 0 {
			first = i
		}
		sizes[i], width = width, max(width/2, lodgenMinAtlas)
		// The level's normal map now carries what its vertices lost.
		chain.Reports[i].ShadingError, chain.Levels[i].Report.ShadingError = 0, 0
	}
	return sizes, first
}

// lodgenReliefHint tells how to keep the relief the levels lost, or is empty when none lost much.
func lodgenReliefHint(levels []scenelod.LODGenLevelReport) string {
	for _, lv := range levels {
		if lv.ShadingError >= lodgenReliefDegrees {
			return fmt.Sprintf("LOD%d is lit %.0f degrees off LOD0 on average, so it looks smoother or more crumpled: -material-lod %d bakes LOD0's relief and colour into a normal map and one material for it and every coarser level", lv.Level, lv.ShadingError, lv.Level)
		}
	}
	return ""
}

// lodPopText is the text report of what -pixel-pop measured for lv against the screen size its surface deviation gives.
func lodPopText(lv scenelod.LODGenLevelReport) string {
	if lv.PixelErrors == nil {
		return ""
	}
	s := fmt.Sprintf(" (deviation %.4f, pixel pop %.4f", lv.DeviationScreenSize, lv.PixelScreenSize)
	if lv.PixelLimited {
		s += ", over budget at every size"
	}
	return s + ")"
}

// lodMaterialText is the text report of lv's materials and textures.
func lodMaterialText(lv scenelod.LODGenLevelReport) string {
	s := fmt.Sprintf(", materials %d", lv.Materials)
	if lv.AtlasSize > 0 {
		s += fmt.Sprintf(" (%dpx atlas)", lv.AtlasSize)
	}
	if len(lv.Textures) > 0 {
		s += fmt.Sprintf(", textures %d (%.2f MiB)", len(lv.Textures), float64(lv.TextureBytes)/(1<<20))
	}
	return s
}

// lodgenMinAtlas is the narrowest atlas -material-lod halves a level's atlas down to, the smallest a bake makes.
const lodgenMinAtlas = 64

// parseMaterialLOD parses the -material-lod spec of a chain of levels levels into each level's atlas width, 0 for a level that keeps its materials: every level from the first the spec names on takes the width the spec gives it, else half the previous level's, and the first one DefaultMaterialAtlasSize.
func parseMaterialLOD(spec string, levels int) ([]int, error) {
	named := map[int]int{}
	start, last := -1, -1
	for _, entry := range strings.Split(spec, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		lvText, sizeText, hasSize := strings.Cut(entry, ":")
		lv, err := strconv.Atoi(strings.TrimSpace(lvText))
		if err != nil {
			return nil, clicore.Usagef("-material-lod entry %q must be level or level:size, such as 2 or 2:1024", entry)
		}
		if lv < 1 || lv >= levels {
			return nil, clicore.Usagef("-material-lod level %d must name a coarser level of the %d-level chain, 1 to %d", lv, levels, levels-1)
		}
		if last >= 0 && lv <= last {
			return nil, clicore.Usagef("-material-lod levels must increase, got %d after %d", lv, last)
		}
		size := 0
		if hasSize {
			size, err = strconv.Atoi(strings.TrimSpace(sizeText))
			if err != nil || !scenecore5.IsValidBakeSize(size) {
				return nil, clicore.Usagef("-material-lod level %d size %q must be a power of two between %d and %d", lv, strings.TrimSpace(sizeText), lodgenMinAtlas, scenecore3.MaxTextureSize)
			}
		}
		if start < 0 {
			start = lv
		}
		named[lv], last = size, lv
	}
	if start < 0 {
		return nil, clicore.Usagef("-material-lod must name a level, such as 2 or 2:1024,3:512")
	}
	sizes := make([]int, levels)
	prev := 0
	for i := start; i < levels; i++ {
		s := named[i]
		switch {
		case s == 0 && i == start:
			s = scenelod.DefaultMaterialAtlasSize
		case s == 0:
			s = max(prev/2, lodgenMinAtlas)
		case prev > 0 && s > prev:
			return nil, clicore.Usagef("-material-lod level %d atlas %d must not be wider than level %d's %d", i, s, i-1, prev)
		}
		sizes[i], prev = s, s
	}
	return sizes, nil
}

func parseLODGenRatios(s string) ([]float64, error) {
	var out []float64
	for _, raw := range strings.Split(s, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
			return nil, clicore.Usagef("-ratios value %q must be in (0, 1]", tok)
		}
		if n := len(out); n > 0 && v >= out[n-1] {
			return nil, clicore.Usagef("-ratios must strictly decrease from finest to coarsest, got %g after %g", v, out[n-1])
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, clicore.Usagef("-ratios must list at least one ratio in (0, 1]")
	}
	return out, nil
}
