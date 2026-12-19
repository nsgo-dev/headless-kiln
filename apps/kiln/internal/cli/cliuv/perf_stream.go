package cliuv

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

// perfStreamFlags are the kiln perf flags of a kiln partition chunks.json.
type perfStreamFlags struct {
	radius     float64
	path       string
	navmesh    string
	from, to   string
	step       float64
	resolution string
	fov        float64
	eyeHeight  float64
	format     string
}

var perfStreamFlagNames = []string{"radius", "path", "navmesh", "from", "to", "step", "resolution", "fov", "eye-height", "format"}

func (f *perfStreamFlags) Define(fs *flag.FlagSet) {
	fs.Float64Var(&f.radius, "radius", 0, "chunks.json: load `radius`; a chunk is resident while its bounds are this close to the player, in XZ for 2d partitions (0 uses the chunk size)")
	fs.StringVar(&f.path, "path", "", "chunks.json: player path JSON `file`, an array of [x,y,z] points or an object with points or waypoints (default: each chunk's floor centre)")
	fs.StringVar(&f.navmesh, "navmesh", "", "chunks.json: kiln navmesh -o JSON `file` to walk the shortest path on from -from to -to")
	fs.StringVar(&f.from, "from", "", "chunks.json: navmesh path start `x,y,z`")
	fs.StringVar(&f.to, "to", "", "chunks.json: navmesh path end `x,y,z`")
	fs.Float64Var(&f.step, "step", 0, "chunks.json: `distance` between samples along the path (0 is a quarter of the chunk size)")
	fs.StringVar(&f.resolution, "resolution", fmt.Sprintf("%dx%d", sceneperf.DefaultStreamWidth, sceneperf.DefaultStreamHeight), "chunks.json: screen `WxH` the required mips are computed for")
	fs.Float64Var(&f.fov, "fov", sceneperf.DefaultStreamFOVDeg, "chunks.json: vertical field of view in `degrees`")
	fs.Float64Var(&f.eyeHeight, "eye-height", sceneperf.DefaultStreamEyeHeight, "chunks.json: camera `height` above each path point")
	fs.StringVar(&f.format, "format", "", "chunks.json: GPU texture `format` bc7, bc1, astc4, astc6 or rgba8 (default astc4 for mobile and vr, bc7 otherwise)")
}

func runPerfStream(a *cliassemble2.App, manifestPath string, target sceneperf.PerfTarget, maxVRAMMB float64, topN int, strict bool, out string, asJSON bool, f perfStreamFlags) error {
	if math.IsNaN(f.radius) || math.IsInf(f.radius, 0) || f.radius < 0 {
		return clicore.Usagef("-radius must be >= 0, got %v", f.radius)
	}
	if math.IsNaN(f.step) || math.IsInf(f.step, 0) || f.step < 0 {
		return clicore.Usagef("-step must be >= 0, got %v", f.step)
	}
	if math.IsNaN(f.fov) || f.fov <= 0 || f.fov >= 180 {
		return clicore.Usagef("-fov must be in (0, 180), got %v", f.fov)
	}
	if math.IsNaN(f.eyeHeight) || math.IsInf(f.eyeHeight, 0) || f.eyeHeight < 0 {
		return clicore.Usagef("-eye-height must be >= 0, got %v", f.eyeHeight)
	}
	w, h, err := parseWxH(f.resolution)
	if err != nil || w < 1 || h < 1 {
		return clicore.Usagef("-resolution: want WxH such as 1920x1080, got %q", f.resolution)
	}
	var format mediatexpack.TextureFormat
	if f.format != "" {
		if format, err = mediatexpack.ParseTextureFormat(f.format); err != nil {
			return clicore.Usagef("-format: %v", err)
		}
	}
	if f.path != "" && f.navmesh != "" {
		return clicore.Usagef("-path and -navmesh are alternatives; give one")
	}
	if (f.navmesh != "") != (f.from != "" && f.to != "") || (f.navmesh == "" && (f.from != "" || f.to != "")) {
		return clicore.Usagef("-navmesh needs both -from and -to, and they need -navmesh")
	}

	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var manifest sceneperf.PartitionManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("%s: not a kiln partition chunks.json: %w", manifestPath, err)
	}
	if len(manifest.Chunks) == 0 {
		return fmt.Errorf("%s: the manifest lists no chunks", manifestPath)
	}
	radius := f.radius
	if radius == 0 {
		radius = manifest.ChunkSize
	}
	step := f.step
	if step == 0 {
		step = manifest.ChunkSize / 4
	}

	var positions []scenecore2.Vec
	switch {
	case f.path != "":
		pts, err := readPerfPath(f.path)
		if err != nil {
			return err
		}
		positions = sceneperf.SamplePolyline(pts, step)
	case f.navmesh != "":
		from, err := clispatial.ParseVec3CSV(f.from)
		if err != nil {
			return clicore.Usagef("-from: %v", err)
		}
		to, err := clispatial.ParseVec3CSV(f.to)
		if err != nil {
			return clicore.Usagef("-to: %v", err)
		}
		navRaw, err := os.ReadFile(f.navmesh)
		if err != nil {
			return err
		}
		var nm scenescatter.NavMeshData
		if err := json.Unmarshal(navRaw, &nm); err != nil {
			return fmt.Errorf("%s: not a kiln navmesh JSON: %w", f.navmesh, err)
		}
		p := nm.FindPath(from, to)
		if !p.Found {
			return fmt.Errorf("%s: no navmesh path from %s to %s", f.navmesh, f.from, f.to)
		}
		pts := make([]scenecore2.Vec, len(p.Waypoints))
		for i, wp := range p.Waypoints {
			pts[i] = scenecore2.Vec(wp)
		}
		positions = sceneperf.SamplePolyline(pts, step)
	}

	dir := filepath.Dir(manifestPath)
	chunks := make([]sceneperf.PartitionChunk, 0, len(manifest.Chunks))
	var ds []diag.Diagnostic
	for _, info := range manifest.Chunks {
		sc, cds, err := climesh.LoadMeshInput(filepath.Join(dir, info.File))
		if err != nil {
			return fmt.Errorf("chunk %s: %w", info.ID, err)
		}
		ds = append(ds, cds...)
		if diag.HasErrors(cds) || sc == nil || sc.Built == nil {
			doc := PerfResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "perf", Diagnostics: ds}}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		chunks = append(chunks, sceneperf.PartitionChunk{Info: info, Built: sc.Built})
	}

	rep, err := sceneperf.StreamBudget(chunks, sceneperf.StreamBudgetOptions{
		Mode:      sceneperf.PartitionMode(manifest.Mode),
		Radius:    radius,
		Positions: positions,
		EyeHeight: f.eyeHeight,
		Width:     w,
		Height:    h,
		FOVDeg:    f.fov,
		Format:    format,
		Target:    target,
		MaxVRAMMB: maxVRAMMB,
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
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "perf", Diagnostics: ds},
		File:       out,
		Streaming:  &rep,
	}
	if strict && !rep.Passed {
		doc.Error = fmt.Sprintf("streaming budget exceeded at %d of %d position(s): %s", rep.OverBudget, len(rep.Samples), rep.Check.Message)
	}
	if !asJSON {
		printPerfStream(a, rep, topN, out)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// readPerfPath reads a player path: an array of [x,y,z] points, or an object with a points or waypoints array (a kiln navmesh path).
func readPerfPath(path string) ([]scenecore2.Vec, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pts []scenecore2.Vec
	if err := json.Unmarshal(raw, &pts); err != nil {
		var obj struct {
			Points    []scenecore2.Vec `json:"points"`
			Waypoints []scenecore2.Vec `json:"waypoints"`
		}
		if json.Unmarshal(raw, &obj) != nil {
			return nil, fmt.Errorf("%s: want an array of [x,y,z] points or an object with points or waypoints: %w", path, err)
		}
		pts = obj.Points
		if len(pts) == 0 {
			pts = obj.Waypoints
		}
	}
	if len(pts) == 0 {
		return nil, errors.New(path + ": the path has no points")
	}
	for _, p := range pts {
		for _, v := range p {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%s: point %v is not finite", path, p)
			}
		}
	}
	return pts, nil
}

func printPerfStream(a *cliassemble2.App, rep sceneperf.StreamBudgetReport, topN int, out string) {
	worst := rep.Samples[rep.Worst]
	fmt.Fprintf(a.Stdout, "perf streaming (%s, %s, radius %.4g, %dx%d, fov %.4g): %s\n",
		rep.Target, rep.Format, rep.Radius, rep.Resolution[0], rep.Resolution[1], rep.FOVDeg, strings.ToUpper(string(rep.Status)))
	fmt.Fprintf(a.Stdout, "  level: %d chunks, %d unique meshes, %d unique textures, %.2f MB all resident at full resolution\n",
		rep.Chunks, rep.UniqueMeshes, rep.UniqueTextures, rep.LevelFullMB)
	fmt.Fprintf(a.Stdout, "  worst: sample %d at %s, %d chunks, %.2f MB streamed (%.2f MB full resolution), budget %.4g MB (%.1f%%)\n",
		worst.Index, fmtPerfVec(worst.Position), len(worst.Chunks), worst.StreamedMB, worst.FullMB, rep.BudgetMB, rep.Check.UtilizationPct)
	fmt.Fprintf(a.Stdout, "  over budget: %d of %d positions\n", rep.OverBudget, len(rep.Samples))

	// The heaviest positions first, ties in path order.
	order := make([]int, len(rep.Samples))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return rep.Samples[order[i]].StreamedMB > rep.Samples[order[j]].StreamedMB })
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "\nSAMPLE\tPOSITION\tCHUNKS\tTRIS\tMESH(MB)\tTEX FULL(MB)\tTEX STREAMED(MB)\tSTREAMED(MB)\tOVER")
	for _, i := range order[:min(topN, len(order))] {
		s := rep.Samples[i]
		over := ""
		if s.OverBudget {
			over = "yes"
		}
		fmt.Fprintf(tw, "%d\t%s\t%d\t%d\t%.2f\t%.2f\t%.2f\t%.2f\t%s\n", s.Index, fmtPerfVec(s.Position), len(s.Chunks), s.Triangles,
			float64(s.MeshBytes)/(1<<20), float64(s.TextureFullBytes)/(1<<20), float64(s.TextureStreamedBytes)/(1<<20), s.StreamedMB, over)
	}
	_ = tw.Flush()

	if len(rep.WorstTextures) > 0 {
		fmt.Fprintf(a.Stdout, "\nTextures at sample %d:\n", worst.Index)
		tw = tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "TEXTURE\tSIZE\tMIP\tCHUNKS\tFULL(MB)\tSTREAMED(MB)")
		for _, t := range rep.WorstTextures[:min(topN, len(rep.WorstTextures))] {
			fmt.Fprintf(tw, "%s\t%dx%d\t%d (%dx%d)\t%d\t%.2f\t%.2f\n", t.Name, t.Width, t.Height, t.Mip, t.MipWidth, t.MipHeight, t.Chunks,
				float64(t.FullBytes)/(1<<20), float64(t.StreamedBytes)/(1<<20))
		}
		_ = tw.Flush()
	}
	for _, n := range rep.Notes {
		fmt.Fprintf(a.Stdout, "note: %s\n", n)
	}
	if out != "" {
		fmt.Fprintf(a.Stdout, "report: %s\n", out)
	}
}

func fmtPerfVec(v scenecore2.Vec) string {
	return fmt.Sprintf("[%.4g, %.4g, %.4g]", v[0], v[1], v[2])
}
