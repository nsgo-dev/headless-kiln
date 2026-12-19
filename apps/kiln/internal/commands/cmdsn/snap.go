package cmdsn

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var SnapCommand = &clikit.Command{
	Name:    "snap",
	Args:    "<a.glb> <b.glb> [c.glb ...]",
	Summary: "Snap two or more GLB assets together with exact bounding-box contact along +Y (stack), +X/+Z (row), grid, or radial circle",
	Define:  mstkDefineSnap,
}

type mstkSnapResult struct {
	clikit.Result
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	authormeshtelevision.StackReport
}

func mstkDefineSnap(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		layoutStr string
		alignStr  string
		gap       float64
		cols      int
		radius    float64
		ground    bool
		centerXZ  bool
		out       string
		asJSON    bool
	)

	fs.StringVar(&layoutStr, "layout", string(authormeshtelevision.StackLayoutStackY), "arrangement `layout`: stack-y (+Y vertical stack), row-x (+X lineup), row-z (+Z lineup), grid (XZ catalog sheet), or circle (radial ring)")
	fs.StringVar(&alignStr, "align", string(authormeshtelevision.StackAlignCenter), "cross-axis `alignment`: center, min, or max")
	fs.Float64Var(&gap, "gap", 0, "spacing in `metres` between consecutive bounding boxes (>= 0)")
	fs.IntVar(&cols, "cols", 0, "grid `columns` for -layout grid (0 = auto ceil(sqrt(N)))")
	fs.Float64Var(&radius, "radius", 0, "ring `radius` in metres for -layout circle (0 = auto from item width and count)")
	fs.BoolVar(&ground, "ground", true, "keep the final combined scene grounded at minY = 0")
	fs.BoolVar(&centerXZ, "center-xz", true, "center the final combined scene XZ around the origin")
	fs.StringVar(&out, "o", "", "output combined GLB `file` (required, must end with .glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 2 {
			return clikit.Usagef("snap requires at least 2 input GLB files, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("snap requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}

		layout, err := authormeshtelevision.ParseStackLayout(layoutStr)
		if err != nil {
			return clikit.Usagef("-layout: %v", err)
		}
		align, err := authormeshtelevision.ParseStackAlign(alignStr)
		if err != nil {
			return clikit.Usagef("-align: %v", err)
		}
		if math.IsNaN(gap) || math.IsInf(gap, 0) || gap < 0 {
			return clikit.Usagef("-gap must be finite and >= 0, got %v", gap)
		}
		if cols < 0 {
			return clikit.Usagef("-cols must be >= 0, got %d", cols)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clikit.Usagef("-radius must be finite and >= 0, got %v", radius)
		}

		opts := authormeshtelevision.StackOptions{
			Layout:   layout,
			Align:    align,
			Gap:      gap,
			Cols:     cols,
			Radius:   radius,
			Ground:   ground,
			CenterXZ: centerXZ,
		}

		rep, err := authormeshtelevision.StackGLBs(args, out, opts)
		if err != nil {
			return err
		}

		var sizeBytes int
		if st, statErr := os.Stat(out); statErr == nil {
			sizeBytes = int(st.Size())
		}

		doc := mstkSnapResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "snap"},
			File:        out,
			Bytes:       sizeBytes,
			StackReport: rep,
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (count=%d layout=%s, verts=%d tris=%d mats=%d, bounds=[%.3f %.3f %.3f]..[%.3f %.3f %.3f], %d bytes)\n",
				out,
				rep.Count, rep.Layout,
				rep.TotalVertices, rep.TotalTriangles, rep.TotalMaterials,
				rep.BoundsMin[0], rep.BoundsMin[1], rep.BoundsMin[2],
				rep.BoundsMax[0], rep.BoundsMax[1], rep.BoundsMax[2],
				sizeBytes,
			)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
