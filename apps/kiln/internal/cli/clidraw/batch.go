package clidraw

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"go.yaml.in/yaml/v3"
)

var BatchCommand = &cliassemble2.Command{
	Name:    "batch",
	Args:    "<jobs.yaml>",
	Summary: "Run a YAML queue of render jobs (multiple cameras, viewpoints, shading modes, lighting overrides or poses), reusing loaded scenes across jobs, and build jobs that build sculpt, assembly or CAD variants over params and seeds side by side and list them in a manifest",
	Define:  defineBatch,
}

type batchManifest = authoruv.BatchManifest

type batchJob = authoruv.BatchJob

type BatchResult struct {
	clicore.JSONResult
	Manifest string `json:"manifest"`
	// BuildManifest is the file listing the build jobs' outputs, when the batch has any.
	BuildManifest string `json:"buildManifest,omitempty"`
	// deviceDoc is the device the run's jobs render on, which the first job that opened a session chose.
	clicore.DeviceDoc
	GOARCH string           `json:"goarch"`
	Jobs   []batchJobResult `json:"jobs"`
	MS     int64            `json:"ms"`
}

type batchJobResult struct {
	AdaptiveError   float64 `json:"adaptiveError,omitempty"`
	GPUReadbacks    int     `json:"gpuReadbacks,omitempty"`
	GPULightSamples uint64  `json:"gpuLightSamples,omitempty"`
	SamplesTraced   uint64  `json:"samplesTraced,omitempty"`

	Name  string `json:"name"`
	Scene string `json:"scene,omitempty"`
	// Build, Variant, Params, Seed and SHA256 describe a build job's output: the file built, the variant's name, the params and seed it was built with, and the output's content hash.
	Build   string             `json:"build,omitempty"`
	Variant string             `json:"variant,omitempty"`
	Params  map[string]float64 `json:"params,omitempty"`
	Seed    *int64             `json:"seed,omitempty"`
	SHA256  string             `json:"sha256,omitempty"`
	// File is the picture or model written, empty for a render job whose passes, in Passes, are all it writes.
	File        string            `json:"file,omitempty"`
	Width       int               `json:"width,omitempty"`
	Height      int               `json:"height,omitempty"`
	PixelSHA256 string            `json:"pixelSha256,omitempty"`
	Passes      map[string]string `json:"passes,omitempty"`
	// DepthRange is the [near, far] view depths of a depth picture, fitted to the view.
	DepthRange []float32 `json:"depthRange,omitempty"`
	clicore.DeviceDoc
	MS    int64  `json:"ms"`
	Error string `json:"error,omitempty"`
	// ds are the job's findings, which batch reports in its diagnostics with the job's name.
	ds []diag.Diagnostic
	// passOrder is the order of Passes the job gives.
	passOrder []string
	// jobName is a build job's name, which its variants' names extend.
	jobName string
}

func defineBatch(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		asJSON  bool
		contErr bool
		device  string
		workers int
	)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.BoolVar(&contErr, "continue", false, "continue running remaining jobs after a job fails")
	fs.IntVar(&workers, "workers", 0, fmt.Sprintf("build `N` variants of consecutive build jobs side by side (0: min(GOMAXPROCS, %d)); outputs and the manifest are the same for any N", MaxRenderReplicas))
	clicore.AddAssetDeviceFlag(fs, &device)
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("batch takes one YAML job manifest file, got %d arguments", len(args))
		}
		device, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		// Every job renders on the device the first job's session chose; a later job that would render elsewhere fails.
		runDevice := &clicore.Common{Device: device}
		manifestPath := args[0]
		raw, err := os.ReadFile(manifestPath)
		if err != nil {
			return err
		}
		if workers < 0 {
			return clicore.Usagef("-workers must be non-negative, got %d", workers)
		}
		man, jobKeys, err := ParseBatchManifest(raw)
		if err != nil {
			return fmt.Errorf("parse %s: %w", manifestPath, err)
		}
		if len(man.Jobs) == 0 {
			return clicore.Usagef("%s defines no jobs", manifestPath)
		}

		manifestDir := filepath.Dir(manifestPath)
		resolvePath := func(p string) string {
			p = strings.TrimSpace(p)
			if p == "" || filepath.IsAbs(p) {
				return p
			}
			cand := filepath.Join(manifestDir, p)
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
			return p
		}

		type cacheKey struct {
			scenePath string
			animPath  string
			fps       int
		}
		cache := make(map[cacheKey]*climesh.RenderInputs)
		loadCached := func(scenePath, animPath string, fps int) (*climesh.RenderInputs, error) {
			k := cacheKey{scenePath: scenePath, animPath: animPath, fps: fps}
			if cached, ok := cache[k]; ok {
				return cached, nil
			}
			cLoad := &clicore.Common{
				Size: clicore.Size{W: 960, H: 540},
				Ss:   1,
				Anim: animPath,
				Fps:  fps,
			}
			in, err := cliassemble2.LoadRenderInputs(scenePath, cLoad)
			if err != nil {
				return nil, err
			}
			cache[k] = in
			return in, nil
		}

		doc := BatchResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "batch"},
			Manifest:   manifestPath,
			GOARCH:     runtime.GOARCH,
			Jobs:       make([]batchJobResult, 0, len(man.Jobs)),
		}
		startAll := time.Now()
		anyFailed := false

		// record adds a job's outcome to doc and returns whether the batch goes on.
		record := func(idx int, res batchJobResult, jerr error) bool {
			name := res.Name
			if jerr != nil {
				anyFailed = true
				res.Error = jerr.Error()
				doc.Jobs = append(doc.Jobs, res)
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Error,
					Code:     "batch-job",
					File:     manifestPath,
					Field:    fmt.Sprintf("jobs[%d]", idx),
					Message:  fmt.Sprintf("%s: %v", name, jerr),
				})
				if !asJSON {
					fmt.Fprintf(a.Stderr, "kiln batch: job %s failed: %v\n", name, jerr)
				}
				return contErr
			}
			doc.Jobs = append(doc.Jobs, res)
			for _, d := range res.ds {
				d.Message = name + ": " + d.Message
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
			if !asJSON {
				for _, f := range res.written() {
					fmt.Fprintln(a.Stdout, f)
				}
			}
			return true
		}

		// Every job's outputs are worked out up front, build jobs' by expanding them into their variants, so a clash stops the batch before anything is written.
		units := make([][]buildUnit, len(man.Jobs))
		renderOut := make([]string, len(man.Jobs))
		expandErr := make([]error, len(man.Jobs))
		outputs := map[string]string{}
		hasBuild := false
		for idx, jb := range man.Jobs {
			if strings.TrimSpace(jb.Build) == "" {
				name := renderJobName(idx, jb)
				var files []string
				renderOut[idx], files, expandErr[idx] = renderOutputs(idx, name, jb)
				for _, f := range files {
					key := filepath.Clean(f)
					if prev, dup := outputs[key]; dup {
						return clicore.Usagef("jobs[%d]: %s writes %s, which %s also writes; give the job its own name or o, or put {name} or {i} in o", idx, name, f, prev)
					}
					outputs[key] = name
				}
				continue
			}
			hasBuild = true
			units[idx], expandErr[idx] = expandBuildJob(idx, jb, jobKeys[idx], resolvePath)
			for _, u := range units[idx] {
				key := filepath.Clean(u.out)
				if prev, dup := outputs[key]; dup {
					return clicore.Usagef("jobs[%d]: %s writes %s, which %s also writes; give o a {variant}, {seed} or param placeholder", idx, u.name, u.out, prev)
				}
				outputs[key] = u.name
			}
		}

		for idx := 0; idx < len(man.Jobs); {
			jb := man.Jobs[idx]
			if strings.TrimSpace(jb.Build) == "" {
				name := renderJobName(idx, jb)
				var res batchJobResult
				var jerr error
				if k := slices.IndexFunc(jobKeys[idx], func(k string) bool { return slices.Contains(buildOnlyKeys, k) }); k >= 0 {
					res, jerr = batchJobResult{}, fmt.Errorf("%s needs build, the file the job builds", jobKeys[idx][k])
				} else if expandErr[idx] != nil {
					jerr = expandErr[idx]
				} else {
					res, jerr = runBatchJob(a, name, renderOut[idx], jb, &man, resolvePath, loadCached, runDevice)
				}
				res.Name = name
				if !record(idx, res, jerr) {
					break
				}
				idx++
				continue
			}
			// Consecutive build jobs build side by side, committed in job and variant order; a job that did not expand fails in its place.
			end := idx
			var run []buildUnit
			for ; end < len(man.Jobs) && strings.TrimSpace(man.Jobs[end].Build) != ""; end++ {
				if expandErr[end] != nil {
					run = append(run, buildUnit{job: end, name: buildJobName(end, man.Jobs[end]), err: expandErr[end]})
					continue
				}
				run = append(run, units[end]...)
			}
			stopped := false
			ws := make([]int, renderWorkers(workers, len(run)))
			OrderedJobs(ws, len(run), func(_ int, k int) batchJobResult {
				t0 := time.Now()
				res, err := runBuildUnit(run[k])
				res.MS = time.Since(t0).Milliseconds()
				if err != nil {
					res.Error = err.Error()
				}
				return res
			}, func(k int, res batchJobResult) bool {
				var err error
				if res.Error != "" {
					err = errors.New(res.Error)
				}
				ok := record(run[k].job, res, err)
				stopped = stopped || !ok
				return ok
			})
			if stopped {
				break
			}
			idx = end
		}
		if hasBuild {
			doc.BuildManifest = strings.TrimSpace(man.BuildManifest)
			if doc.BuildManifest == "" {
				stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(manifestPath), ".yaml"), ".yml")
				doc.BuildManifest = filepath.Join("out", stem+".variants.json")
			}
			if err := writeBuildManifest(doc.BuildManifest, manifestPath, doc.Jobs); err != nil {
				return err
			}
		}

		if runDevice.Pinned != nil {
			doc.DeviceDoc = clicore.DeviceDocOf(*runDevice.Pinned)
		}
		doc.MS = time.Since(startAll).Milliseconds()
		if anyFailed {
			doc.OK = false
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// renderJobName is the name of the idx-th job, a render job.
func renderJobName(idx int, jb batchJob) string {
	if name := strings.TrimSpace(jb.Name); name != "" {
		return name
	}
	return fmt.Sprintf("job-%d", idx+1)
}

// renderOutputs is where the idx-th job, a render job, writes: its o with {name} and {i}, the job's index, filled in, or out/<name> with its format's extension, and the files that gives, one per pass unless the format holds them all. A format or pass the job gets wrong gives no files here, since running the job reports it.
func renderOutputs(idx int, name string, jb batchJob) (out string, files []string, err error) {
	format := strings.ToLower(strings.TrimSpace(jb.Format))
	if format == "" {
		format = rendercore.FormatPNG
	}
	if out = strings.TrimSpace(jb.Out); out == "" {
		out = filepath.Join("out", clicore.SanitizeFilePart(name)+renderpasses.FormatExt(format))
	}
	out = outPlaceholderRE.ReplaceAllStringFunc(out, func(m string) string {
		switch m {
		case "{name}":
			return name
		case "{i}":
			return strconv.Itoa(idx)
		}
		if err == nil {
			err = fmt.Errorf("o: a render job fills in {name} and {i}, not %s", m)
		}
		return m
	})
	if err != nil || renderpasses.ValidateFormat(format) != nil {
		return out, nil, err
	}
	o := climesh.OutputFlags{Format: format}
	if len(jb.Passes) > 0 {
		var perr error
		if o.Passes, perr = climesh.ParsePasses(strings.Join(jb.Passes, ",")); perr != nil {
			return out, nil, nil
		}
	}
	if o.WantsBeauty() || format == rendercore.FormatEXR {
		files = append(files, out)
	}
	if format != rendercore.FormatEXR {
		for _, p := range o.AuxPasses() {
			files = append(files, climesh.PassOutputPath(out, p))
		}
	}
	return out, files, nil
}

// written lists the files the job wrote, its passes in the order it names them.
func (r *batchJobResult) written() []string {
	var files []string
	if r.File != "" {
		files = append(files, r.File)
	}
	for _, p := range r.passOrder {
		if f := r.Passes[p]; f != "" && !slices.Contains(files, f) {
			files = append(files, f)
		}
	}
	return files
}

// buildJobName is the name a build job's failure is reported under.
func buildJobName(idx int, jb batchJob) string {
	if name := strings.TrimSpace(jb.Name); name != "" {
		return name
	}
	if b := strings.TrimSpace(jb.Build); b != "" {
		return clicore.SanitizeFilePart(modelStem(b))
	}
	return fmt.Sprintf("job-%d", idx+1)
}

// parseBatchManifest decodes a batch file strictly, so a misspelt key is an error, and returns the keys each job sets.
func ParseBatchManifest(raw []byte) (batchManifest, [][]string, error) {
	var man batchManifest
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&man); err != nil && !errors.Is(err, io.EOF) {
		return man, nil, err
	}
	var keyed struct {
		Jobs []map[string]yaml.Node `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(raw, &keyed); err != nil {
		return man, nil, err
	}
	keys := make([][]string, len(man.Jobs))
	for i := range keys {
		if i < len(keyed.Jobs) {
			keys[i] = slices.Sorted(maps.Keys(keyed.Jobs[i]))
		}
	}
	return man, keys, nil
}

func runBatchJob(
	a *cliassemble2.App,
	name, out string,
	jb batchJob,
	man *batchManifest,
	resolvePath func(string) string,
	loadCached func(scenePath, animPath string, fps int) (*climesh.RenderInputs, error),
	runDevice *clicore.Common,
) (batchJobResult, error) {
	t0 := time.Now()
	sceneRaw := jb.Scene
	if sceneRaw == "" {
		sceneRaw = man.Scene
	}
	if strings.TrimSpace(sceneRaw) == "" {
		return batchJobResult{Name: name}, errors.New("missing scene path")
	}
	scenePath := resolvePath(sceneRaw)
	animRaw := jb.Anim
	if animRaw == "" {
		animRaw = man.Anim
	}
	animPath := resolvePath(animRaw)

	c := &clicore.Common{
		Size:             clicore.Size{W: 960, H: 540},
		Ss:               1,
		Fxaa:             "auto",
		FxaaMode:         rendercore.FXAAAuto,
		FogShadowSamples: 4,
		Anim:             animPath,
		Camera:           strings.TrimSpace(jb.Camera),
		Fps:              animcore.DefaultFPS,
		Device:           runDevice.Device,
		Pinned:           runDevice.Pinned,
	}
	if man.FPS > 0 {
		c.Fps = man.FPS
	}
	if jb.FPS > 0 {
		c.Fps = jb.FPS
	}
	sizeStr := jb.Size
	if sizeStr == "" {
		sizeStr = man.Size
	}
	if strings.TrimSpace(sizeStr) != "" {
		if err := c.Size.Set(sizeStr); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("size: %w", err)
		}
	}
	if jb.SS > 0 {
		if jb.SS > clicore.MaxSS {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("ss must be 1-%d, got %d", clicore.MaxSS, jb.SS)
		}
		c.Ss = jb.SS
	}
	if jb.MSAA != 0 {
		if jb.MSAA != 1 && jb.MSAA != 4 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("msaa must be 0, 1 or 4, got %d", jb.MSAA)
		}
		c.Msaa = jb.MSAA
	}
	if jb.T != nil && jb.Frame != 0 {
		return batchJobResult{Name: name, Scene: scenePath}, errors.New("t and frame cannot be used together")
	}
	if jb.T != nil {
		if animPath == "" {
			return batchJobResult{Name: name, Scene: scenePath}, errors.New("t needs anim")
		}
		c.T = *jb.T
		c.TSet = true
	}
	if jb.Frame != 0 {
		if animPath == "" {
			return batchJobResult{Name: name, Scene: scenePath}, errors.New("frame needs anim")
		}
		c.Frame = jb.Frame
	}

	o := &climesh.OutputFlags{
		Format:     rendercore.FormatPNG,
		Shading:    rendercore.ShadingLit,
		Renderer:   climesh.RendererRaster,
		Spp:        64,
		Bounces:    3,
		Seed:       1,
		Probes:     "auto",
		MotionBlur: 1,
		Shutter:    renderanime.DefaultShutter,
		WireColor:  renderlookdev.DefaultWireframeColor,
		Ipd:        renderlookdev.DefaultIPD,
	}
	if strings.TrimSpace(jb.Format) != "" {
		o.Format = strings.ToLower(strings.TrimSpace(jb.Format))
		if err := renderpasses.ValidateFormat(o.Format); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
	}
	if strings.TrimSpace(jb.Shading) != "" {
		o.Shading = strings.ToLower(strings.TrimSpace(jb.Shading))
		if _, err := rendercore.ParseShading(o.Shading); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
	}
	if strings.TrimSpace(jb.Renderer) != "" {
		o.Renderer = strings.ToLower(strings.TrimSpace(jb.Renderer))
		if o.Renderer != climesh.RendererRaster && o.Renderer != climesh.RendererPathtrace {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("renderer must be raster or pathtrace, got %q", jb.Renderer)
		}
	}
	if jb.Adaptive != nil {
		if o.Renderer != climesh.RendererPathtrace {
			return batchJobResult{Name: name, Scene: scenePath}, errors.New("adaptive requires renderer: pathtrace")
		}
		o.Adaptive = *jb.Adaptive
		if err := climesh.ValidateAdaptive(o.Adaptive); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
	}
	if jb.SPP > 0 {
		o.Spp = jb.SPP
	}
	if jb.Bounces > 0 {
		o.Bounces, o.BouncesGiven = jb.Bounces, true
	}
	if jb.Seed != nil {
		if *jb.Seed < 0 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("seed must be positive, got %d", *jb.Seed)
		}
		if *jb.Seed > 0 {
			o.Seed = uint64(*jb.Seed)
		}
	}
	if len(jb.Passes) > 0 {
		passes, err := climesh.ParsePasses(strings.Join(jb.Passes, ","))
		if err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		o.Passes = passes
	}
	o.Wireframe = jb.Wireframe
	if strings.TrimSpace(jb.WireframeColor) != "" {
		col, err := climesh.ParseHexColor(jb.WireframeColor)
		if err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		o.WireColor = col
	}
	o.Grid = jb.Grid
	o.Bounds = jb.Bounds
	o.Guides = jb.Guides
	o.Stamp = jb.Stamp
	o.Studio = jb.Studio
	o.Transparent = jb.Transparent
	if jb.Exposure != nil {
		o.ExposureEV = *jb.Exposure
		o.ExposureSet = true
	}
	if strings.TrimSpace(jb.ToneMap) != "" {
		o.Tonemap = strings.ToLower(strings.TrimSpace(jb.ToneMap))
		if _, _, err := rendercore.ParseToneMap(o.Tonemap); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
	}
	if jb.Gamma != 0 {
		if jb.Gamma < 0 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("gamma must be positive, got %v", jb.Gamma)
		}
		o.Gamma = jb.Gamma
	}
	o.View = strings.ToLower(strings.TrimSpace(jb.View))
	if o.View != "" {
		if !scenecore6.ValidView(o.View) {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("unknown view %q", o.View)
		}
		if c.Camera != "" {
			return batchJobResult{Name: name, Scene: scenePath}, errors.New("view and camera cannot be used together")
		}
	}
	o.FrameObject = strings.TrimSpace(jb.FrameObject)
	o.IsolateIDs = jb.Isolate
	o.HideIDs = jb.Hide
	if strings.TrimSpace(jb.Stereo) != "" {
		o.Stereo = strings.ToLower(strings.TrimSpace(jb.Stereo))
		if err := renderlookdev.ValidateStereo(o.Stereo); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		if jb.IPD != nil {
			o.Ipd = *jb.IPD
		}
		if o.Ipd <= 0 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("ipd must be positive, got %v", o.Ipd)
		}
		o.Convergence = jb.Convergence
		if o.Convergence < 0 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("convergence must be non-negative, got %v", o.Convergence)
		}
	}

	in, err := loadCached(scenePath, animPath, c.Fps)
	if err != nil {
		return batchJobResult{Name: name, Scene: scenePath}, err
	}
	if diag.HasErrors(in.Ds) {
		return batchJobResult{Name: name, Scene: scenePath}, errors.New(in.Ds[0].Message)
	}
	if o.FrameObject != "" && in.Sc.Built.Objects[o.FrameObject] == nil {
		return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("frameObject: unknown object id %q", o.FrameObject)
	}

	// Apply per-job temporary overrides cleanly with deferred restores.
	if c.Camera != "" {
		restoreCam, ok := scenecore5.SetActiveCamera(in.Sc.Built, c.Camera)
		if !ok {
			ids := scenecore4.CameraIDs(in.Sc.Built)
			if len(ids) == 0 {
				return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("camera: unknown camera id %q; the scene has no camera", c.Camera)
			}
			for i, id := range ids {
				ids[i] = strconv.Quote(id)
			}
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("camera: unknown camera id %q; the cameras are %s", c.Camera, strings.Join(ids, ", "))
		}
		defer restoreCam()
	}
	restoreVis, err := scenecore6.ApplyVisibility(in.Sc.Built, o.IsolateIDs, o.HideIDs)
	if err != nil {
		return batchJobResult{Name: name, Scene: scenePath}, err
	}
	defer restoreVis()
	if o.Studio {
		defer scenecore8.ApplyStudioLighting(in.Sc.Built)()
	}

	var poseT time.Duration
	if in.Clip != nil {
		poseT, err = c.PoseTime(in.Clip)
		if err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		defer in.Clip.Pose(0)
	}

	o.FitDepthRange(in.Sc, in.Clip, c, []time.Duration{poseT}, false)
	var sess *renderanime.Session
	var info rendercore.DeviceInfo
	if o.Renderer == climesh.RendererPathtrace {
		hw, selected, openErr := rendercore.OpenPathTracer(c.SessionDevice())
		if openErr != nil {
			return batchJobResult{Name: name, Scene: scenePath}, openErr
		}
		if hw != nil {
			defer hw.Close()
		}
		c.PathDevice, c.Tracer = hw, new(rendercore.Tracer)
		defer c.Tracer.Close()
		info = selected
		if runDevice.Pinned == nil {
			runDevice.PinDevice(info)
			a.WarnDevice(info)
		}
		c.HostClock = a.HostClock()
		c.DeviceChanged = func(changed rendercore.DeviceInfo) {
			info = changed
			a.WarnDevice(changed)
		}
	} else {
		sess, err = renderanime.NewSession(in.Sc.Built, climesh.WithParticles(o.SessionOptions(c), in.Clip))
		if err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		defer sess.Close()
		info = sess.DeviceInfo()
		if runDevice.Pinned != nil {
			if err := clicore.CheckPinned(runDevice.Pinned.Device, sess); err != nil {
				return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("the batch renders on the %s: %w", runDevice.Pinned.Device, err)
			}
		} else {
			runDevice.PinDevice(info)
			a.WarnDevice(info)
		}
	}

	warnedFOV := false
	var sf *climesh.SampledFrame
	var ferr error
	if o.WantsBeauty() {
		sf, ferr = climesh.RenderSampledFrame(in.Sc, in.Clip, sess, nil, c, o, poseT, &warnedFOV)
	} else {
		sf = &climesh.SampledFrame{}
		if in.Clip != nil {
			in.Clip.Pose(poseT)
		}
		var ok bool
		sf.Cam, sf.Track, ok = climesh.ResolveCamera(in.Sc, in.Clip, sess, poseT, float32(c.Size.W)/float32(c.Size.H), o)
		sf.NoCam = !ok
	}
	if sf.NoCam {
		return batchJobResult{Name: name, Scene: scenePath}, errors.New("scene has no camera")
	}
	if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
		return batchJobResult{Name: name, Scene: scenePath}, ferr
	}

	auxList := o.AuxPasses()
	var auxImgs map[string]*image.RGBA
	var auxChans map[string][]renderpasses.PassChannel
	if len(auxList) > 0 {
		if in.Clip != nil {
			in.Clip.Pose(poseT)
		}
		var perr error
		auxImgs, auxChans, perr = climesh.RenderAuxPasses(in.Sc, in.Clip, poseT, sess, sf, auxList, c, o)
		if perr != nil {
			return batchJobResult{Name: name, Scene: scenePath}, perr
		}
	}

	outW, outH := o.OutputSize(c)
	res := batchJobResult{
		Name:       name,
		Scene:      scenePath,
		Width:      outW,
		Height:     outH,
		DepthRange: o.DepthRangeSlice(),
		DeviceDoc:  clicore.DeviceDocOf(info),
	}
	if o.WantsBeauty() || o.Format == rendercore.FormatEXR {
		res.File = out
	}
	if o.Renderer == climesh.RendererPathtrace {
		res.AdaptiveError = o.Adaptive
		res.SamplesTraced = sf.Stats.SamplesTraced
		res.GPUReadbacks, res.GPULightSamples = sf.Stats.GPUReadbacks, sf.Stats.GPULightSamples
		res.ds = scenetemple.PathtraceDiagnostics(in.Sc, false)
	}
	if len(o.Passes) > 0 {
		res.Passes, res.passOrder = make(map[string]string, len(o.Passes)), o.Passes
	}
	if o.Format == rendercore.FormatEXR && len(o.Passes) > 0 {
		pixHash, werr := climesh.WriteMultiLayerEXR(out, o, sf, auxImgs, auxChans)
		if werr != nil {
			return res, werr
		}
		res.PixelSHA256 = pixHash
		for _, p := range o.Passes {
			res.Passes[p] = out
		}
	} else {
		if o.WantsBeauty() {
			if in.Clip != nil && (o.Grid || o.Bounds || o.Wireframe) {
				in.Clip.Pose(poseT)
			}
			var fps int
			var loop bool
			if in.Clip != nil {
				fps, loop = in.Clip.FPS, in.Clip.Loop
			}
			climesh.ApplyPostOverlays(sf, in.Sc, c, o, nil, fps, loop, climesh.PoseFrameIndex(c, in.Clip, poseT), scenePath, poseT.Seconds())
			pixHash, werr := climesh.WriteSampledOutput(out, o.Format, sf)
			if werr != nil {
				return res, werr
			}
			res.PixelSHA256 = pixHash
			if len(o.Passes) > 0 {
				res.Passes[renderpasses.PassBeauty] = out
			}
		}
		for _, p := range auxList {
			pPath := climesh.PassOutputPath(out, p)
			if werr := climesh.WritePNGFile(pPath, auxImgs[p]); werr != nil {
				return res, werr
			}
			res.Passes[p] = pPath
		}
	}
	res.MS = time.Since(t0).Milliseconds()
	return res, nil
}
