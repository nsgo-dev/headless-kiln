package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/assets"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/gen"
)

var genCommand = &command{
	name:    "gen",
	args:    "image <prompt...|file.character.yaml> | turnaround <file.character.yaml|prompt...> | model <front.png|views dir> | keys set|list|remove|base <provider> [url]",
	summary: "Generate concept images and character turnarounds with an OpenAI-compatible images API and 3D models with Tencent Hunyuan 3D, cached so a rerun never pays twice, each file with a provenance sidecar",
	define:  defineGen,
}

// genFlags are the flags each gen operation takes, besides -json.
var genFlags = map[string][]string{
	"image":       {"o", "model", "size", "quality", "background", "ref", "base-url", "dry-run", "force", "timeout"},
	"turnaround":  {"o", "model", "size", "quality", "ref", "front", "views", "base-url", "dry-run", "force", "timeout"},
	"model":       {"o", "model", "view", "pbr", "faces", "format", "poll", "base-url", "dry-run", "force", "timeout"},
	"keys set":    {"open", "no-open"},
	"keys list":   {},
	"keys remove": {},
	"keys base":   {},
}

// genResult is the -json document of kiln gen image, turnaround and model.
type genResult struct {
	result
	Operation string               `json:"operation"`
	Provider  string               `json:"provider"`
	Model     string               `json:"model"`
	Outputs   []gen.Output         `json:"outputs,omitempty"`
	Views     []gen.ViewOutput     `json:"views,omitempty"`
	DryRun    bool                 `json:"dryRun,omitempty"`
	Requests  []gen.RequestPreview `json:"requests,omitempty"`
	NeedsKey  *genNeedsKey         `json:"needsKey,omitempty"`
	Warnings  []string             `json:"warnings,omitempty"`
}

// genNeedsKey tells a person, or an agent relaying to one, how to give kiln a provider's key.
type genNeedsKey struct {
	Provider string `json:"provider"`
	Env      string `json:"env"`
	KeyPage  string `json:"keyPage"`
	Command  string `json:"command"`
}

// genOpts are the parsed flags of one gen run.
type genOpts struct {
	out, model, size, quality, background, front, views, baseURL, format string
	refs, viewFlags                                                      multiFlag
	pbr, dryRun, force, asJSON, openPage, noOpen                         bool
	faces                                                                int
	poll, timeout                                                        time.Duration
}

// multiFlag is a repeatable string flag.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func defineGen(a *app, fs *flag.FlagSet) func(args []string) error {
	o := &genOpts{}
	fs.StringVar(&o.out, "o", "", "image: PNG file (default out/gen/<prompt hash>.png); turnaround: directory of <view>.png (default out/<name>-views); model: .glb file (default <views dir>.glb or <front>.glb)")
	fs.StringVar(&o.model, "model", "", "provider `model`: an image model such as gpt-image-2 (the default), or hy-3d-3.1 (the default), hy-3d-3.0 or hy-3d-express for model")
	fs.StringVar(&o.size, "size", "", "image `WxH`, such as 1024x1536, or auto (default the character's image.size, else 1024x1536)")
	fs.StringVar(&o.quality, "quality", "", "image `quality`: low, medium, high or auto (default the character's image.quality, else high)")
	fs.StringVar(&o.background, "background", "", "image `background`: transparent, opaque or auto; left to the model when empty")
	fs.Var(&o.refs, "ref", "reference image `file` to edit from (/v1/images/edits) instead of generating from the prompt alone; repeatable")
	fs.StringVar(&o.front, "front", "", "turnaround: existing front image `file` to draw the other views from instead of generating one")
	fs.StringVar(&o.views, "views", "", "turnaround: comma-separated `views` to draw: front, back, left, right, left_front, right_front (default the character's views, else front,back,left,right)")
	fs.Var(&o.viewFlags, "view", "model: extra view `type=url|file` for Hunyuan's multi_view_images (back, left, right, top, bottom, left_front or right_front); a local file is published with "+gen.UploadEnv+"; repeatable")
	fs.BoolVar(&o.pbr, "pbr", true, "model: ask for PBR materials")
	fs.IntVar(&o.faces, "faces", 0, "model: target face `count`, 3000-1500000 (0 is the provider's default)")
	fs.StringVar(&o.format, "format", "GLB", "model: result `format` the provider exports and kiln downloads; GLB is what kiln import and kiln rig read")
	fs.DurationVar(&o.poll, "poll", 10*time.Second, "model: how often to poll the job (`duration`)")
	fs.StringVar(&o.baseURL, "base-url", "", "provider base `URL`, overriding KILN_OPENAI_BASE_URL / KILN_HUNYUAN_BASE_URL and kiln gen keys base")
	fs.BoolVar(&o.dryRun, "dry-run", false, "print the requests without sending them or reading a key")
	fs.BoolVar(&o.force, "force", false, "send the request again even when the output or the cache already holds its result")
	fs.DurationVar(&o.timeout, "timeout", 30*time.Minute, "give up after this `duration`; a submitted model job is resumed by the next run")
	fs.BoolVar(&o.openPage, "open", false, "keys set: open the key page in the browser without asking")
	fs.BoolVar(&o.noOpen, "no-open", false, "keys set: never offer to open the key page")
	fs.BoolVar(&o.asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) == 0 {
			return usagef("gen takes an operation: image, turnaround, model or keys")
		}
		op, rest := args[0], args[1:]
		if op == "keys" {
			if len(rest) == 0 {
				return usagef("gen keys takes set, list, remove or base")
			}
			op, rest = "keys "+rest[0], rest[1:]
		}
		allowed, ok := genFlags[op]
		if !ok {
			return usagef("unknown gen operation %q: want image, turnaround, model or keys set|list|remove|base", op)
		}
		var wrong []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "json" && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return usagef("gen %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if strings.HasPrefix(op, "keys ") {
			return a.genKeys(op, rest, o)
		}
		if err := gen.ValidImageSize(o.size); err != nil {
			return usagef("-size: %v", err)
		}
		if o.quality != "" && !slices.Contains([]string{"low", "medium", "high", "auto"}, o.quality) {
			return usagef("-quality must be low, medium, high or auto, got %q", o.quality)
		}
		if o.background != "" && !slices.Contains([]string{"transparent", "opaque", "auto"}, o.background) {
			return usagef("-background must be transparent, opaque or auto, got %q", o.background)
		}
		if o.timeout <= 0 || o.poll <= 0 {
			return usagef("-timeout and -poll must be positive")
		}
		ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
		defer cancel()
		switch op {
		case "image":
			return a.genImage(ctx, rest, o)
		case "turnaround":
			return a.genTurnaround(ctx, rest, o)
		default:
			return a.genModel(ctx, rest, o)
		}
	}
}

// genRunner builds the runner of one gen run from the app's injected parts.
func (a *app) genRunner(o *genOpts, provider string) (*gen.Runner, *assetsEnv) {
	x := a.assetsEnv(false)
	r := &gen.Runner{
		Settings:     &gen.Settings{Creds: x.creds, Getenv: x.term.getenv},
		Client:       a.genClient,
		Cache:        a.genCache,
		Force:        o.force,
		DryRun:       o.dryRun,
		PollInterval: o.poll,
		Now:          a.clock,
		Log:          func(format string, args ...any) { fmt.Fprintf(a.stderr, "kiln gen: "+format+"\n", args...) },
	}
	if r.Client == nil {
		r.Client = gen.NewClient()
	}
	if r.Cache == nil {
		r.Cache = gen.DefaultCache()
	}
	if o.baseURL != "" {
		r.Bases = map[string]string{provider: o.baseURL}
	}
	if t := x.term.getenv(gen.UploadEnv); t != "" {
		r.Uploader = &gen.Uploader{Template: t, Run: a.genUpload}
	}
	return r, x
}

// genFail finishes a gen run that failed with err, reporting a missing key in needsKey.
func (a *app) genFail(doc *genResult, err error, asJSON bool) error {
	if nk, ok := errors.AsType[*gen.NeedsKeyError](err); ok {
		p := nk.Provider
		doc.NeedsKey = &genNeedsKey{Provider: p.Name, Env: p.KeyEnv, KeyPage: p.KeyPage, Command: "kiln gen keys set " + p.Name}
	}
	doc.Error = err.Error()
	return a.finish(asJSON, doc, &doc.result)
}

// loadCharacter reads a *.character.yaml, reporting its diagnostics.
func loadCharacter(path string) (*gen.Character, []diag.Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	c, ds := gen.ParseCharacter(path, data)
	return c, ds, nil
}

func isCharacterFile(args []string) bool {
	return len(args) == 1 && strings.HasSuffix(strings.ToLower(args[0]), ".character.yaml")
}

// subjectOf returns the subject of the prompts and the character, if args name one.
func subjectOf(args []string, doc *genResult) (string, *gen.Character, error) {
	if len(args) == 0 {
		return "", nil, usagef("gen %s takes a prompt or a *.character.yaml file", doc.Operation)
	}
	if !isCharacterFile(args) {
		return strings.TrimSpace(strings.Join(args, " ")), nil, nil
	}
	c, ds, err := loadCharacter(args[0])
	if err != nil {
		return "", nil, err
	}
	if len(ds) > 0 {
		doc.Diagnostics = ds
		return "", nil, errReported
	}
	return c.Subject(), c, nil
}

func (a *app) genImage(ctx context.Context, args []string, o *genOpts) error {
	doc := &genResult{result: result{Version: jsonVersion, Command: "gen"}, Operation: "image", Provider: gen.OpenAI}
	subject, c, err := subjectOf(args, doc)
	if err == errReported {
		return a.finish(o.asJSON, doc, &doc.result)
	} else if err != nil {
		return err
	}
	req := &gen.ImageRequest{Model: o.model, Prompt: subject, Size: o.size, Quality: o.quality, Background: o.background}
	if c != nil {
		// A character's image is its front view, with the turnaround's scaffolding.
		req.Prompt = gen.ViewPrompt(subject, "front", c.Pose, c.Avoid)
		req.Model = firstNonEmpty(o.model, c.Image.Model)
		req.Size = firstNonEmpty(o.size, c.Image.Size)
		req.Quality = firstNonEmpty(o.quality, c.Image.Quality)
	}
	req.Model = firstNonEmpty(req.Model, gen.LookupProvider(gen.OpenAI).DefaultModel)
	doc.Model = req.Model
	for _, f := range o.refs {
		in, err := gen.ReadInput(f, "reference")
		if err != nil {
			return usagef("-ref: %v", err)
		}
		req.Refs = append(req.Refs, in)
	}
	out := o.out
	if out == "" {
		name := "image-" + gen.RequestKey(req.Prompt)[:12]
		if c != nil {
			name = slugName(c.Name)
		}
		out = filepath.Join("out", "gen", name+".png")
	}
	if !strings.EqualFold(filepath.Ext(out), ".png") {
		return usagef("-o %q must end with .png", out)
	}
	r, _ := a.genRunner(o, gen.OpenAI)
	if o.dryRun {
		oc, _ := r.OpenAI(false)
		doc.DryRun, doc.Requests = true, []gen.RequestPreview{oc.Preview(req)}
		a.printPreviews(doc.Requests, o.asJSON)
		return a.finish(o.asJSON, doc, &doc.result)
	}
	res, err := r.Image(ctx, req, out)
	if err != nil {
		return a.genFail(doc, err, o.asJSON)
	}
	doc.Outputs = []gen.Output{*res}
	if !o.asJSON {
		fmt.Fprintf(a.stdout, "%s (%s)\n", res.Path, res.State)
	}
	return a.finish(o.asJSON, doc, &doc.result)
}

// turnaroundOf builds the turnaround a gen turnaround or kiln character run draws.
func turnaroundOf(subject string, c *gen.Character, o *genOpts) (*gen.Turnaround, error) {
	t := &gen.Turnaround{Subject: subject, Model: o.model, Size: o.size, Quality: o.quality, Front: o.front, Views: gen.DefaultViews}
	if c != nil {
		t.Pose, t.Avoid, t.Views = c.Pose, c.Avoid, c.Views
		t.Model = firstNonEmpty(o.model, c.Image.Model)
		t.Size = firstNonEmpty(o.size, c.Image.Size)
		t.Quality = firstNonEmpty(o.quality, c.Image.Quality)
	}
	t.Model = firstNonEmpty(t.Model, gen.LookupProvider(gen.OpenAI).DefaultModel)
	t.Size = firstNonEmpty(t.Size, gen.DefaultImageSize)
	t.Quality = firstNonEmpty(t.Quality, gen.DefaultQuality)
	if o.views != "" {
		t.Views = nil
		for v := range strings.SplitSeq(o.views, ",") {
			v = strings.TrimSpace(v)
			if !slices.Contains(gen.CharacterViews, v) {
				return nil, usagef("-views: unknown view %q; want %s", v, strings.Join(gen.CharacterViews, ", "))
			}
			t.Views = append(t.Views, v)
		}
	}
	for _, f := range o.refs {
		in, err := gen.ReadInput(f, "reference")
		if err != nil {
			return nil, usagef("-ref: %v", err)
		}
		t.Refs = append(t.Refs, in)
	}
	return t, nil
}

func (a *app) genTurnaround(ctx context.Context, args []string, o *genOpts) error {
	doc := &genResult{result: result{Version: jsonVersion, Command: "gen"}, Operation: "turnaround", Provider: gen.OpenAI}
	subject, c, err := subjectOf(args, doc)
	if err == errReported {
		return a.finish(o.asJSON, doc, &doc.result)
	} else if err != nil {
		return err
	}
	t, err := turnaroundOf(subject, c, o)
	if err != nil {
		return err
	}
	doc.Model = t.Model
	dir := o.out
	if dir == "" {
		name := "turnaround-" + gen.RequestKey(subject)[:12]
		if c != nil {
			name = slugName(c.Name)
		}
		dir = filepath.Join("out", name+"-views")
	}
	r, _ := a.genRunner(o, gen.OpenAI)
	if o.dryRun {
		doc.DryRun, doc.Requests = true, previewTurnaround(r, t, dir)
		a.printPreviews(doc.Requests, o.asJSON)
		return a.finish(o.asJSON, doc, &doc.result)
	}
	views, err := r.Turnaround(ctx, t, dir)
	doc.Views = views
	if err != nil {
		return a.genFail(doc, err, o.asJSON)
	}
	if !o.asJSON {
		for _, v := range views {
			fmt.Fprintf(a.stdout, "%s\t%s (%s)\n", v.View, v.Path, v.State)
		}
	}
	return a.finish(o.asJSON, doc, &doc.result)
}

// previewTurnaround lists the requests a turnaround into dir sends, the edits naming the front image they wait for.
func previewTurnaround(r *gen.Runner, t *gen.Turnaround, dir string) []gen.RequestPreview {
	oc, _ := r.OpenAI(false)
	var out []gen.RequestPreview
	for _, req := range t.Pending(dir) {
		out = append(out, oc.Preview(req))
	}
	return out
}

// printPreviews shows -dry-run requests to a person; -json carries them in the document.
func (a *app) printPreviews(ps []gen.RequestPreview, asJSON bool) {
	if asJSON {
		return
	}
	for _, p := range ps {
		_ = writeJSON(a.stdout, p)
	}
}

// meshSpecOf builds a model request from a front image or a turnaround directory and the -view flags. A directory's other views go along only when an uploader can publish them.
func (a *app) meshSpecOf(input string, o *genOpts, r *gen.Runner, c *gen.Character) (*gen.MeshSpec, []string, error) {
	var warnings []string
	front := input
	var dirViews []gen.MeshView
	if st, err := os.Stat(input); err == nil && st.IsDir() {
		front = gen.ViewPath(input, "front")
		for _, v := range gen.HunyuanViews {
			p := gen.ViewPath(input, v)
			data, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			dirViews = append(dirViews, gen.MeshView{Type: v, File: p, Data: data})
		}
	}
	explicit := map[string]bool{}
	var views []gen.MeshView
	for _, f := range o.viewFlags {
		typ, val, ok := strings.Cut(f, "=")
		if !ok || val == "" {
			return nil, nil, usagef("-view %q: want type=url or type=file", f)
		}
		if !gen.ValidHunyuanView(typ) {
			return nil, nil, usagef("-view %q: the type must be %s", f, strings.Join(gen.HunyuanViews, ", "))
		}
		explicit[typ] = true
		if strings.HasPrefix(val, "https://") || strings.HasPrefix(val, "http://") {
			views = append(views, gen.MeshView{Type: typ, URL: val})
			continue
		}
		data, err := os.ReadFile(val)
		if err != nil {
			return nil, nil, usagef("-view %s: %v", typ, err)
		}
		views = append(views, gen.MeshView{Type: typ, File: val, Data: data})
	}
	in, err := gen.ReadInput(front, "front")
	if err != nil {
		return nil, nil, usagef("front image: %v", err)
	}
	s := &gen.MeshSpec{Model: o.model, Front: in, EnablePBR: o.pbr, FaceCount: o.faces, Format: strings.ToUpper(o.format)}
	if c != nil {
		s.Model = firstNonEmpty(o.model, c.Mesh.Model)
		if s.FaceCount == 0 {
			s.FaceCount = c.Mesh.Faces
		}
		if c.Mesh.PBR != nil {
			s.EnablePBR = *c.Mesh.PBR
		}
	}
	s.Model = firstNonEmpty(s.Model, gen.LookupProvider(gen.Hunyuan).DefaultModel)
	if c != nil && s.FaceCount == 0 && s.Model != "hy-3d-express" {
		s.FaceCount = gen.DefaultCharFaces
	}
	s.Views = views
	var skipped []string
	for _, v := range dirViews {
		if explicit[v.Type] || s.Model == "hy-3d-express" {
			continue
		}
		if r.Uploader == nil {
			skipped = append(skipped, v.Type)
			continue
		}
		s.Views = append(s.Views, v)
	}
	if len(skipped) > 0 {
		warnings = append(warnings, fmt.Sprintf("sending only the front: Hunyuan takes the %s views only as URLs; pass -view <type>=<url> or set %s to publish them", strings.Join(skipped, ", "), gen.UploadEnv))
	}
	return s, warnings, nil
}

func (a *app) genModel(ctx context.Context, args []string, o *genOpts) error {
	doc := &genResult{result: result{Version: jsonVersion, Command: "gen"}, Operation: "model", Provider: gen.Hunyuan}
	if len(args) != 1 {
		return usagef("gen model takes one front image or turnaround directory")
	}
	r, _ := a.genRunner(o, gen.Hunyuan)
	s, warnings, err := a.meshSpecOf(args[0], o, r, nil)
	if err != nil {
		return err
	}
	doc.Model, doc.Warnings = s.Model, warnings
	out := o.out
	if out == "" {
		// The model goes beside its input: a front image's extension, not a dot in a directory's name, gives way to .glb.
		in := filepath.Clean(args[0])
		if fi, err := os.Stat(in); err == nil && fi.IsDir() {
			if b := filepath.Base(in); b == "." || b == ".." {
				if abs, err := filepath.Abs(in); err == nil {
					in = abs
				}
			}
			out = in + ".glb"
		} else {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".glb"
		}
	}
	if s.Format == "GLB" && !strings.EqualFold(filepath.Ext(out), ".glb") {
		return usagef("-o %q must end with .glb", out)
	}
	a.printWarnings(doc.Command, doc.Warnings, o.asJSON)
	if o.dryRun {
		p, err := r.PreviewMesh(s)
		if err != nil {
			return usagef("%v", err)
		}
		doc.DryRun, doc.Requests = true, []gen.RequestPreview{p}
		a.printPreviews(doc.Requests, o.asJSON)
		return a.finish(o.asJSON, doc, &doc.result)
	}
	res, err := r.Mesh(ctx, s, out)
	if err != nil {
		return a.genFail(doc, err, o.asJSON)
	}
	doc.Outputs = []gen.Output{*res}
	if s.Format == "GLB" {
		if ds, err := convertToGLB(out, ""); err != nil {
			doc.Diagnostics = ds
			doc.Error = fmt.Sprintf("kiln cannot load the generated model %s: %v", out, err)
		}
	}
	if !o.asJSON && doc.Error == "" {
		fmt.Fprintf(a.stdout, "%s (%s)\n", res.Path, res.State)
	}
	return a.finish(o.asJSON, doc, &doc.result)
}

func (a *app) printWarnings(cmd string, ws []string, asJSON bool) {
	if asJSON {
		return
	}
	for _, w := range ws {
		fmt.Fprintf(a.stderr, "kiln %s: %s\n", cmd, w)
	}
}

type genKeyStatus struct {
	Provider string `json:"provider"`
	Env      string `json:"env"`
	Set      bool   `json:"set"`
	From     string `json:"from,omitempty"`
	Masked   string `json:"masked,omitempty"`
	Base     string `json:"base"`
	BaseFrom string `json:"baseFrom"`
	KeyPage  string `json:"keyPage"`
}

type genKeysResult struct {
	result
	Keys []genKeyStatus `json:"keys"`
}

// genKeys runs keys set, list, remove and base. Like kiln assets key, none of them runs under kiln mcp and a key is never an argument or printed.
func (a *app) genKeys(op string, rest []string, o *genOpts) error {
	_, x := a.genRunner(o, "")
	st := &gen.Settings{Creds: x.creds, Getenv: x.term.getenv}
	if x.term.getenv(mcpEnv) != "" {
		return fmt.Errorf("gen %s is for a person at a terminal, not kiln mcp", op)
	}
	doc := genKeysResult{result: result{Version: jsonVersion, Command: "gen"}, Keys: []genKeyStatus{}}
	if op == "keys list" {
		if len(rest) != 0 {
			return usagef("gen keys list takes no arguments")
		}
		for i := range gen.Providers {
			p := &gen.Providers[i]
			k, from := st.Key(p)
			base, baseFrom := st.Base(p)
			s := genKeyStatus{Provider: p.Name, Env: p.KeyEnv, Set: k != "", From: from, Base: base, BaseFrom: baseFrom, KeyPage: p.KeyPage}
			if k != "" {
				s.Masked = assets.Mask(k)
			}
			doc.Keys = append(doc.Keys, s)
		}
		if !o.asJSON {
			tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
			for _, k := range doc.Keys {
				state := "not set"
				if k.Set {
					state = k.Masked + " from " + k.From
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s (%s)\n", k.Provider, state, k.Env, k.Base, k.BaseFrom)
			}
			_ = tw.Flush()
		}
		return a.finish(o.asJSON, &doc, &doc.result)
	}
	if len(rest) == 0 {
		return usagef("gen %s takes a provider: %s", op, strings.Join(gen.ProviderNames(), ", "))
	}
	p := gen.LookupProvider(rest[0])
	if p == nil {
		return usagef("unknown provider %q: want %s", rest[0], strings.Join(gen.ProviderNames(), ", "))
	}
	switch op {
	case "keys base":
		if len(rest) != 2 {
			return usagef("gen keys base takes a provider and a base URL, or default to forget it")
		}
		base := rest[1]
		if base == "default" {
			base = ""
		} else if !strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://") {
			return usagef("the base URL must start with https:// or http://, got %q", base)
		}
		if err := st.SetBase(p, base); err != nil {
			return err
		}
		if !o.asJSON {
			b, from := st.Base(p)
			fmt.Fprintf(a.stdout, "%s base URL: %s (%s)\n", p.Name, b, from)
		}
		return a.finish(o.asJSON, &doc, &doc.result)
	case "keys remove":
		if len(rest) != 1 {
			return usagef("gen keys remove takes one provider")
		}
		from, err := st.RemoveKey(p)
		if err != nil {
			return err
		}
		if !o.asJSON {
			if len(from) == 0 {
				fmt.Fprintf(a.stdout, "no stored %s key\n", p.Name)
			} else {
				fmt.Fprintf(a.stdout, "removed the %s key from the %s\n", p.Name, strings.Join(from, " and the "))
			}
		}
		return a.finish(o.asJSON, &doc, &doc.result)
	}
	if len(rest) != 1 {
		return usagef("gen keys set takes one provider and never the key itself, which it reads from the terminal or stdin")
	}
	if o.openPage && o.noOpen {
		return usagef("-open and -no-open are mutually exclusive")
	}
	interactive := x.interactive(o.asJSON)
	fmt.Fprintf(a.stderr, "Get a %s key at %s\n", p.Title, p.KeyPage)
	if interactive && !o.noOpen && (o.openPage || a.confirm(x, "Open it in the browser?")) {
		if err := x.term.open(p.KeyPage); err != nil {
			fmt.Fprintf(a.stderr, "Could not open a browser (%v); open the link above.\n", err)
		}
	}
	var key string
	var err error
	if interactive {
		fmt.Fprint(a.stderr, "Paste the key (input hidden): ")
		key, err = x.term.readSecret()
		fmt.Fprintln(a.stderr)
	} else {
		key, err = x.term.readLine()
	}
	if err != nil {
		doc.Error = "reading the key: " + err.Error()
		return a.finish(o.asJSON, &doc, &doc.result)
	}
	if key = strings.TrimSpace(key); key == "" {
		doc.Error = "no key given"
		return a.finish(o.asJSON, &doc, &doc.result)
	}
	where, err := st.SetKey(p, key)
	if err != nil {
		return err
	}
	if where == assets.FromFile {
		fmt.Fprintf(a.stderr, "Saved %s key %s to %s. No keychain is available, so it is stored as plain text, readable only by you.\n", p.Name, assets.Mask(key), x.creds.CredentialsFile())
	} else {
		fmt.Fprintf(a.stderr, "Saved %s key %s to the system keychain.\n", p.Name, assets.Mask(key))
	}
	return a.finish(o.asJSON, &doc, &doc.result)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// slugName turns a character's name into a file name: lower case letters, digits and hyphens.
func slugName(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.TrimSuffix(b.String(), "-")
	if s == "" {
		return "character"
	}
	return s
}
