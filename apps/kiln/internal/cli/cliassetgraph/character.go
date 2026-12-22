package cliassetgraph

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
)

var characterCommand = &cliassemble2.Command{
	Name:    "character",
	Args:    "<file.character.yaml>",
	Summary: "Turn a *.character.yaml into a game character: generate its turnaround and 3D model or take existing ones, then decimate, texture, give a toon look, rig, add expressions and clips, export glb, vrm and a USD-ready glb, and render a turntable and review sheets, skipping each step whose output is current",
	Define:  defineCharacter,
}

func defineCharacter(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	o := &clicore.GenOpts{Pbr: true, Format: "GLB"}
	var mp4, redo bool
	var frames, ss int
	var until string
	var tsize clicore.Size
	tsize = clicore.Size{W: 720, H: 960}
	fs.StringVar(&o.Out, "o", "", "output `dir` (default out/<name>)")
	fs.StringVar(&until, "until", "", "stop after the `step` named: "+strings.Join(clicore.CharacterSteps, ", "))
	fs.BoolVar(&mp4, "mp4", true, "write the turntable as anim.mp4 when ffmpeg is on PATH, else as anim.gif")
	fs.IntVar(&frames, "frames", 36, "turntable frames `N`")
	fs.Var(&tsize, "size", "turntable and review frame size `N|WxH`")
	fs.IntVar(&ss, "ss", 2, fmt.Sprintf("supersampling factor `N` (1-%d) of the turntable and review frames, which also use 4x multisampling; on -device cpu 2 makes a 720x960 frame take about a minute and a half, so lower it there to save time", clicore.MaxSS))
	var device string
	clicore.AddDeviceFlag(fs, &device)
	fs.Var(&o.ViewFlags, "view", "extra view `type=url` for the model step, as kiln gen model -view; repeatable")
	fs.StringVar(&o.Views, "views", "", "comma-separated `views` to draw, overriding the character's views")
	fs.DurationVar(&o.Poll, "poll", 10*time.Second, "how often to poll the model job (`duration`)")
	fs.DurationVar(&o.Timeout, "timeout", time.Hour, "give up after this `duration`; a rerun resumes a submitted model job")
	fs.BoolVar(&o.DryRun, "dry-run", false, "print the plan and the requests it would send, without sending them or reading a key")
	fs.BoolVar(&redo, "force", false, "redo every step, taking the views and the model from the cache when their requests are unchanged")
	fs.BoolVar(&o.Force, "regenerate", false, "redo every step and pay again for the views and the model, ignoring the cache")
	fs.BoolVar(&o.AsJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if !clicore.IsCharacterFile(args) {
			return clicore.Usagef("character takes one *.character.yaml file")
		}
		d, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		if o.Timeout <= 0 || o.Poll <= 0 || frames < 2 || frames > 360 {
			return clicore.Usagef("-timeout and -poll must be positive and -frames between 2 and 360")
		}
		if ss < 1 || ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
		}
		if until != "" && !slices.Contains(clicore.CharacterSteps, until) {
			return clicore.Usagef("-until must be one of %s, got %q", strings.Join(clicore.CharacterSteps, ", "), until)
		}
		c, ds, err := clicore.LoadCharacter(args[0])
		if err != nil {
			return err
		}
		doc := &clicore.CharacterResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "character"}, Character: args[0], Steps: []clicore.CharacterStep{}}
		if len(ds) > 0 {
			doc.Diagnostics = ds
			return a.Finish(o.AsJSON, doc, &doc.JSONResult)
		}
		name := clicore.SlugName(c.Name)
		dir := o.Out
		if dir == "" {
			dir = filepath.Join("out", name)
		}
		doc.Dir = dir
		ctx, cancel := context.WithTimeout(context.Background(), o.Timeout)
		defer cancel()
		p := &CharacterRun{A: a, o: o, C: c, doc: doc, dir: dir, name: name, mp4: mp4, redo: redo || o.Force, frames: frames, size: tsize, ss: ss, device: d, until: until}
		return p.Run(ctx)
	}
}

// characterRun is one kiln character run.
type CharacterRun struct {
	A         *cliassemble2.App `json:"-" yaml:"-" xml:"-"`
	o         *clicore.GenOpts
	C         *gen.Character
	doc       *clicore.CharacterResult
	dir, name string
	mp4       bool
	// redo ignores existing outputs; o.force, from -regenerate, also makes the runner ignore the cache.
	redo     bool
	frames   int
	size     clicore.Size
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
	Projected bool `json:"-" yaml:"-" xml:"-"`
	// planned is set once a -dry-run step is planned, since the steps after it then cannot know their inputs.
	planned bool
}

// file is a path in the output dir named after the character.
func (p *CharacterRun) file(suffix string) string { return filepath.Join(p.dir, p.name+suffix) }

func (p *CharacterRun) Run(ctx context.Context) error {
	a, o, doc := p.A, p.o, p.doc
	p.viewsDir = filepath.Join(p.dir, "views")
	p.model = p.file(".glb")
	if p.C.Local() {
		p.model = p.C.Source.Mesh
	}
	p.scene = p.file(".scene.yaml")
	p.turnDir = filepath.Join(p.dir, "turntable")
	t, err := clicore.TurnaroundOf(p.C.Subject(), p.C, o)
	if err != nil {
		return err
	}
	r, _ := a.GenRunner(o, "")
	p.inputs = map[string]string{}
	if data, err := os.ReadFile(filepath.Join(p.dir, clicore.StepsFile)); err == nil {
		_ = json.Unmarshal(data, &p.inputs)
	}
	g := &p.C.Game
	steps := []struct {
		name string
		on   bool
		do   func() (clicore.CharacterStep, error)
	}{
		{clicore.StepViews, !p.C.Local() || len(p.C.Views) > 0 && p.C.Source.Views.Front != "", func() (clicore.CharacterStep, error) { return p.views(ctx, r, t) }},
		{clicore.StepModel, true, func() (clicore.CharacterStep, error) { return p.Mesh(ctx, r) }},
		{clicore.StepMesh, true, p.meshStep},
		{clicore.StepTexture, g.ProjectViews() && (!p.C.Local() || p.C.Source.Views.Front != ""), p.textureStep},
		{clicore.StepToon, g.Look == "toon", p.toonStep},
		{clicore.StepRig, g.Rigged(), p.rigStep},
		{clicore.StepExpressions, g.Rigged() && len(g.Expressions) > 0, p.expressionsStep},
		{clicore.StepClips, g.Rigged() && len(g.Clips) > 0, p.clipsStep},
		{clicore.StepExport, len(g.Export) > 0, p.exportStep},
		{clicore.StepScene, true, p.sceneStep},
		{clicore.StepTurntable, true, p.turntable},
		{clicore.StepReview, true, p.reviewStep},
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
				doc.NeedsKey = &clicore.GenNeedsKey{Provider: pr.Name, Env: pr.KeyEnv, KeyPage: pr.KeyPage, Command: "kiln gen keys set " + pr.Name}
			}
			doc.Error = fmt.Sprintf("step %s: %v", s.name, err)
			a.PrintWarnings(doc.Command, doc.Warnings, o.AsJSON)
			return a.Finish(o.AsJSON, doc, &doc.JSONResult)
		}
		doc.Steps = append(doc.Steps, st)
		p.report(st)
		p.planned = p.planned || st.State == "planned"
		if s.name == p.until {
			break
		}
	}
	doc.DryRun = o.DryRun
	a.PrintWarnings(doc.Command, doc.Warnings, o.AsJSON)
	if o.DryRun {
		a.PrintPreviews(doc.Requests, o.AsJSON)
	}
	return a.Finish(o.AsJSON, doc, &doc.JSONResult)
}

// report prints one step's outcome to a person.
func (p *CharacterRun) report(st clicore.CharacterStep) {
	if p.o.AsJSON {
		return
	}
	line := fmt.Sprintf("%-11s %s", st.Name, st.State)
	if len(st.Outputs) > 0 {
		line += "  " + strings.Join(st.Outputs, ", ")
	}
	if st.Note != "" {
		line += "  (" + st.Note + ")"
	}
	fmt.Fprintln(p.A.Stdout, line)
}

// skip says whether the views can be skipped, and fills their line when so.
func (p *CharacterRun) skip(st *clicore.CharacterStep, paths ...string) bool {
	if p.redo || !clicore.AllExist(paths...) {
		return false
	}
	st.State, st.Outputs, st.Note = "skipped", paths, "output exists; -force redoes it"
	return true
}

func (p *CharacterRun) views(ctx context.Context, r *gen.Runner, t *gen.Turnaround) (clicore.CharacterStep, error) {
	if p.C.Source.Views.Front != "" {
		return p.sourceViews()
	}
	var st clicore.CharacterStep
	var paths []string
	for _, v := range append([]string{"front"}, t.Views...) {
		if path := gen.ViewPath(p.viewsDir, v); !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	// Existing views are kept, so a hand-fixed one survives and only missing views are drawn; say when the character changed since the front was drawn, since the views keep or follow the old one.
	t.Keep = !p.redo
	if t.Keep && (t.Front == "" || clicore.AllExist(paths...)) && clicore.AllExist(paths[0]) && !gen.Current(paths[0], r.ImageRequestKey(t.Requests(nil)[0])) {
		p.doc.Warnings = append(p.doc.Warnings, paths[0]+" was not drawn from this character's current prompt; -force draws the views again")
	}
	if p.skip(&st, paths...) {
		return st, nil
	}
	if p.o.DryRun {
		p.doc.Requests = append(p.doc.Requests, clicore.PreviewTurnaround(r, t, p.viewsDir)...)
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
func (p *CharacterRun) sourceViews() (clicore.CharacterStep, error) {
	files, names := p.C.Source.Views.Files()
	var srcs, outs []string
	for _, n := range names {
		srcs = append(srcs, *files[n])
		outs = append(outs, gen.ViewPath(p.viewsDir, n))
	}
	return p.local(clicore.StepViews, clicore.InputsOf(names, srcs...), "copied from source.views", outs, func() error {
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
func (p *CharacterRun) Mesh(ctx context.Context, r *gen.Runner) (clicore.CharacterStep, error) {
	p.cur = p.model
	var st clicore.CharacterStep
	if p.C.Local() {
		st.State, st.Outputs, st.Note = "skipped", []string{p.model}, "source.mesh"
		return st, nil
	}
	if p.o.DryRun && (p.planned || !clicore.AllExist(gen.ViewPath(p.viewsDir, "front"))) {
		st.State, st.Outputs, st.Note = "planned", []string{p.model}, "image-to-3D job from views/front.png once it is drawn"
		return st, nil
	}
	s, warnings, err := p.A.MeshSpecOf(p.viewsDir, p.o, r, p.C)
	if err != nil {
		return st, err
	}
	key := r.MeshRequestKey(s)
	if !p.o.Force && gen.Current(p.model, key) {
		st.State, st.Outputs, st.Note = "skipped", []string{p.model}, "output is current"
		return st, nil
	}
	if !p.redo && clicore.AllExist(p.model) {
		if prov, err := gen.ReadProvenance(p.model); err == nil && (prov == nil || prov.RequestKey == key) {
			st.State, st.Outputs, st.Note = "skipped", []string{p.model}, "kept: it was not generated by this request or was edited; -force replaces it"
			return st, nil
		}
	}
	p.doc.Warnings = append(p.doc.Warnings, warnings...)
	if p.o.DryRun {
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
	if _, err := climesh.ConvertToGLB(p.model, ""); err != nil {
		return st, fmt.Errorf("kiln cannot load the generated model: %w", err)
	}
	st.State, st.Outputs, st.Note = "ran", []string{p.model}, res.State
	return st, nil
}

// local decides a local step: skipped when its outputs exist and it last ran from the same inputs, planned on -dry-run, else run by do, whose inputs are then recorded.
func (p *CharacterRun) local(step, inputs, note string, outputs []string, do func() error) (clicore.CharacterStep, error) {
	st := clicore.CharacterStep{Note: note}
	if !p.redo && !p.planned && inputs != "" && p.inputs[step] == inputs && clicore.AllExist(outputs...) {
		st.State, st.Outputs = "skipped", outputs
		st.Note = strings.TrimPrefix(note+"; inputs unchanged", "; ")
		return st, nil
	}
	if p.o.DryRun {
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
	return st, os.WriteFile(filepath.Join(p.dir, clicore.StepsFile), append(data, '\n'), 0o644)
}

// runSub is run, reached through a variable because the command table that run looks in holds kiln character itself.
var runSub func(args []string, a *cliassemble2.App) int

func init() { runSub = InternalRun }

// sub runs another kiln command in this process with -json and returns its document's error, if any.
func (p *CharacterRun) sub(args ...string) error {
	_, err := p.subOut(args...)
	return err
}

// subOut is sub that also returns the command's JSON document.
func (p *CharacterRun) subOut(args ...string) ([]byte, error) {
	var out, errOut bytes.Buffer
	sa := *p.A
	sa.Stdin, sa.Stdout, sa.Stderr = strings.NewReader(""), &out, &errOut
	code := runSub(append(args, "-json"), &sa)
	if code == clicore.ExitOK {
		return out.Bytes(), nil
	}
	var doc clicore.JSONResult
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
