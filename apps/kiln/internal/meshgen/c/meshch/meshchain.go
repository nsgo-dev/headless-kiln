package meshch

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshchainCommand = &clikit.Command{
	Name:    "meshchain",
	Summary: "Generate procedural interlocking hanging, catenary, anchor, shackle, and coiled iron chain GLBs",
	Define:  mchnDefine,
}

type mchnResult struct {
	clikit.Result
	authormeshchest.MeshChainReport
}

func mchnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchest.DefaultMeshChainOptions()
	var (
		outPath    string
		style      string
		length     float64
		linkSize   float64
		thickness  float64
		sag        float64
		mounts     bool
		chainColor string
		mountColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "chain `style`: hanging, catenary, anchor, shackle, or coiled")
	fs.Float64Var(&length, "length", defaults.Length, "total chain `length` or catenary span in meters (> 0)")
	fs.Float64Var(&linkSize, "link-size", defaults.LinkSize, "single link outer `length` in meters (> 0)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "wire/bar cross-section `radius` in meters (> 0)")
	fs.Float64Var(&sag, "sag", defaults.Sag, "catenary vertical `droop` in meters for catenary style (>= 0)")
	fs.BoolVar(&mounts, "mounts", defaults.Mounts, "add end anchor rings, wall mounting plates, or anchor shackles")
	fs.StringVar(&chainColor, "chain-color", defaults.ChainColor, "forged iron chain `color` in #RRGGBB hex")
	fs.StringVar(&mountColor, "mount-color", defaults.MountColor, "contrasting mount plate, stud, and cuff `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for natural link twist jitter")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chain takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chain needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "hanging", "catenary", "anchor", "shackle", "coiled":
		default:
			return clikit.Usagef("-style must be hanging, catenary, anchor, shackle, or coiled, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(linkSize) || math.IsInf(linkSize, 0) || linkSize <= 0 {
			return clikit.Usagef("-link-size must be finite and > 0, got %v", linkSize)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be finite and > 0, got %v", thickness)
		}
		if thickness >= linkSize*0.22 {
			return clikit.Usagef("-thickness (%g) must be < 0.22 * -link-size (%g)", thickness, linkSize)
		}
		if math.IsNaN(sag) || math.IsInf(sag, 0) || sag < 0 {
			return clikit.Usagef("-sag must be finite and >= 0, got %v", sag)
		}

		opts := authormeshchest.MeshChainOptions{
			Style:      style,
			Length:     length,
			LinkSize:   linkSize,
			Thickness:  thickness,
			Sag:        sag,
			Mounts:     mounts,
			ChainColor: chainColor,
			MountColor: mountColor,
			Seed:       seed,
		}

		rep, err := authormeshchest.WriteMeshChainGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchnResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshchain"},
			MeshChainReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, links=%d, materials=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.LinkCount, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
