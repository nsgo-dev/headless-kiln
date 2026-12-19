package cli

import (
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

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/impostorshader"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenevfx"
)

const (
	billboardModeOctahedral = "octahedral"
	billboardModeCross      = scenevfx.BillboardModeCross
	billboardModeTri        = scenevfx.BillboardModeTri
	billboardModeQuad       = scenevfx.BillboardModeQuad
)

var billboardCommand = &command{
	name:    "billboard",
	args:    "<file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>",
	summary: "Bake octahedral impostor atlases (albedo, normal, depth and JSON) or cross-card far-LOD billboard GLB meshes",
	define:  defineBillboard,
}

type billboardResult struct {
	result
	Input       string                          `json:"input"`
	Mode        string                          `json:"mode"`
	OutDir      string                          `json:"outDir,omitempty"`
	Albedo      string                          `json:"albedo,omitempty"`
	Normal      string                          `json:"normal,omitempty"`
	Depth       string                          `json:"depth,omitempty"`
	Manifest    string                          `json:"manifest,omitempty"`
	Shaders     []string                        `json:"shaders,omitempty"`
	Mesh        string                          `json:"mesh,omitempty"`
	Grid        int                             `json:"grid,omitempty"`
	Hemisphere  bool                            `json:"hemisphere,omitempty"`
	NormalSpace string                          `json:"normalSpace,omitempty"`
	AtlasWidth  int                             `json:"atlasWidth"`
	AtlasHeight int                             `json:"atlasHeight"`
	CellWidth   int                             `json:"cellWidth"`
	CellHeight  int                             `json:"cellHeight"`
	Views       int                             `json:"views"`
	Sphere      *mediatexdelight.ImpostorSphere `json:"boundingSphere,omitempty"`
	MeshStats   *scenevfx.BillboardMeshStats    `json:"meshStats,omitempty"`
	Bytes       int                             `json:"bytes,omitempty"`
	PixelSHA256 string                          `json:"pixelSha256,omitempty"`
	deviceDoc
	GOARCH string `json:"goarch"`
	MS     int64  `json:"ms"`
}

func defineBillboard(a *app, fs *flag.FlagSet) func(args []string) error {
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
		vars         modelVars
		asJSON       bool
		shaderList   string
		shaderOut    string
	)

	fs.StringVar(&mode, "mode", billboardModeOctahedral, "far-LOD bake `mode`: octahedral (NxN octahedral impostor atlas), cross (2 crossed quads = 4 tris), tri (3 star-crossed quads = 6 tris) or quad (1 card = 2 tris)")
	fs.StringVar(&out, "o", "", "output `directory` for -mode octahedral (default out/<name>-impostor) or output `.glb` file for -mode cross|tri|quad (default out/<name>-billboard.glb)")
	fs.StringVar(&meshOut, "mesh", "", "optional single-quad impostor card `.glb` file to write in -mode octahedral, sized to the bounding sphere")
	fs.IntVar(&grid, "grid", mediatexdelight.ImpostorDefaultGrid, fmt.Sprintf("octahedral grid resolution `N` (%d-%d, produces NxN views) for -mode octahedral", mediatexdelight.ImpostorMinGrid, mediatexdelight.ImpostorMaxGrid))
	fs.BoolVar(&hemi, "hemi", true, "bake upper-hemisphere octahedral directions (ground-based props/trees); set -hemi=false for full-sphere assets")
	fs.IntVar(&atlasSize, "atlas-size", mediatexdelight.ImpostorDefaultAtlasSize, fmt.Sprintf("target atlas width in `pixels` (%d-%d)", mediatexdelight.ImpostorMinAtlasSize, mediatexdelight.ImpostorMaxAtlasSize))
	fs.BoolVar(&normals, "normals", true, "bake a pixel-aligned normal atlas (normal.png in octahedral mode, or <stem>_normal.png + embedded NormalTexture in cross-card modes)")
	fs.StringVar(&normalSpace, "normal-space", mediatexdelight.ImpostorNormalSpaceTangent, "normal atlas coordinate `space` for -mode octahedral: tangent (camera/tangent space) or world (world space)")
	fs.StringVar(&shaderList, "shader", "", "comma-separated runtime impostor shader `targets` to write for -mode octahedral, with the bake's constants filled in: unity-hlsl (Shader Graph Custom Function file), unreal-hlsl (Custom expression code and wiring notes), godot (Godot 4 .gdshader) or wgsl (NSGo Game material shader)")
	fs.StringVar(&shaderOut, "shader-out", "", "output `directory` for -shader files (default <-o>/shaders)")
	fs.BoolVar(&depth, "depth", true, "bake a pixel-aligned linear normalized depth atlas (depth.png) in -mode octahedral")
	fs.Float64Var(&alphaCutoff, "alpha-cutoff", scenevfx.DefaultBillboardAlphaCutoff, "alpha mask `cutoff` in [0, 1] for generated billboard/impostor GLB materials")
	fs.BoolVar(&unlit, "unlit", false, "mark generated billboard/impostor GLB materials as unlit")
	fs.BoolVar(&studio, "studio", false, "override scene lighting with a studio lighting rig")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPresetProduct, "studio lighting `preset` when -studio is enabled")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", maxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	addAssetDeviceFlag(fs, &device)
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
	fs.Var(&vars.params, "param", paramUsage)
	fs.BoolVar(&vars.noCache, "no-cache", false, noCacheUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("billboard takes one model or scene file, got %d arguments", len(args))
		}
		mode = strings.ToLower(strings.TrimSpace(mode))
		switch mode {
		case billboardModeOctahedral, billboardModeCross, billboardModeTri, billboardModeQuad:
		default:
			return usagef("-mode must be octahedral, cross, tri or quad, got %q", mode)
		}
		if atlasSize < mediatexdelight.ImpostorMinAtlasSize || atlasSize > mediatexdelight.ImpostorMaxAtlasSize {
			return usagef("-atlas-size must be between %d and %d, got %d", mediatexdelight.ImpostorMinAtlasSize, mediatexdelight.ImpostorMaxAtlasSize, atlasSize)
		}
		if ss < 1 || ss > maxSS {
			return usagef("-ss must be between 1 and %d, got %d", maxSS, ss)
		}
		if msaa != 1 && msaa != 4 {
			return usagef("-msaa must be 1 or 4, got %d", msaa)
		}
		if math.IsNaN(alphaCutoff) || math.IsInf(alphaCutoff, 0) || alphaCutoff < 0 || alphaCutoff > 1 {
			return usagef("-alpha-cutoff must be between 0 and 1, got %v", alphaCutoff)
		}
		normalSpace = strings.ToLower(strings.TrimSpace(normalSpace))
		if normalSpace != mediatexdelight.ImpostorNormalSpaceTangent && normalSpace != mediatexdelight.ImpostorNormalSpaceWorld {
			return usagef("-normal-space must be tangent or world, got %q", normalSpace)
		}
		preset, err := scenecore6.ParseStudioPreset(studioPreset)
		if err != nil {
			return usagef("-studio-preset: %v", err)
		}
		parsedDevice, err := parseDeviceFlag(device)
		if err != nil {
			return err
		}
		isoIDs, err := parseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := parseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}

		shaderTargets, err := parseShaderTargets(shaderList)
		if err != nil {
			return err
		}
		if shaderOut != "" && len(shaderTargets) == 0 {
			return usagef("-shader-out needs -shader")
		}
		if len(shaderTargets) > 0 && mode != billboardModeOctahedral {
			return usagef("-shader is only used with -mode octahedral")
		}

		inputPath := args[0]
		if err := requireModelVars(vars, inputPath); err != nil {
			return err
		}

		if mode == billboardModeOctahedral {
			if grid < mediatexdelight.ImpostorMinGrid || grid > mediatexdelight.ImpostorMaxGrid {
				return usagef("-grid must be between %d and %d, got %d", mediatexdelight.ImpostorMinGrid, mediatexdelight.ImpostorMaxGrid, grid)
			}
			if atlasSize/grid < 4 {
				return usagef("-atlas-size %d is too small for -grid %d (need at least %d)", atlasSize, grid, grid*4)
			}
			if meshOut != "" && !strings.EqualFold(filepath.Ext(meshOut), ".glb") {
				return usagef("-mesh must end in .glb, got %q", meshOut)
			}
		} else {
			if meshOut != "" {
				return usagef("-mesh is only used with -mode octahedral; use -o <out.glb> for -mode %s", mode)
			}
			if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o must end in .glb for -mode %s, got %q", mode, out)
			}
		}

		t0 := time.Now()
		c := &common{
			assetRoot: assetRoot,
			size:      size{W: 64, H: 64},
			ss:        ss,
			msaa:      msaa,
			fxaa:      "off",
			fxaaMode:  rendercore.FXAAOff,
			device:    parsedDevice,
			json:      asJSON,
			renders:   true,
			vars:      vars,
		}

		doc := billboardResult{
			result: result{Version: jsonVersion, Command: "billboard", Diagnostics: []diag.Diagnostic{}},
			Input:  inputPath,
			Mode:   mode,
			GOARCH: runtime.GOARCH,
		}

		in, err := loadRenderInputs(inputPath, c)
		if err != nil {
			return err
		}
		doc.BuildCache = in.buildCache
		doc.Diagnostics = append(doc.Diagnostics, in.ds...)
		if diag.HasErrors(doc.Diagnostics) {
			diag.Sort(doc.Diagnostics)
			return a.finish(asJSON, &doc, &doc.result)
		}

		restoreVis, err := scenecore6.ApplyVisibility(in.sc.Built, isoIDs, hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()

		if studio {
			defer scenecore7.ApplyStudioLightingWith(in.sc.Built, scenecore3.StudioOptions{Preset: preset})()
		}

		bounds, ok, err := scenecore8.TargetBounds(in.sc.Built, target)
		if err != nil {
			return usagef("-target: %v", err)
		}
		if !ok {
			doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(inputPath, nil, renderlookdev.Stats{}))
			diag.Sort(doc.Diagnostics)
			return a.finish(asJSON, &doc, &doc.result)
		}

		stem := sceneBase(inputPath)
		if mode == billboardModeOctahedral {
			if out == "" {
				out = filepath.Join("out", stem+"-impostor")
			}
			if len(shaderTargets) > 0 && shaderOut == "" {
				shaderOut = filepath.Join(out, "shaders")
			}
			err = a.runOctahedralImpostor(in.sc.Built, target, bounds, stem, out, meshOut, grid, hemi, atlasSize, normals, normalSpace, depth, alphaCutoff, unlit, shaderTargets, shaderOut, c, &doc)
		} else {
			if out == "" {
				out = filepath.Join("out", stem+"-billboard.glb")
			}
			err = a.runCrossCardBillboard(in.sc.Built, target, bounds, stem, mode, out, atlasSize, normals, alphaCutoff, unlit, c, &doc)
		}
		if err != nil {
			return err
		}

		if c.pinned != nil {
			doc.deviceDoc = deviceDocOf(*c.pinned)
		}
		doc.MS = time.Since(t0).Milliseconds()
		diag.Sort(doc.Diagnostics)
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func (a *app) runOctahedralImpostor(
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
	c *common,
	doc *billboardResult,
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
	if cellSize*c.ss > maxEdge {
		return usagef("cell size %d with -ss %d exceeds %d", cellSize, c.ss, maxEdge)
	}

	opts := c.renderOptions()
	opts.W = cellSize
	opts.H = cellSize
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true

	sess, err := renderanime.NewSession(built, opts)
	if err != nil {
		return err
	}
	defer sess.Close()
	wasUnpinned := c.pinned == nil
	c.pinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.warnDevice(*c.pinned)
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
		cam := impostorOrthoCamera(center, radius, dir)
		albedo, _, ferr := sess.Frame(cam)
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			return fmt.Errorf("billboard octahedral cell (%d,%d): %w", cell.Row, cell.Col, ferr)
		}
		if albedo == nil {
			albedo = image.NewRGBA(image.Rect(0, 0, cellSize, cellSize))
		}
		albedoCells[i] = albedo

		if wantNormals || wantDepth {
			nImg, dImg := renderBillboardCompanions(built, cam, albedo, center, radius, cellSize, cellSize, wantNormals, normalSpace, wantDepth)
			if wantNormals {
				normalCells[i] = nImg
			}
			if wantDepth {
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
		if err := mediaexr.WritePNG(depthPath, depthAtlas); err != nil {
			return err
		}
	}

	if meshOut != "" {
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
		if err := os.MkdirAll(filepath.Dir(meshOut), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(meshOut, glbBytes); err != nil {
			return err
		}
		doc.Mesh = meshOut
		doc.MeshStats = &stats
		doc.Bytes = len(glbBytes)
	}

	atlasW, atlasH := albedoAtlas.Bounds().Dx(), albedoAtlas.Bounds().Dy()
	invGrid := 1.0 / float64(grid)
	sphere := mediatexdelight.ImpostorSphere{
		Center: [3]float64{billboardRound6(float64(center.X)), billboardRound6(float64(center.Y)), billboardRound6(float64(center.Z))},
		Radius: billboardRound6(float64(radius)),
	}
	pixelHash := renderanime.PixelHash(albedoAtlas)
	manifest := mediatexdelight.ImpostorManifest{
		Version:        1,
		Mode:           billboardModeOctahedral,
		Grid:           grid,
		Hemisphere:     hemi,
		AtlasWidth:     atlasW,
		AtlasHeight:    atlasH,
		CellWidth:      cellSize,
		CellHeight:     cellSize,
		UVCellSize:     [2]float64{billboardRound6(invGrid), billboardRound6(invGrid)},
		BoundingSphere: sphere,
		Albedo:         "albedo.png",
		ShaderParams: mediatexdelight.ImpostorShaderParams{
			GridSize:     grid,
			InvGridSize:  billboardRound6(invGrid),
			Hemisphere:   hemi,
			SphereCenter: sphere.Center,
			SphereRadius: sphere.Radius,
			DepthNear:    billboardRound6(float64(depthNear)),
			DepthFar:     billboardRound6(float64(depthFar)),
			UVCellSize:   [2]float64{billboardRound6(invGrid), billboardRound6(invGrid)},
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
		if doc.Shaders, err = writeImpostorShaders(shaderOut, shaderTargets, impostorshader.ParamsFromManifest(manifest, alphaCutoff)); err != nil {
			return err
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

	if !c.json {
		fmt.Fprintf(a.stdout, "%s (%dx%d, %dx%d octahedral)\n%s\n", albedoPath, atlasW, atlasH, grid, grid, manifestPath)
		if normalPath != "" {
			fmt.Fprintln(a.stdout, normalPath)
		}
		if depthPath != "" {
			fmt.Fprintln(a.stdout, depthPath)
		}
		if meshOut != "" {
			fmt.Fprintln(a.stdout, meshOut)
		}
		for _, p := range doc.Shaders {
			fmt.Fprintln(a.stdout, p)
		}
	}
	return nil
}

// parseShaderTargets parses -shader into its distinct targets in impostorshader.Targets order.
func parseShaderTargets(s string) ([]string, error) {
	names, err := parseListFlag("-shader", strings.ToLower(s))
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if !slices.Contains(impostorshader.Targets, n) {
			return nil, usagef("-shader must be %s, got %q", strings.Join(impostorshader.Targets, ", "), n)
		}
	}
	var out []string
	for _, t := range impostorshader.Targets {
		if slices.Contains(names, t) {
			out = append(out, t)
		}
	}
	return out, nil
}

// writeImpostorShaders writes the shader files of each target for an impostor baked with p into dir and returns their paths.
func writeImpostorShaders(dir string, targets []string, p impostorshader.Params) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var paths []string
	for _, t := range targets {
		files, err := impostorshader.Generate(t, p)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			path := filepath.Join(dir, f.Name)
			if err := mediaexr.WriteFile(path, f.Data); err != nil {
				return nil, err
			}
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// crossCard is a cross-card far-LOD billboard baked from a model: one albedo view per card, and optionally one normal view, packed into a horizontal strip whose UVRects BuildBillboardMesh maps onto the cards, and the card's size and center in world space.
type crossCard struct {
	Mode          string
	Albedo        *image.RGBA
	Normal        *image.RGBA
	UVRects       [][4]float64
	Center        math3d.Vec3
	Width, Height float64
	CellW, CellH  int
	Views         int
}

// spec is the BillboardSpec of k's card mesh, named name, with the albedo and normal textures named albedoName and normalName.
func (k *crossCard) spec(name, albedoName, normalName string, alphaCutoff float64, unlit bool) scenevfx.BillboardSpec {
	s := scenevfx.BillboardSpec{
		Mode:        k.Mode,
		Name:        name,
		Center:      k.Center,
		Width:       k.Width,
		Height:      k.Height,
		UVRects:     k.UVRects,
		Albedo:      k.Albedo,
		AlbedoName:  albedoName,
		AlphaCutoff: alphaCutoff,
		Unlit:       unlit,
	}
	if k.Normal != nil {
		s.Normal = k.Normal
		s.NormalName = normalName
	}
	return s
}

// bakeCrossCard renders built, or its object target, from each card angle of mode (scene.BillboardAngles) into views atlasSize wide in all, on the device c pins, for kiln billboard and kiln lodgen -far-lod.
func (a *app) bakeCrossCard(
	built *scenemodel.Built,
	target string,
	bounds math3d.AABB,
	mode string,
	atlasSize int,
	wantNormals bool,
	c *common,
) (*crossCard, error) {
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
	if cellW*c.ss > maxEdge || cellH*c.ss > maxEdge {
		return nil, usagef("billboard view size %dx%d with -ss %d exceeds %d", cellW, cellH, c.ss, maxEdge)
	}

	opts := c.renderOptions()
	opts.W = cellW
	opts.H = cellH
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true

	sess, err := renderanime.NewSession(built, opts)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	wasUnpinned := c.pinned == nil
	c.pinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.warnDevice(*c.pinned)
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
			nImg, _ := renderBillboardCompanions(built, cam, albedo, center, radius, cellW, cellH, true, mediatexdelight.ImpostorNormalSpaceTangent, false)
			normalViews[i] = nImg
		}
	}

	k := &crossCard{Mode: mode, Center: center, Width: cardW, Height: cardH, CellW: cellW, CellH: cellH, Views: nViews}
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

func (a *app) runCrossCardBillboard(
	built *scenemodel.Built,
	target string,
	bounds math3d.AABB,
	stem, mode, outGLB string,
	atlasSize int,
	wantNormals bool,
	alphaCutoff float64,
	unlit bool,
	c *common,
	doc *billboardResult,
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

	cardScene, stats, err := scenevfx.BuildBillboardMesh(card.spec(stem+"_billboard", filepath.Base(albedoPath), filepath.Base(normalPath), alphaCutoff, unlit))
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

	if !c.json {
		fmt.Fprintf(a.stdout, "%s (%d tris, %d bytes)\n%s\n", outGLB, stats.Triangles, len(glbBytes), albedoPath)
		if normalPath != "" {
			fmt.Fprintln(a.stdout, normalPath)
		}
	}
	return nil
}

func impostorOrthoCamera(center math3d.Vec3, radius float32, dir math3d.Vec3) *scene3d.Camera {
	if radius < 1e-4 {
		radius = 1e-4
	}
	dir = dir.Norm()
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.995 {
		if dir.Y > 0 {
			up = math3d.Vec3{Z: -1}
		} else {
			up = math3d.Vec3{Z: 1}
		}
	}
	dist := radius*2.5 + 1.0
	pos := center.Add(dir.Scale(dist))
	cam := scene3d.NewOrthographicCamera(pos, radius*2.0, 1.0, 0.05, dist+radius*2.0+1.0)
	cam.LookAt(center, up)
	return cam
}

func renderBillboardCompanions(
	built *scenemodel.Built,
	cam *scene3d.Camera,
	beauty *image.RGBA,
	sphereCenter math3d.Vec3,
	sphereRadius float32,
	w, h int,
	wantNormal bool,
	normalSpace string,
	wantDepth bool,
) (normalImg, depthImg *image.RGBA) {
	gb := renderpasses.RenderGBuffer(built, cam, w, h, image.Rectangle{})
	right := cam.Right()
	up := cam.Up()
	negFwd := cam.Forward().Scale(-1)

	view := cam.ViewMatrix()
	centerZ := -view.TransformPoint(sphereCenter).Z
	nearZ := max(float32(0), centerZ-sphereRadius)
	farZ := centerZ + sphereRadius
	if farZ <= nearZ {
		nearZ, farZ = 0.1, 100
	}
	invSpan := float32(1) / (farZ - nearZ)

	if wantNormal {
		normalImg = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if wantDepth {
		depthImg = image.NewRGBA(image.Rect(0, 0, w, h))
	}

	for y := range h {
		for x := range w {
			ba := beauty.Pix[y*beauty.Stride+x*4+3]
			if ba == 0 {
				continue
			}
			idx := y*w + x
			hit := gb.Hit[idx]
			hi := idx
			if !hit {
				hi, hit = billboardNearestHit(gb, x, y)
			}
			off := y*w*4 + x*4
			if wantNormal {
				var r, g, b uint8 = 128, 128, 255
				if hit {
					wn := gb.Normal[hi]
					var enc math3d.Vec3
					if normalSpace == mediatexdelight.ImpostorNormalSpaceWorld {
						enc = wn
					} else {
						enc = math3d.Vec3{X: wn.Dot(right), Y: wn.Dot(up), Z: wn.Dot(negFwd)}
					}
					if enc.LenSq() > 1e-12 {
						enc = enc.Norm()
					} else {
						enc = math3d.Vec3{Z: 1}
					}
					r = billboardClampByte(float64(enc.X*0.5+0.5) * 255)
					g = billboardClampByte(float64(enc.Y*0.5+0.5) * 255)
					b = billboardClampByte(float64(enc.Z*0.5+0.5) * 255)
				}
				pr, pg, pb, pa := billboardPremul(r, g, b, ba)
				normalImg.Pix[off+0] = pr
				normalImg.Pix[off+1] = pg
				normalImg.Pix[off+2] = pb
				normalImg.Pix[off+3] = pa
			}
			if wantDepth {
				var g uint8 = 255
				if hit {
					d := (gb.ViewZ[hi] - nearZ) * invSpan
					if d < 0 {
						d = 0
					} else if d > 1 {
						d = 1
					}
					g = billboardClampByte(float64(d) * 255)
				}
				pr, pg, pb, pa := billboardPremul(g, g, g, ba)
				depthImg.Pix[off+0] = pr
				depthImg.Pix[off+1] = pg
				depthImg.Pix[off+2] = pb
				depthImg.Pix[off+3] = pa
			}
		}
	}
	return normalImg, depthImg
}

func billboardNearestHit(gb *renderpasses.GBuffer, x, y int) (int, bool) {
	offsets := [8][2]int{
		{0, -1}, {-1, 0}, {1, 0}, {0, 1},
		{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
	}
	for _, o := range offsets {
		nx, ny := x+o[0], y+o[1]
		if nx < 0 || nx >= gb.W || ny < 0 || ny >= gb.H {
			continue
		}
		if idx := ny*gb.W + nx; gb.Hit[idx] {
			return idx, true
		}
	}
	return 0, false
}

func billboardPremul(r, g, b, a uint8) (uint8, uint8, uint8, uint8) {
	if a == 255 {
		return r, g, b, 255
	}
	if a == 0 {
		return 0, 0, 0, 0
	}
	aa := uint32(a)
	return uint8((uint32(r)*aa + 127) / 255),
		uint8((uint32(g)*aa + 127) / 255),
		uint8((uint32(b)*aa + 127) / 255),
		a
}

func billboardClampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func billboardRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
