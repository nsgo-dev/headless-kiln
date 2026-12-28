package clitintmask

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemultires"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MultiresCommand = &cliassemble2.Command{
	Name:    "multires",
	Args:    "<cage" + clicore.ModelArgExts + "|scene.yaml|.cad.yaml|.sculpt.yaml>",
	Summary: "Capture sculpted detail from a high-poly target as multiresolution displacement layers over a Loop subdivision cage, rebuild any level from the cage and its layer, and bake or apply vector displacement maps",
	Define:  defineMultires,
}

// MultiresResult is kiln multires' -json document.
type MultiresResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	// Target is the -target the layer was captured from, Layer the layer file written (-save) or read (-layer), and FromVDM the -from-vdm map the level was rebuilt from.
	Target   string   `json:"target,omitempty"`
	Layer    string   `json:"layer,omitempty"`
	FromVDM  string   `json:"fromVdm,omitempty"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	// Levels is how many levels the layer holds, and Level the one written to File.
	Levels  int                          `json:"levels,omitempty"`
	Level   int                          `json:"level"`
	Mesh    *scenemultires.Report        `json:"mesh,omitempty"`
	Capture *scenemultires.CaptureReport `json:"capture,omitempty"`
	VDM     *MultiresVDMResult           `json:"vdm,omitempty"`
}

// MultiresVDMResult is the vector displacement map -vdm wrote.
type MultiresVDMResult struct {
	File string `json:"file"`
	scenemultires.VDMReport
}

func defineMultires(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		target     string
		layerPath  string
		fromVDM    string
		save       string
		levels     int
		level      int
		cageOffset float64
		maxRayDist float64
		out        string
		vdmPath    string
		vdmSize    int
		vdmSpace   string
		asJSON     bool
	)
	fs.StringVar(&target, "target", "", "capture the layer from this high-poly `file` (.glb, .gltf, .obj, .stl, .fbx, scene, .cad.yaml or .sculpt.yaml), projecting every vertex of each level onto it along its normal with kiln bakemaps' cage rays; excludes -layer and -from-vdm")
	fs.StringVar(&layerPath, "layer", "", "rebuild from this layer `file` written by -save, captured over the same cage or the cage posed or edited without changing its topology; excludes -target and -from-vdm")
	fs.StringVar(&fromVDM, "from-vdm", "", "rebuild -level by displacing the cage, subdivided -level times, by this vector displacement map `file` (.exr), read in -vdm-space at each vertex's UV; excludes -target and -layer")
	fs.StringVar(&save, "save", "", "with -target, write the layer to this `file` (default out/<name>.multires.json)")
	fs.IntVar(&levels, "levels", 3, fmt.Sprintf("with -target, how many subdivision `levels` (1-%d) to capture, each a round of Loop subdivision of the displaced level below, quadrupling the triangles", scenemultires.MaxLevels))
	fs.IntVar(&level, "level", -1, "the `level` to write to -o and -vdm, 0 being the cage (default the layer's finest; needed with -from-vdm)")
	fs.Float64Var(&cageOffset, "cage-offset", 0, "with -target, how far out along each vertex's normal its ray starts, in `metres` (0 picks twice the farthest any vertex of the level lies from the target)")
	fs.Float64Var(&maxRayDist, "max-ray-dist", 0, "with -target, how far past each vertex its ray searches inward, in `metres` (0 picks it as -cage-offset does)")
	fs.StringVar(&out, "o", "", "output mesh `file` of -level ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-multires.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&vdmPath, "vdm", "", "also bake -level as a vector displacement map `file` (.exr, 32-bit float RGB, alpha marking the UV charts) over the cage's UVs, which must lie within 0 to 1 without overlapping: the offset from the cage subdivided -level times to the level's surface")
	fs.IntVar(&vdmSize, "vdm-size", 1024, "with -vdm, the map's `size` in texels, a power of two from 64")
	fs.StringVar(&vdmSpace, "vdm-space", string(scenemultires.VDMTangent), "with -vdm or -from-vdm, the `space` of the map's vectors: tangent (MikkTSpace tangent, bitangent and normal of the subdivided cage in R, G and B) or object (the part's own axes)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("multires takes one cage model or scene file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		sources := 0
		for _, s := range []string{target, layerPath, fromVDM} {
			if s != "" {
				sources++
			}
		}
		if sources != 1 {
			return clicore.Usagef("multires needs exactly one of -target, -layer and -from-vdm")
		}
		if target == "" {
			for _, f := range []string{"save", "levels", "cage-offset", "max-ray-dist"} {
				if set[f] {
					return clicore.Usagef("-%s needs -target", f)
				}
			}
		}
		if levels < 1 || levels > scenemultires.MaxLevels {
			return clicore.Usagef("-levels must be between 1 and %d, got %d", scenemultires.MaxLevels, levels)
		}
		for name, v := range map[string]float64{"cage-offset": cageOffset, "max-ray-dist": maxRayDist} {
			if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return clicore.Usagef("-%s must be a finite number of metres, at least 0, got %v", name, v)
			}
		}
		if level < -1 || (set["level"] && level < 0) {
			return clicore.Usagef("-level must be at least 0, got %d", level)
		}
		if target != "" && level > levels {
			return clicore.Usagef("-level %d is past the %d -levels captured", level, levels)
		}
		if vdmPath != "" && level == 0 {
			return clicore.Usagef("-vdm needs a -level of at least 1; level 0 is the cage itself")
		}
		if fromVDM != "" {
			if level < 1 {
				return clicore.Usagef("-from-vdm needs -level, the level the map was baked at, at least 1")
			}
			if vdmPath != "" {
				return clicore.Usagef("-vdm bakes from a layer; it cannot be used with -from-vdm")
			}
		}
		if vdmPath == "" && set["vdm-size"] {
			return clicore.Usagef("-vdm-size needs -vdm")
		}
		if vdmPath == "" && fromVDM == "" && set["vdm-space"] {
			return clicore.Usagef("-vdm-space needs -vdm or -from-vdm")
		}
		space, err := scenemultires.ParseVDMSpace(vdmSpace)
		if err != nil {
			return clicore.Usagef("-vdm-space: %v", err)
		}
		if vdmPath != "" && !strings.EqualFold(filepath.Ext(vdmPath), ".exr") {
			return clicore.Usagef("-vdm %q must end with .exr", vdmPath)
		}
		if vdmPath != "" && !scenecore5.IsValidBakeSize(vdmSize) {
			return clicore.Usagef("-vdm-size must be a power of two between 64 and %d, got %d", scenecore3.MaxTextureSize, vdmSize)
		}

		inPath := args[0]
		cageSc, ds, stem, err := clibakemaps.LoadBakeInput(inPath)
		if err != nil && cageSc == nil {
			return err
		}
		stem = clicore.SanitizeFilePart(stem)
		if out == "" {
			out = filepath.Join("out", stem+"-multires.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		doc := MultiresResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "multires", Diagnostics: ds},
			Input:      inPath,
			Target:     target,
			FromVDM:    fromVDM,
			Format:     format,
		}
		if diag.HasErrors(ds) || cageSc == nil || cageSc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		cage := cageSc.Built

		var layer *scenemultires.Layer
		switch {
		case target != "":
			targetSc, tds, _, err := clibakemaps.LoadBakeInput(target)
			if err != nil && targetSc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, tds...)
			if diag.HasErrors(tds) || targetSc == nil || targetSc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			var rep scenemultires.CaptureReport
			if layer, rep, err = scenemultires.Capture(cage, targetSc.Built, scenemultires.CaptureOptions{Levels: levels, CageOffset: cageOffset, MaxRayDist: maxRayDist}); err != nil {
				return err
			}
			doc.Capture = &rep
			if save == "" {
				save = filepath.Join("out", stem+".multires.json")
			}
			var buf bytes.Buffer
			if err := scenemultires.Encode(&buf, layer); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(save), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(save, buf.Bytes()); err != nil {
				return err
			}
			doc.Layer = save
		case layerPath != "":
			f, err := os.Open(layerPath)
			if err != nil {
				return err
			}
			layer, err = scenemultires.Decode(f)
			f.Close()
			if err != nil {
				return fmt.Errorf("%s: %w", layerPath, err)
			}
			doc.Layer = layerPath
		}
		if layer != nil {
			doc.Levels = layer.Levels
			if level < 0 {
				level = layer.Levels
			}
			if level > layer.Levels {
				return clicore.Usagef("-level %d is past the layer's %d levels", level, layer.Levels)
			}
		}
		doc.Level = level

		if vdmPath != "" {
			vdm, rep, err := scenemultires.BakeVDM(cage, layer, level, vdmSize, space)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(vdmPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteLinearEXR(vdmPath, vdmImage(vdm), true); err != nil {
				return err
			}
			doc.VDM = &MultiresVDMResult{File: vdmPath, VDMReport: rep}
		}

		var mrep scenemultires.Report
		if fromVDM != "" {
			vdm, err := readVDM(fromVDM, space)
			if err != nil {
				return err
			}
			if mrep, err = scenemultires.ApplyVDM(cage, vdm, level); err != nil {
				return err
			}
		} else if mrep, err = scenemultires.Reconstruct(cage, layer, level); err != nil {
			return err
		}
		doc.Mesh = &mrep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(cage, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			if outBytes, _, err = sceneexportglb.ExportGLB(cage, modelAnims); err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(cage, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			printMultires(a.Stdout, &doc)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func printMultires(w io.Writer, doc *MultiresResult) {
	if c := doc.Capture; c != nil {
		for _, l := range c.Levels {
			fmt.Fprintf(w, "level %d: %d vertices, %d triangles, displacement up to %.4g m, target within %.4g m (mean %.4g m), %d rays missed\n", l.Level, l.Vertices, l.Triangles, l.MaxDisplacement, l.MaxTargetError, l.MeanTargetError, l.Misses)
		}
	}
	if doc.Layer != "" && doc.Capture != nil {
		fmt.Fprintf(w, "%s (%d levels)\n", doc.Layer, doc.Levels)
	}
	if v := doc.VDM; v != nil {
		fmt.Fprintf(w, "%s (%dx%d %s space, level %d, coverage %.1f%%, round trip within %.4g m)\n", v.File, v.Size, v.Size, v.Space, v.Level, 100*v.Coverage, v.MaxRoundTripError)
	}
	fmt.Fprintf(w, "%s (level %d, %d vertices, %d triangles, %d bytes)\n", doc.File, doc.Level, doc.Mesh.Vertices, doc.Mesh.Triangles, doc.Bytes)
}

// vdmImage is vdm as an RGBA image, alpha 1 on the texels a UV chart covers once grown and 0 elsewhere.
func vdmImage(vdm *scenemultires.VDM) *mediaexr.LinearImage {
	img := mediaexr.NewLinearImage(vdm.Size, vdm.Size)
	for o := range vdm.Size * vdm.Size {
		copy(img.Pix[4*o:4*o+3], vdm.Pix[3*o:3*o+3])
		if vdm.Covered[o] {
			img.Pix[4*o+3] = 1
		}
	}
	return img
}

// readVDM reads a square vector displacement map from the R, G and B channels of an OpenEXR file.
func readVDM(path string, space scenemultires.VDMSpace) (*scenemultires.VDM, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	w, h, chans, err := mediaexr.DecodeMultiLayerEXR(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if w != h || w < 1 {
		return nil, fmt.Errorf("%s: a vector displacement map must be square, got %dx%d", path, w, h)
	}
	vdm := &scenemultires.VDM{Size: w, Space: space, Pix: make([]float32, 3*w*h)}
	for c, name := range []string{"R", "G", "B"} {
		ch, ok := chans[name]
		if !ok {
			return nil, errors.New(path + ": the map has no " + name + " channel")
		}
		for o, v := range ch {
			vdm.Pix[3*o+c] = v
		}
	}
	return vdm, nil
}
