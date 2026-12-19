package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneboids"
)

var importCommand = &command{
	name:    "import",
	args:    "<model.glb|.gltf|.obj|.stl|.fbx|.vox|.ply|.map>",
	summary: "Import an external 3D model (.glb, .gltf, .obj, .stl, or .fbx, MagicaVoxel .vox, .ply mesh or Quake/Valve 220 .map level converted to a .glb beside it) into a ready-to-render NSGo Game *.scene.yaml with an auto-framed camera, lighting and a fading floor, for its own materials or, with -look toon, cel shading; a .map's entities become objects that kiln export -o <file>.map writes back",
	define:  defineImport,
}

type importResult struct {
	result
	Model      string          `json:"model"`
	Scene      string          `json:"scene,omitempty"`
	Preview    string          `json:"preview,omitempty"`
	Triangles  int             `json:"triangles"`
	Vertices   int             `json:"vertices"`
	Meshes     int             `json:"meshes"`
	Materials  int             `json:"materials"`
	Animations []string        `json:"animations,omitempty"`
	Bounds     *scenecore4.Box `json:"bounds,omitempty"`
	Scale      float64         `json:"scale"`
	Offset     scenecore2.Vec  `json:"offset"`
	// Converted is the .glb an .fbx, .vox, .ply or .map model was converted to, which the scene draws, and FBX, Vox, PLY or Map what the conversion read and left out.
	Converted string                   `json:"converted,omitempty"`
	FBX       *scenefbx.FBXReport      `json:"fbx,omitempty"`
	Vox       *sceneboids.VoxReport    `json:"vox,omitempty"`
	PLY       *scenelighting.PLYReport `json:"ply,omitempty"`
	Map       *scenepagoda.MapReport   `json:"map,omitempty"`
	// MaterialFiles are the material files written beside the scene: the floor's and, with -look toon, the one laid over the model.
	MaterialFiles []string `json:"materialFiles,omitempty"`
}

func defineImport(a *app, fs *flag.FlagSet) func(args []string) error {
	previewSz := size{W: 480, H: 360}
	var (
		out           string
		preview       string
		center        bool
		ground        bool
		floor         bool
		normalizeSize float64
		unit, up      string
		lookName      string
		asJSON        bool
		mapScale      float64
	)
	fs.StringVar(&out, "o", "", "output scene YAML `file` (default <model dir>/<model stem>.scene.yaml)")
	fs.StringVar(&preview, "preview", "", "optional preview PNG `file` to render immediately after import")
	fs.Var(&previewSz, "size", "preview PNG size `WxH` (used with -preview)")
	fs.BoolVar(&center, "center", true, "center the imported model horizontally at X=0, Z=0 (default false for a .map, whose origin places its level)")
	fs.BoolVar(&ground, "ground", true, "place the bottom of the imported model at Y=0 (default false for a .map)")
	fs.BoolVar(&floor, "floor", true, "add a ground plane under the imported model, wide enough for kiln turntable and fading out before its edge, with its material in <scene stem>.floor.material.yaml (default false for a .map, which has floors of its own)")
	fs.StringVar(&lookName, "look", "", "`look` of the lights, backdrop and materials: pbr renders the model's own materials under a physically based rig, and is refused for a model whose materials carry toon looks; toon lights it for toon shading and, unless every material of the model carries a toon look of its own (as kiln mesh -toon writes), lays <scene stem>.toon.material.yaml (two cel bands with a lavender shadow colour, an outline and a soft rim) over its textures with materialOverlay (default toon for a model whose materials carry toon looks, else pbr)")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale the model so its largest dimension equals `metres` (0 keeps native size)")
	fs.StringVar(&unit, "unit", "", "length `unit` the model is in: m, cm, mm or in (default mm for .stl, which carries no unit, and m for the others; an .fbx states its own)")
	fs.StringVar(&up, "up", "", "the model's up `axis`, y or z, turned to the scene's +Y (default z for .stl, as slicers and CAD tools write it, and y for the others; an .fbx states its own)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	defineMapScale(fs, &mapScale)
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("import takes one model file (.glb, .gltf, .obj, .stl, .fbx, .vox, .ply or .map), got %d arguments", len(args))
		}
		modelPath := args[0]
		ext := strings.ToLower(filepath.Ext(modelPath))
		if !isMeshModel(modelPath) {
			return usagef("model %q must end with .glb, .gltf, .obj, .stl, .fbx, .vox, .ply or .map", modelPath)
		}
		mapOpts, err := mapScaleOptions(fs, modelPath, mapScale)
		if err != nil {
			return err
		}
		if ext == ".map" {
			if unit != "" || up != "" {
				return usagef("-unit and -up do not apply to a .map, which is converted Y-up at -map-scale metres per unit")
			}
			// A level keeps its origin and needs no floor of import's, unless asked for.
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			center, ground, floor = center && set["center"], ground && set["ground"], floor && set["floor"]
		}
		if ext == ".fbx" && (unit != "" || up != "") {
			return usagef("-unit and -up do not apply to an .fbx, which states its unit and axes in its GlobalSettings")
		}
		if ext == ".vox" && (unit != "" || up != "") {
			return usagef("-unit and -up do not apply to a .vox, which is converted Y-up at %g m per voxel; convert it with kiln convert -voxel-size for another size", sceneboids.DefaultVoxelSize)
		}
		frame, err := scenecore7.MeshFrame(ext, unit, up)
		if err != nil {
			return usagef("-unit must be m, cm, mm or in and -up y or z, got -unit %q -up %q", unit, up)
		}
		if math.IsNaN(normalizeSize) || math.IsInf(normalizeSize, 0) || normalizeSize < 0 {
			return usagef("-normalize-size must be non-negative metres, got %v", normalizeSize)
		}
		if lookName != "" {
			if _, err := parseLook(lookName); err != nil {
				return err
			}
		}
		absModel, err := filepath.Abs(modelPath)
		if err != nil {
			return err
		}
		if _, err := os.Stat(absModel); err != nil {
			return err
		}
		stem := strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel))
		var converted string
		var fbxRep *scenefbx.FBXReport
		var voxRep *sceneboids.VoxReport
		var plyRep *scenelighting.PLYReport
		var mapRep *scenepagoda.MapReport
		if isMap(absModel) {
			// As for a .vox, the scene draws the .map converted to <model>.map.glb beside it.
			glb, rep, err := convertMapFile(absModel, mapOpts)
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			mapRep = &rep
		} else if isVox(absModel) {
			// As for an .fbx, the scene draws the .vox converted to <model>.vox.glb beside it.
			glb, rep, err := convertVoxFile(absModel, sceneboids.VoxOptions{})
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			voxRep = &rep
		} else if isPLY(absModel) {
			// As for a .vox, the scene draws the .ply converted to <model>.ply.glb beside it, placed by -unit and -up.
			glb, rep, err := convertPLYFile(absModel)
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			plyRep = &rep
		} else if isFBX(absModel) {
			// NSGo Game's scenes draw glTF, OBJ and STL, so the scene draws the .fbx converted to <model>.fbx.glb beside it.
			glb, rep, err := convertFBXFile(absModel)
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			fbxRep = &rep
		}
		modelDir := filepath.Dir(absModel)
		if out == "" {
			out = filepath.Join(filepath.Dir(modelPath), stem+".scene.yaml")
		}
		absOut, err := filepath.Abs(out)
		if err != nil {
			return err
		}
		outDir := filepath.Dir(absOut)
		relModel, err := filepath.Rel(outDir, absModel)
		if err != nil || strings.HasPrefix(relModel, "..") {
			return usagef("-o %q must be in the model's directory or an ancestor of it so the scene can reference %q without '..'", out, modelPath)
		}
		relModel = filepath.ToSlash(relModel)

		// Probe the raw model in-memory to measure exact bounds, counts and animation clips.
		probeYAML := fmt.Sprintf(`version: 4
name: Probe
layers:
  - name: main
    objects:
      - id: asset
%s        model: %q
`, frame.ObjectYAML("        ", 1), filepath.Base(absModel))
		probe := filepath.Join(modelDir, "_kiln_import_probe.scene.yaml")
		sc, ds, err := sceneclothedit1.LoadBytes(probe, []byte(probeYAML), scenecore2.LoadOptions{FS: os.DirFS(modelDir)})
		ds = scenecore4.WrappedModelDiagnostics(probe, modelPath, ds)
		if err != nil && sc == nil {
			return err
		}
		doc := importResult{
			result:    result{Version: jsonVersion, Command: "import", Diagnostics: ds},
			Model:     modelPath,
			Scale:     1,
			Converted: converted,
			FBX:       fbxRep,
			Vox:       voxRep,
			PLY:       plyRep,
			Map:       mapRep,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		// A model whose materials carry toon looks draws them itself: it is staged for toon shading, and a material laid over it would replace them.
		ownToon := false
		if mdl := sc.Built.Models["asset"]; mdl != nil {
			ownToon = scenefbx.HasToonMaterials(mdl.Doc)
		}
		switch {
		case lookName == "" && ownToon:
			lookName = lookToon
		case lookName == "":
			lookName = lookPBR
		case lookName == lookPBR && ownToon:
			// Every render draws the looks a model's materials carry, which a physically based rig blows out to white.
			return usagef("-look pbr cannot stage %s: its materials carry toon looks of their own (kiln mesh -toon), which every render draws; use -look toon, or import the model from before -toon", modelPath)
		}
		look, err := parseLook(lookName)
		if err != nil {
			return err
		}
		if ownToon {
			look.model = ""
		}

		// Measure bounds and animation clips.
		bounds, ok, _ := scenecore8.TargetBounds(sc.Built, "asset")
		scale := 1.0
		var offset [3]float64
		var finalBounds *scenecore4.Box
		if ok {
			sz := bounds.Size()
			if normalizeSize > 0 {
				maxDim := math.Max(float64(sz.X), math.Max(float64(sz.Y), float64(sz.Z)))
				if maxDim > 1e-6 {
					scale = normalizeSize / maxDim
				}
			}
			sMin := [3]float64{float64(bounds.Min.X) * scale, float64(bounds.Min.Y) * scale, float64(bounds.Min.Z) * scale}
			sMax := [3]float64{float64(bounds.Max.X) * scale, float64(bounds.Max.Y) * scale, float64(bounds.Max.Z) * scale}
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
			fMin := scenecore2.Vec{round4(float32(sMin[0] + offset[0])), round4(float32(sMin[1] + offset[1])), round4(float32(sMin[2] + offset[2]))}
			fMax := scenecore2.Vec{round4(float32(sMax[0] + offset[0])), round4(float32(sMax[1] + offset[1])), round4(float32(sMax[2] + offset[2]))}
			finalBounds = &scenecore4.Box{Min: fMin, Max: fMax}
		}

		// Compute counts and animation names.
		for _, d := range sc.Built.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				m := d.Parts[pi].Mesh
				doc.Vertices += len(m.Positions)
				if len(m.Indices) >= 3 {
					doc.Triangles += len(m.Indices) / 3
				} else {
					doc.Triangles += len(m.Positions) / 3
				}
			}
		}
		doc.Meshes = sc.Built.Meshes
		doc.Materials = sc.Built.Materials
		if mdl := sc.Built.Models["asset"]; mdl != nil && mdl.Doc != nil {
			for i, an := range mdl.Doc.Animations {
				name := an.Name
				if name == "" {
					name = fmt.Sprintf("clip_%d", i)
				}
				doc.Animations = append(doc.Animations, name)
			}
		}
		doc.Bounds = finalBounds
		doc.Scale = sig6(frame.Scale * scale)
		doc.Offset = scenecore2.Vec{round4(float32(offset[0])), round4(float32(offset[1])), round4(float32(offset[2]))}

		// Compute an auto-framed 3/4 camera position for the imported scene.
		var camPos [3]float64
		var camPitch, camYaw float64
		var floorSize float64 = 6
		var camNear *float32
		if finalBounds != nil {
			cx := (finalBounds.Min[0] + finalBounds.Max[0]) * 0.5
			cy := (finalBounds.Min[1] + finalBounds.Max[1]) * 0.5
			cz := (finalBounds.Min[2] + finalBounds.Max[2]) * 0.5
			dx := finalBounds.Max[0] - finalBounds.Min[0]
			dy := finalBounds.Max[1] - finalBounds.Min[1]
			dz := finalBounds.Max[2] - finalBounds.Min[2]
			rad := math.Max(math.Sqrt(dx*dx+dy*dy+dz*dz)*0.5, scenecore4.MinFrameRadius)
			dist := rad * 3.1
			dirX, dirY, dirZ := 0.58, 0.42, 0.70
			nLen := math.Sqrt(dirX*dirX + dirY*dirY + dirZ*dirZ)
			dirX, dirY, dirZ = dirX/nLen, dirY/nLen, dirZ/nLen
			camPos = [3]float64{cx + dirX*dist, cy + dirY*dist, cz + dirZ*dist}
			// Camera local -Z points toward center: yaw around Y, pitch around X.
			toX, toY, toZ := cx-camPos[0], cy-camPos[1], cz-camPos[2]
			camYaw = math.Atan2(-toX, -toZ)
			horiz := math.Sqrt(toX*toX + toZ*toZ)
			camPitch = math.Atan2(toY, horiz)
			// The floor reaches past what an orbiting camera sees around the model, kiln turntable's included, and fades out well inside its edge.
			floorSize = math.Max(4, math.Ceil(rad*10))
			camNear = scenecore4.ImportCameraNear(dist)
		} else {
			camPos = [3]float64{2.2, 1.6, 2.8}
			camPitch, camYaw = -0.35, 0.65
		}

		// Emit a clean, schema-valid NSGo Game v4 scene YAML.
		sceneStem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(absOut), ".yaml"), ".scene")
		floorMat := sceneStem + ".floor.material.yaml"
		modelMat := sceneStem + ".toon.material.yaml"
		var b strings.Builder
		fmt.Fprintf(&b, "version: 4\nname: %s\n", sanitizeFilePart(stem))
		b.WriteString(look.environment)
		b.WriteString("layers:\n  - name: main\n    objects:\n")
		fmt.Fprintf(&b, "      - id: cam\n        x: %.4g\n        \"y\": %.4g\n        posZ: %.4g\n        rotX: %.4g\n        rotY: %.4g\n        camera:\n          fov: 40\n%s          current: true\n",
			round4(float32(camPos[0])), round4(float32(camPos[1])), round4(float32(camPos[2])),
			round4(float32(camPitch)), round4(float32(camYaw)), scenecore2.ImportCameraNearYAML(camNear))
		b.WriteString(look.lights)
		if floor {
			fmt.Fprintf(&b, "      - id: ground\n        scaleX: %.4g\n        scaleZ: %.4g\n        mesh: plane\n        material: %q\n", floorSize, floorSize, floorMat)
		}
		var place strings.Builder
		if math.Abs(offset[0]) > 1e-4 {
			fmt.Fprintf(&place, "        x: %.4g\n", round4(float32(offset[0])))
		}
		if math.Abs(offset[1]) > 1e-4 {
			fmt.Fprintf(&place, "        \"y\": %.4g\n", round4(float32(offset[1])))
		}
		if math.Abs(offset[2]) > 1e-4 {
			fmt.Fprintf(&place, "        posZ: %.4g\n", round4(float32(offset[2])))
		}
		place.WriteString(frame.ObjectYAML("        ", scale))
		if mapRep != nil {
			used := map[string]bool{}
			for _, line := range strings.Split(b.String(), "\n") {
				if id, ok := strings.CutPrefix(strings.TrimSpace(line), "- id: "); ok {
					used[id] = true
				}
			}
			b.WriteString(mapImportYAML(mapRep, sanitizeFilePart(stem), place.String(), relModel, look.materialRef(modelMat), used))
		} else {
			fmt.Fprintf(&b, "      - id: %s\n", sanitizeFilePart(stem))
			b.WriteString(place.String())
			fmt.Fprintf(&b, "        model: %q\n", relModel)
			b.WriteString(look.materialRef(modelMat))
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		for _, mf := range []struct{ name, body string }{{floorMat, look.floor}, {modelMat, look.model}} {
			if mf.body == "" || (mf.name == floorMat && !floor) {
				continue
			}
			p := filepath.Join(filepath.Dir(out), mf.name)
			if err := mediaexr.WriteFile(p, []byte(mf.body)); err != nil {
				return err
			}
			doc.MaterialFiles = append(doc.MaterialFiles, p)
		}
		if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
			return err
		}
		doc.Scene = out

		if preview != "" {
			psc, pds, perr := sceneclothedit1.Load(out, scenecore2.LoadOptions{})
			if perr != nil {
				return perr
			}
			doc.Diagnostics = append(doc.Diagnostics, pds...)
			if !diag.HasErrors(pds) && psc != nil && psc.Built != nil {
				sess, serr := renderanime.NewSession(psc.Built, rendercore.Options{W: previewSz.W, H: previewSz.H, MSAA: 4})
				if serr != nil {
					return serr
				}
				defer sess.Close()
				cam, ok := psc.Built.ActiveCamera(float32(previewSz.W) / float32(previewSz.H))
				if ok {
					img, _, ferr := sess.Frame(cam)
					if ferr == nil {
						if err := writePNGFile(preview, img); err != nil {
							return err
						}
						doc.Preview = preview
					}
				}
			}
		}

		if !asJSON {
			fmt.Fprintln(a.stdout, out)
			if doc.Preview != "" {
				fmt.Fprintln(a.stdout, doc.Preview)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
