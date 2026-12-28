package cmdw

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// WaterbodyCommand generates procedural game rivers, waterfalls and ponds with a baked foam/depth/speed/fade mask in the scenewaterbody.WaterMaskAttribute vertex attribute (not COLOR_0), TEXCOORD_1 flow vectors, optional riverbed/basin geometry and an optional top-down RG flowmap + B foam PNG texture.
var WaterbodyCommand = &clikit.Command{
	Name:    "waterbody",
	Summary: "Generate procedural game river, waterfall or pond mesh with flow and foam data",
	Define:  defineWaterbody,
}

type waterbodyResult struct {
	clikit.Result
	File       string                        `json:"file,omitempty"`
	Bytes      int                           `json:"bytes,omitempty"`
	Meshes     int                           `json:"meshes,omitempty"`
	Materials  int                           `json:"materials,omitempty"`
	FlowmapOut string                        `json:"flowmapOut,omitempty"`
	Stats      scenewaterbody.WaterbodyStats `json:"stats"`
}

func defineWaterbody(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		wbType     string
		pointsStr  string
		width      float64
		bankWidth  float64
		height     float64
		dropCurve  float64
		poolRadius float64
		depth      float64
		radius     float64
		roughness  float64
		subdiv     int
		withBed    bool
		flowmapOut string
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&wbType, "type", string(scenewaterbody.DefaultWaterbodyType),
		fmt.Sprintf("waterbody `type`: %s; kiln gen mesh waterfall is the full version of waterfall", strings.Join(scenewaterbody.WaterbodyTypes(), ", ")))
	fs.StringVar(&pointsStr, "points", "", "semicolon-separated 3D x,y,z or 2D x,z spline `points` for river (optional; defaults to a meandering river)")
	fs.Float64Var(&width, "width", scenewaterbody.DefaultWaterbodyWidth, "river or waterfall surface width in `metres` (> 0)")
	fs.Float64Var(&bankWidth, "bank-width", scenewaterbody.DefaultWaterbodyBankWidth, "river bank width per side in `metres` for -with-bed (>= 0)")
	fs.Float64Var(&height, "height", scenewaterbody.DefaultWaterbodyHeight, "waterfall drop height in `metres` (> 0)")
	fs.Float64Var(&dropCurve, "drop-curve", scenewaterbody.DefaultWaterbodyDropCurve, "waterfall forward plunge throw ratio `ratio` in (0, 4]")
	fs.Float64Var(&poolRadius, "pool-radius", 0, "waterfall splash pool radius in `metres` (0 auto-scales from width)")
	fs.Float64Var(&depth, "depth", scenewaterbody.DefaultWaterbodyDepth, "water channel, pool or pond depth in `metres` (> 0)")
	fs.Float64Var(&radius, "radius", scenewaterbody.DefaultWaterbodyRadius, "pond radius in `metres` (> 0)")
	fs.Float64Var(&roughness, "roughness", scenewaterbody.DefaultWaterbodyRoughness, "pond shoreline irregularity in `[0,1]`")
	fs.IntVar(&subdiv, "subdiv", scenewaterbody.DefaultWaterbodySubdiv,
		fmt.Sprintf("mesh subdivision resolution `N` (%d-%d)", scenewaterbody.MinWaterbodySubdiv, scenewaterbody.MaxWaterbodySubdiv))
	fs.BoolVar(&withBed, "with-bed", false, "include sunken riverbed/bank channel or shoreline basin mesh")
	fs.StringVar(&flowmapOut, "flowmap", "", "optional output top-down 2D RG flowmap + B foam `.png` texture")
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for shoreline noise and ripples")
	fs.StringVar(&out, "o", "", "output `.glb` file (required unless -flowmap is set), with the shader mask (R foam, G depth, B flow speed, A edge fade) in the "+scenewaterbody.WaterMaskAttribute+" VEC4 attribute instead of COLOR_0")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("waterbody takes no positional arguments, got %d", len(args))
		}
		if err := clikit.CheckValue("type", cmp.Or(wbType, string(scenewaterbody.DefaultWaterbodyType)), scenewaterbody.WaterbodyTypes()...); err != nil {
			return err
		}
		if out == "" && flowmapOut == "" {
			return clikit.Usagef("waterbody needs at least one output: -o <out.glb> or -flowmap <flowmap.png>")
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if flowmapOut != "" && !strings.EqualFold(filepath.Ext(flowmapOut), ".png") {
			return clikit.Usagef("-flowmap must end in .png, got %q", flowmapOut)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		var pts [][3]float64
		if strings.TrimSpace(pointsStr) != "" {
			var err error
			pts, err = scenewaterbody.ParseRoadPointsFlag(pointsStr)
			if err != nil {
				return clikit.Usagef("-points: %v", err)
			}
		}

		name := "waterbody"
		if out != "" {
			name = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		}

		opts := scenewaterbody.WaterbodyOptions{
			Name:        name,
			Type:        scenewaterbody.WaterbodyType(wbType),
			Points:      pts,
			Width:       width,
			BankWidth:   bankWidth,
			Height:      height,
			DropCurve:   dropCurve,
			PoolRadius:  poolRadius,
			Depth:       depth,
			Radius:      radius,
			Subdiv:      subdiv,
			WithBed:     withBed,
			WantFlowmap: flowmapOut != "",
			Seed:        seed,
		}
		if set["roughness"] {
			r := roughness
			opts.Roughness = &r
		}

		res, err := scenewaterbody.BuildWaterbody(opts)
		if err != nil {
			return err
		}

		doc := waterbodyResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "waterbody",
				Diagnostics: []diag.Diagnostic{},
			},
			File:       out,
			FlowmapOut: flowmapOut,
			Stats:      res.Stats,
		}

		if out != "" {
			glbBytes, report, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, glbBytes); err != nil {
				return err
			}
			doc.Bytes = len(glbBytes)
			doc.Meshes = report.Meshes
			doc.Materials = report.Materials
		}

		if flowmapOut != "" && res.FlowMap != nil {
			if err := os.MkdirAll(filepath.Dir(flowmapOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(flowmapOut, res.FlowMap); err != nil {
				return err
			}
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if out != "" {
				fmt.Fprintf(w, "generated %s waterbody (%d parts, %d verts, %d tris, mean foam %.2f) -> %s (%d bytes)\n",
					doc.Stats.Type, doc.Stats.Parts, doc.Stats.Vertices, doc.Stats.Triangles,
					doc.Stats.MeanFoam, out, doc.Bytes)
			}
			if flowmapOut != "" {
				fmt.Fprintf(w, "  flowmap (%dx%d) -> %s\n", doc.Stats.FlowmapSize, doc.Stats.FlowmapSize, flowmapOut)
			}
		})
	}
}
