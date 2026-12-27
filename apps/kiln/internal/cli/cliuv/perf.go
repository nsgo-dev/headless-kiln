package cliuv

import (
	"bytes"
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

var PerfCommand = &cliassemble2.Command{
	Name:    "perf",
	Args:    "<scene.yaml|asset.glb|chunks.json>",
	Summary: "Profile static scene or GLB performance metrics (triangles, draw calls, VRAM, bones, lights) against platform budgets, or a kiln partition level's streamed memory along a player path; for a folder of textures use kiln texaudit",
	Define:  definePerf,
}

type PerfResult struct {
	clicore.JSONResult
	File string `json:"file,omitempty"`
	*sceneperf.PerfReport
	Streaming *sceneperf.StreamBudgetReport `json:"streaming,omitempty"`
}

func definePerf(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		targetStr string
		maxTris   int
		maxDraws  int
		maxVRAMMB float64
		maxBones  int
		topN      int
		strict    bool
		out       string
		asJSON    bool
		stream    perfStreamFlags
	)
	fs.StringVar(&targetStr, "target", string(sceneperf.PerfTargetDesktop), "target platform `preset` of a whole scene's budget, all its instances at once: mobile, web, vr, console or desktop; kiln check -budget holds one asset to the per-asset budget of a platform")
	fs.IntVar(&maxTris, "max-tris", 0, "override maximum instanced triangle `count` (0 uses preset)")
	fs.IntVar(&maxDraws, "max-draws", 0, "override maximum draw call `count` (0 uses preset)")
	fs.Float64Var(&maxVRAMMB, "max-vram-mb", 0, "override maximum VRAM budget in `MB` (0 uses preset)")
	fs.IntVar(&maxBones, "max-bones", 0, "override maximum bone `count` per rig (0 uses preset)")
	fs.IntVar(&topN, "top", 5, "number of top offenders to list per category `N`")
	fs.BoolVar(&strict, "strict", false, "return a non-zero exit code when any budget is exceeded")
	fs.StringVar(&out, "o", "", "write the full JSON performance report to `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	stream.Define(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("perf takes one .scene.yaml, .glb or chunks.json file, got %d arguments", len(args))
		}
		target, err := sceneperf.ParsePerfTarget(targetStr)
		if err != nil {
			return clicore.Usagef("-target: %v", err)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if strings.EqualFold(filepath.Ext(args[0]), ".json") {
			for _, name := range []string{"max-tris", "max-draws", "max-bones"} {
				if set[name] {
					return clicore.Usagef("-%s applies to scenes and .glb files; a chunks.json report checks streamed memory against -max-vram-mb", name)
				}
			}
			if math.IsNaN(maxVRAMMB) || math.IsInf(maxVRAMMB, 0) || maxVRAMMB < 0 {
				return clicore.Usagef("-max-vram-mb must be >= 0, got %v", maxVRAMMB)
			}
			if topN < 1 {
				return clicore.Usagef("-top must be >= 1, got %d", topN)
			}
			return runPerfStream(a, args[0], target, maxVRAMMB, topN, strict, out, asJSON, stream)
		}
		for _, name := range perfStreamFlagNames {
			if set[name] {
				return clicore.Usagef("-%s applies to a kiln partition chunks.json", name)
			}
		}
		if maxTris < 0 {
			return clicore.Usagef("-max-tris must be >= 0, got %d", maxTris)
		}
		if maxDraws < 0 {
			return clicore.Usagef("-max-draws must be >= 0, got %d", maxDraws)
		}
		if math.IsNaN(maxVRAMMB) || math.IsInf(maxVRAMMB, 0) || maxVRAMMB < 0 {
			return clicore.Usagef("-max-vram-mb must be >= 0, got %v", maxVRAMMB)
		}
		if maxBones < 0 {
			return clicore.Usagef("-max-bones must be >= 0, got %d", maxBones)
		}
		if topN < 1 {
			return clicore.Usagef("-top must be >= 1, got %d", topN)
		}

		rep, err := sceneperf.ProfilePerf(args[0], sceneperf.PerfOptions{
			Target:       target,
			MaxTriangles: maxTris,
			MaxDrawCalls: maxDraws,
			MaxVRAMMB:    maxVRAMMB,
			MaxBones:     maxBones,
			TopN:         topN,
		})
		if err != nil {
			return err
		}

		if out != "" {
			var buf bytes.Buffer
			if err := clicore.WriteJSON(&buf, rep); err != nil {
				return err
			}
			if err := WriteBytesAtomic(out, buf.Bytes()); err != nil {
				return err
			}
		}

		doc := PerfResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "perf"},
			File:       out,
			PerfReport: &rep,
		}
		if strict && !rep.Passed {
			var failed []string
			for _, c := range rep.Checks {
				if c.Status == sceneperf.PerfStatusFail {
					failed = append(failed, c.Message)
				}
			}
			doc.Error = "performance budget exceeded: " + strings.Join(failed, "; ")
		}

		if !asJSON {
			printPerfReport(a, rep, out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func printPerfReport(a *cliassemble2.App, rep sceneperf.PerfReport, out string) {
	fmt.Fprintf(a.Stdout, "perf (%s, %s): %s\n", rep.Target, rep.InputKind, strings.ToUpper(string(rep.Status)))
	fmt.Fprintf(a.Stdout, "  geometry:  %d tris (%d unique), %d verts, %d draw calls (%d instanced)\n",
		rep.Geometry.TotalTriangles, rep.Geometry.UniqueTriangles, rep.Geometry.TotalVertices,
		rep.Geometry.DrawCalls, rep.Geometry.InstancedDrawCalls)
	fmt.Fprintf(a.Stdout, "  materials: %d unique, %d opaque / %d mask / %d blend (%.1f%%), %d double-sided, %d shader variants\n",
		rep.Materials.UniqueMaterials, rep.Materials.OpaquePrimitives, rep.Materials.MaskPrimitives,
		rep.Materials.BlendPrimitives, rep.Materials.BlendDrawCallPct, rep.Materials.DoubleSidedPrimitives,
		rep.Materials.ShaderVariants)
	fmt.Fprintf(a.Stdout, "  vram:      %.2f MB total (%.2f MB compressed) = %.2f MB tex RGBA8 (%.2f MB BC7/ASTC, %d textures) + %.2f MB geom\n",
		rep.VRAM.TotalMB, rep.VRAM.TotalCompressedMB, rep.VRAM.TextureRGBA8MB, rep.VRAM.TextureCompressedMB,
		rep.VRAM.TextureCount, rep.VRAM.GeometryMB)
	fmt.Fprintf(a.Stdout, "  rigging:   %d skinned meshes, %d max bones/rig, %d active bones\n",
		rep.Rigging.SkinnedMeshes, rep.Rigging.MaxBonesPerRig, rep.Rigging.TotalActiveBones)
	fmt.Fprintf(a.Stdout, "  lighting:  %d lights (%d dir, %d point, %d spot, %d area), %d shadow casters\n",
		rep.Lighting.TotalLights, rep.Lighting.DirectionalLights, rep.Lighting.PointLights,
		rep.Lighting.SpotLights, rep.Lighting.AreaLights, rep.Lighting.ShadowCastingLights)

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "\nMETRIC\tSTATUS\tVALUE\tBUDGET\tUTIL\tMESSAGE")
	for _, c := range rep.Checks {
		fmt.Fprintf(tw, "%s\t%s\t%.2f %s\t%.2f %s\t%.1f%%\t%s\n",
			c.Metric, strings.ToUpper(string(c.Status)), c.Value, c.Unit, c.Budget, c.Unit, c.UtilizationPct, c.Message)
	}
	_ = tw.Flush()

	if len(rep.TopOffenders.ByTriangles) > 0 {
		fmt.Fprintln(a.Stdout, "\nTop offenders (by triangles):")
		tw2 := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw2, "NAME\tINSTANCES\tTRIS\tDRAWS\tTEX(MB)\tGEOM(MB)")
		for _, o := range rep.TopOffenders.ByTriangles {
			fmt.Fprintf(tw2, "%s\t%d\t%d\t%d\t%.2f\t%.2f\n",
				o.Name, o.Instances, o.Triangles, o.DrawCalls, o.TextureVRAMMB, o.GeometryVRAMMB)
		}
		_ = tw2.Flush()
	}

	if len(rep.Recommendations) > 0 {
		fmt.Fprintln(a.Stdout, "\nRecommendations:")
		for _, r := range rep.Recommendations {
			fmt.Fprintf(a.Stdout, "  - %s\n", r)
		}
	}
	if out != "" {
		fmt.Fprintf(a.Stdout, "report: %s\n", out)
	}
}
