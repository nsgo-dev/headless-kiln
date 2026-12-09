package kiln

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// AssetKind identifies the source format of an asset loaded by LoadAsset.
type AssetKind string

const (
	// AssetScene is a standard NSGo Game scene file (*.scene.yaml or *.scene.yml).
	AssetScene AssetKind = "scene"
	// AssetModel is a standalone 3D model (.glb, .gltf, .obj, or .stl).
	AssetModel AssetKind = "model"
	// AssetSculpt is a declarative Kiln SDF sculpt (*.sculpt.yaml or *.sculpt.yml).
	AssetSculpt AssetKind = "sculpt"
	// AssetCAD is a parametric Kiln CAD model (*.cad.yaml or *.cad.yml).
	AssetCAD AssetKind = "cad"
	// AssetAssembly is a hybrid Kiln assembly recipe (*.assembly.yaml or *.assembly.yml).
	AssetAssembly AssetKind = "assembly"
)

// AssetOptions configures LoadAsset for any Kiln-supported asset format
// (.glb, .gltf, .obj, .stl, *.scene.yaml, *.sculpt.yaml, *.cad.yaml, *.assembly.yaml).
//
// The zero value loads *.scene.yaml files as authored and loads standalone models,
// sculpts, CAD models, and assemblies with auto-framing, horizontal centering,
// grounding at Y=0, and default key/fill lighting (without a ground plane).
type AssetOptions struct {
	// Camera, when non-empty, selects the named camera object as the active camera (for *.scene.yaml).
	Camera string
	// StudioLighting replaces lights with Kiln's calibrated 3-point studio lookdev rig and ensures ambient fill and backdrop sky when missing.
	StudioLighting bool
	// Isolate restricts visible drawables to these object IDs and their subtrees. Lights and cameras are never hidden.
	Isolate []string
	// Hide excludes these object IDs and their subtrees from rendering.
	Hide []string
	// BakeProbes bakes any unbaked reflectionProbe and lightProbeGrid objects at rest pose after loading (for *.scene.yaml).
	BakeProbes bool
	// ProbeCacheDir overrides the probe cache directory when BakeProbes is true (empty uses <user cache dir>/kiln/probes; "-" disables disk caching).
	ProbeCacheDir string
	// NoCenter disables horizontal centering at X=0, Z=0 (and Y=0 when NoGround is also true) for non-scene assets.
	NoCenter bool
	// NoGround disables placing the bottom of non-scene assets at Y=0.
	NoGround bool
	// Floor adds a neutral ground plane under non-scene assets.
	Floor bool
	// NormalizeSize, when > 0, uniformly scales non-scene assets so their largest dimension equals NormalizeSize metres.
	NormalizeSize float64
}

// DetectAssetKind returns the AssetKind implied by assetPath's extension
// (case-insensitive) and true when the format is supported by LoadAsset.
func DetectAssetKind(assetPath string) (AssetKind, bool) {
	l := strings.ToLower(strings.TrimSpace(assetPath))
	switch {
	case strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml"):
		return AssetSculpt, true
	case strings.HasSuffix(l, ".cad.yaml") || strings.HasSuffix(l, ".cad.yml"):
		return AssetCAD, true
	case strings.HasSuffix(l, ".assembly.yaml") || strings.HasSuffix(l, ".assembly.yml"):
		return AssetAssembly, true
	case strings.HasSuffix(l, ".scene.yaml") || strings.HasSuffix(l, ".scene.yml"):
		return AssetScene, true
	}
	switch strings.ToLower(filepath.Ext(l)) {
	case ".glb", ".gltf", ".obj", ".stl":
		return AssetModel, true
	default:
		return "", false
	}
}

// LoadAsset detects and loads any Kiln-supported asset (.glb, .gltf, .obj, .stl,
// *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml) into a built,
// ready-to-render Scene. Non-scene assets receive auto-framing, optional
// centering/grounding/scale normalization, and default lighting (or studio
// lighting when opts.StudioLighting is true).
func LoadAsset(assetPath string, opts AssetOptions) (*Scene, []Diagnostic, error) {
	if math.IsNaN(opts.NormalizeSize) || math.IsInf(opts.NormalizeSize, 0) || opts.NormalizeSize < 0 {
		return nil, nil, fmt.Errorf("kiln: normalize size must be non-negative metres, got %v", opts.NormalizeSize)
	}
	kind, ok := DetectAssetKind(assetPath)
	if !ok {
		return nil, nil, fmt.Errorf("kiln: unsupported asset format %q (expected .glb, .gltf, .obj, .stl, *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml)", assetPath)
	}

	sceneOpts := SceneOptions{
		Camera:         opts.Camera,
		StudioLighting: opts.StudioLighting,
		Isolate:        opts.Isolate,
		Hide:           opts.Hide,
		BakeProbes:     opts.BakeProbes,
		ProbeCacheDir:  opts.ProbeCacheDir,
	}

	switch kind {
	case AssetScene:
		return LoadScene(assetPath, sceneOpts)

	case AssetModel:
		absPath, err := filepath.Abs(assetPath)
		if err != nil {
			return nil, nil, err
		}
		sc, ds, err := scene.LoadModelFS(os.DirFS(filepath.Dir(absPath)), filepath.Base(absPath), scene.ImportOptions{
			Center:        !opts.NoCenter,
			Ground:        !opts.NoGround,
			Floor:         opts.Floor,
			NormalizeSize: opts.NormalizeSize,
		})
		return finalizeScene(sc, ds, err, SceneOptions{
			StudioLighting: opts.StudioLighting,
			Isolate:        opts.Isolate,
			Hide:           opts.Hide,
		})

	case AssetSculpt:
		sc, ds, err := loadSculptAsset(assetPath, scene.AssemblyPart{})
		if err != nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), err
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), ErrNotBuilt
		}
		if err := prepareAssetScene(sc, assetPath, opts); err != nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), err
		}
		diag.Sort(ds)
		return finalizeScene(sc, ds, nil, SceneOptions{
			StudioLighting: opts.StudioLighting,
			Isolate:        opts.Isolate,
			Hide:           opts.Hide,
		})

	case AssetCAD:
		sc, ds, err := loadCADAsset(assetPath, nil, "", "")
		if err != nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), err
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), ErrNotBuilt
		}
		if err := prepareAssetScene(sc, assetPath, opts); err != nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), err
		}
		diag.Sort(ds)
		return finalizeScene(sc, ds, nil, SceneOptions{
			StudioLighting: opts.StudioLighting,
			Isolate:        opts.Isolate,
			Hide:           opts.Hide,
		})

	case AssetAssembly:
		sc, ds, err := loadAssemblyAsset(assetPath)
		if err != nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), err
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), ErrNotBuilt
		}
		if err := prepareAssetScene(sc, assetPath, opts); err != nil {
			diag.Sort(ds)
			return nil, fromInternalDiags(ds), err
		}
		diag.Sort(ds)
		return finalizeScene(sc, ds, nil, SceneOptions{
			StudioLighting: opts.StudioLighting,
			Isolate:        opts.Isolate,
			Hide:           opts.Hide,
		})

	default:
		return nil, nil, fmt.Errorf("kiln: unsupported asset format %q", assetPath)
	}
}

func loadSculptAsset(srcPath string, part scene.AssemblyPart) (*scene.Scene, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, nil, err
	}
	sdoc, sdiags := scene.ParseSculpt(srcPath, raw)
	if len(sdiags) > 0 && diag.HasErrors(sdiags) {
		return nil, sdiags, nil
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(srcPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".sculpt")
	if sdoc.Name == "" {
		sdoc.Name = sanitizeAssetID(stem)
	}
	field, err := scene.CompileSculpt(sdoc, 0)
	if err != nil {
		return nil, append(sdiags, scene.SculptDiagnostic(srcPath, raw, err)), nil
	}
	var sc *scene.Scene
	if field.HasShells() {
		sc, _, err = scene.BuildSculptShellScene(sdoc.Name, field, scene.SculptSurfaceOptions{})
		if err != nil {
			return nil, append(sdiags, scene.SculptDiagnostic(srcPath, raw, err)), nil
		}
	} else {
		mesh, _, _, err := field.PolygonizeStats()
		if err != nil {
			return nil, append(sdiags, scene.SculptDiagnostic(srcPath, raw, err)), nil
		}
		sc = scene.WrapSculptAsScene(sdoc.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}})
	}

	needUV := part.BakePBR || part.Material != ""
	atlasSize := part.TexSize
	if atlasSize == 0 {
		atlasSize = 512
	}
	transform := math3d.Mat4Identity()
	if needUV {
		rep, uerr := scene.ApplyMeshModifiers(sc.Built, scene.MeshProcessOptions{
			UnwrapUV:        true,
			UnwrapAtlasSize: atlasSize,
			UnwrapAtlasMax:  max(atlasSize, 2048),
		})
		if uerr != nil {
			return nil, sdiags, uerr
		}
		transform = rep.Transform
		if rep.UVAtlasSize > 0 {
			atlasSize = rep.UVAtlasSize
		}
	}

	if _, perr := scene.PaintSculpt(sc, field, transform, true); perr != nil {
		return nil, sdiags, perr
	}
	if part.BakePBR {
		if _, berr := scene.BakeSculptColors(sc, field, transform, atlasSize); berr != nil {
			return nil, sdiags, berr
		}
		if _, berr := scene.BakeSculptPBR(sc, field, transform, scene.SculptPBRBakeOptions{
			Size:              atlasSize,
			BakeAO:            true,
			BakeORM:           true,
			ModulateBaseColor: field.HasAODarken(),
		}); berr != nil {
			return nil, sdiags, berr
		}
		if _, berr := scene.BakeSculptNormals(sc, field, transform, atlasSize); berr != nil {
			return nil, sdiags, berr
		}
	}
	if field.HasBones() {
		if _, serr := scene.SkinSculpt(sc, field, transform); serr != nil {
			return nil, sdiags, serr
		}
	}
	return sc, sdiags, nil
}

// loadCADAsset builds the CAD file at srcPath with params overriding its own, as field of the assembly asmPath sets them.
func loadCADAsset(srcPath string, params map[string]float64, asmPath, field string) (*scene.Scene, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, nil, err
	}
	parsed, diags := cad.Parse(srcPath, raw)
	if len(diags) > 0 && diag.HasErrors(diags) {
		return nil, diags, nil
	}
	if ods := cad.OverrideParams(parsed, params, asmPath, field); len(ods) > 0 {
		return nil, append(diags, ods...), nil
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(srcPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".cad")
	if parsed.Name == "" {
		parsed.Name = sanitizeAssetID(stem)
	}
	asm, compDiags := cad.CompileWith(parsed, cad.CompileOptions{LoadMesh: scene.LoadMeshTriangles})
	diags = append(diags, compDiags...)
	if diag.HasErrors(diags) {
		return nil, diags, nil
	}
	return buildCADScene(asm), diags, nil
}

func buildCADScene(asm *cad.CompiledAssembly) *scene.Scene {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node, len(asm.Parts)),
	}

	matIDByName := make(map[string]uint32, len(asm.Materials))
	matByName := make(map[string]scenemodel.Material, len(asm.Materials))
	var matNames []string
	var nextMeshID uint32

	for _, cp := range asm.Parts {
		tris := cp.Mesh.Triangulate(cp.Material)
		if len(tris) == 0 {
			continue
		}
		n := scene3d.NewNode(cp.Name)
		_ = root.AddChild(n)
		b.Objects[cp.Name] = n

		d := &scenemodel.Drawable{
			Node:   n,
			Object: cp.Name,
			Parts:  make([]scenemodel.Part, 0, len(tris)),
		}
		for _, tp := range tris {
			mName := tp.Material
			if mName == "" {
				mName = cad.DefaultMaterialName
			}
			mid, ok := matIDByName[mName]
			if !ok {
				mid = uint32(len(matNames))
				matIDByName[mName] = mid
				matNames = append(matNames, mName)
				if cm, exists := asm.MaterialMap[mName]; exists {
					matByName[mName] = cm.Material
				} else if cm, exists := asm.MaterialMap[cad.DefaultMaterialName]; exists {
					matByName[mName] = cm.Material
				}
			}
			d.Parts = append(d.Parts, scenemodel.Part{
				Mesh:       tp.Mesh,
				MeshID:     nextMeshID,
				Material:   matByName[mName],
				MaterialID: mid,
			})
			nextMeshID++
		}
		b.Drawables = append(b.Drawables, d)
	}
	b.Meshes = int(nextMeshID)
	b.Materials = len(matNames)
	return &scene.Scene{Path: asm.Name + ".cad.yaml", Built: b}
}

func loadAssemblyAsset(inPath string) (*scene.Scene, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return nil, nil, err
	}
	asmDoc, ds := scene.ParseAssembly(inPath, raw)
	if len(ds) > 0 && diag.HasErrors(ds) {
		return nil, ds, nil
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".assembly")
	if asmDoc.Name == "" {
		asmDoc.Name = sanitizeAssetID(stem)
	}

	baseDir := filepath.Dir(inPath)
	resolvePartPath := func(rel string) string {
		if filepath.IsAbs(rel) {
			return rel
		}
		return filepath.Join(baseDir, filepath.FromSlash(rel))
	}

	procCache := make(map[string]*scene.ProcTexResult)
	getProcMat := func(matName string) (*scene.ProcTexResult, error) {
		if cached, ok := procCache[matName]; ok {
			return cached, nil
		}
		var opts scene.ProcTexOptions
		if spec, ok := asmDoc.Materials[matName]; ok {
			var oerr error
			opts, oerr = scene.ProcTexOptionsFromAssembly(spec)
			if oerr != nil {
				return nil, oerr
			}
		} else {
			preset, perr := scene.ParseProcTexPreset(matName)
			if perr != nil {
				return nil, perr
			}
			opts = scene.ProcTexOptions{Preset: preset, Size: 512, Scale: 1.0}
		}
		res, serr := scene.SynthesizeProcTex(opts)
		if serr != nil {
			return nil, fmt.Errorf("material %q: %w", matName, serr)
		}
		procCache[matName] = res
		return res, nil
	}

	loadedParts := make([]scene.LoadedAssemblyPart, 0, len(asmDoc.Parts))
	for i, part := range asmDoc.Parts {
		var (
			sc     *scene.Scene
			pdiags []diag.Diagnostic
			srcRel string
		)
		switch {
		case part.Sculpt != "":
			srcRel = part.Sculpt
			sc, pdiags, err = loadSculptAsset(resolvePartPath(part.Sculpt), part)
		case part.CAD != "":
			srcRel = part.CAD
			sc, pdiags, err = loadCADAsset(resolvePartPath(part.CAD), part.Params, inPath, fmt.Sprintf("parts[%d].params", i))
		default:
			srcRel = part.Model
			sc, pdiags, err = loadRawModelAsset(resolvePartPath(part.Model))
		}
		if len(pdiags) > 0 {
			ds = append(ds, pdiags...)
		}
		if err != nil {
			return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, err)
		}
		if diag.HasErrors(pdiags) || sc == nil || sc.Built == nil {
			return nil, ds, nil
		}

		if part.Material != "" {
			procRes, merr := getProcMat(part.Material)
			if merr != nil {
				return nil, ds, fmt.Errorf("part %q: %w", part.ID, merr)
			}
			if builtNeedsUVs(sc.Built) {
				atlasSize := part.TexSize
				if atlasSize == 0 {
					atlasSize = procRes.Size
				}
				if _, uerr := scene.ApplyMeshModifiers(sc.Built, scene.MeshProcessOptions{
					UnwrapUV:        true,
					UnwrapAtlasSize: atlasSize,
					UnwrapAtlasMax:  max(atlasSize, 2048),
				}); uerr != nil {
					return nil, ds, fmt.Errorf("part %q unwrap UVs: %w", part.ID, uerr)
				}
			}
			if err := scene.ApplyProcTexToBuilt(sc.Built, procRes, sanitizeAssetID(part.ID+"_"+part.Material), true); err != nil {
				return nil, ds, fmt.Errorf("part %q apply material: %w", part.ID, err)
			}
		}

		loadedParts = append(loadedParts, scene.LoadedAssemblyPart{Spec: part, Scene: sc})
	}

	mergedSc, _, err := scene.MergeAssemblyParts(asmDoc.Name, loadedParts)
	if err != nil {
		return nil, ds, err
	}
	return mergedSc, ds, nil
}

func loadRawModelAsset(modelPath string) (*scene.Scene, []diag.Diagnostic, error) {
	absModel, err := filepath.Abs(modelPath)
	if err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(absModel); err != nil {
		return nil, nil, err
	}
	mDir := filepath.Dir(absModel)
	stem := strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel))
	id := sanitizeAssetID(stem)
	wrapper := filepath.Join(mDir, "_kiln_asset_model.scene.yaml")
	sc, ds, err := scene.LoadBytes(wrapper, scene.WrapModelYAML(id, id, filepath.Base(absModel)), scene.LoadOptions{FS: os.DirFS(mDir)})
	return sc, scene.WrappedModelDiagnostics(wrapper, modelPath, ds), err
}

// prepareAssetScene equips a compiled sculpt, CAD, or assembly scene with a
// scene3d.Scene world, optional centering/grounding/scale normalization, an
// optional floor plane, an auto-framed camera, default key/fill lighting,
// 0-based sequential mesh/material IDs, and deterministic ObjectIDs order.
func prepareAssetScene(sc *scene.Scene, assetPath string, opts AssetOptions) error {
	if sc == nil || sc.Built == nil {
		return ErrNotBuilt
	}
	sc.Path = assetPath
	sc.Dir = filepath.Dir(assetPath)
	b := sc.Built

	if b.Layers == nil {
		b.Layers = map[string]*scene3d.Node{}
	}
	mainLayer := b.Layers["main"]
	if mainLayer == nil {
		mainLayer = scene3d.NewNode("main")
		b.Layers["main"] = mainLayer
	}
	if b.Objects == nil {
		b.Objects = map[string]*scene3d.Node{}
	}

	world := scene3d.NewScene()
	layerNames := make([]string, 0, len(b.Layers))
	for ln := range b.Layers {
		layerNames = append(layerNames, ln)
	}
	sort.Strings(layerNames)
	for _, ln := range layerNames {
		if n := b.Layers[ln]; n != nil && n.Parent() == nil {
			_ = world.Add(n)
		}
	}
	sc.World = world
	world.UpdateTransforms()

	// Apply optional NormalizeSize, Center, and Ground via a wrapper transform node
	// so skeletal hierarchies and skins remain intact.
	center := !opts.NoCenter
	ground := !opts.NoGround
	if opts.NormalizeSize > 0 || center || ground {
		if bounds, ok, _ := scene.TargetBounds(b, ""); ok {
			scale := 1.0
			if opts.NormalizeSize > 0 {
				sz := bounds.Size()
				maxDim := math.Max(float64(sz.X), math.Max(float64(sz.Y), float64(sz.Z)))
				if maxDim > 1e-6 {
					scale = opts.NormalizeSize / maxDim
				}
			}
			sMin := [3]float64{float64(bounds.Min.X) * scale, float64(bounds.Min.Y) * scale, float64(bounds.Min.Z) * scale}
			sMax := [3]float64{float64(bounds.Max.X) * scale, float64(bounds.Max.Y) * scale, float64(bounds.Max.Z) * scale}
			var offset [3]float64
			if center {
				offset[0] = -(sMin[0] + sMax[0]) * 0.5
				offset[2] = -(sMin[2] + sMax[2]) * 0.5
				if !ground {
					offset[1] = -(sMin[1] + sMax[1]) * 0.5
				}
			}
			if ground {
				offset[1] = -sMin[1]
			}

			needTransform := math.Abs(scale-1.0) > 1e-4 ||
				math.Abs(offset[0]) > 1e-4 ||
				math.Abs(offset[1]) > 1e-4 ||
				math.Abs(offset[2]) > 1e-4
			if needTransform {
				wrapper := scene3d.NewNode("_asset_root")
				children := append([]*scene3d.Node(nil), mainLayer.Children()...)
				for _, ch := range children {
					_ = ch.SetParent(wrapper, false)
				}
				wrapper.SetScale(math3d.Vec3{X: float32(scale), Y: float32(scale), Z: float32(scale)})
				wrapper.SetPosition(math3d.Vec3{X: float32(offset[0]), Y: float32(offset[1]), Z: float32(offset[2])})
				_ = mainLayer.AddChild(wrapper)
				world.UpdateTransforms()
			}
		}
	}

	bounds, hasBounds, _ := scene.TargetBounds(b, "")
	var (
		camPos    math3d.Vec3
		camPitch  float32
		camYaw    float32
		floorSize float32 = 6
		camNear   *float32
	)
	if hasBounds {
		c := bounds.Center()
		sz := bounds.Size()
		rad := math.Max(math.Sqrt(float64(sz.X*sz.X+sz.Y*sz.Y+sz.Z*sz.Z))*0.5, scene.MinFrameRadius)
		dist := rad * 3.1
		dirX, dirY, dirZ := 0.58, 0.42, 0.70
		nLen := math.Sqrt(dirX*dirX + dirY*dirY + dirZ*dirZ)
		dirX, dirY, dirZ = dirX/nLen, dirY/nLen, dirZ/nLen
		camPos = math3d.Vec3{
			X: float32(float64(c.X) + dirX*dist),
			Y: float32(float64(c.Y) + dirY*dist),
			Z: float32(float64(c.Z) + dirZ*dist),
		}
		toX := float64(c.X - camPos.X)
		toY := float64(c.Y - camPos.Y)
		toZ := float64(c.Z - camPos.Z)
		camYaw = float32(math.Atan2(-toX, -toZ))
		horiz := math.Sqrt(toX*toX + toZ*toZ)
		camPitch = float32(math.Atan2(toY, horiz))
		floorSize = float32(math.Max(4, math.Ceil(rad*6)))
		camNear = scene.ImportCameraNear(dist)
	} else {
		camPos = math3d.Vec3{X: 2.2, Y: 1.6, Z: 2.8}
		camPitch, camYaw = -0.35, 0.65
	}

	// Optional neutral ground plane.
	if opts.Floor {
		planeMesh, err := scenemodel.PrimitiveMesh("plane")
		if err != nil {
			return fmt.Errorf("kiln: build floor mesh: %w", err)
		}
		floorNode := scene3d.NewNode("ground")
		floorNode.SetScale(math3d.Vec3{X: floorSize, Y: 1, Z: floorSize})
		_ = mainLayer.AddChild(floorNode)
		b.Objects["ground"] = floorNode
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   floorNode,
			Object: "ground",
			Parts: []scenemodel.Part{{
				Mesh: planeMesh,
				Material: scenemodel.Material{
					BaseColor: math3d.Vec4{X: 0.55, Y: 0.55, Z: 0.58, W: 1},
					Roughness: 0.9,
				},
			}},
		})
	}

	// Auto-framed camera.
	if len(b.Cameras) == 0 {
		camNode := scene3d.NewNode("cam")
		camNode.SetPosition(camPos)
		camNode.SetRotation(math3d.QuatFromEuler(camPitch, camYaw, 0))
		_ = mainLayer.AddChild(camNode)
		b.Objects["cam"] = camNode
		fov := float32(40)
		b.Cameras = append(b.Cameras, &scenemodel.Camera{
			Node:   camNode,
			Object: "cam",
			Doc: sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    camNear,
				Current: true,
			},
		})
	}

	// Default key/fill lighting and environment when none are present.
	if len(b.Lights) == 0 {
		makeDir := func(name, colorHex string, intensity float32, shadows bool, y, pitch, yaw float32) *scenemodel.Light {
			n := scene3d.NewNode(name)
			n.SetPosition(math3d.Vec3{Y: y})
			n.SetRotation(math3d.QuatFromEuler(pitch, yaw, 0))
			_ = mainLayer.AddChild(n)
			b.Objects[name] = n
			in := intensity
			return &scenemodel.Light{
				Node:   n,
				Object: name,
				Doc: sceneformat.LightDoc{
					Kind:      sceneformat.LightDirectional,
					Color:     colorHex,
					Intensity: &in,
					Shadows:   shadows,
				},
			}
		}
		b.Lights = []*scenemodel.Light{
			makeDir("key_light", "#fff4e6", 2.4, true, 6, -0.65, 0.6),
			makeDir("fill_light", "#c8dcff", 0.8, false, 4, -0.35, -0.85),
		}
	}
	if !b.Environment.Present {
		b.Environment = scenemodel.Environment{
			Present: true,
			Ambient: render3d.AmbientLight{
				Color:     math3d.Vec3{X: 0.92, Y: 0.95, Z: 1.0},
				Intensity: 0.3,
			},
			SkyKind:       sceneformat.SkyColor,
			SkyColor:      math3d.Vec3{X: 0.032, Y: 0.036, Z: 0.044},
			SkyClearColor: core.RGB(0x30343c),
		}
	}

	// Ensure 0-based sequential MeshID and MaterialID values for scenemodel.NewRenderer.
	syncBuiltIDs(b)

	// Populate deterministic ObjectIDs order.
	if len(sc.Order) == 0 && len(b.Objects) > 0 {
		order := make([]string, 0, len(b.Objects))
		for id := range b.Objects {
			order = append(order, id)
		}
		sort.Strings(order)
		sc.Order = order
	}

	world.UpdateTransforms()
	return nil
}

func syncBuiltIDs(b *scenemodel.Built) {
	if b == nil {
		return
	}
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = nextMesh
			nextMesh++
			d.Parts[pi].MaterialID = nextMat
			nextMat++
		}
	}
	b.Meshes = int(nextMesh)
	b.Materials = int(nextMat)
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

func sanitizeAssetID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "asset"
	}
	return out
}
