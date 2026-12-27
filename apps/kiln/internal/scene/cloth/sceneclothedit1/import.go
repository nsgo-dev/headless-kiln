package sceneclothedit1

import (
	"fmt"
	"io/fs"
	"math"
	"path"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// ImportModelYAML probes a standalone .glb/.gltf/.obj/.stl model in fsys, read in its format's default frame (see MeshFrame), and builds a ready-to-render NSGo Game v4 scene YAML document with auto-framing, optional centering/grounding/scale normalization, and default key/fill lighting.
// modelPath must be a valid slash-separated path inside fsys.
func ImportModelYAML(fsys fs.FS, modelPath string, opts scenecore2.ImportOptions) ([]byte, []diag.Diagnostic, error) {
	if fsys == nil {
		return nil, nil, fmt.Errorf("scene: nil filesystem")
	}
	clean := path.Clean(filepath.ToSlash(modelPath))
	if !fs.ValidPath(clean) || clean == "." {
		return nil, nil, fmt.Errorf("scene: invalid model path %q", modelPath)
	}
	ext := strings.ToLower(path.Ext(clean))
	switch ext {
	case ".glb", ".gltf", ".obj", ".stl":
	default:
		return nil, nil, fmt.Errorf("scene: model %q must end with .glb, .gltf, .obj or .stl", modelPath)
	}
	if math.IsNaN(opts.NormalizeSize) || math.IsInf(opts.NormalizeSize, 0) || opts.NormalizeSize < 0 {
		return nil, nil, fmt.Errorf("scene: normalize size must be non-negative metres, got %v", opts.NormalizeSize)
	}
	if _, err := fs.Stat(fsys, clean); err != nil {
		return nil, nil, err
	}

	dir := path.Dir(clean)
	base := path.Base(clean)
	stem := strings.TrimSuffix(base, path.Ext(base))
	subFS := fsys
	if dir != "." {
		var err error
		subFS, err = fs.Sub(fsys, dir)
		if err != nil {
			return nil, nil, err
		}
	}

	// Probe the model in-memory, in its format's default frame, to measure exact bounds.
	frame, _ := scenecore7.MeshFrame(ext, "", "")
	probeYAML := scenecore8.WrapModelYAML("Probe", "asset", base)
	probePath := path.Join(dir, "_kiln_import_probe.scene.yaml")
	sc, ds, err := LoadWrappedModel(probePath, clean, []byte(probeYAML), scenecore2.LoadOptions{FS: subFS, SkipAutoLightmaps: true})
	if err != nil {
		return nil, ds, err
	}

	bounds, ok, _ := scenecore8.TargetBounds(sc.Built, "asset")
	scale := 1.0
	var offset [3]float64
	var finalMin, finalMax [3]float64
	hasBounds := false
	if ok {
		sz := bounds.Size()
		if opts.NormalizeSize > 0 {
			maxDim := math.Max(float64(sz.X), math.Max(float64(sz.Y), float64(sz.Z)))
			if maxDim > 1e-6 {
				scale = opts.NormalizeSize / maxDim
			}
		}
		sMin := [3]float64{float64(bounds.Min.X) * scale, float64(bounds.Min.Y) * scale, float64(bounds.Min.Z) * scale}
		sMax := [3]float64{float64(bounds.Max.X) * scale, float64(bounds.Max.Y) * scale, float64(bounds.Max.Z) * scale}
		if opts.Center {
			offset[0] = -(sMin[0] + sMax[0]) * 0.5
			offset[2] = -(sMin[2] + sMax[2]) * 0.5
			if !opts.Ground {
				offset[1] = -(sMin[1] + sMax[1]) * 0.5
			}
		}
		if opts.Ground {
			offset[1] = -sMin[1]
		}
		finalMin = [3]float64{
			scenecore2.ImportRound4(sMin[0] + offset[0]),
			scenecore2.ImportRound4(sMin[1] + offset[1]),
			scenecore2.ImportRound4(sMin[2] + offset[2]),
		}
		finalMax = [3]float64{
			scenecore2.ImportRound4(sMax[0] + offset[0]),
			scenecore2.ImportRound4(sMax[1] + offset[1]),
			scenecore2.ImportRound4(sMax[2] + offset[2]),
		}
		hasBounds = true
	}

	var camPos [3]float64
	var camPitch, camYaw float64
	var floorSize float64 = 6
	var camNear *float32
	if hasBounds {
		cx := (finalMin[0] + finalMax[0]) * 0.5
		cy := (finalMin[1] + finalMax[1]) * 0.5
		cz := (finalMin[2] + finalMax[2]) * 0.5
		dx := finalMax[0] - finalMin[0]
		dy := finalMax[1] - finalMin[1]
		dz := finalMax[2] - finalMin[2]
		rad := math.Max(math.Sqrt(dx*dx+dy*dy+dz*dz)*0.5, scenecore4.MinFrameRadius)
		dist := rad * 3.1
		dirX, dirY, dirZ := 0.58, 0.42, 0.70
		nLen := math.Sqrt(dirX*dirX + dirY*dirY + dirZ*dirZ)
		dirX, dirY, dirZ = dirX/nLen, dirY/nLen, dirZ/nLen
		camPos = [3]float64{cx + dirX*dist, cy + dirY*dist, cz + dirZ*dist}
		toX, toY, toZ := cx-camPos[0], cy-camPos[1], cz-camPos[2]
		camYaw = math.Atan2(-toX, -toZ)
		horiz := math.Sqrt(toX*toX + toZ*toZ)
		camPitch = math.Atan2(toY, horiz)
		floorSize = math.Max(4, math.Ceil(rad*6))
		camNear = scenecore4.ImportCameraNear(dist)
	} else {
		camPos = [3]float64{2.2, 1.6, 2.8}
		camPitch, camYaw = -0.35, 0.65
	}

	id := scenecore2.SanitizeImportID(stem)
	// The model is named after its file, so the objects around it give way when the file has the name of one of them.
	preview := func(name string) string {
		return scenecore2.PreviewID(name, func(taken string) bool { return taken == id })
	}
	var b strings.Builder
	fmt.Fprintf(&b, "version: 4\nname: %s\n", scenecore8.YAMLName(id))
	fmt.Fprintf(&b, "environment:\n  sky:\n    kind: %s\n  ambientIntensity: %.4g\nlayers:\n  - name: main\n    objects:\n",
		scenecore3.DefaultAssetSkyKind, scenecore3.DefaultAssetAmbientIntensity)
	fmt.Fprintf(&b, "      - id: %s\n        x: %.4g\n        \"y\": %.4g\n        posZ: %.4g\n        rotX: %.4g\n        rotY: %.4g\n        camera:\n          fov: 40\n%s          current: true\n",
		preview("cam"), scenecore2.ImportRound4(camPos[0]), scenecore2.ImportRound4(camPos[1]), scenecore2.ImportRound4(camPos[2]),
		scenecore2.ImportRound4(camPitch), scenecore2.ImportRound4(camYaw), scenecore2.ImportCameraNearYAML(camNear))
	fmt.Fprintf(&b, "      - id: %s\n        \"y\": 6\n        rotX: -0.65\n        rotY: 0.6\n        light:\n          kind: directional\n          color: \"#fff4e6\"\n          intensity: 2.4\n          shadows: true\n", preview("key_light"))
	fmt.Fprintf(&b, "      - id: %s\n        \"y\": 4\n        rotX: -0.35\n        rotY: -0.85\n        light:\n          kind: directional\n          color: \"#c8dcff\"\n          intensity: 0.8\n", preview("fill_light"))
	if opts.Floor {
		fmt.Fprintf(&b, "      - id: %s\n        scaleX: %.4g\n        scaleZ: %.4g\n        mesh: plane\n", preview("ground"), floorSize, floorSize)
	}
	fmt.Fprintf(&b, "      - id: %s\n", scenecore8.YAMLName(id))
	if math.Abs(offset[0]) > 1e-4 {
		fmt.Fprintf(&b, "        x: %.4g\n", scenecore2.ImportRound4(offset[0]))
	}
	if math.Abs(offset[1]) > 1e-4 {
		fmt.Fprintf(&b, "        \"y\": %.4g\n", scenecore2.ImportRound4(offset[1]))
	}
	if math.Abs(offset[2]) > 1e-4 {
		fmt.Fprintf(&b, "        posZ: %.4g\n", scenecore2.ImportRound4(offset[2]))
	}
	b.WriteString(frame.ObjectYAML("        ", scale))
	fmt.Fprintf(&b, "        model: %q\n", base)
	return []byte(b.String()), ds, nil
}

// LoadModelFS loads a standalone .glb, .gltf, .obj or .stl model from fsys as a built Scene with auto-framed camera and lighting. The object drawing the model and the camera, lights and floor around it are tagged as such (scenecore8.ModelFileTag and PreviewTag), so a .glb written from the scene holds the model's own nodes only.
func LoadModelFS(fsys fs.FS, modelPath string, opts scenecore2.ImportOptions) (*Scene, []diag.Diagnostic, error) {
	yamlBytes, ds, err := ImportModelYAML(fsys, modelPath, opts)
	if err != nil {
		return nil, ds, err
	}
	clean := path.Clean(filepath.ToSlash(modelPath))
	dir := path.Dir(clean)
	base := path.Base(clean)
	stem := strings.TrimSuffix(base, path.Ext(base))
	subFS := fsys
	if dir != "." {
		subFS, err = fs.Sub(fsys, dir)
		if err != nil {
			return nil, nil, err
		}
	}
	scenePath := path.Join(dir, stem+".scene.yaml")
	sc, ds, err := LoadBytes(scenePath, yamlBytes, scenecore2.LoadOptions{FS: subFS, SkipAutoLightmaps: true})
	if sc != nil && sc.Built != nil {
		model := scenecore2.SanitizeImportID(stem)
		for _, o := range sc.Doc.Layers[0].Objects {
			tag := scenecore8.PreviewTag
			if o.ID == model {
				tag = scenecore8.ModelFileTag
			}
			sc.Built.Objects[o.ID].AddTag(tag)
		}
	}
	return sc, ds, err
}
