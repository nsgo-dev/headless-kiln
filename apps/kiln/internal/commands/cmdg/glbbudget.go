package cmdg

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
)

var GlbbudgetCommand = &clikit.Command{
	Name:    "glbbudget",
	Args:    "<input.glb>",
	Summary: "Audit GLB file size, VRAM, draw calls and rigging against game platform budgets",
	Define:  glbbDefine,
}

type glbbResult struct {
	clikit.Result
	*authorglb.GLBBudgetReport
}

func glbbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		profileStr   string
		maxTris      int
		maxDrawCalls int
		maxMaterials int
		maxBones     int
		maxInfl      int
		maxTexDim    int
		maxFileMB    float64
		maxVRAMMB    float64
		strict       bool
		asJSON       bool
	)
	fs.StringVar(&profileStr, "profile", string(authorglb.GLBBudgetProfileWeb), "target platform budget `profile`: "+scenepreflight.PlatformProfileNames())
	fs.IntVar(&maxTris, "max-tris", 0, "override maximum triangle `count` (0 uses profile)")
	fs.IntVar(&maxDrawCalls, "max-draw-calls", 0, "override maximum draw call `count` (0 uses profile)")
	fs.IntVar(&maxMaterials, "max-materials", 0, "override maximum material `count` (0 uses profile)")
	fs.IntVar(&maxBones, "max-bones", 0, "override maximum skin joint `count` (0 uses profile)")
	fs.IntVar(&maxInfl, "max-influences", 0, "override maximum bone influences per vertex `count` (0 uses profile)")
	fs.IntVar(&maxTexDim, "max-tex-dim", 0, "override maximum texture dimension in `pixels` (0 uses profile)")
	fs.Float64Var(&maxFileMB, "max-file-mb", 0, "override maximum GLB file size in `MB` (0 uses profile)")
	fs.Float64Var(&maxVRAMMB, "max-vram-mb", 0, "override maximum total VRAM budget in `MB` (0 uses profile)")
	fs.BoolVar(&strict, "strict", false, "return a non-zero exit code when any budget limit is exceeded")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("glbbudget takes one .glb file, got %d arguments", len(args))
		}
		profile, err := authorglb.ParseGLBBudgetProfile(profileStr)
		if err != nil {
			return clikit.Usagef("-profile: %v", err)
		}
		if maxTris < 0 {
			return clikit.Usagef("-max-tris must be >= 0, got %d", maxTris)
		}
		if maxDrawCalls < 0 {
			return clikit.Usagef("-max-draw-calls must be >= 0, got %d", maxDrawCalls)
		}
		if maxMaterials < 0 {
			return clikit.Usagef("-max-materials must be >= 0, got %d", maxMaterials)
		}
		if maxBones < 0 {
			return clikit.Usagef("-max-bones must be >= 0, got %d", maxBones)
		}
		if maxInfl < 0 {
			return clikit.Usagef("-max-influences must be >= 0, got %d", maxInfl)
		}
		if maxTexDim < 0 {
			return clikit.Usagef("-max-tex-dim must be >= 0, got %d", maxTexDim)
		}
		if math.IsNaN(maxFileMB) || math.IsInf(maxFileMB, 0) || maxFileMB < 0 {
			return clikit.Usagef("-max-file-mb must be >= 0, got %v", maxFileMB)
		}
		if math.IsNaN(maxVRAMMB) || math.IsInf(maxVRAMMB, 0) || maxVRAMMB < 0 {
			return clikit.Usagef("-max-vram-mb must be >= 0, got %v", maxVRAMMB)
		}

		rep, err := authorglb.AuditGLBBudget(args[0], authorglb.GLBBudgetOptions{
			Profile:       profile,
			MaxTriangles:  maxTris,
			MaxDrawCalls:  maxDrawCalls,
			MaxMaterials:  maxMaterials,
			MaxBones:      maxBones,
			MaxInfluences: maxInfl,
			MaxTexDim:     maxTexDim,
			MaxFileMB:     maxFileMB,
			MaxVRAMMB:     maxVRAMMB,
		})
		if err != nil {
			return err
		}

		doc := glbbResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "glbbudget"},
			GLBBudgetReport: &rep,
		}
		if strict && !rep.Pass {
			msgs := make([]string, 0, len(rep.Violations))
			for _, v := range rep.Violations {
				msgs = append(msgs, v.Message)
			}
			doc.Error = "budget exceeded: " + strings.Join(msgs, "; ")
		}

		if !asJSON {
			glbbPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func glbbPrintReport(a *clikit.IO, rep authorglb.GLBBudgetReport) {
	const mib = 1024.0 * 1024.0
	verdict := "PASS"
	if !rep.Pass {
		verdict = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "glbbudget (%s): %s — %s\n", rep.Profile, verdict, rep.Input)
	fmt.Fprintf(a.Stdout, "  file:      %.2f MB (%d bytes = %d JSON + %d BIN)\n",
		float64(rep.FileBytes)/mib, rep.FileBytes, rep.JSONChunkBytes, rep.BinChunkBytes)
	fmt.Fprintf(a.Stdout, "  vram:      %.2f MB total = %.2f MB geometry + %.2f MB textures (mipmapped RGBA8)\n",
		float64(rep.TotalVRAMBytes)/mib, float64(rep.GeometryVRAMBytes)/mib, float64(rep.TextureVRAMBytes)/mib)
	fmt.Fprintf(a.Stdout, "  geometry:  %d tris, %d verts, %d draw calls, %d meshes, %d morph targets\n",
		rep.Triangles, rep.Vertices, rep.DrawCalls, rep.Meshes, rep.MorphTargets)
	if rep.MorphTargetBytes > 0 {
		fmt.Fprintf(a.Stdout, "  morphs:    %d bytes of deltas, %d after kiln shape compress\n", rep.MorphTargetBytes, rep.MorphCompressedBytes)
	}
	fmt.Fprintf(a.Stdout, "  assets:    %d materials, %d textures (max dim %dpx), %d skins (max %d joints, %d influences), %d animations\n",
		rep.Materials, rep.Textures, rep.MaxTextureDim, rep.Skins, rep.MaxSkinJoints, rep.MaxInfluences, rep.Animations)

	if len(rep.Violations) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "\nMETRIC\tACTUAL\tLIMIT\tMESSAGE")
		for _, v := range rep.Violations {
			fmt.Fprintf(tw, "%s\t%d\t%d\t%s\n", v.Metric, v.Actual, v.Limit, v.Message)
		}
		_ = tw.Flush()
	}
}
