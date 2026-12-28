package cmdm

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var MasksplitCommand = &clikit.Command{
	Name:    "slopemat",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Split a GLB mesh's triangles into procedural slope and height PBR material slots using a biome preset",
	Define:  mskpDefine,
}

type mskpResult struct {
	clikit.Result
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	authornormal.MaskSplitReport
}

func mskpPresetList() string {
	presets := authornormal.ListMaskSplitPresets()
	names := make([]string, 0, len(presets))
	for _, p := range presets {
		names = append(names, string(p))
	}
	return strings.Join(names, ", ")
}

func mskpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr     string
		steepAngle    float64
		lowPct        float64
		highPct       float64
		overhangAngle float64
		out           string
		asJSON        bool
	)

	fs.StringVar(&presetStr, "preset", string(authornormal.DefaultMaskSplitPreset),
		fmt.Sprintf("biome PBR material `preset` (%s)", mskpPresetList()))
	fs.Float64Var(&steepAngle, "steep-angle", authornormal.DefaultMaskSplitSteepAngleDeg,
		"slope threshold in `degrees` from vertical up Y+ above which faces get cliff/rock material (0-180)")
	fs.Float64Var(&lowPct, "low-pct", authornormal.DefaultMaskSplitLowHeightPct,
		"normalized elevation `ratio` in [0, 1] below which gentle faces get low/waterline material")
	fs.Float64Var(&highPct, "high-pct", authornormal.DefaultMaskSplitHighHeightPct,
		"normalized elevation `ratio` in [0, 1] above which gentle faces get high/peak material")
	fs.Float64Var(&overhangAngle, "overhang-angle", authornormal.DefaultMaskSplitOverhangAngleDeg,
		"angle threshold in `degrees` from vertical up Y+ above which underside faces get overhang material (0-180)")
	fs.StringVar(&out, "o", "",
		"output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("slopemat takes one input .glb file, got %d arguments", len(args))
		}
		if out == "" {
			return clikit.Usagef("slopemat needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		preset, err := authornormal.ParseMaskSplitPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if math.IsNaN(steepAngle) || math.IsInf(steepAngle, 0) || steepAngle < 0 || steepAngle > 180 {
			return clikit.Usagef("-steep-angle must be in [0, 180], got %v", steepAngle)
		}
		if math.IsNaN(overhangAngle) || math.IsInf(overhangAngle, 0) || overhangAngle < 0 || overhangAngle > 180 {
			return clikit.Usagef("-overhang-angle must be in [0, 180], got %v", overhangAngle)
		}
		if overhangAngle < steepAngle {
			return clikit.Usagef("-overhang-angle (%v) must be >= -steep-angle (%v)", overhangAngle, steepAngle)
		}
		if math.IsNaN(lowPct) || math.IsInf(lowPct, 0) || lowPct < 0 || lowPct > 1 {
			return clikit.Usagef("-low-pct must be in [0, 1], got %v", lowPct)
		}
		if math.IsNaN(highPct) || math.IsInf(highPct, 0) || highPct < 0 || highPct > 1 {
			return clikit.Usagef("-high-pct must be in [0, 1], got %v", highPct)
		}
		if lowPct > highPct {
			return clikit.Usagef("-low-pct (%v) must be <= -high-pct (%v)", lowPct, highPct)
		}

		inPath := args[0]
		rep, err := authornormal.MaskSplitGLB(inPath, out, authornormal.MaskSplitOptions{
			Preset:           preset,
			SteepAngleDeg:    steepAngle,
			LowHeightPct:     lowPct,
			HighHeightPct:    highPct,
			OverhangAngleDeg: overhangAngle,
		})
		if err != nil {
			return err
		}

		info, err := os.Stat(out)
		var outBytes int
		if err == nil {
			outBytes = int(info.Size())
		}

		doc := mskpResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "slopemat",
				Diagnostics: append([]diag.Diagnostic{}, rep.Warnings...),
			},
			File:            out,
			Bytes:           outBytes,
			MaskSplitReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "slopemat preset=%s %d tris -> %d materials -> %s (%d bytes)\n",
				rep.Preset, rep.TotalTriangles, rep.MaterialCount, out, outBytes)
			for _, bk := range rep.Buckets {
				fmt.Fprintf(w, "  %-22s %6d tris (%.2f%%)\n", bk.Material, bk.Triangles, bk.Percent)
			}
		})
	}
}
