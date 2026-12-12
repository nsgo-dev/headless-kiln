package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/gen"
)

var characterCommand = &command{
	name:    "character",
	args:    "<file.character.yaml>",
	summary: "Turn a *.character.yaml into a game character: generate its turnaround and 3D model or take existing ones, then decimate, texture, give a toon look, rig, add expressions and clips, export glb, vrm and a USD-ready glb, and render a turntable and review sheets, skipping each step whose output is current",
	define:  defineCharacter,
}

// Steps of kiln character, in order.
const (
	stepViews       = "views"
	stepModel       = "model"
	stepMesh        = "mesh"
	stepTexture     = "texture"
	stepToon        = "toon"
	stepRig         = "rig"
	stepExpressions = "expressions"
	stepClips       = "clips"
	stepExport      = "export"
	stepScene       = "scene"
	stepTurntable   = "turntable"
	stepReview      = "review"
)

// characterSteps are the step names in order, for -until.
var characterSteps = []string{stepViews, stepModel, stepMesh, stepTexture, stepToon, stepRig, stepExpressions, stepClips, stepExport, stepScene, stepTurntable, stepReview}

// characterStep is one step's line in the -json manifest.
type characterStep struct {
	Name string `json:"name"`
	// State is ran, skipped (its output is current or kept, or this kiln lacks what it needs), planned (-dry-run) or failed.
	State   string   `json:"state"`
	Outputs []string `json:"outputs,omitempty"`
	Note    string   `json:"note,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type characterResult struct {
	result
	Character string               `json:"character"`
	Dir       string               `json:"dir"`
	Steps     []characterStep      `json:"steps"`
	DryRun    bool                 `json:"dryRun,omitempty"`
	Requests  []gen.RequestPreview `json:"requests,omitempty"`
	NeedsKey  *genNeedsKey         `json:"needsKey,omitempty"`
	Warnings  []string             `json:"warnings,omitempty"`
}

func defineCharacter(a *app, fs *flag.FlagSet) func(args []string) error {
	o := &genOpts{pbr: true, format: "GLB"}
	var mp4, redo bool
	var frames, ss int
	var until string
	var tsize size
	tsize = size{W: 720, H: 960}
	fs.StringVar(&o.out, "o", "", "output `dir` (default out/<name>)")
	fs.StringVar(&until, "until", "", "stop after the `step` named: "+strings.Join(characterSteps, ", "))
	fs.BoolVar(&mp4, "mp4", true, "write the turntable as anim.mp4 when ffmpeg is on PATH, else as anim.gif")
	fs.IntVar(&frames, "frames", 36, "turntable frames `N`")
	fs.Var(&tsize, "size", "turntable and review frame size `WxH`")
	fs.IntVar(&ss, "ss", 2, fmt.Sprintf("supersampling factor `N` (1-%d) of the turntable and review frames, which also use 4x multisampling; on -device cpu 2 makes a 720x960 frame take about a minute and a half, so lower it there to save time", maxSS))
	var device string
	addDeviceFlag(fs, &device)
	fs.Var(&o.viewFlags, "view", "extra view `type=url` for the model step, as kiln gen model -view; repeatable")
	fs.StringVar(&o.views, "views", "", "comma-separated `views` to draw, overriding the character's views")
	fs.DurationVar(&o.poll, "poll", 10*time.Second, "how often to poll the model job (`duration`)")
	fs.DurationVar(&o.timeout, "timeout", time.Hour, "give up after this `duration`; a rerun resumes a submitted model job")
	fs.BoolVar(&o.dryRun, "dry-run", false, "print the plan and the requests it would send, without sending them or reading a key")
	fs.BoolVar(&redo, "force", false, "redo every step, taking the views and the model from the cache when their requests are unchanged")
	fs.BoolVar(&o.force, "regenerate", false, "redo every step and pay again for the views and the model, ignoring the cache")
	fs.BoolVar(&o.asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if !isCharacterFile(args) {
			return usagef("character takes one *.character.yaml file")
		}
		d, err := parseDeviceFlag(device)
		if err != nil {
			return err
		}
		if o.timeout <= 0 || o.poll <= 0 || frames < 2 || frames > 360 {
			return usagef("-timeout and -poll must be positive and -frames between 2 and 360")
		}
		if ss < 1 || ss > maxSS {
			return usagef("-ss must be between 1 and %d, got %d", maxSS, ss)
		}
		if until != "" && !slices.Contains(characterSteps, until) {
			return usagef("-until must be one of %s, got %q", strings.Join(characterSteps, ", "), until)
		}
		c, ds, err := loadCharacter(args[0])
		if err != nil {
			return err
		}
		doc := &characterResult{result: result{Version: jsonVersion, Command: "character"}, Character: args[0], Steps: []characterStep{}}
		if len(ds) > 0 {
			doc.Diagnostics = ds
			return a.finish(o.asJSON, doc, &doc.result)
		}
		name := slugName(c.Name)
		dir := o.out
		if dir == "" {
			dir = filepath.Join("out", name)
		}
		doc.Dir = dir
		ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
		defer cancel()
		p := &characterRun{a: a, o: o, c: c, doc: doc, dir: dir, name: name, mp4: mp4, redo: redo || o.force, frames: frames, size: tsize, ss: ss, device: d, until: until}
		return p.run(ctx)
	}
}

// characterRun is one kiln character run.
type characterRun struct {
	a         *app
	o         *genOpts
	c         *gen.Character
	doc       *characterResult
	dir, name string
	mp4       bool
	// redo ignores existing outputs; o.force, from -regenerate, also makes the runner ignore the cache.
	redo     bool
	frames   int
	size     size
	ss       int
	device   string
	until    string
	viewsDir string
	// model is the generated model, or source.mesh; cur is the newest model a step wrote, which the next step reads.
	model, cur     string
	scene, turnDir string
	// inputs is the steps file: the inputs each local step last ran from.
	inputs map[string]string
	// projected is set once the texture step paints the concept views onto the model, which the toon step then keeps as painted (toonFlatKeep).
	projected bool
	// planned is set once a -dry-run step is planned, since the steps after it then cannot know their inputs.
	planned bool
}

// stepsFile, in the output dir, records the inputs of the local steps, so a rerun redoes a step when a file it reads or its settings changed and keeps it otherwise.
const stepsFile = "steps.json"

// file is a path in the output dir named after the character.
func (p *characterRun) file(suffix string) string { return filepath.Join(p.dir, p.name+suffix) }

func (p *characterRun) run(ctx context.Context) error {
	a, o, doc := p.a, p.o, p.doc
	p.viewsDir = filepath.Join(p.dir, "views")
	p.model = p.file(".glb")
	if p.c.Local() {
		p.model = p.c.Source.Mesh
	}
	p.scene = p.file(".scene.yaml")
	p.turnDir = filepath.Join(p.dir, "turntable")
	t, err := turnaroundOf(p.c.Subject(), p.c, o)
	if err != nil {
		return err
	}
	r, _ := a.genRunner(o, "")
	p.inputs = map[string]string{}
	if data, err := os.ReadFile(filepath.Join(p.dir, stepsFile)); err == nil {
		_ = json.Unmarshal(data, &p.inputs)
	}
	g := &p.c.Game
	steps := []struct {
		name string
		on   bool
		do   func() (characterStep, error)
	}{
		{stepViews, !p.c.Local() || len(p.c.Views) > 0 && p.c.Source.Views.Front != "", func() (characterStep, error) { return p.views(ctx, r, t) }},
		{stepModel, true, func() (characterStep, error) { return p.mesh(ctx, r) }},
		{stepMesh, true, p.meshStep},
		{stepTexture, g.ProjectViews() && (!p.c.Local() || p.c.Source.Views.Front != ""), p.textureStep},
		{stepToon, g.Look == "toon", p.toonStep},
		{stepRig, g.Rigged(), p.rigStep},
		{stepExpressions, g.Rigged() && len(g.Expressions) > 0, p.expressionsStep},
		{stepClips, g.Rigged() && len(g.Clips) > 0, p.clipsStep},
		{stepExport, len(g.Export) > 0, p.exportStep},
		{stepScene, true, p.sceneStep},
		{stepTurntable, true, p.turntable},
		{stepReview, true, p.reviewStep},
	}
	for _, s := range steps {
		if !s.on {
			if s.name == p.until {
				break
			}
			continue
		}
		st, err := s.do()
		st.Name = s.name
		if err != nil {
			st.State, st.Error = "failed", err.Error()
			doc.Steps = append(doc.Steps, st)
			p.report(st)
			if nk, ok := errors.AsType[*gen.NeedsKeyError](err); ok {
				pr := nk.Provider
				doc.NeedsKey = &genNeedsKey{Provider: pr.Name, Env: pr.KeyEnv, KeyPage: pr.KeyPage, Command: "kiln gen keys set " + pr.Name}
			}
			doc.Error = fmt.Sprintf("step %s: %v", s.name, err)
			a.printWarnings(doc.Command, doc.Warnings, o.asJSON)
			return a.finish(o.asJSON, doc, &doc.result)
		}
		doc.Steps = append(doc.Steps, st)
		p.report(st)
		p.planned = p.planned || st.State == "planned"
		if s.name == p.until {
			break
		}
	}
	doc.DryRun = o.dryRun
	a.printWarnings(doc.Command, doc.Warnings, o.asJSON)
	if o.dryRun {
		a.printPreviews(doc.Requests, o.asJSON)
	}
	return a.finish(o.asJSON, doc, &doc.result)
}

// report prints one step's outcome to a person.
func (p *characterRun) report(st characterStep) {
	if p.o.asJSON {
		return
	}
	line := fmt.Sprintf("%-11s %s", st.Name, st.State)
	if len(st.Outputs) > 0 {
		line += "  " + strings.Join(st.Outputs, ", ")
	}
	if st.Note != "" {
		line += "  (" + st.Note + ")"
	}
	fmt.Fprintln(p.a.stdout, line)
}

// allExist reports whether every path exists.
func allExist(paths ...string) bool {
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// skip says whether the views can be skipped, and fills their line when so.
func (p *characterRun) skip(st *characterStep, paths ...string) bool {
	if p.redo || !allExist(paths...) {
		return false
	}
	st.State, st.Outputs, st.Note = "skipped", paths, "output exists; -force redoes it"
	return true
}

func (p *characterRun) views(ctx context.Context, r *gen.Runner, t *gen.Turnaround) (characterStep, error) {
	if p.c.Source.Views.Front != "" {
		return p.sourceViews()
	}
	var st characterStep
	var paths []string
	for _, v := range append([]string{"front"}, t.Views...) {
		if path := gen.ViewPath(p.viewsDir, v); !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	// Existing views are kept, so a hand-fixed one survives and only missing views are drawn; say when the character changed since the front was drawn, since the views keep or follow the old one.
	t.Keep = !p.redo
	if t.Keep && (t.Front == "" || allExist(paths...)) && allExist(paths[0]) && !gen.Current(paths[0], r.ImageRequestKey(t.Requests(nil)[0])) {
		p.doc.Warnings = append(p.doc.Warnings, paths[0]+" was not drawn from this character's current prompt; -force draws the views again")
	}
	if p.skip(&st, paths...) {
		return st, nil
	}
	if p.o.dryRun {
		p.doc.Requests = append(p.doc.Requests, previewTurnaround(r, t, p.viewsDir)...)
		st.State, st.Outputs = "planned", paths
		return st, nil
	}
	outs, err := r.Turnaround(ctx, t, p.viewsDir)
	reused := true
	for _, v := range outs {
		st.Outputs = append(st.Outputs, v.Path)
		reused = reused && v.State == gen.StateReused
	}
	if err != nil {
		return st, err
	}
	st.State = "ran"
	if reused {
		st.State, st.Note = "skipped", "outputs are current"
	}
	return st, nil
}

// sourceViews copies source.views into views/ as PNG, where the model and texture steps read views from.
func (p *characterRun) sourceViews() (characterStep, error) {
	files, names := p.c.Source.Views.Files()
	var srcs, outs []string
	for _, n := range names {
		srcs = append(srcs, *files[n])
		outs = append(outs, gen.ViewPath(p.viewsDir, n))
	}
	return p.local(stepViews, inputsOf(names, srcs...), "copied from source.views", outs, func() error {
		if err := os.MkdirAll(p.viewsDir, 0o755); err != nil {
			return err
		}
		for i, src := range srcs {
			data, err := os.ReadFile(src)
			if err != nil {
				return err
			}
			if data, err = gen.PNGBytes(data); err != nil {
				return fmt.Errorf("%s: %w", src, err)
			}
			if err := os.WriteFile(outs[i], data, 0o644); err != nil {
				return err
			}
		}
		return nil
	})
}

// mesh makes the model, or keeps it when it is the current views' result or a model kiln gen did not make from these views' request (placed or edited by hand); a model generated from other views or settings is made again.
func (p *characterRun) mesh(ctx context.Context, r *gen.Runner) (characterStep, error) {
	p.cur = p.model
	var st characterStep
	if p.c.Local() {
		st.State, st.Outputs, st.Note = "skipped", []string{p.model}, "source.mesh"
		return st, nil
	}
	if p.o.dryRun && (p.planned || !allExist(gen.ViewPath(p.viewsDir, "front"))) {
		st.State, st.Outputs, st.Note = "planned", []string{p.model}, "image-to-3D job from views/front.png once it is drawn"
		return st, nil
	}
	s, warnings, err := p.a.meshSpecOf(p.viewsDir, p.o, r, p.c)
	if err != nil {
		return st, err
	}
	key := r.MeshRequestKey(s)
	if !p.o.force && gen.Current(p.model, key) {
		st.State, st.Outputs, st.Note = "skipped", []string{p.model}, "output is current"
		return st, nil
	}
	if !p.redo && allExist(p.model) {
		if prov, err := gen.ReadProvenance(p.model); err == nil && (prov == nil || prov.RequestKey == key) {
			st.State, st.Outputs, st.Note = "skipped", []string{p.model}, "kept: it was not generated by this request or was edited; -force replaces it"
			return st, nil
		}
	}
	p.doc.Warnings = append(p.doc.Warnings, warnings...)
	if p.o.dryRun {
		req, err := r.PreviewMesh(s)
		if err != nil {
			return st, err
		}
		p.doc.Requests = append(p.doc.Requests, req)
		st.State, st.Outputs = "planned", []string{p.model}
		return st, nil
	}
	res, err := r.Mesh(ctx, s, p.model)
	if err != nil {
		return st, err
	}
	if _, err := convertToGLB(p.model, ""); err != nil {
		return st, fmt.Errorf("kiln cannot load the generated model: %w", err)
	}
	st.State, st.Outputs, st.Note = "ran", []string{p.model}, res.State
	return st, nil
}

// inputsOf fingerprints a local step's settings and the content of the files it reads; it is empty while one of the files is missing.
func inputsOf(settings []string, files ...string) string {
	parts := slices.Clone(settings)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return ""
		}
		parts = append(parts, filepath.ToSlash(f)+"="+gen.SHA256Hex(data))
	}
	return gen.RequestKey(parts)
}

// local decides a local step: skipped when its outputs exist and it last ran from the same inputs, planned on -dry-run, else run by do, whose inputs are then recorded.
func (p *characterRun) local(step, inputs, note string, outputs []string, do func() error) (characterStep, error) {
	st := characterStep{Note: note}
	if !p.redo && !p.planned && inputs != "" && p.inputs[step] == inputs && allExist(outputs...) {
		st.State, st.Outputs = "skipped", outputs
		st.Note = strings.TrimPrefix(note+"; inputs unchanged", "; ")
		return st, nil
	}
	if p.o.dryRun {
		st.State, st.Outputs = "planned", outputs
		return st, nil
	}
	if err := do(); err != nil {
		return st, err
	}
	st.State, st.Outputs = "ran", outputs
	p.inputs[step] = inputs
	data, err := json.MarshalIndent(p.inputs, "", "  ")
	if err != nil {
		return st, err
	}
	return st, os.WriteFile(filepath.Join(p.dir, stepsFile), append(data, '\n'), 0o644)
}

// runSub is run, reached through a variable because the command table that run looks in holds kiln character itself.
var runSub func(args []string, a *app) int

func init() { runSub = run }

// sub runs another kiln command in this process with -json and returns its document's error, if any.
func (p *characterRun) sub(args ...string) error {
	_, err := p.subOut(args...)
	return err
}

// subOut is sub that also returns the command's JSON document.
func (p *characterRun) subOut(args ...string) ([]byte, error) {
	var out, errOut bytes.Buffer
	sa := *p.a
	sa.stdin, sa.stdout, sa.stderr = strings.NewReader(""), &out, &errOut
	code := runSub(append(args, "-json"), &sa)
	if code == ExitOK {
		return out.Bytes(), nil
	}
	var doc result
	if json.Unmarshal(out.Bytes(), &doc) == nil && doc.Error != "" {
		return nil, fmt.Errorf("kiln %s: %s", args[0], doc.Error)
	}
	if json.Unmarshal(out.Bytes(), &doc) == nil && len(doc.Diagnostics) > 0 {
		var msgs []string
		for _, d := range doc.Diagnostics {
			msgs = append(msgs, d.String())
		}
		return nil, fmt.Errorf("kiln %s: %s", args[0], strings.Join(msgs, "; "))
	}
	return nil, fmt.Errorf("kiln %s failed: %s", args[0], strings.TrimSpace(errOut.String()))
}
