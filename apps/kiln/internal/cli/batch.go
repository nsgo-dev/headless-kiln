package cli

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

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var batchCommand = &command{
	name:    "batch",
	args:    "<jobs.yaml>",
	summary: "Run a YAML queue of render jobs (multiple cameras, viewpoints, shading modes, lighting overrides or poses), reusing loaded scenes across jobs, and build jobs that build sculpt, assembly or CAD variants over params and seeds side by side and list them in a manifest",
	define:  defineBatch,
}

type batchManifest struct {
	Scene string `yaml:"scene"`
	Anim  string `yaml:"anim"`
	Size  string `yaml:"size"`
	FPS   int    `yaml:"fps"`
	// BuildManifest is where the outputs of build jobs are listed (default out/<batch file name>.variants.json).
	BuildManifest string     `yaml:"buildManifest"`
	Jobs          []batchJob `yaml:"jobs"`
}

type batchJob struct {
	Name string `yaml:"name"`
	// Build makes the job build this *.sculpt.yaml, *.assembly.yaml or *.cad.yaml file to o instead of rendering, once per variant: each combination of Matrix's values, by each of Seeds.
	Build  string               `yaml:"build"`
	Params map[string]float64   `yaml:"params"`
	Matrix map[string][]float64 `yaml:"matrix"`
	Seeds  seedList             `yaml:"seeds"`
	// Flags are more flags of the build command, such as -resolution 32.
	Flags          []string `yaml:"flags"`
	Scene          string   `yaml:"scene"`
	Anim           string   `yaml:"anim"`
	Out            string   `yaml:"o"`
	Size           string   `yaml:"size"`
	SS             int      `yaml:"ss"`
	MSAA           int      `yaml:"msaa"`
	Camera         string   `yaml:"camera"`
	View           string   `yaml:"view"`
	FrameObject    string   `yaml:"frameObject"`
	T              *float64 `yaml:"t"`
	Frame          int      `yaml:"frame"`
	FPS            int      `yaml:"fps"`
	Format         string   `yaml:"format"`
	Shading        string   `yaml:"shading"`
	Passes         []string `yaml:"passes"`
	Wireframe      bool     `yaml:"wireframe"`
	WireframeColor string   `yaml:"wireframeColor"`
	Grid           bool     `yaml:"grid"`
	Bounds         bool     `yaml:"bounds"`
	Guides         bool     `yaml:"guides"`
	Stamp          bool     `yaml:"stamp"`
	Studio         bool     `yaml:"studio"`
	Transparent    bool     `yaml:"transparent"`
	Exposure       *float64 `yaml:"exposure"`
	ToneMap        string   `yaml:"tonemap"`
	Gamma          float64  `yaml:"gamma"`
	Isolate        []string `yaml:"isolate"`
	Hide           []string `yaml:"hide"`
	Stereo         string   `yaml:"stereo"`
	IPD            *float64 `yaml:"ipd"`
	Convergence    float64  `yaml:"convergence"`
	Renderer       string   `yaml:"renderer"`
	SPP            int      `yaml:"spp"`
	Bounces        int      `yaml:"bounces"`
	// Seed is the path tracer's seed in a render job and the file's seed in a build job.
	Seed *int64 `yaml:"seed"`
}

type batchResult struct {
	result
	Manifest string `json:"manifest"`
	// BuildManifest is the file listing the build jobs' outputs, when the batch has any.
	BuildManifest string `json:"buildManifest,omitempty"`
	// deviceDoc is the device the run's jobs render on, which the first job that opened a session chose.
	deviceDoc
	GOARCH string           `json:"goarch"`
	Jobs   []batchJobResult `json:"jobs"`
	MS     int64            `json:"ms"`
}

type batchJobResult struct {
	Name  string `json:"name"`
	Scene string `json:"scene,omitempty"`
	// Build, Variant, Params, Seed and SHA256 describe a build job's output: the file built, the variant's name, the params and seed it was built with, and the output's content hash.
	Build       string             `json:"build,omitempty"`
	Variant     string             `json:"variant,omitempty"`
	Params      map[string]float64 `json:"params,omitempty"`
	Seed        *int64             `json:"seed,omitempty"`
	SHA256      string             `json:"sha256,omitempty"`
	File        string             `json:"file,omitempty"`
	Width       int                `json:"width,omitempty"`
	Height      int                `json:"height,omitempty"`
	PixelSHA256 string             `json:"pixelSha256,omitempty"`
	Passes      map[string]string  `json:"passes,omitempty"`
	deviceDoc
	MS    int64  `json:"ms"`
	Error string `json:"error,omitempty"`
	// ds are the job's findings, which batch reports in its diagnostics with the job's name.
	ds []diag.Diagnostic
	// jobName is a build job's name, which its variants' names extend.
	jobName string
}

func defineBatch(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		asJSON  bool
		contErr bool
		device  string
		workers int
	)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.BoolVar(&contErr, "continue", false, "continue running remaining jobs after a job fails")
	fs.IntVar(&workers, "workers", 0, fmt.Sprintf("build `N` variants of consecutive build jobs side by side (0: min(GOMAXPROCS, %d)); outputs and the manifest are the same for any N", maxRenderReplicas))
	addDeviceFlag(fs, &device)
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("batch takes one YAML job manifest file, got %d arguments", len(args))
		}
		device, err := parseDeviceFlag(device)
		if err != nil {
			return err
		}
		// Every job renders on the device the first job's session chose; a later job that would render elsewhere fails.
		runDevice := &common{device: device}
		manifestPath := args[0]
		raw, err := os.ReadFile(manifestPath)
		if err != nil {
			return err
		}
		if workers < 0 {
			return usagef("-workers must be non-negative, got %d", workers)
		}
		man, jobKeys, err := parseBatchManifest(raw)
		if err != nil {
			return fmt.Errorf("parse %s: %w", manifestPath, err)
		}
		if len(man.Jobs) == 0 {
			return usagef("%s defines no jobs", manifestPath)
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
		cache := make(map[cacheKey]*renderInputs)
		loadCached := func(scenePath, animPath string, fps int) (*renderInputs, error) {
			k := cacheKey{scenePath: scenePath, animPath: animPath, fps: fps}
			if cached, ok := cache[k]; ok {
				return cached, nil
			}
			cLoad := &common{
				size: size{W: 960, H: 540},
				ss:   1,
				anim: animPath,
				fps:  fps,
			}
			in, err := loadRenderInputs(scenePath, cLoad)
			if err != nil {
				return nil, err
			}
			cache[k] = in
			return in, nil
		}

		doc := batchResult{
			result:   result{Version: jsonVersion, Command: "batch"},
			Manifest: manifestPath,
			GOARCH:   runtime.GOARCH,
			Jobs:     make([]batchJobResult, 0, len(man.Jobs)),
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
					fmt.Fprintf(a.stderr, "kiln batch: job %s failed: %v\n", name, jerr)
				}
				return contErr
			}
			doc.Jobs = append(doc.Jobs, res)
			for _, d := range res.ds {
				d.Message = name + ": " + d.Message
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
			if !asJSON && res.File != "" {
				fmt.Fprintln(a.stdout, res.File)
			}
			return true
		}

		// Build jobs expand into their variants up front, so a clash of outputs stops the batch before anything is written.
		units := make([][]buildUnit, len(man.Jobs))
		expandErr := make([]error, len(man.Jobs))
		outputs := map[string]string{}
		hasBuild := false
		for idx, jb := range man.Jobs {
			if strings.TrimSpace(jb.Build) == "" {
				continue
			}
			hasBuild = true
			units[idx], expandErr[idx] = expandBuildJob(idx, jb, jobKeys[idx], resolvePath)
			for _, u := range units[idx] {
				key := filepath.Clean(u.out)
				if prev, dup := outputs[key]; dup {
					return usagef("jobs[%d]: %s writes %s, which %s also writes; give o a {variant}, {seed} or param placeholder", idx, u.name, u.out, prev)
				}
				outputs[key] = u.name
			}
		}

		for idx := 0; idx < len(man.Jobs); {
			jb := man.Jobs[idx]
			if strings.TrimSpace(jb.Build) == "" {
				name := strings.TrimSpace(jb.Name)
				if name == "" {
					name = fmt.Sprintf("job-%d", idx+1)
				}
				var res batchJobResult
				var jerr error
				if k := slices.IndexFunc(jobKeys[idx], func(k string) bool { return slices.Contains(buildOnlyKeys, k) }); k >= 0 {
					res, jerr = batchJobResult{}, fmt.Errorf("%s needs build, the file the job builds", jobKeys[idx][k])
				} else {
					res, jerr = runBatchJob(a, name, jb, &man, resolvePath, loadCached, runDevice)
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
			orderedJobs(ws, len(run), func(_ int, k int) batchJobResult {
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

		if runDevice.pinned != nil {
			doc.deviceDoc = deviceDocOf(*runDevice.pinned)
		}
		doc.MS = time.Since(startAll).Milliseconds()
		if anyFailed {
			doc.OK = false
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// buildJobName is the name a build job's failure is reported under.
func buildJobName(idx int, jb batchJob) string {
	if name := strings.TrimSpace(jb.Name); name != "" {
		return name
	}
	if b := strings.TrimSpace(jb.Build); b != "" {
		return sanitizeFilePart(modelStem(b))
	}
	return fmt.Sprintf("job-%d", idx+1)
}

// parseBatchManifest decodes a batch file strictly, so a misspelt key is an error, and returns the keys each job sets.
func parseBatchManifest(raw []byte) (batchManifest, [][]string, error) {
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
	a *app,
	name string,
	jb batchJob,
	man *batchManifest,
	resolvePath func(string) string,
	loadCached func(scenePath, animPath string, fps int) (*renderInputs, error),
	runDevice *common,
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

	c := &common{
		size:             size{W: 960, H: 540},
		ss:               1,
		fxaa:             "auto",
		fxaaMode:         render.FXAAAuto,
		fogShadowSamples: 4,
		anim:             animPath,
		camera:           strings.TrimSpace(jb.Camera),
		fps:              anim.DefaultFPS,
		device:           runDevice.device,
		pinned:           runDevice.pinned,
	}
	if man.FPS > 0 {
		c.fps = man.FPS
	}
	if jb.FPS > 0 {
		c.fps = jb.FPS
	}
	sizeStr := jb.Size
	if sizeStr == "" {
		sizeStr = man.Size
	}
	if strings.TrimSpace(sizeStr) != "" {
		if err := c.size.Set(sizeStr); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("size: %w", err)
		}
	}
	if jb.SS > 0 {
		if jb.SS > maxSS {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("ss must be 1-%d, got %d", maxSS, jb.SS)
		}
		c.ss = jb.SS
	}
	if jb.MSAA != 0 {
		if jb.MSAA != 1 && jb.MSAA != 4 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("msaa must be 0, 1 or 4, got %d", jb.MSAA)
		}
		c.msaa = jb.MSAA
	}
	if jb.T != nil && jb.Frame != 0 {
		return batchJobResult{Name: name, Scene: scenePath}, errors.New("t and frame cannot be used together")
	}
	if jb.T != nil {
		if animPath == "" {
			return batchJobResult{Name: name, Scene: scenePath}, errors.New("t needs anim")
		}
		c.t = *jb.T
		c.tSet = true
	}
	if jb.Frame != 0 {
		if animPath == "" {
			return batchJobResult{Name: name, Scene: scenePath}, errors.New("frame needs anim")
		}
		c.frame = jb.Frame
	}

	o := &outputFlags{
		format:     render.FormatPNG,
		shading:    render.ShadingLit,
		renderer:   rendererRaster,
		spp:        64,
		bounces:    3,
		seed:       1,
		probes:     "auto",
		motionBlur: 1,
		shutter:    render.DefaultShutter,
		wireColor:  render.DefaultWireframeColor,
		ipd:        render.DefaultIPD,
	}
	if strings.TrimSpace(jb.Format) != "" {
		o.format = strings.ToLower(strings.TrimSpace(jb.Format))
		if err := render.ValidateFormat(o.format); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
	}
	if strings.TrimSpace(jb.Shading) != "" {
		o.shading = strings.ToLower(strings.TrimSpace(jb.Shading))
		if _, err := render.ParseShading(o.shading); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
	}
	if strings.TrimSpace(jb.Renderer) != "" {
		o.renderer = strings.ToLower(strings.TrimSpace(jb.Renderer))
		if o.renderer != rendererRaster && o.renderer != rendererPathtrace {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("renderer must be raster or pathtrace, got %q", jb.Renderer)
		}
	}
	if jb.SPP > 0 {
		o.spp = jb.SPP
	}
	if jb.Bounces > 0 {
		o.bounces = jb.Bounces
	}
	if jb.Seed != nil {
		if *jb.Seed < 0 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("seed must be positive, got %d", *jb.Seed)
		}
		if *jb.Seed > 0 {
			o.seed = uint64(*jb.Seed)
		}
	}
	if len(jb.Passes) > 0 {
		passes, err := parsePasses(strings.Join(jb.Passes, ","))
		if err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		o.passes = passes
	}
	o.wireframe = jb.Wireframe
	if strings.TrimSpace(jb.WireframeColor) != "" {
		col, err := parseHexColor(jb.WireframeColor)
		if err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		o.wireColor = col
	}
	o.grid = jb.Grid
	o.bounds = jb.Bounds
	o.guides = jb.Guides
	o.stamp = jb.Stamp
	o.studio = jb.Studio
	o.transparent = jb.Transparent
	if jb.Exposure != nil {
		o.exposureEV = *jb.Exposure
		o.exposureSet = true
	}
	if strings.TrimSpace(jb.ToneMap) != "" {
		o.tonemap = strings.ToLower(strings.TrimSpace(jb.ToneMap))
		if _, _, err := render.ParseToneMap(o.tonemap); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
	}
	if jb.Gamma != 0 {
		if jb.Gamma < 0 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("gamma must be positive, got %v", jb.Gamma)
		}
		o.gamma = jb.Gamma
	}
	o.view = strings.ToLower(strings.TrimSpace(jb.View))
	if o.view != "" {
		if !scene.ValidView(o.view) {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("unknown view %q", o.view)
		}
		if c.camera != "" {
			return batchJobResult{Name: name, Scene: scenePath}, errors.New("view and camera cannot be used together")
		}
	}
	o.frameObject = strings.TrimSpace(jb.FrameObject)
	o.isolateIDs = jb.Isolate
	o.hideIDs = jb.Hide
	if strings.TrimSpace(jb.Stereo) != "" {
		o.stereo = strings.ToLower(strings.TrimSpace(jb.Stereo))
		if err := render.ValidateStereo(o.stereo); err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		if jb.IPD != nil {
			o.ipd = *jb.IPD
		}
		if o.ipd <= 0 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("ipd must be positive, got %v", o.ipd)
		}
		o.convergence = jb.Convergence
		if o.convergence < 0 {
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("convergence must be non-negative, got %v", o.convergence)
		}
	}

	out := strings.TrimSpace(jb.Out)
	if out == "" {
		out = filepath.Join("out", sanitizeFilePart(name)+render.FormatExt(o.format))
	}

	in, err := loadCached(scenePath, animPath, c.fps)
	if err != nil {
		return batchJobResult{Name: name, Scene: scenePath}, err
	}
	if diag.HasErrors(in.ds) {
		return batchJobResult{Name: name, Scene: scenePath}, errors.New(in.ds[0].Message)
	}
	if o.frameObject != "" && in.sc.Built.Objects[o.frameObject] == nil {
		return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("frameObject: unknown object id %q", o.frameObject)
	}

	// Apply per-job temporary overrides cleanly with deferred restores.
	if c.camera != "" {
		restoreCam, ok := scene.SetActiveCamera(in.sc.Built, c.camera)
		if !ok {
			ids := scene.CameraIDs(in.sc.Built)
			if len(ids) == 0 {
				return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("camera: unknown camera id %q; the scene has no camera", c.camera)
			}
			for i, id := range ids {
				ids[i] = strconv.Quote(id)
			}
			return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("camera: unknown camera id %q; the cameras are %s", c.camera, strings.Join(ids, ", "))
		}
		defer restoreCam()
	}
	restoreVis, err := scene.ApplyVisibility(in.sc.Built, o.isolateIDs, o.hideIDs)
	if err != nil {
		return batchJobResult{Name: name, Scene: scenePath}, err
	}
	defer restoreVis()
	if o.studio {
		defer scene.ApplyStudioLighting(in.sc.Built)()
	}

	var poseT time.Duration
	if in.clip != nil {
		poseT, err = c.poseTime(in.clip)
		if err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		defer in.clip.Pose(0)
	}

	var sess *render.Session
	info := c.cpuDevice(reasonPathtrace)
	if o.renderer != rendererPathtrace {
		sess, err = render.NewSession(in.sc.Built, withParticles(o.sessionOptions(c), in.clip))
		if err != nil {
			return batchJobResult{Name: name, Scene: scenePath}, err
		}
		defer sess.Close()
		info = sess.DeviceInfo()
		if runDevice.pinned != nil {
			if err := checkPinned(runDevice.pinned.Device, sess); err != nil {
				return batchJobResult{Name: name, Scene: scenePath}, fmt.Errorf("the batch renders on the %s: %w", runDevice.pinned.Device, err)
			}
		} else {
			runDevice.pinDevice(info)
			a.warnDevice(info)
		}
	}

	warnedFOV := false
	var sf *sampledFrame
	var ferr error
	if o.wantsBeauty() {
		sf, ferr = renderSampledFrame(in.sc, in.clip, sess, nil, c, o, poseT, &warnedFOV)
	} else {
		sf = &sampledFrame{}
		if in.clip != nil {
			in.clip.Pose(poseT)
		}
		var ok bool
		sf.cam, sf.track, ok = frameCamera(in.clip, poseT, sess)
		sf.noCam = !ok
	}
	if sf.noCam {
		return batchJobResult{Name: name, Scene: scenePath}, errors.New("scene has no camera")
	}
	if ferr != nil && !errors.Is(ferr, render.ErrEmptyRender) {
		return batchJobResult{Name: name, Scene: scenePath}, ferr
	}

	auxList := o.auxPasses()
	var auxImgs map[string]*image.RGBA
	if len(auxList) > 0 {
		if in.clip != nil {
			in.clip.Pose(poseT)
		}
		auxImgs = make(map[string]*image.RGBA, len(auxList))
		for _, p := range auxList {
			pImg, perr := sess.FramePass(sf.cam, p)
			if perr != nil {
				return batchJobResult{Name: name, Scene: scenePath}, perr
			}
			auxImgs[p] = pImg
		}
	}

	outW, outH := o.outputSize(c)
	res := batchJobResult{
		Name:      name,
		Scene:     scenePath,
		File:      out,
		Width:     outW,
		Height:    outH,
		deviceDoc: deviceDocOf(info),
	}
	if o.renderer == rendererPathtrace {
		res.ds = scene.PathtraceDiagnostics(in.sc, false)
	}
	if len(o.passes) > 0 {
		res.Passes = make(map[string]string, len(o.passes))
	}
	if o.format == render.FormatEXR && len(o.passes) > 0 {
		pixHash, werr := writeMultiLayerEXR(out, o, sf, auxImgs)
		if werr != nil {
			return res, werr
		}
		res.PixelSHA256 = pixHash
		for _, p := range o.passes {
			res.Passes[p] = out
		}
	} else {
		if o.wantsBeauty() {
			if in.clip != nil && (o.grid || o.bounds || o.wireframe) {
				in.clip.Pose(poseT)
			}
			var fps int
			var loop bool
			if in.clip != nil {
				fps, loop = in.clip.FPS, in.clip.Loop
			}
			applyPostOverlays(sf, in.sc, c, o, nil, fps, loop, poseFrameIndex(c, in.clip, poseT), scenePath, poseT.Seconds())
			pixHash, werr := writeSampledOutput(out, o.format, sf)
			if werr != nil {
				return res, werr
			}
			res.PixelSHA256 = pixHash
			if len(o.passes) > 0 {
				res.Passes[render.PassBeauty] = out
			}
		}
		for _, p := range auxList {
			pPath := passOutputPath(out, p)
			if werr := writePNGFile(pPath, auxImgs[p]); werr != nil {
				return res, werr
			}
			res.Passes[p] = pPath
		}
	}
	res.MS = time.Since(t0).Milliseconds()
	return res, nil
}
