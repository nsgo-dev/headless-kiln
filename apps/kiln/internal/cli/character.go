package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/gen"
)

var characterCommand = &command{
	name:    "character",
	args:    "<file.character.yaml>",
	summary: "Turn a *.character.yaml into a game character: generate its turnaround and 3D model, optionally rig it, import it into a scene and render a turntable, skipping each step whose output is current",
	define:  defineCharacter,
}

// Steps of kiln character, in order.
const (
	stepViews     = "views"
	stepModel     = "model"
	stepRig       = "rig"
	stepScene     = "scene"
	stepTurntable = "turntable"
)

// characterStep is one step's line in the -json manifest.
type characterStep struct {
	Name string `json:"name"`
	// State is ran, skipped (its output is current or kept), planned (-dry-run) or failed.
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
	var rig, mp4, redo bool
	var frames int
	var tsize size
	tsize = size{W: 540, H: 720}
	fs.StringVar(&o.out, "o", "", "output `dir` (default out/<name>)")
	fs.BoolVar(&rig, "rig", false, "auto-rig the model with kiln rig before importing it")
	fs.BoolVar(&mp4, "mp4", true, "write the turntable as anim.mp4 when ffmpeg is on PATH, else as anim.gif")
	fs.IntVar(&frames, "frames", 36, "turntable frames `N`")
	fs.Var(&tsize, "size", "turntable frame size `WxH`")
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
		p := &characterRun{a: a, o: o, c: c, doc: doc, dir: dir, name: name, rig: rig, mp4: mp4, redo: redo || o.force, frames: frames, size: tsize, device: d}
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
	rig, mp4  bool
	// redo ignores existing outputs; o.force, from -regenerate, also makes the runner ignore the cache.
	redo           bool
	frames         int
	size           size
	device         string
	viewsDir       string
	model, rigged  string
	scene, turnDir string
	// inputs is the steps file: the inputs each local step last ran from.
	inputs map[string]string
	// planned is set once a -dry-run step is planned, since the steps after it then cannot know their inputs.
	planned bool
}

// stepsFile, in the output dir, records the inputs of the local steps (rig, scene and turntable), so a rerun redoes a step when its model, scene or settings changed and keeps it otherwise.
const stepsFile = "steps.json"

func (p *characterRun) run(ctx context.Context) error {
	a, o, doc := p.a, p.o, p.doc
	p.viewsDir = filepath.Join(p.dir, "views")
	p.model = filepath.Join(p.dir, p.name+".glb")
	p.rigged = filepath.Join(p.dir, p.name+"-rigged.glb")
	p.scene = filepath.Join(p.dir, p.name+".scene.yaml")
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
	steps := []struct {
		name string
		do   func() (characterStep, error)
	}{
		{stepViews, func() (characterStep, error) { return p.views(ctx, r, t) }},
		{stepModel, func() (characterStep, error) { return p.mesh(ctx, r) }},
		{stepRig, p.rigStep},
		{stepScene, p.sceneStep},
		{stepTurntable, p.turntable},
	}
	for _, s := range steps {
		if s.name == stepRig && !p.rig {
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
			a.printWarnings(doc.Warnings, o.asJSON)
			return a.finish(o.asJSON, doc, &doc.result)
		}
		doc.Steps = append(doc.Steps, st)
		p.report(st)
		p.planned = p.planned || st.State == "planned"
	}
	doc.DryRun = o.dryRun
	a.printWarnings(doc.Warnings, o.asJSON)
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
	line := fmt.Sprintf("%-9s %s", st.Name, st.State)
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

// mesh makes the model, or keeps it when it is the current views' result or a model kiln gen did not make from these views' request (placed or edited by hand); a model generated from other views or settings is made again.
func (p *characterRun) mesh(ctx context.Context, r *gen.Runner) (characterStep, error) {
	var st characterStep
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
	var out, errOut bytes.Buffer
	sa := *p.a
	sa.stdin, sa.stdout, sa.stderr = strings.NewReader(""), &out, &errOut
	code := runSub(append(args, "-json"), &sa)
	if code == ExitOK {
		return nil
	}
	var doc result
	if json.Unmarshal(out.Bytes(), &doc) == nil && doc.Error != "" {
		return fmt.Errorf("kiln %s: %s", args[0], doc.Error)
	}
	if json.Unmarshal(out.Bytes(), &doc) == nil && len(doc.Diagnostics) > 0 {
		var msgs []string
		for _, d := range doc.Diagnostics {
			msgs = append(msgs, d.String())
		}
		return fmt.Errorf("kiln %s: %s", args[0], strings.Join(msgs, "; "))
	}
	return fmt.Errorf("kiln %s failed: %s", args[0], strings.TrimSpace(errOut.String()))
}

// sceneModel is the model the scene shows: the rigged one when rigging.
func (p *characterRun) sceneModel() string {
	if p.rig {
		return p.rigged
	}
	return p.model
}

func (p *characterRun) rigStep() (characterStep, error) {
	return p.local(stepRig, inputsOf(nil, p.model), "", []string{p.rigged}, func() error {
		return p.sub("rig", p.model, "-o", p.rigged)
	})
}

func (p *characterRun) sceneStep() (characterStep, error) {
	height := strconv.FormatFloat(p.c.Height, 'g', -1, 64)
	note := ""
	if p.o.dryRun {
		note = "standard studio scene, scaled to " + height + " m"
	}
	return p.local(stepScene, inputsOf([]string{"height=" + height}, p.sceneModel()), note, []string{p.scene}, func() error {
		return p.sub("import", p.sceneModel(), "-o", p.scene, "-normalize-size", height)
	})
}

func (p *characterRun) turntable() (characterStep, error) {
	lookPath := p.a.lookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	anim := filepath.Join(p.turnDir, "anim.gif")
	flagAnim, note := "-gif", ""
	if _, err := lookPath("ffmpeg"); p.mp4 && err == nil {
		anim, flagAnim = filepath.Join(p.turnDir, "anim.mp4"), "-mp4"
	} else if p.mp4 {
		note = "ffmpeg is not on PATH, so the turntable is a GIF"
	}
	// Orbit the character alone: kiln import's ground plane would otherwise set the framing.
	target := sanitizeFilePart(strings.TrimSuffix(filepath.Base(p.sceneModel()), filepath.Ext(p.sceneModel())))
	settings := []string{flagAnim, "frames=" + strconv.Itoa(p.frames), "size=" + p.size.String(), "target=" + target}
	return p.local(stepTurntable, inputsOf(settings, p.scene, p.sceneModel()), note, []string{anim, filepath.Join(p.turnDir, "contact.png")}, func() error {
		return p.sub("turntable", p.scene, "-o", p.turnDir, "-target", target, flagAnim, "-frames", strconv.Itoa(p.frames), "-size", p.size.String(), "-device", p.device)
	})
}
