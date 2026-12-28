package cliassemble2

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenebillboardcloud"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var BillboardCommand = &Command{
	Name:    "billboard",
	Args:    "<model" + clicore.ModelArgExts + " | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>",
	Summary: "Bake octahedral impostor atlases (albedo, normal, depth and JSON) or cross-card far-LOD billboard GLB meshes",
	Define:  defineBillboard,
}

func defineBillboard(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		mode         string
		out          string
		meshOut      string
		grid         int
		hemi         bool
		atlasSize    int
		normals      bool
		normalSpace  string
		depth        bool
		alphaCutoff  float64
		unlit        bool
		studio       bool
		studioPreset string
		ss           int
		msaa         int
		device       string
		target       string
		isolateStr   string
		hideStr      string
		assetRoot    string
		vars         clicore.ModelVars
		asJSON       bool
		shaderList   string
		shaderOut    string
		cloudPlanes  int
		cloudError   float64
	)

	fs.StringVar(&mode, "mode", climesh.BillboardModeOctahedral, "far-LOD bake `mode`: octahedral (NxN octahedral impostor atlas), cross (2 crossed quads = 4 tris), tri (3 star-crossed quads = 6 tris), quad (1 card = 2 tris) or cloud (a billboard cloud: cards fitted to the model's surfaces, one quad each)")
	fs.StringVar(&out, "o", "", "output `directory` for -mode octahedral (default out/<name>-impostor) or output .glb file for -mode cross|tri|quad|cloud (default out/<name>-billboard.glb)")
	fs.StringVar(&meshOut, "mesh", "", "optional single-quad impostor card `.glb` file to write in -mode octahedral, sized to the bounding sphere; -shader wgsl writes <-o>/card.glb when this is unset or outside the NSGo Game project")
	fs.IntVar(&grid, "grid", mediatexdelight.ImpostorDefaultGrid, fmt.Sprintf("octahedral grid resolution `N` (%d-%d, produces NxN views) for -mode octahedral", mediatexdelight.ImpostorMinGrid, mediatexdelight.ImpostorMaxGrid))
	fs.BoolVar(&hemi, "hemi", true, "bake upper-hemisphere octahedral directions (ground-based props/trees); set -hemi=false for full-sphere assets")
	fs.IntVar(&atlasSize, "atlas-size", mediatexdelight.ImpostorDefaultAtlasSize, fmt.Sprintf("target atlas width in `pixels` (%d-%d); for -mode cloud the largest atlas edge", mediatexdelight.ImpostorMinAtlasSize, mediatexdelight.ImpostorMaxAtlasSize))
	fs.BoolVar(&normals, "normals", true, "bake a pixel-aligned normal atlas (normal.png in octahedral mode, or <stem>_normal.png + embedded NormalTexture in the card modes)")
	fs.StringVar(&normalSpace, "normal-space", mediatexdelight.ImpostorNormalSpaceTangent, "normal atlas coordinate `space` for -mode octahedral: tangent (camera/tangent space) or world (world space)")
	fs.StringVar(&shaderList, "shader", "", "comma-separated runtime impostor shader `targets` to write for -mode octahedral, with the bake's constants filled in: unity-hlsl (Shader Graph Custom Function file), unreal-hlsl (Custom expression code and wiring notes), godot (Godot 4 .gdshader) or wgsl (NSGo Game material shader, with the impostor.material.yaml drawing the card through it and an impostor.scene.yaml switching from the model to the card with distance)")
	fs.StringVar(&shaderOut, "shader-out", "", "output `directory` for -shader files (default <-o>/shaders)")
	fs.BoolVar(&depth, "depth", true, "bake a pixel-aligned linear normalized depth atlas (depth.png) in -mode octahedral")
	fs.IntVar(&cloudPlanes, "cloud-planes", scenebillboardcloud.DefaultMaxPlanes, fmt.Sprintf("most cards `N` of -mode cloud (1-%d); triangles no card takes within the budget are left out and counted in the JSON", scenebillboardcloud.MaxPlanesLimit))
	fs.Float64Var(&cloudError, "cloud-error", scenebillboardcloud.DefaultError, fmt.Sprintf("distance a triangle may lie from its -mode cloud card, as a `fraction` of the bounding diagonal (above 0, at most %g)", scenebillboardcloud.MaxError))
	fs.Float64Var(&alphaCutoff, "alpha-cutoff", scenevfx.DefaultBillboardAlphaCutoff, "alpha mask `cutoff` in [0, 1] for generated billboard/impostor GLB materials")
	fs.BoolVar(&unlit, "unlit", false, "mark generated billboard/impostor GLB materials as unlit")
	fs.BoolVar(&studio, "studio", false, "override scene lighting with a studio lighting rig")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPresetProduct, "studio lighting `preset` when -studio is enabled")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.Var(&vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("billboard takes one model or scene file, got %d arguments", len(args))
		}
		mode = strings.ToLower(strings.TrimSpace(mode))
		switch mode {
		case climesh.BillboardModeOctahedral, climesh.BillboardModeCross, climesh.BillboardModeTri, climesh.BillboardModeQuad, climesh.BillboardModeCloud:
		default:
			return clicore.Usagef("-mode must be octahedral, cross, tri, quad or cloud, got %q", mode)
		}
		cloudOpts, err := ParseCloudOptions(cloudPlanes, cloudError)
		if err != nil {
			return err
		}
		if stray := setFlags(fs, "cloud-planes", "cloud-error"); len(stray) > 0 && mode != climesh.BillboardModeCloud {
			return clicore.Usagef("%s needs -mode cloud", strings.Join(stray, " and "))
		}
		if atlasSize < mediatexdelight.ImpostorMinAtlasSize || atlasSize > mediatexdelight.ImpostorMaxAtlasSize {
			return clicore.Usagef("-atlas-size must be between %d and %d, got %d", mediatexdelight.ImpostorMinAtlasSize, mediatexdelight.ImpostorMaxAtlasSize, atlasSize)
		}
		if ss < 1 || ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
		}
		if msaa != 1 && msaa != 4 {
			return clicore.Usagef("-msaa must be 1 or 4, got %d", msaa)
		}
		if math.IsNaN(alphaCutoff) || math.IsInf(alphaCutoff, 0) || alphaCutoff < 0 || alphaCutoff > 1 {
			return clicore.Usagef("-alpha-cutoff must be between 0 and 1, got %v", alphaCutoff)
		}
		normalSpace = strings.ToLower(strings.TrimSpace(normalSpace))
		if normalSpace != mediatexdelight.ImpostorNormalSpaceTangent && normalSpace != mediatexdelight.ImpostorNormalSpaceWorld {
			return clicore.Usagef("-normal-space must be tangent or world, got %q", normalSpace)
		}
		preset, err := scenecore6.ParseStudioPreset(studioPreset)
		if err != nil {
			return clicore.Usagef("-studio-preset: %v", err)
		}
		parsedDevice, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}

		shaderTargets, err := climesh.ParseShaderTargets(shaderList)
		if err != nil {
			return err
		}
		if shaderOut != "" && len(shaderTargets) == 0 {
			return clicore.Usagef("-shader-out needs -shader")
		}
		if len(shaderTargets) > 0 && mode != climesh.BillboardModeOctahedral {
			return clicore.Usagef("-shader is only used with -mode octahedral")
		}

		inputPath := args[0]
		if err := clibakemaps.RequireModelVars(vars, inputPath); err != nil {
			return err
		}

		if mode == climesh.BillboardModeOctahedral {
			if grid < mediatexdelight.ImpostorMinGrid || grid > mediatexdelight.ImpostorMaxGrid {
				return clicore.Usagef("-grid must be between %d and %d, got %d", mediatexdelight.ImpostorMinGrid, mediatexdelight.ImpostorMaxGrid, grid)
			}
			if atlasSize/grid < 4 {
				return clicore.Usagef("-atlas-size %d is too small for -grid %d (need at least %d)", atlasSize, grid, grid*4)
			}
			if meshOut != "" && !strings.EqualFold(filepath.Ext(meshOut), ".glb") {
				return clicore.Usagef("-mesh must end in .glb, got %q", meshOut)
			}
		} else {
			if meshOut != "" {
				return clicore.Usagef("-mesh is only used with -mode octahedral; use -o <out.glb> for -mode %s", mode)
			}
			if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o must end in .glb for -mode %s, got %q", mode, out)
			}
		}

		t0 := time.Now()
		c := &clicore.Common{
			AssetRoot: assetRoot,
			Size:      clicore.Size{W: 64, H: 64},
			Ss:        ss,
			Msaa:      msaa,
			Fxaa:      "off",
			FxaaMode:  rendercore.FXAAOff,
			Device:    parsedDevice,
			Json:      asJSON,
			Renders:   true,
			Vars:      vars,
		}

		doc := climesh.BillboardResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "billboard", Diagnostics: []diag.Diagnostic{}},
			Input:      inputPath,
			Mode:       mode,
			GOARCH:     runtime.GOARCH,
		}

		in, err := LoadRenderInputs(inputPath, c)
		if err != nil {
			return err
		}
		doc.BuildCache = in.BuildCache
		doc.Diagnostics = append(doc.Diagnostics, in.Ds...)
		if diag.HasErrors(doc.Diagnostics) {
			diag.Sort(doc.Diagnostics)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		restoreVis, err := scenecore6.ApplyVisibility(in.Sc.Built, isoIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()

		if studio {
			defer scenecore7.ApplyStudioLightingWith(in.Sc.Built, scenecore3.StudioOptions{Preset: preset})()
		}

		bounds, ok, err := scenecore8.TargetBounds(in.Sc.Built, target)
		if err != nil {
			return clicore.Usagef("-target: %v", err)
		}
		if !ok {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(inputPath, nil, renderlookdev.Stats{}))
			diag.Sort(doc.Diagnostics)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		stem := clicore.SceneBase(inputPath)
		if mode == climesh.BillboardModeOctahedral {
			if out == "" {
				out = filepath.Join("out", stem+"-impostor")
			}
			if len(shaderTargets) > 0 && shaderOut == "" {
				shaderOut = filepath.Join(out, "shaders")
			}
			var model []byte
			if slices.Contains(shaderTargets, impostorshader.TargetWGSL) {
				if model, err = climesh.ImpostorModelGLB(inputPath, in.Sc.Built, len(isoIDs) > 0 || len(hideIDs) > 0); err != nil {
					return err
				}
			}
			err = a.runOctahedralImpostor(in.Sc.Built, target, bounds, stem, out, meshOut, grid, hemi, atlasSize, normals, normalSpace, depth, alphaCutoff, unlit, shaderTargets, shaderOut, model, c, &doc)
		} else if mode == climesh.BillboardModeCloud {
			if out == "" {
				out = filepath.Join("out", stem+"-billboard.glb")
			}
			err = a.runCloudBillboard(in.Sc.Built, target, bounds, stem, out, cloudOpts, atlasSize, normals, alphaCutoff, unlit, c, &doc)
		} else {
			if out == "" {
				out = filepath.Join("out", stem+"-billboard.glb")
			}
			err = a.runCrossCardBillboard(in.Sc.Built, target, bounds, stem, mode, out, atlasSize, normals, alphaCutoff, unlit, c, &doc)
		}
		if err != nil {
			return err
		}

		if c.Pinned != nil {
			doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		}
		doc.MS = time.Since(t0).Milliseconds()
		diag.Sort(doc.Diagnostics)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func (a *App) runOctahedralImpostor(
	built *scenemodel.Built,
	target string,
	bounds math3d.AABB,
	stem, outDir, meshOut string,
	grid int,
	hemi bool,
	atlasSize int,
	wantNormals bool,
	normalSpace string,
	wantDepth bool,
	alphaCutoff float64,
	unlit bool,
	shaderTargets []string,
	shaderOut string,
	model []byte,
	c *clicore.Common,
	doc *climesh.BillboardResult,
) error {
	center, radius, err := scenevfx.BoundingSphere(built, target, bounds)
	if err != nil {
		return err
	}
	cells, err := mediatexdelight.OctahedralGrid(grid, hemi)
	if err != nil {
		return err
	}
	cellSize := atlasSize / grid
	if cellSize*c.Ss > clicore.MaxEdge {
		return clicore.Usagef("cell size %d with -ss %d exceeds %d", cellSize, c.Ss, clicore.MaxEdge)
	}

	opts := c.RenderOptions()
	opts.W = cellSize
	opts.H = cellSize
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true

	sess, err := renderanime.NewSession(built, opts)
	if err != nil {
		return err
	}
	defer sess.Close()
	wasUnpinned := c.Pinned == nil
	c.PinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.WarnDevice(*c.Pinned)
	}

	albedoCells := make([]*image.RGBA, len(cells))
	var normalCells, depthCells []*image.RGBA
	if wantNormals {
		normalCells = make([]*image.RGBA, len(cells))
	}
	if wantDepth {
		depthCells = make([]*image.RGBA, len(cells))
	}

	dist := radius*2.5 + 1.0
	depthNear := max(float32(0), dist-radius)
	depthFar := dist + radius

	for i, cell := range cells {
		dir := math3d.Vec3{
			X: float32(cell.Direction[0]),
			Y: float32(cell.Direction[1]),
			Z: float32(cell.Direction[2]),
		}
		cam := climesh.ImpostorOrthoCamera(center, radius, dir)
		albedo, _, ferr := sess.Frame(cam)
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			return fmt.Errorf("billboard octahedral cell (%d,%d): %w", cell.Row, cell.Col, ferr)
		}
		if albedo == nil {
			albedo = image.NewRGBA(image.Rect(0, 0, cellSize, cellSize))
		}
		albedoCells[i] = albedo

		if wantNormals || wantDepth {
			nImg, dImg := climesh.RenderBillboardCompanions(built, cam, albedo, center, radius, cellSize, cellSize, wantNormals, normalSpace, wantDepth)
			if wantNormals {
				normalCells[i] = nImg
			}
			if wantDepth {
				mediatexdelight.ImpostorDepthStraight(dImg)
				depthCells[i] = dImg
			}
		}
	}

	albedoAtlas, err := mediatexdelight.PackAtlasGrid(albedoCells, grid, grid)
	if err != nil {
		return err
	}
	var normalAtlas, depthAtlas *image.RGBA
	if wantNormals {
		if normalAtlas, err = mediatexdelight.PackAtlasGrid(normalCells, grid, grid); err != nil {
			return err
		}
	}
	if wantDepth {
		if depthAtlas, err = mediatexdelight.PackAtlasGrid(depthCells, grid, grid); err != nil {
			return err
		}
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	albedoPath := filepath.Join(outDir, "albedo.png")
	if err := mediaexr.WritePNG(albedoPath, albedoAtlas); err != nil {
		return err
	}
	var normalPath, depthPath string
	if normalAtlas != nil {
		normalPath = filepath.Join(outDir, "normal.png")
		if err := mediaexr.WritePNG(normalPath, normalAtlas); err != nil {
			return err
		}
	}
	if depthAtlas != nil {
		depthPath = filepath.Join(outDir, "depth.png")
		if err := mediaexr.WritePNG(depthPath, mediatexdelight.StraightView(depthAtlas)); err != nil {
			return err
		}
	}

	// The NSGo Game far-LOD scene draws the card from inside its project, so -shader wgsl writes one into outDir unless -mesh writes it there.
	cardOut := meshOut
	if model != nil && (meshOut == "" || !climesh.InNSGoProject(outDir, meshOut)) {
		cardOut = filepath.Join(outDir, climesh.ImpostorCardFile)
	}
	if cardOut != "" {
		meshSpec := scenevfx.BillboardSpec{
			Mode:        scenevfx.BillboardModeImpostor,
			Name:        stem + "_impostor",
			Center:      center,
			Width:       float64(radius * 2),
			Height:      float64(radius * 2),
			Albedo:      albedoAtlas,
			AlbedoName:  "albedo.png",
			AlphaCutoff: alphaCutoff,
			Unlit:       unlit,
		}
		if normalAtlas != nil && normalSpace == mediatexdelight.ImpostorNormalSpaceTangent {
			meshSpec.Normal = normalAtlas
			meshSpec.NormalName = "normal.png"
		}
		cardScene, stats, err := scenevfx.BuildBillboardMesh(meshSpec)
		if err != nil {
			return err
		}
		glbBytes, _, err := sceneexportglb.ExportGLB(cardScene.Built, nil)
		if err != nil {
			return err
		}
		for _, p := range []string{meshOut, cardOut} {
			if p == "" {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(p, glbBytes); err != nil {
				return err
			}
		}
		doc.Mesh = cmp.Or(meshOut, cardOut)
		doc.MeshStats = &stats
		doc.Bytes = len(glbBytes)
	}

	atlasW, atlasH := albedoAtlas.Bounds().Dx(), albedoAtlas.Bounds().Dy()
	invGrid := 1.0 / float64(grid)
	sphere := mediatexdelight.ImpostorSphere{
		Center: [3]float64{climesh.BillboardRound6(float64(center.X)), climesh.BillboardRound6(float64(center.Y)), climesh.BillboardRound6(float64(center.Z))},
		Radius: climesh.BillboardRound6(float64(radius)),
	}
	pixelHash := renderanime.PixelHash(albedoAtlas)
	manifest := mediatexdelight.ImpostorManifest{
		Version:        1,
		Mode:           climesh.BillboardModeOctahedral,
		Grid:           grid,
		Hemisphere:     hemi,
		AtlasWidth:     atlasW,
		AtlasHeight:    atlasH,
		CellWidth:      cellSize,
		CellHeight:     cellSize,
		UVCellSize:     [2]float64{climesh.BillboardRound6(invGrid), climesh.BillboardRound6(invGrid)},
		BoundingSphere: sphere,
		Albedo:         "albedo.png",
		ShaderParams: mediatexdelight.ImpostorShaderParams{
			GridSize:     grid,
			InvGridSize:  climesh.BillboardRound6(invGrid),
			Hemisphere:   hemi,
			SphereCenter: sphere.Center,
			SphereRadius: sphere.Radius,
			DepthNear:    climesh.BillboardRound6(float64(depthNear)),
			DepthFar:     climesh.BillboardRound6(float64(depthFar)),
			UVCellSize:   [2]float64{climesh.BillboardRound6(invGrid), climesh.BillboardRound6(invGrid)},
		},
		Cells:       cells,
		GOARCH:      runtime.GOARCH,
		PixelSHA256: pixelHash,
	}
	if normalPath != "" {
		manifest.Normal = "normal.png"
		manifest.ShaderParams.NormalSpace = normalSpace
	}
	if depthPath != "" {
		manifest.Depth = "depth.png"
	}
	if meshOut != "" {
		manifest.Mesh = filepath.Base(meshOut)
	}

	manifestPath := filepath.Join(outDir, "impostor.json")
	if err := mediatexdelight.WriteImpostorManifest(manifestPath, manifest); err != nil {
		return err
	}
	if len(shaderTargets) > 0 {
		params := impostorshader.ParamsFromManifest(manifest, alphaCutoff)
		if doc.Shaders, err = climesh.WriteImpostorShaders(shaderOut, shaderTargets, params); err != nil {
			return err
		}
		if model != nil {
			n := climesh.ImpostorNSGo{Dir: outDir, Shader: filepath.Join(shaderOut, impostorshader.WGSLFile), Card: cardOut, Model: model, Name: stem + " far LOD", P: params, Cell: cellSize}
			if err := climesh.WriteImpostorNSGo(n, doc); err != nil {
				return err
			}
		}
	}

	doc.OutDir = outDir
	doc.Albedo = albedoPath
	doc.Normal = normalPath
	doc.Depth = depthPath
	doc.Manifest = manifestPath
	doc.Grid = grid
	doc.Hemisphere = hemi
	if normalPath != "" {
		doc.NormalSpace = normalSpace
	}
	doc.AtlasWidth = atlasW
	doc.AtlasHeight = atlasH
	doc.CellWidth = cellSize
	doc.CellHeight = cellSize
	doc.Views = len(cells)
	doc.Sphere = &sphere
	doc.PixelSHA256 = pixelHash

	if !c.Json {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, %dx%d octahedral)\n%s\n", albedoPath, atlasW, atlasH, grid, grid, manifestPath)
		if normalPath != "" {
			fmt.Fprintln(a.Stdout, normalPath)
		}
		if depthPath != "" {
			fmt.Fprintln(a.Stdout, depthPath)
		}
		if doc.Mesh != "" {
			fmt.Fprintln(a.Stdout, doc.Mesh)
		}
		for _, p := range doc.Shaders {
			fmt.Fprintln(a.Stdout, p)
		}
		if doc.Scene != "" {
			fmt.Fprintf(a.Stdout, "%s\n%s\n%s (impostor beyond %g m)\n", doc.Material, doc.Model, doc.Scene, doc.LODDistance)
		}
	}
	return nil
}

// bakeCrossCard renders built, or its object target, from each card angle of mode (scene.BillboardAngles) into views atlasSize wide in all, on the device c pins, for kiln billboard and kiln lodgen -far-lod.
func (a *App) bakeCrossCard(
	built *scenemodel.Built,
	target string,
	bounds math3d.AABB,
	mode string,
	atlasSize int,
	wantNormals bool,
	c *clicore.Common,
) (*climesh.CrossCard, error) {
	angles, err := scenevfx.BillboardAngles(mode)
	if err != nil {
		return nil, err
	}
	center := bounds.Center()
	size := bounds.Size()

	// Horizontal diameter enclosing all vertices around (center.X, center.Z) so
	// no view angle clips the asset silhouette.
	var maxHorizSq float64
	_ = scenecore7.VisitPositions(built, target, func(p math3d.Vec3) {
		dx := float64(p.X - center.X)
		dz := float64(p.Z - center.Z)
		if sq := dx*dx + dz*dz; sq > maxHorizSq {
			maxHorizSq = sq
		}
	})
	cardW := math.Sqrt(maxHorizSq) * 2.0
	if cardW < 1e-3 {
		cardW = math.Max(float64(size.X), float64(size.Z))
	}
	if cardW < 1e-3 {
		cardW = 1.0
	}
	cardH := float64(size.Y)
	if cardH < 1e-3 {
		cardH = cardW
	}
	aspect := cardW / cardH

	nViews := len(angles)
	cellW := max(8, atlasSize/nViews)
	cellH := max(8, int(math.Round(float64(cellW)/aspect)))
	if cellH > atlasSize {
		cellH = atlasSize
		cellW = max(8, int(math.Round(float64(cellH)*aspect)))
	}
	if cellW*c.Ss > clicore.MaxEdge || cellH*c.Ss > clicore.MaxEdge {
		return nil, clicore.Usagef("billboard view size %dx%d with -ss %d exceeds %d", cellW, cellH, c.Ss, clicore.MaxEdge)
	}

	opts := c.RenderOptions()
	opts.W = cellW
	opts.H = cellH
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true

	sess, err := renderanime.NewSession(built, opts)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	wasUnpinned := c.Pinned == nil
	c.PinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.WarnDevice(*c.Pinned)
	}

	albedoViews := make([]*image.RGBA, nViews)
	var normalViews []*image.RGBA
	if wantNormals {
		normalViews = make([]*image.RGBA, nViews)
	}

	radius := float32(math.Hypot(cardW*0.5, cardH*0.5))
	for i, azDeg := range angles {
		azRad := azDeg * math.Pi / 180.0
		dir := math3d.Vec3{X: float32(math.Sin(azRad)), Z: float32(math.Cos(azRad))}
		dist := radius*2.5 + 1.0
		pos := center.Add(dir.Scale(dist))
		cam := scene3d.NewOrthographicCamera(pos, float32(cardH), float32(aspect), 0.05, dist+radius*2.0+1.0)
		cam.LookAt(center, math3d.Vec3{Y: 1})

		albedo, _, ferr := sess.Frame(cam)
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			return nil, fmt.Errorf("billboard %s view %d: %w", mode, i, ferr)
		}
		if albedo == nil {
			albedo = image.NewRGBA(image.Rect(0, 0, cellW, cellH))
		}
		albedoViews[i] = albedo

		if wantNormals {
			nImg, _ := climesh.RenderBillboardCompanions(built, cam, albedo, center, radius, cellW, cellH, true, mediatexdelight.ImpostorNormalSpaceTangent, false)
			normalViews[i] = nImg
		}
	}

	k := &climesh.CrossCard{Mode: mode, Center: center, Width: cardW, Height: cardH, CellW: cellW, CellH: cellH, Views: nViews}
	if k.Albedo, k.UVRects, err = mediatexdelight.PackBillboardStrip(albedoViews); err != nil {
		return nil, err
	}
	if wantNormals {
		if k.Normal, _, err = mediatexdelight.PackBillboardStrip(normalViews); err != nil {
			return nil, err
		}
	}
	return k, nil
}

func (a *App) runCrossCardBillboard(
	built *scenemodel.Built,
	target string,
	bounds math3d.AABB,
	stem, mode, outGLB string,
	atlasSize int,
	wantNormals bool,
	alphaCutoff float64,
	unlit bool,
	c *clicore.Common,
	doc *climesh.BillboardResult,
) error {
	card, err := a.bakeCrossCard(built, target, bounds, mode, atlasSize, wantNormals, c)
	if err != nil {
		return err
	}

	outDir := filepath.Dir(outGLB)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	baseStem := strings.TrimSuffix(outGLB, filepath.Ext(outGLB))
	albedoPath := baseStem + "_albedo.png"
	if err := mediaexr.WritePNG(albedoPath, card.Albedo); err != nil {
		return err
	}
	var normalPath string
	if card.Normal != nil {
		normalPath = baseStem + "_normal.png"
		if err := mediaexr.WritePNG(normalPath, card.Normal); err != nil {
			return err
		}
	}

	cardScene, stats, err := scenevfx.BuildBillboardMesh(card.Spec(stem+"_billboard", filepath.Base(albedoPath), filepath.Base(normalPath), alphaCutoff, unlit))
	if err != nil {
		return err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(cardScene.Built, nil)
	if err != nil {
		return err
	}
	if err := mediaexr.WriteFile(outGLB, glbBytes); err != nil {
		return err
	}

	doc.Albedo = albedoPath
	doc.Normal = normalPath
	if normalPath != "" {
		doc.NormalSpace = mediatexdelight.ImpostorNormalSpaceTangent
	}
	doc.Mesh = outGLB
	doc.MeshStats = &stats
	doc.Bytes = len(glbBytes)
	doc.AtlasWidth = card.Albedo.Bounds().Dx()
	doc.AtlasHeight = card.Albedo.Bounds().Dy()
	doc.CellWidth = card.CellW
	doc.CellHeight = card.CellH
	doc.Views = card.Views
	doc.PixelSHA256 = renderanime.PixelHash(card.Albedo)

	if !c.Json {
		fmt.Fprintf(a.Stdout, "%s (%d tris, %d bytes)\n%s\n", outGLB, stats.Triangles, len(glbBytes), albedoPath)
		if normalPath != "" {
			fmt.Fprintln(a.Stdout, normalPath)
		}
	}
	return nil
}

// setFlags returns the names, with their dash, of the flags among names the command line set.
func setFlags(fs *flag.FlagSet, names ...string) []string {
	var out []string
	fs.Visit(func(f *flag.Flag) {
		if slices.Contains(names, f.Name) {
			out = append(out, "-"+f.Name)
		}
	})
	return out
}

// ParseCloudOptions checks the -cloud-planes and -cloud-error flags of kiln billboard and kiln lodgen.
func ParseCloudOptions(planes int, errFrac float64) (scenebillboardcloud.Options, error) {
	if planes < 1 || planes > scenebillboardcloud.MaxPlanesLimit {
		return scenebillboardcloud.Options{}, clicore.Usagef("-cloud-planes must be between 1 and %d, got %d", scenebillboardcloud.MaxPlanesLimit, planes)
	}
	if math.IsNaN(errFrac) || errFrac <= 0 || errFrac > scenebillboardcloud.MaxError {
		return scenebillboardcloud.Options{}, clicore.Usagef("-cloud-error must be above 0 and at most %g, got %v", scenebillboardcloud.MaxError, errFrac)
	}
	return scenebillboardcloud.Options{MaxPlanes: planes, Error: errFrac}, nil
}
