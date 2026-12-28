package cliassemble3

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

var SdfbakeCommand = &cliassemble2.Command{
	Name:    "sdfbake",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Bake a mesh into a 3D signed distance field volume texture for VFX collision, distance-field AO and raymarching",
	Define:  defineSDFBake,
}

func defineSDFBake(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		resolution int
		padding    int
		narrowBand float64
		format     string
		out        string
		asJSON     bool
	)
	fs.IntVar(&resolution, "resolution", sceneperf.SDFBakeDefaultResolution, fmt.Sprintf("voxel count `N` along the longest axis, padding included (%d-%d); voxels are cubes", sceneperf.SDFBakeMinResolution, sceneperf.SDFBakeMaxResolution))
	fs.IntVar(&padding, "padding", sceneperf.SDFBakeDefaultPadding, "margin in `voxels` between the mesh bounds and each face of the volume")
	fs.Float64Var(&narrowBand, "narrow-band", 0, "clamp distances to ±`metres` around the surface and spend the 16-bit range on that band (0 keeps the full distance)")
	fs.StringVar(&format, "format", "slices-png", "volume `encoding`: "+strings.Join(clispatial.SdfbakeFormats, ", ")+"; slices-png is one 16-bit grayscale atlas of the Z slices, nsgo an NSGo Game particles3d emitter with the volume as its sdf collider")
	fs.StringVar(&out, "o", "", "output `directory` for the volume and sdf.json (default out/<name>-sdf)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("sdfbake takes one input mesh or scene file, got %d arguments", len(args))
		}
		inputPath := args[0]
		if resolution < sceneperf.SDFBakeMinResolution || resolution > sceneperf.SDFBakeMaxResolution {
			return clicore.Usagef("-resolution must be between %d and %d, got %d", sceneperf.SDFBakeMinResolution, sceneperf.SDFBakeMaxResolution, resolution)
		}
		if padding < 0 || 2*padding >= resolution {
			return clicore.Usagef("-padding must be between 0 and %d for -resolution %d, got %d", (resolution-1)/2, resolution, padding)
		}
		if math.IsNaN(narrowBand) || math.IsInf(narrowBand, 0) || narrowBand < 0 {
			return clicore.Usagef("-narrow-band must be non-negative, got %v", narrowBand)
		}
		var ext string
		switch format {
		case "slices-png":
			ext = ".png"
		case "raw16", "raw-float":
			ext = ".raw"
		case "nsgo":
			ext = ".particles3d.yaml"
		default:
			return clicore.Usagef("-format must be one of %s, got %q", strings.Join(clispatial.SdfbakeFormats, ", "), format)
		}

		stem := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
		if !clicore.IsMeshModel(inputPath) {
			stem = clicore.SceneBase(inputPath)
		}
		stem = clicore.SanitizeFilePart(stem)
		if out == "" {
			out = filepath.Join("out", stem+"-sdf")
		}

		doc := clispatial.SdfbakeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "sdfbake"},
			Input:      inputPath,
			Format:     format,
		}
		srcScene, ds, err := climesh.LoadMeshInput(inputPath)
		if err != nil && srcScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || srcScene == nil || srcScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		vol, err := sceneperf.BakeSDFVolume(srcScene.Built, sceneperf.SDFBakeOptions{
			Resolution: resolution,
			Padding:    padding,
			NarrowBand: narrowBand,
			FillAtlas:  format == "slices-png",
		})
		if err != nil {
			return err
		}
		data, meta, err := clispatial.EncodeSDFVolume(vol, format, narrowBand)
		if err != nil {
			return err
		}
		meta.File = "sdf" + ext
		meta.Padding = padding

		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		file := filepath.Join(out, meta.File)
		if err := mediaexr.WriteFile(file, data); err != nil {
			return err
		}
		metaBytes, err := json.MarshalIndent(meta, "", "  ")
		if err != nil {
			return err
		}
		metaPath := filepath.Join(out, "sdf.json")
		if err := mediaexr.WriteFile(metaPath, append(metaBytes, '\n')); err != nil {
			return err
		}

		doc.Dir = out
		doc.File = file
		doc.Meta = metaPath
		doc.Bytes = len(data)
		doc.Triangles = vol.Triangles
		doc.Resolution = vol.Dims
		doc.VoxelSize = clispatial.Sig6(vol.Voxel)
		doc.InsideVoxels = vol.Inside
		doc.MinDistance = clispatial.Sig6(vol.MinDistance)
		doc.MaxDistance = clispatial.Sig6(vol.MaxDistance)
		doc.Bounds = meta.Bounds
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%dx%d voxels of %.4g m, %d inside, %d bytes)\n",
				file, vol.Dims[0], vol.Dims[1], vol.Dims[2], vol.Voxel, vol.Inside, len(data))
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
