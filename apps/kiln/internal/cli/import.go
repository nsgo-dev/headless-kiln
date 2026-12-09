package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var importCommand = &command{
	name:    "import",
	args:    "<model.glb|.gltf|.obj|.stl>",
	summary: "Import an external 3D model (.glb, .gltf, .obj or .stl) into a ready-to-render NSGo Game *.scene.yaml with auto-framed camera and studio lighting",
	define:  defineImport,
}

type importResult struct {
	result
	Model      string     `json:"model"`
	Scene      string     `json:"scene,omitempty"`
	Preview    string     `json:"preview,omitempty"`
	Triangles  int        `json:"triangles"`
	Vertices   int        `json:"vertices"`
	Meshes     int        `json:"meshes"`
	Materials  int        `json:"materials"`
	Animations []string   `json:"animations,omitempty"`
	Bounds     *scene.Box `json:"bounds,omitempty"`
	Scale      float64    `json:"scale"`
	Offset     scene.Vec  `json:"offset"`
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
		asJSON        bool
	)
	fs.StringVar(&out, "o", "", "output scene YAML `file` (default <model dir>/<model stem>.scene.yaml)")
	fs.StringVar(&preview, "preview", "", "optional preview PNG `file` to render immediately after import")
	fs.Var(&previewSz, "size", "preview PNG size `WxH` (used with -preview)")
	fs.BoolVar(&center, "center", true, "center the imported model horizontally at X=0, Z=0")
	fs.BoolVar(&ground, "ground", true, "place the bottom of the imported model at Y=0")
	fs.BoolVar(&floor, "floor", true, "add a neutral ground plane under the imported model")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale the model so its largest dimension equals `metres` (0 keeps native size)")
	fs.StringVar(&unit, "unit", "", "length `unit` the model is in: m, cm, mm or in (default mm for .stl, which carries no unit, and m for the others)")
	fs.StringVar(&up, "up", "", "the model's up `axis`, y or z, turned to the scene's +Y (default z for .stl, as slicers and CAD tools write it, and y for the others)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("import takes one model file (.glb, .gltf, .obj or .stl), got %d arguments", len(args))
		}
		modelPath := args[0]
		ext := strings.ToLower(filepath.Ext(modelPath))
		switch ext {
		case ".glb", ".gltf", ".obj", ".stl":
		default:
			return usagef("model %q must end with .glb, .gltf, .obj or .stl", modelPath)
		}
		frame, err := scene.MeshFrame(ext, unit, up)
		if err != nil {
			return usagef("-unit must be m, cm, mm or in and -up y or z, got -unit %q -up %q", unit, up)
		}
		if math.IsNaN(normalizeSize) || math.IsInf(normalizeSize, 0) || normalizeSize < 0 {
			return usagef("-normalize-size must be non-negative metres, got %v", normalizeSize)
		}
		absModel, err := filepath.Abs(modelPath)
		if err != nil {
			return err
		}
		if _, err := os.Stat(absModel); err != nil {
			return err
		}
		modelDir := filepath.Dir(absModel)
		stem := strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel))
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
		sc, ds, err := scene.LoadBytes(probe, []byte(probeYAML), scene.LoadOptions{FS: os.DirFS(modelDir)})
		ds = scene.WrappedModelDiagnostics(probe, modelPath, ds)
		if err != nil && sc == nil {
			return err
		}
		doc := importResult{
			result: result{Version: jsonVersion, Command: "import", Diagnostics: ds},
			Model:  modelPath,
			Scale:  1,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		// Measure bounds and animation clips.
		bounds, ok, _ := scene.TargetBounds(sc.Built, "asset")
		scale := 1.0
		var offset [3]float64
		var finalBounds *scene.Box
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
			fMin := scene.Vec{round4(float32(sMin[0] + offset[0])), round4(float32(sMin[1] + offset[1])), round4(float32(sMin[2] + offset[2]))}
			fMax := scene.Vec{round4(float32(sMax[0] + offset[0])), round4(float32(sMax[1] + offset[1])), round4(float32(sMax[2] + offset[2]))}
			finalBounds = &scene.Box{Min: fMin, Max: fMax}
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
		doc.Offset = scene.Vec{round4(float32(offset[0])), round4(float32(offset[1])), round4(float32(offset[2]))}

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
			rad := math.Max(math.Sqrt(dx*dx+dy*dy+dz*dz)*0.5, scene.MinFrameRadius)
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
			floorSize = math.Max(4, math.Ceil(rad*6))
			camNear = scene.ImportCameraNear(dist)
		} else {
			camPos = [3]float64{2.2, 1.6, 2.8}
			camPitch, camYaw = -0.35, 0.65
		}

		// Emit a clean, schema-valid NSGo Game v4 scene YAML.
		var b strings.Builder
		fmt.Fprintf(&b, "version: 4\nname: %s\n", sanitizeFilePart(stem))
		b.WriteString("environment:\n  sky:\n    kind: gradient\n  ambientIntensity: 0.3\nlayers:\n  - name: main\n    objects:\n")
		fmt.Fprintf(&b, "      - id: cam\n        x: %.4g\n        \"y\": %.4g\n        posZ: %.4g\n        rotX: %.4g\n        rotY: %.4g\n        camera:\n          fov: 40\n%s          current: true\n",
			round4(float32(camPos[0])), round4(float32(camPos[1])), round4(float32(camPos[2])),
			round4(float32(camPitch)), round4(float32(camYaw)), scene.ImportCameraNearYAML(camNear))
		b.WriteString("      - id: key_light\n        \"y\": 6\n        rotX: -0.65\n        rotY: 0.6\n        light:\n          kind: directional\n          color: \"#fff4e6\"\n          intensity: 2.4\n          shadows: true\n")
		b.WriteString("      - id: fill_light\n        \"y\": 4\n        rotX: -0.35\n        rotY: -0.85\n        light:\n          kind: directional\n          color: \"#c8dcff\"\n          intensity: 0.8\n")
		if floor {
			fmt.Fprintf(&b, "      - id: ground\n        scaleX: %.4g\n        scaleZ: %.4g\n        mesh: plane\n", floorSize, floorSize)
		}
		fmt.Fprintf(&b, "      - id: %s\n", sanitizeFilePart(stem))
		if math.Abs(offset[0]) > 1e-4 {
			fmt.Fprintf(&b, "        x: %.4g\n", round4(float32(offset[0])))
		}
		if math.Abs(offset[1]) > 1e-4 {
			fmt.Fprintf(&b, "        \"y\": %.4g\n", round4(float32(offset[1])))
		}
		if math.Abs(offset[2]) > 1e-4 {
			fmt.Fprintf(&b, "        posZ: %.4g\n", round4(float32(offset[2])))
		}
		b.WriteString(frame.ObjectYAML("        ", scale))
		fmt.Fprintf(&b, "        model: %q\n", relModel)

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
			return err
		}
		doc.Scene = out

		if preview != "" {
			psc, pds, perr := scene.Load(out, scene.LoadOptions{})
			if perr != nil {
				return perr
			}
			doc.Diagnostics = append(doc.Diagnostics, pds...)
			if !diag.HasErrors(pds) && psc != nil && psc.Built != nil {
				sess, serr := render.NewSession(psc.Built, render.Options{W: previewSz.W, H: previewSz.H, MSAA: 4})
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
