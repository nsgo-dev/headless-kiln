package meshsu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsubmarineCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshsubmarine",
	Summary: "Generate procedural research, naval, nautilus, bathyscaphe, sci-fi, nuclear, WWII U-boat, and explorer submarine, and research submersible, bathysphere, and ROV GLBs, among them the 1960 Trieste bathyscaphe, a solo bubble sub, a steampunk sub and a mini-sub",
	Define:  msubDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"research-skids", "research"}, {"trieste", "trieste"}, {"rov", "rov"}, {"solo-bubble", "solo"}, {"steampunk", "steampunk"}, {"scifi-minisub", "scifi"}},
	Command: mbthCommand,
})

type msubResult struct {
	clikit.Result
	authormeshtelevision.MeshSubmarineReport
}

func msubDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshSubmarineOptions()
	var (
		outPath    string
		style      string
		length     float64
		lit        bool
		hullColor  string
		trimColor  string
		glassColor string
		asJSON     bool
		own        msubVariantFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "submarine `style`: research, naval, nautilus, bathyscaphe, scifi, one of the exterior hulls "+strings.Join(msbmhStyleNames, ", ")+" (nuclear attack sub, WWII U-boat and yellow bathyscaphe explorer), or one of the submersibles "+strings.Join(msbmsStyleNames, ", ")+" (deep-sea research submersible, 1930s bathysphere and ROV pod); kiln gen mesh divingbell is the full version of bathysphere")
	fs.Float64Var(&length, "length", defaults.Length, "overall hull `length` in meters (0 uses style default: 5.5 for research/scifi, 18 for naval/nautilus, 4 for bathyscaphe; with "+strings.Join(msbmsStyleNames, ", ")+", "+fmt.Sprintf("%.1f..%.1f, default %.1f", msbmsMinDepth, msbmsMaxDepth, msbmsDefaultDepth)+")")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate front floodlights and viewport glow")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "hull material `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim and hardware `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "viewport glass `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	own.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh submarine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh submarine needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		variant := msubVariantArgs{style: style, length: length, lit: lit, out: outPath, asJSON: asJSON, own: own}
		if _, ok := msbmhStyles[style]; ok {
			return msbmhRun(a, set, variant)
		}
		if _, ok := msbmsStyles[style]; ok {
			return msbmsRun(a, set, variant)
		}
		for _, name := range msubVariantOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, strings.Join(append(append([]string{}, msbmhStyleNames...), msbmsStyleNames...), ", "))
			}
		}
		switch style {
		case "research", "naval", "nautilus", "bathyscaphe", "scifi":
		default:
			return clikit.Usagef("-style must be research, naval, nautilus, bathyscaphe, scifi, %s, or %s, got %q", strings.Join(msbmhStyleNames, ", "), strings.Join(msbmsStyleNames, ", "), style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}

		opts := authormeshtelevision.MeshSubmarineOptions{
			Style:      style,
			Length:     length,
			Lit:        lit,
			HullColor:  hullColor,
			TrimColor:  trimColor,
			GlassColor: glassColor,
		}

		rep, err := authormeshtelevision.WriteMeshSubmarineGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msubResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshsubmarine"},
			MeshSubmarineReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%g, lit=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Lit, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
