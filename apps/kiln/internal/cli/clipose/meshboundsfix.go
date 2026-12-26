package clipose

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var MeshboundsfixCommand = &cliassemble2.Command{
	Name:    "meshboundsfix",
	Args:    "<input.glb>",
	Summary: "Audit and repair glTF POSITION and animation timestamp accessor min/max bounds with optional frustum-culling padding, or with -anim compute culling bounds that hold every animation clip and write them for glTF and game engines",
	Define:  mbfxDefine,
}

type MbfxResult struct {
	clicore.JSONResult
	authorbuild.MeshBoundsFixReport
	// Anim holds the animated culling bounds with -anim.
	Anim *authorbuild.AnimBoundsReport `json:"anim,omitempty"`
	// Sidecars are the engine files -engine wrote.
	Sidecars []string `json:"sidecars,omitempty"`
	// Notes are what an engine still needs done by hand.
	Notes []string `json:"notes,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func mbfxDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		pad       float64
		allAcc    bool
		checkOnly bool
		asJSON    bool
		animList  string
		fps       int
		engines   string
		outDir    string
		unity     clikit.UnityPackage
	)

	fs.StringVar(&outPath, "o", "", "output GLB `path` (required unless -check-only)")
	fs.Float64Var(&pad, "pad", 0, "symmetric world-space padding in `metres` (>= 0) added to POSITION bounds for frustum-culling safety; with -anim it pads the animated bounds instead and POSITION bounds stay exact")
	fs.BoolVar(&allAcc, "all", false, "recompute min/max for all numeric accessors, not only POSITION and animation input")
	fs.BoolVar(&checkOnly, "check-only", false, "audit bounds without writing an output file and fail if any bounds are missing or stale")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&animList, "anim", "", "sample `clips` (all, or comma-separated names) with skins and morph targets posed and write bounds holding every pose: per clip and combined on the glTF scene's extras.kiln_bounds in model space, per mesh node on its extras in node space")
	fs.IntVar(&fps, "fps", 30, "with -anim: samples per second `N` (1-240), besides every key time")
	fs.StringVar(&engines, "engine", "", "with -anim: comma-separated `engines` to write the bounds for: godot (<stem>.bounds.gd setting custom_aabb, named in the model's .import), unreal (<stem>.bounds.unreal.py setting the Skeletal Mesh bounds extensions) or unity (<stem>.bounds.unity.json and KilnAnimBounds.cs setting SkinnedMeshRenderer.localBounds)")
	fs.StringVar(&outDir, "out-dir", "", "with -engine: `directory` for the engine files (default the directory of -o); a Godot .import always sits beside the model")
	unity.Define(fs, "-engine unity: also pack the Unity sidecar and its editor script, in an Editor folder, into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<-o file name>)")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshboundsfix takes one input GLB file, got %d arguments", len(args))
		}
		if !checkOnly && strings.TrimSpace(outPath) == "" {
			return clicore.Usagef("-o is required unless -check-only is set")
		}
		if !checkOnly {
			if err := clikit.NeedGLB(outPath, "it repairs the accessors of a .glb file"); err != nil {
				return err
			}
		}
		if math.IsNaN(pad) || math.IsInf(pad, 0) || pad < 0 {
			return clicore.Usagef("-pad must be finite and >= 0, got %v", pad)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if animList == "" {
			for _, name := range []string{"fps", "engine", "out-dir", "unitypackage", "unity-root"} {
				if set[name] {
					return clicore.Usagef("-%s needs -anim", name)
				}
			}
		} else {
			return mbfxRunAnim(a, args[0], outPath, animList, fps, pad, allAcc, checkOnly, engines, outDir, &unity, asJSON)
		}

		opts := authorbuild.DefaultMeshBoundsFixOptions()
		opts.Pad = pad
		opts.AllAccessors = allAcc
		opts.CheckOnly = checkOnly

		rep, err := authorbuild.FixMeshBoundsGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := MbfxResult{
			JSONResult:          clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshboundsfix"},
			MeshBoundsFixReport: rep,
		}
		if !rep.Pass {
			doc.Error = fmt.Sprintf("bounds check failed: %d accessor(s) need repair (%d missing, %d stale, max drift %.6g)",
				rep.FixedCount, rep.MissingBefore, rep.StaleBefore, rep.MaxDrift)
		}

		if !asJSON {
			mbfxPrintReport(a, rep, checkOnly)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func mbfxPrintReport(a *cliassemble2.App, rep authorbuild.MeshBoundsFixReport, checkOnly bool) {
	status := "OK"
	if checkOnly {
		if rep.Pass {
			status = "PASS"
		} else {
			status = "FAIL"
		}
	}
	fmt.Fprintf(a.Stdout, "meshboundsfix: %s — %s (inspected=%d/%d, fixed=%d, missing=%d, stale=%d, pad=%.4g, maxDrift=%.6g)\n",
		status, rep.Input, rep.InspectedCount, rep.TotalAccessors, rep.FixedCount, rep.MissingBefore, rep.StaleBefore, rep.Pad, rep.MaxDrift)
	if rep.Output != "" {
		fmt.Fprintf(a.Stdout, "  wrote: %s\n", rep.Output)
	}
	if len(rep.Accessors) == 0 {
		return
	}

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  ACC\tROLE\tTYPE\tCOUNT\tSTATE\tDRIFT\tAFTER_MIN\tAFTER_MAX")
	for _, acc := range rep.Accessors {
		state := "ok"
		if acc.MissingBefore {
			state = "missing"
		} else if acc.StaleBefore {
			state = "stale"
		}
		if acc.Padded {
			state += "+pad"
		}
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%d\t%s\t%.6g\t%s\t%s\n",
			acc.Index, acc.Role, acc.Type, acc.Count, state, acc.MaxDrift,
			MbfxFmtVec(acc.AfterMin), MbfxFmtVec(acc.AfterMax))
	}
	_ = tw.Flush()
}

func MbfxFmtVec(vals []float64) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = fmt.Sprintf("%.4g", v)
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// mbfxRunAnim is meshboundsfix -anim: exact bind-pose accessor bounds, the animated bounds in glTF extras, and each -engine's files.
func mbfxRunAnim(a *cliassemble2.App, in, outPath, animList string, fps int, pad float64, allAcc, checkOnly bool, engineList, outDir string, unity *clikit.UnityPackage, asJSON bool) error {
	if checkOnly {
		return clicore.Usagef("-anim writes a model, so it does not take -check-only")
	}
	if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
		return clicore.Usagef("-o %q must end with .glb", outPath)
	}
	if fps < 1 || fps > 240 {
		return clicore.Usagef("-fps must be between 1 and 240, got %d", fps)
	}
	var clips []string
	if !strings.EqualFold(strings.TrimSpace(animList), "all") {
		clips = clicore.SplitClipList(animList)
		if len(clips) == 0 {
			return clicore.Usagef("-anim needs all or clip names")
		}
	}
	var engines []string
	for _, e := range clicore.SplitClipList(engineList) {
		e = strings.ToLower(e)
		if !slices.Contains(authorbuild.AnimBoundsEngines, e) {
			return clicore.Usagef("-engine %q: want %s", e, strings.Join(authorbuild.AnimBoundsEngines, ", "))
		}
		if !slices.Contains(engines, e) {
			engines = append(engines, e)
		}
	}
	if outDir != "" && len(engines) == 0 {
		return clicore.Usagef("-out-dir needs -engine")
	}
	if outDir == "" {
		outDir = filepath.Dir(outPath)
	}
	if err := unity.Check(slices.Contains(engines, "unity"), "-engine unity", "Assets/Kiln/"+strings.TrimSuffix(filepath.Base(outPath), filepath.Ext(outPath))); err != nil {
		return err
	}

	doc := MbfxResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshboundsfix"}}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	inBytes, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	opts := authorbuild.DefaultMeshBoundsFixOptions()
	opts.AllAccessors = allAcc
	glb, rep, err := authorbuild.FixMeshBoundsGLBBytes(inBytes, opts)
	if err != nil {
		return fail(err)
	}
	rep.Input = in
	doc.MeshBoundsFixReport = rep

	sc, ds, err := climesh.LoadMeshInput(in)
	doc.Diagnostics = append(doc.Diagnostics, ds...)
	if err != nil && sc == nil {
		return fail(err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	ab, err := authorbuild.ComputeAnimBounds(sc.Built, authorbuild.AnimBoundsOptions{Clips: clips, FPS: fps, Pad: pad})
	if err != nil {
		return fail(err)
	}
	doc.Anim = &ab
	if glb, err = authorbuild.WriteAnimBoundsGLB(glb, ab); err != nil {
		return fail(err)
	}
	if dir := filepath.Dir(outPath); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail(err)
		}
	}
	if err := mediaexr.WriteFile(outPath, glb); err != nil {
		return fail(err)
	}
	doc.Output = outPath

	files, err := authorbuild.AnimBoundsEngineFiles(ab, filepath.Base(outPath), engines)
	if err != nil {
		return fail(err)
	}
	if len(files) > 0 {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fail(err)
		}
	}
	var sources []unitypackage.Source
	for _, f := range files {
		p := filepath.Join(outDir, f.Name)
		if err := mediaexr.WriteFile(p, f.Data); err != nil {
			return fail(err)
		}
		doc.Sidecars = append(doc.Sidecars, p)
		switch {
		case strings.HasSuffix(f.Name, ".bounds.unity.json"):
			sources = append(sources, unitypackage.Source{File: p, Path: f.Name})
		case f.Name == authorbuild.AnimBoundsUnityScriptName:
			// The editor script keeps the Editor folder earlier packages put it in, since its guid derives from its path; its #if UNITY_EDITOR guard already keeps it out of player builds.
			sources = append(sources, unitypackage.Source{File: p, Path: "Editor/" + f.Name})
		}
		if strings.HasSuffix(f.Name, ".bounds.gd") {
			note, err := mbfxGodotImport(outPath, clibakemaps.GodotResPath(p))
			if err != nil {
				return fail(err)
			}
			doc.Sidecars = append(doc.Sidecars, outPath+".import")
			if note != "" {
				doc.Notes = append(doc.Notes, note)
			}
		}
	}

	if unity.File != "" {
		if err := unity.PackFiles(sources); err != nil {
			return fail(fmt.Errorf("meshboundsfix: %w", err))
		}
		doc.UnityPackage = unity.File
	}
	if !asJSON {
		mbfxPrintAnim(a, &doc)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// mbfxGodotImport names script as the import script in model's Godot .import, keeping the rest of it; when the .import already names another script, it is left alone and the returned note says so.
func mbfxGodotImport(model, script string) (string, error) {
	p := model + ".import"
	old, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	raw, err := animimport.EncodeGodotImport(old, animimport.ImportSettings{}, script)
	if err != nil {
		return "", fmt.Errorf("%s: %w", p, err)
	}
	if err := mediaexr.WriteFile(p, raw); err != nil {
		return "", err
	}
	if !strings.Contains(string(raw), fmt.Sprintf("import_script/path=%q", script)) {
		return fmt.Sprintf("godot: %s already names another import script, which Godot runs instead of %s; call that script's _post_import from it or merge them", p, script), nil
	}
	return "", nil
}

func mbfxPrintAnim(a *cliassemble2.App, doc *MbfxResult) {
	ab := doc.Anim
	fmt.Fprintf(a.Stdout, "meshboundsfix: wrote %s (%d clips @ %d fps, pad=%.4g, bind-pose POSITION bounds exact, %d fixed)\n", doc.Output, len(ab.Clips), ab.FPS, ab.Pad, doc.FixedCount)
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  CLIP\tSAMPLES\tMIN\tMAX\tPAST_BIND_NEG\tPAST_BIND_POS")
	fmt.Fprintf(tw, "  (bind)\t\t%s\t%s\t\t\n", MbfxFmtVec(ab.Bind.Min[:]), MbfxFmtVec(ab.Bind.Max[:]))
	for _, c := range ab.Clips {
		fmt.Fprintf(tw, "  %s\t%d\t%s\t%s\t%s\t%s\n", c.Name, c.Samples, MbfxFmtVec(c.Bounds.Min[:]), MbfxFmtVec(c.Bounds.Max[:]), MbfxFmtVec(c.Exceed.Neg[:]), MbfxFmtVec(c.Exceed.Pos[:]))
	}
	fmt.Fprintf(tw, "  (combined)\t\t%s\t%s\t%s\t%s\n", MbfxFmtVec(ab.Combined.Min[:]), MbfxFmtVec(ab.Combined.Max[:]), MbfxFmtVec(ab.Exceed.Neg[:]), MbfxFmtVec(ab.Exceed.Pos[:]))
	_ = tw.Flush()
	for _, p := range doc.Sidecars {
		fmt.Fprintf(a.Stdout, "  wrote: %s\n", p)
	}
	for _, n := range doc.Notes {
		fmt.Fprintf(a.Stdout, "  note: %s\n", n)
	}
	if doc.UnityPackage != "" {
		fmt.Fprintf(a.Stdout, "  wrote: %s\n", doc.UnityPackage)
	}
}
