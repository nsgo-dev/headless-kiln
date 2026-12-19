package cli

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

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelodgen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenevfx"
)

var lodgenCommand = &command{
	name:    "lodgen",
	args:    "<model.glb|.gltf|.obj|.stl|.fbx|scene.yaml>",
	summary: "Generate a calibrated, GPU-optimized game-engine LOD chain with surface deviation error and screen-size transition thresholds",
	define:  defineLODGen,
}

type lodgenResult struct {
	result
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
}

type lodgenManifest struct {
	Version              int                          `json:"version"`
	Input                string                       `json:"input"`
	Preset               string                       `json:"preset,omitempty"`
	BoundingSphereRadius float64                      `json:"boundingSphereRadius"`
	BoundingDiagonal     float64                      `json:"boundingDiagonal"`
	Levels               []scenelod.LODGenLevelReport `json:"levels"`
}

func defineLODGen(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir     string
		outFile    string
		preset     string
		ratiosSpec string
		maxError   float64
		cacheSize  int
		pixelError float64
		farLOD     string
		farScreen  float64
		farSize    int
		boneLOD    string
		minWeight  float64
		vertexAO   bool
		aoSamples  int
		aoSource   string
		aoAttr     string
		aoDistance float64
		asJSON     bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for per-level <stem>_LOD<n>.glb files and lods.json manifest (default out/<stem>-lods when -o is unset)")
	fs.StringVar(&outFile, "o", "", "combined multi-LOD output `file` ending in .glb containing <name>_LOD0, <name>_LOD1, ...")
	fs.StringVar(&preset, "preset", scenelod.LODPresetProp, "LOD ratio preset `name` (hero, prop, foliage or mobile); ignored when -ratios is set")
	fs.StringVar(&ratiosSpec, "ratios", "", "explicit comma-separated decreasing triangle `ratios` in (0, 1], such as 1.0,0.5,0.25,0.1")
	fs.Float64Var(&maxError, "max-error", 0, "optional QEM simplification error `bound` (0 disables)")
	fs.IntVar(&cacheSize, "cache-size", scenemesh.DefaultOptimizeCacheSize, fmt.Sprintf("FIFO post-transform vertex cache size `N` for ACMR/ATVR reporting (1-%d)", scenemesh.MaxOptimizeCacheSize))
	fs.Float64Var(&pixelError, "pixel-error", scenelod.DefaultLODPixelError, "screen-space geometric error `pixels` at 1080p used to calibrate screenSize thresholds")
	fs.StringVar(&farLOD, "far-lod", "", "append a billboard card as the far LOD level, baked as kiln billboard -mode bakes it: `layout` cross (2 crossed quads), tri (3 star-crossed quads) or quad (1 card), with an alpha-cutout material")
	fs.Float64Var(&farScreen, "far-screen", 0.02, "screen-height `fraction` below which the -far-lod card replaces the coarsest decimated level; must be below that level's screenSize")
	fs.IntVar(&farSize, "far-size", 512, fmt.Sprintf("-far-lod card atlas width in `pixels` (%d-%d)", mediatexdelight.ImpostorMinAtlasSize, mediatexdelight.ImpostorMaxAtlasSize))
	fs.StringVar(&boneLOD, "bone-lod", "", "skeleton LOD `spec` level:groups;...: the joints each coarser level drops from its skin, such as 2:fingers,face,twist;3:helpers; a group is "+strings.Join(animimport.BoneGroups, ", ")+" or a glob on joint names such as *_twist*, and a level also drops what finer levels drop; a dropped joint's weights move to its nearest kept ancestor")
	fs.Float64Var(&minWeight, "bone-lod-min-weight", 0, "drop from each coarser level's skin the joints whose largest influence on that level is below `weight` (0 keeps them), folding their weights into their nearest kept ancestor")
	fs.BoolVar(&vertexAO, "vertex-ao", false, "bake ambient occlusion into every geometry level's vertices, consistent across the chain so the shading does not pop where levels switch")
	fs.IntVar(&aoSamples, "ao-samples", 32, fmt.Sprintf("-vertex-ao hemisphere rays per vertex `N` (1-%d)", scenevertex.MaxVertexBakeSamples))
	fs.StringVar(&aoSource, "ao-source", scenelod.LODAOSourceLOD0, "-vertex-ao `source`: lod0 bakes LOD0 once and gives each coarser vertex the AO of the closest point on LOD0; self bakes every level's vertices against LOD0's geometry as the occluder")
	fs.StringVar(&aoAttr, "ao-attr", "COLOR_0", "-vertex-ao target `attribute`: COLOR_0 multiplies into existing vertex colors or creates them; another name (COLOR_1 and up, or a leading underscore such as _AO) writes a VEC4 attribute and keeps COLOR_0")
	fs.Float64Var(&aoDistance, "ao-distance", 0, "-vertex-ao ray `length` in metres (0 = a quarter of LOD0's bounding diagonal)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("lodgen takes one model or scene file, got %d arguments", len(args))
		}
		if cacheSize < 1 || cacheSize > scenemesh.MaxOptimizeCacheSize {
			return usagef("-cache-size must be between 1 and %d, got %d", scenemesh.MaxOptimizeCacheSize, cacheSize)
		}
		if math.IsNaN(maxError) || math.IsInf(maxError, 0) || maxError < 0 {
			return usagef("-max-error must be >= 0, got %v", maxError)
		}
		if math.IsNaN(pixelError) || math.IsInf(pixelError, 0) || pixelError <= 0 {
			return usagef("-pixel-error must be > 0, got %v", pixelError)
		}

		farLOD = strings.ToLower(strings.TrimSpace(farLOD))
		switch farLOD {
		case "", billboardModeCross, billboardModeTri, billboardModeQuad:
		case billboardModeOctahedral:
			return usagef("-far-lod octahedral is not supported: an octahedral impostor needs its runtime shader; use kiln billboard -mode octahedral -shader")
		default:
			return usagef("-far-lod must be cross, tri or quad, got %q", farLOD)
		}
		if farLOD == "" {
			var stray []string
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "far-screen" || f.Name == "far-size" {
					stray = append(stray, "-"+f.Name)
				}
			})
			if len(stray) > 0 {
				return usagef("%s needs -far-lod", strings.Join(stray, " and "))
			}
		}
		if math.IsNaN(farScreen) || farScreen <= 0 || farScreen >= 1 {
			return usagef("-far-screen must be between 0 and 1, got %v", farScreen)
		}
		if farSize < mediatexdelight.ImpostorMinAtlasSize || farSize > mediatexdelight.ImpostorMaxAtlasSize {
			return usagef("-far-size must be between %d and %d, got %d", mediatexdelight.ImpostorMinAtlasSize, mediatexdelight.ImpostorMaxAtlasSize, farSize)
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
				return usagef("%v", err)
			}
			nLevels = len(r)
		}
		if math.IsNaN(minWeight) || minWeight < 0 || minWeight >= 1 {
			return usagef("-bone-lod-min-weight must be at least 0 and below 1, got %v", minWeight)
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
				return usagef("%s needs -vertex-ao", strings.Join(stray, " and "))
			}
		}
		switch {
		case aoSamples < 1 || aoSamples > scenevertex.MaxVertexBakeSamples:
			return usagef("-ao-samples must be between 1 and %d, got %d", scenevertex.MaxVertexBakeSamples, aoSamples)
		case aoSource != scenelod.LODAOSourceLOD0 && aoSource != scenelod.LODAOSourceSelf:
			return usagef("-ao-source must be lod0 or self, got %q", aoSource)
		case math.IsNaN(aoDistance) || math.IsInf(aoDistance, 0) || aoDistance < 0:
			return usagef("-ao-distance must be a non-negative number, got %v", aoDistance)
		}
		if aoAttr != "COLOR_0" {
			if err := scenecore4.ValidateVertexColorAttribute(aoAttr); err != nil {
				return usagef("-ao-attr: %v", err)
			}
		}

		if outFile != "" && !strings.EqualFold(filepath.Ext(outFile), ".glb") {
			return usagef("-o %q must end with .glb", outFile)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if outDir == "" && outFile == "" {
			outDir = filepath.Join("out", stem+"-lods")
		}

		doc := lodgenResult{
			result: result{Version: jsonVersion, Command: "lodgen"},
			Input:  inPath,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		chain, err := scenemeshops.BuildLODChain(context.Background(), sc.Built, scenelod.LODGenOptions{
			Preset:              preset,
			Ratios:              ratios,
			MaxError:            float32(maxError),
			CacheSize:           cacheSize,
			PixelErrorTolerance: pixelError,
		})
		if err != nil {
			return err
		}
		if dropJoint != nil || minWeight > 0 {
			scenelod.ApplyBoneLOD(sc.Built, chain, scenelod.BoneLODOptions{Drop: dropJoint, MinWeight: float32(minWeight)})
			if chain.Reports[0].Joints == 0 {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLODSkipped, Stage: diag.StageMesh, File: inPath, Message: "the model has no skin for -bone-lod or -bone-lod-min-weight to drop joints from"})
			}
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
			if card, err = a.lodgenFarCard(sc.Built, stem, farLOD, farSize, asJSON); err != nil {
				return err
			}
			if err := chain.AppendCard(card.Built.Drawables[0], farLOD, farScreen); err != nil {
				return usagef("-far-screen: %v", err)
			}
		}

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
				if ao != nil && aoAttr != "COLOR_0" {
					if glbBytes, err = ao.WriteAttr(glbBytes, i); err != nil {
						return fmt.Errorf("export LOD%d: %w", i, err)
					}
				}
				baseName := fmt.Sprintf("%s_LOD%d.glb", stem, i)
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
				baseName := fmt.Sprintf("%s_LOD%d.glb", stem, n)
				levelPath := filepath.Join(outDir, baseName)
				if err := mediaexr.WriteFile(levelPath, glbBytes); err != nil {
					return err
				}
				doc.Levels[n].File = levelPath
				manifestLevels = append(manifestLevels, doc.Levels[n])
				manifestLevels[n].File = filepath.ToSlash(baseName)
			}

			manifest := lodgenManifest{
				Version:              jsonVersion,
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
			combinedBytes, sib, err := scenelodgen.ExportCombinedLODGLB(sc.Built, chain, modelAnims)
			if err != nil {
				return fmt.Errorf("export combined LODs: %w", err)
			}
			doc.Diagnostics = append(doc.Diagnostics, lodSiblingDiagnostics(outFile, sib)...)
			if ao != nil && aoAttr != "COLOR_0" {
				if combinedBytes, err = ao.WriteCombinedAttr(combinedBytes); err != nil {
					return fmt.Errorf("export combined LODs: %w", err)
				}
			}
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
					fmt.Fprintf(a.stdout, "LOD%d (%s billboard): %d tris, %d verts, screenSize %.4f\n", lv.Level, lv.Billboard, lv.Triangles, lv.Vertices, lv.ScreenSize)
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
				fmt.Fprintf(a.stdout, "LOD%d (ratio %.2f): %d tris, %d verts%s, acmr %.4f, maxErr %.6f, meanErr %.6f, screenSize %.4f%s\n",
					lv.Level, lv.Ratio, lv.Triangles, lv.Vertices, joints, lv.ACMR, lv.MaxError, lv.MeanError, lv.ScreenSize, aoText)
			}
			if r := doc.VertexAO; r != nil {
				how := "written as a VEC4 attribute, COLOR_0 kept"
				if r.Attr == "COLOR_0" {
					how = "created"
					if r.MultipliedParts > 0 {
						how = fmt.Sprintf("multiplied into the existing vertex colors of %d parts", r.MultipliedParts)
					}
				}
				fmt.Fprintf(a.stdout, "vertex AO from %s, %d samples, distance %.4f: %s %s\n", r.Source, r.Samples, r.Distance, r.Attr, how)
			}
			if doc.Manifest != "" {
				fmt.Fprintf(a.stdout, "%s\n", doc.Manifest)
			}
			if doc.CombinedFile != "" {
				fmt.Fprintf(a.stdout, "%s (%d bytes)\n", doc.CombinedFile, doc.CombinedBytes)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// lodgenFarCard bakes the far card of kiln lodgen -far-lod from b at rest with kiln billboard's cross-card bake, on the CPU so the same input gives the same bytes on every machine of a GOARCH, lit as kiln billboard lights a model without lights of its own. b is left as it was.
func (a *app) lodgenFarCard(b *scenemodel.Built, stem, mode string, atlasSize int, asJSON bool) (*sceneclothedit1.Scene, error) {
	if len(b.Lights) == 0 {
		defer scenecore8.ApplyStudioLighting(b)()
	}
	bounds, ok, err := scenecore8.TargetBounds(b, "")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("lodgen: model has no visible geometry for the far card")
	}
	c := &common{size: size{W: 64, H: 64}, ss: 1, msaa: 4, fxaa: "off", fxaaMode: rendercore.FXAAOff, device: rendercore.DeviceCPU, json: asJSON, renders: true}
	k, err := a.bakeCrossCard(b, "", bounds, mode, atlasSize, true, c)
	if err != nil {
		return nil, err
	}
	name := stem + "_billboard"
	sc, _, err := scenevfx.BuildBillboardMesh(k.spec(name, name+"_albedo.png", name+"_normal.png", scenevfx.DefaultBillboardAlphaCutoff, false))
	return sc, err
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
			return nil, usagef("-bone-lod entry %q must be level:groups, such as 2:fingers,face", entry)
		}
		if lv < 1 || lv >= levels {
			return nil, usagef("-bone-lod level %d must name a coarser level of the %d-level chain, 1 to %d", lv, levels, levels-1)
		}
		if seen[lv] {
			return nil, usagef("-bone-lod names level %d twice", lv)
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
					return nil, usagef("-bone-lod pattern %q: %v", g, err)
				}
				rules = append(rules, rule{lv, func(name string) bool {
					ok, _ := path.Match(pat, strings.ToLower(name))
					return ok
				}})
			default:
				return nil, usagef("-bone-lod group %q must be %s, or a glob on joint names such as *_twist*", g, strings.Join(animimport.BoneGroups, ", "))
			}
		}
		if len(rules) == n {
			return nil, usagef("-bone-lod level %d lists no groups", lv)
		}
	}
	if len(rules) == 0 {
		return nil, usagef("-bone-lod must list level:groups, such as 2:fingers,face")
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

func parseLODGenRatios(s string) ([]float64, error) {
	var out []float64
	for _, raw := range strings.Split(s, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
			return nil, usagef("-ratios value %q must be in (0, 1]", tok)
		}
		if n := len(out); n > 0 && v >= out[n-1] {
			return nil, usagef("-ratios must strictly decrease from finest to coarsest, got %g after %g", v, out[n-1])
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, usagef("-ratios must list at least one ratio in (0, 1]")
	}
	return out, nil
}
