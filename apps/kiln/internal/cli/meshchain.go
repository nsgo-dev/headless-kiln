package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshchainCommand = &command{
	name:    "meshchain",
	summary: "Generate procedural interlocking hanging, catenary, anchor, shackle, and coiled iron chain GLBs",
	define:  mchnDefine,
}

type mchnResult struct {
	result
	author.MeshChainReport
}

func mchnDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshChainOptions()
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
			return usagef("meshchain takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshchain needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "hanging", "catenary", "anchor", "shackle", "coiled":
		default:
			return usagef("-style must be hanging, catenary, anchor, shackle, or coiled, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(linkSize) || math.IsInf(linkSize, 0) || linkSize <= 0 {
			return usagef("-link-size must be finite and > 0, got %v", linkSize)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return usagef("-thickness must be finite and > 0, got %v", thickness)
		}
		if thickness >= linkSize*0.22 {
			return usagef("-thickness (%g) must be < 0.22 * -link-size (%g)", thickness, linkSize)
		}
		if math.IsNaN(sag) || math.IsInf(sag, 0) || sag < 0 {
			return usagef("-sag must be finite and >= 0, got %v", sag)
		}

		opts := author.MeshChainOptions{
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

		rep, err := author.WriteMeshChainGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchnResult{
			result:          result{Version: jsonVersion, Command: "meshchain"},
			MeshChainReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, links=%d, materials=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.LinkCount, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
