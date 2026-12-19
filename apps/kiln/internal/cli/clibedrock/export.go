// Package clibedrock is kiln export's Minecraft Bedrock output: a .geo.json entity geometry with its texture atlas, animations and, on request, a Blockbench project.
package clibedrock

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/bedrock"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportbedrock"
)

// Ext is the suffix of a Bedrock geometry output.
const Ext = ".geo.json"

// Cube size bounds in Bedrock units: a sixteenth of a pixel up to four blocks.
const (
	MinCubeSize = 0.0625
	MaxCubeSize = 64.0
)

// IsBedrock reports whether path names a Bedrock geometry file.
func IsBedrock(path string) bool { return strings.HasSuffix(strings.ToLower(path), Ext) }

// Flags are the export flags that apply only to a .geo.json output.
type Flags struct {
	CubeSize   float64
	PolyMesh   bool
	BoxUV      bool
	BBModel    bool
	Identifier string
}

// Names lists the flags Define adds.
var Names = []string{"cube-size", "poly-mesh", "box-uv", "bbmodel", "identifier"}

// otherFlags are kiln export's flags that a .geo.json output takes too.
var otherFlags = []string{"o", "json", "only", "model-clips"}

// Define adds the .geo.json flags to kiln export's flag set.
func (f *Flags) Define(fs *flag.FlagSet) {
	fs.Float64Var(&f.CubeSize, "cube-size", 1, fmt.Sprintf("with a .geo.json output, the edge in Bedrock `units` (1/16 block) of the cubes a surface that is not an axis-aligned box is approximated with, voxelized in its bone and merged greedily into larger boxes (%g-%g)", MinCubeSize, MaxCubeSize))
	fs.BoolVar(&f.PolyMesh, "poly-mesh", false, "with a .geo.json output, write surfaces that are not axis-aligned boxes as Bedrock poly meshes (format 1.16.0) instead of cubes")
	fs.BoolVar(&f.BoxUV, "box-uv", false, "with a .geo.json output, lay cubes out in Bedrock's box UV, the skin layout, instead of per-face UVs, which leave out faces other cubes cover")
	fs.BoolVar(&f.BBModel, "bbmodel", false, "with a .geo.json output, also write <stem>.bbmodel, a Blockbench project in its Bedrock entity format with the texture and animations embedded")
	fs.StringVar(&f.Identifier, "identifier", "", "with a .geo.json output, the geometry's `identifier`, geometry.<name> in lower case letters, digits, underscores and dots (default geometry.<stem>); animations are named animation.<name>.<clip>")
}

// Options is one kiln export run to a .geo.json.
type Options struct {
	Set       map[string]bool
	ScenePath string
	Out       string
	Only      []string
	ClipMode  string
	AsJSON    bool
	Flags
}

type outFile struct {
	path string
	data []byte
}

var identifierRE = regexp.MustCompile(`^geometry\.[a-z0-9_.]+$`)

// RunExport writes the scene or model at o.ScenePath as a Bedrock entity: <stem>.geo.json, its <stem>.png texture, <stem>.animation.json when its models carry clips (and -model-clips keep), and with -bbmodel <stem>.bbmodel.
func RunExport(a *cliassemble2.App, o Options) error {
	for name := range o.Set {
		if !slices.Contains(otherFlags, name) && !slices.Contains(Names, name) {
			return clicore.Usagef("-%s does not apply to a .geo.json output", name)
		}
	}
	if !(o.CubeSize >= MinCubeSize && o.CubeSize <= MaxCubeSize) || math.IsNaN(o.CubeSize) {
		return clicore.Usagef("-cube-size must be between %g and %g units, got %v", MinCubeSize, MaxCubeSize, o.CubeSize)
	}
	base := filepath.Base(o.Out)
	stem := base[:len(base)-len(Ext)]
	if stem == "" {
		return clicore.Usagef("-o %q needs a name before %s", o.Out, Ext)
	}
	id := o.Identifier
	if id == "" {
		id = bedrock.Identifier(stem)
	} else if !identifierRE.MatchString(id) {
		return clicore.Usagef("-identifier %q must be geometry.<name> in lower case letters, digits, underscores and dots", id)
	}
	sc, ds, err := climesh.LoadMeshInput(o.ScenePath)
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return err
	}
	if err != nil && !diag.HasErrors(ds) {
		return err
	}
	doc := clibakemaps.ExportResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "export", Diagnostics: ds}, Scene: o.ScenePath, Format: "geo.json", Only: o.Only}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	restoreVis, err := scenecore6.ApplyVisibility(sc.Built, o.Only, nil)
	if err != nil {
		return clicore.Usagef("-only: %v", strings.TrimPrefix(err.Error(), "-isolate: "))
	}
	defer restoreVis()
	model, err := sceneexportbedrock.Model(sc.Built, o.ClipMode != "drop")
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	res, err := bedrock.Export(model, bedrock.Options{Identifier: id, CubeSize: o.CubeSize, PolyMesh: o.PolyMesh, BoxUV: o.BoxUV, Pack: sceneexportbedrock.Pack})
	if err != nil {
		doc.Error = err.Error()
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	dir := filepath.Dir(o.Out)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var png bytes.Buffer
	if err := mediaexr.EncodePNG(&png, res.Texture); err != nil {
		return err
	}
	texName := stem + ".png"
	files := []outFile{{o.Out, res.Geometry}, {filepath.Join(dir, texName), png.Bytes()}}
	if res.Animation != nil {
		files = append(files, outFile{filepath.Join(dir, stem+".animation.json"), res.Animation})
	}
	if o.BBModel {
		files = append(files, outFile{filepath.Join(dir, stem+".bbmodel"), res.BBModel(stem, texName, png.Bytes())})
	}
	for i, f := range files {
		if err := mediaexr.WriteFile(f.path, f.data); err != nil {
			return err
		}
		if i > 0 {
			doc.Sidecars = append(doc.Sidecars, f.path)
		}
	}
	rep := res.Report
	doc.File, doc.Bytes, doc.Bedrock = o.Out, len(res.Geometry), &rep
	for _, c := range rep.Clips {
		doc.AnimationNames = append(doc.AnimationNames, c.Name)
	}
	doc.Animations = len(rep.Clips)
	if !o.AsJSON {
		fmt.Fprintf(a.Stdout, "%s (%d bytes): %s, %d bones, %d cubes (%d boxes, %d voxel cubes", o.Out, len(res.Geometry), rep.Identifier, rep.Bones, rep.Cubes, rep.BoxCubes, rep.VoxelCubes)
		if rep.Inflated > 0 {
			fmt.Fprintf(a.Stdout, ", %d inflated", rep.Inflated)
		}
		fmt.Fprint(a.Stdout, ")")
		if rep.PolyMeshes > 0 {
			fmt.Fprintf(a.Stdout, ", %d poly meshes of %d triangles", rep.PolyMeshes, rep.Polys)
		}
		fmt.Fprintf(a.Stdout, ", %dx%d texture\n", rep.Texture[0], rep.Texture[1])
		for _, c := range rep.Clips {
			loop := ""
			if c.Loop {
				loop = ", looping"
			}
			fmt.Fprintf(a.Stdout, "  %s: %gs, %d bones, %d keys%s\n", c.Name, c.Length, c.Bones, c.Keys, loop)
		}
		for _, p := range doc.Sidecars {
			fmt.Fprintf(a.Stdout, "  wrote %s\n", p)
		}
	}
	return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
}
