package cliassemble2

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
)

var GenCommand = &Command{
	Name:    "gen",
	OutExts: []string{".png", ".glb", ""},
	Args:    "image <prompt...|file.character.yaml> | turnaround <file.character.yaml|prompt...> | model <front.png|views dir> | keys set|list|remove|base <provider> [url]",
	Summary: "Generate concept images and character turnarounds with an OpenAI-compatible images API and 3D models with Tencent Hunyuan 3D, cached so a rerun never pays twice, each file with a provenance sidecar",
	Define:  defineGen,
}

func defineGen(a *App, fs *flag.FlagSet) func(args []string) error {
	o := &clicore.GenOpts{}
	fs.StringVar(&o.Out, "o", "", "image: PNG file (default out/gen/<prompt hash>.png); turnaround: directory of <view>.png (default out/<name>-views); model: .glb file (default <views dir>.glb or <front>.glb)")
	fs.StringVar(&o.Model, "model", "", "provider `model`: an image model such as gpt-image-2 (the default), or hy-3d-3.1 (the default), hy-3d-3.0 or hy-3d-express for model")
	fs.StringVar(&o.Size, "size", "", "image `N|WxH`, such as 1024x1536, or auto (default the character's image.size, else 1024x1536)")
	fs.StringVar(&o.Quality, "quality", "", "image `quality`: low, medium, high or auto (default the character's image.quality, else high)")
	fs.StringVar(&o.Background, "background", "", "image `background`: transparent, opaque or auto; left to the model when empty")
	fs.Var(&o.Refs, "ref", "reference image `file` to edit from (/v1/images/edits) instead of generating from the prompt alone; repeatable")
	fs.StringVar(&o.Front, "front", "", "turnaround: existing front image `file` to draw the other views from instead of generating one")
	fs.StringVar(&o.Views, "views", "", "turnaround: comma-separated `views` to draw: front, back, left, right, left_front, right_front (default the character's views, else front,back,left,right)")
	fs.Var(&o.ViewFlags, "view", "model: extra view `type=url|file` for Hunyuan's multi_view_images (back, left, right, top, bottom, left_front or right_front); a local file is published with "+gen.UploadEnv+"; repeatable")
	fs.BoolVar(&o.Pbr, "pbr", true, "model: ask for PBR materials")
	fs.IntVar(&o.Faces, "faces", 0, "model: target face `count`, 3000-1500000 (0 is the provider's default)")
	fs.StringVar(&o.Format, "format", "GLB", "model: result `format` the provider exports and kiln downloads; GLB is what kiln import and kiln rig read")
	fs.DurationVar(&o.Poll, "poll", 10*time.Second, "model: how often to poll the job (`duration`)")
	fs.StringVar(&o.BaseURL, "base-url", "", "provider base `URL`, overriding KILN_OPENAI_BASE_URL / KILN_HUNYUAN_BASE_URL and kiln gen keys base")
	fs.BoolVar(&o.DryRun, "dry-run", false, "print the requests without sending them or reading a key")
	fs.BoolVar(&o.Force, "force", false, "send the request again even when the output or the cache already holds its result")
	fs.DurationVar(&o.Timeout, "timeout", 30*time.Minute, "give up after this `duration`; a submitted model job is resumed by the next run")
	fs.BoolVar(&o.OpenPage, "open", false, "keys set: open the key page in the browser without asking")
	fs.BoolVar(&o.NoOpen, "no-open", false, "keys set: never offer to open the key page")
	fs.BoolVar(&o.AsJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) == 0 {
			return clicore.Usagef("gen takes an operation: image, turnaround, model or keys")
		}
		op, rest := args[0], args[1:]
		if op == "keys" {
			if len(rest) == 0 {
				return clicore.Usagef("gen keys takes set, list, remove or base")
			}
			op, rest = "keys "+rest[0], rest[1:]
		}
		allowed, ok := clicore.GenFlags[op]
		if !ok {
			return clicore.Usagef("unknown gen operation %q: want image, turnaround, model or keys set|list|remove|base", op)
		}
		var wrong []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "json" && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return clicore.Usagef("gen %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if strings.HasPrefix(op, "keys ") {
			return a.genKeys(op, rest, o)
		}
		o.Size = gen.SquareImageSize(o.Size)
		if err := gen.ValidImageSize(o.Size); err != nil {
			return clicore.Usagef("-size: %v", err)
		}
		if o.Quality != "" && !slices.Contains([]string{"low", "medium", "high", "auto"}, o.Quality) {
			return clicore.Usagef("-quality must be low, medium, high or auto, got %q", o.Quality)
		}
		if o.Background != "" && !slices.Contains([]string{"transparent", "opaque", "auto"}, o.Background) {
			return clicore.Usagef("-background must be transparent, opaque or auto, got %q", o.Background)
		}
		if o.Timeout <= 0 || o.Poll <= 0 {
			return clicore.Usagef("-timeout and -poll must be positive")
		}
		ctx, cancel := context.WithTimeout(context.Background(), o.Timeout)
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
func (a *App) GenRunner(o *clicore.GenOpts, provider string) (*gen.Runner, *climesh.AssetsEnv) {
	x := a.assetsEnv(false)
	r := &gen.Runner{
		Settings:     &gen.Settings{Creds: x.Creds, Getenv: x.Term.Getenv},
		Client:       a.GenClient,
		Cache:        a.GenCache,
		Force:        o.Force,
		DryRun:       o.DryRun,
		PollInterval: o.Poll,
		Now:          a.Clock,
		Log:          func(format string, args ...any) { fmt.Fprintf(a.Stderr, "kiln gen: "+format+"\n", args...) },
	}
	if r.Client == nil {
		r.Client = gen.NewClient()
	}
	if r.Cache == nil {
		r.Cache = gen.DefaultCache()
	}
	if o.BaseURL != "" {
		r.Bases = map[string]string{provider: o.BaseURL}
	}
	if t := x.Term.Getenv(gen.UploadEnv); t != "" {
		r.Uploader = &gen.Uploader{Template: t, Run: a.GenUpload}
	}
	return r, x
}

// genFail finishes a gen run that failed with err, reporting a missing key in needsKey.
func (a *App) genFail(doc *clicore.GenResult, err error, asJSON bool) error {
	if nk, ok := errors.AsType[*gen.NeedsKeyError](err); ok {
		p := nk.Provider
		doc.NeedsKey = &clicore.GenNeedsKey{Provider: p.Name, Env: p.KeyEnv, KeyPage: p.KeyPage, Command: p.SetupCommand()}
	}
	return a.Fail(asJSON, doc, &doc.JSONResult, err)
}

func (a *App) genImage(ctx context.Context, args []string, o *clicore.GenOpts) error {
	doc := &clicore.GenResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "gen"}, Operation: "image", Provider: gen.OpenAI}
	subject, c, err := clicore.SubjectOf(args, doc)
	if err == clicore.ErrReported {
		return a.Finish(o.AsJSON, doc, &doc.JSONResult)
	} else if err != nil {
		return err
	}
	req := &gen.ImageRequest{Model: o.Model, Prompt: subject, Size: o.Size, Quality: o.Quality, Background: o.Background}
	if c != nil {
		// A character's image is its front view, with the turnaround's scaffolding.
		req.Prompt = gen.ViewPrompt(subject, "front", c.Pose, c.Avoid)
		req.Model = clicore.FirstNonEmpty(o.Model, c.Image.Model)
		req.Size = clicore.FirstNonEmpty(o.Size, c.Image.Size)
		req.Quality = clicore.FirstNonEmpty(o.Quality, c.Image.Quality)
	}
	req.Model = clicore.FirstNonEmpty(req.Model, gen.LookupProvider(gen.OpenAI).DefaultModel)
	doc.Model = req.Model
	for _, f := range o.Refs {
		in, err := gen.ReadInput(f, "reference")
		if err != nil {
			return clicore.Usagef("-ref: %v", err)
		}
		req.Refs = append(req.Refs, in)
	}
	out := o.Out
	if out == "" {
		name := "image-" + gen.RequestKey(req.Prompt)[:12]
		if c != nil {
			name = clicore.SlugName(c.Name)
		}
		out = filepath.Join("out", "gen", name+".png")
	}
	if !strings.EqualFold(filepath.Ext(out), ".png") {
		return clicore.Usagef("-o %q must end with .png", out)
	}
	r, _ := a.GenRunner(o, gen.OpenAI)
	if o.DryRun {
		oc, _ := r.OpenAI(false)
		doc.DryRun, doc.Requests = true, []gen.RequestPreview{oc.Preview(req)}
		a.PrintPreviews(doc.Requests, o.AsJSON)
		return a.Finish(o.AsJSON, doc, &doc.JSONResult)
	}
	res, err := r.Image(ctx, req, out)
	if err != nil {
		return a.genFail(doc, err, o.AsJSON)
	}
	doc.Outputs = []gen.Output{*res}
	if !o.AsJSON {
		fmt.Fprintf(a.Stdout, "%s (%s)\n", res.Path, res.State)
	}
	return a.Finish(o.AsJSON, doc, &doc.JSONResult)
}

func (a *App) genTurnaround(ctx context.Context, args []string, o *clicore.GenOpts) error {
	doc := &clicore.GenResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "gen"}, Operation: "turnaround", Provider: gen.OpenAI}
	subject, c, err := clicore.SubjectOf(args, doc)
	if err == clicore.ErrReported {
		return a.Finish(o.AsJSON, doc, &doc.JSONResult)
	} else if err != nil {
		return err
	}
	t, err := clicore.TurnaroundOf(subject, c, o)
	if err != nil {
		return err
	}
	doc.Model = t.Model
	dir := o.Out
	if dir == "" {
		name := "turnaround-" + gen.RequestKey(subject)[:12]
		if c != nil {
			name = clicore.SlugName(c.Name)
		}
		dir = filepath.Join("out", name+"-views")
	}
	if err := clikit.CheckFolderFlag("o", dir); err != nil {
		return err
	}
	r, _ := a.GenRunner(o, gen.OpenAI)
	if o.DryRun {
		doc.DryRun, doc.Requests = true, clicore.PreviewTurnaround(r, t, dir)
		a.PrintPreviews(doc.Requests, o.AsJSON)
		return a.Finish(o.AsJSON, doc, &doc.JSONResult)
	}
	views, err := r.Turnaround(ctx, t, dir)
	doc.Views = views
	if err != nil {
		return a.genFail(doc, err, o.AsJSON)
	}
	if !o.AsJSON {
		for _, v := range views {
			fmt.Fprintf(a.Stdout, "%s\t%s (%s)\n", v.View, v.Path, v.State)
		}
	}
	return a.Finish(o.AsJSON, doc, &doc.JSONResult)
}

// printPreviews shows -dry-run requests to a person; -json carries them in the document.
func (a *App) PrintPreviews(ps []gen.RequestPreview, asJSON bool) {
	if asJSON {
		return
	}
	for _, p := range ps {
		_ = clicore.WriteJSON(a.Stdout, p)
	}
}

// meshSpecOf builds a model request from a front image or a turnaround directory and the -view flags. A directory's other views go along only when an uploader can publish them.
func (a *App) MeshSpecOf(input string, o *clicore.GenOpts, r *gen.Runner, c *gen.Character) (*gen.MeshSpec, []string, error) {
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
	for _, f := range o.ViewFlags {
		typ, val, ok := strings.Cut(f, "=")
		if !ok || val == "" {
			return nil, nil, clicore.Usagef("-view %q: want type=url or type=file", f)
		}
		if !gen.ValidHunyuanView(typ) {
			return nil, nil, clicore.Usagef("-view %q: the type must be %s", f, strings.Join(gen.HunyuanViews, ", "))
		}
		explicit[typ] = true
		if strings.HasPrefix(val, "https://") || strings.HasPrefix(val, "http://") {
			views = append(views, gen.MeshView{Type: typ, URL: val})
			continue
		}
		data, err := os.ReadFile(val)
		if err != nil {
			return nil, nil, clicore.Usagef("-view %s: %v", typ, err)
		}
		views = append(views, gen.MeshView{Type: typ, File: val, Data: data})
	}
	in, err := gen.ReadInput(front, "front")
	if err != nil {
		return nil, nil, clicore.Usagef("front image: %v", err)
	}
	s := &gen.MeshSpec{Model: o.Model, Front: in, EnablePBR: o.Pbr, FaceCount: o.Faces, Format: strings.ToUpper(o.Format)}
	if c != nil {
		s.Model = clicore.FirstNonEmpty(o.Model, c.Mesh.Model)
		if s.FaceCount == 0 {
			s.FaceCount = c.Mesh.Faces
		}
		if c.Mesh.PBR != nil {
			s.EnablePBR = *c.Mesh.PBR
		}
	}
	s.Model = clicore.FirstNonEmpty(s.Model, gen.LookupProvider(gen.Hunyuan).DefaultModel)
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

func (a *App) genModel(ctx context.Context, args []string, o *clicore.GenOpts) error {
	doc := &clicore.GenResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "gen"}, Operation: "model", Provider: gen.Hunyuan}
	if len(args) != 1 {
		return clicore.Usagef("gen model takes one front image or turnaround directory")
	}
	r, _ := a.GenRunner(o, gen.Hunyuan)
	s, warnings, err := a.MeshSpecOf(args[0], o, r, nil)
	if err != nil {
		return err
	}
	doc.Model, doc.Warnings = s.Model, warnings
	out := o.Out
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
		return clicore.Usagef("-o %q must end with .glb", out)
	}
	a.PrintWarnings(doc.Command, doc.Warnings, o.AsJSON)
	if o.DryRun {
		p, err := r.PreviewMesh(s)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		doc.DryRun, doc.Requests = true, []gen.RequestPreview{p}
		a.PrintPreviews(doc.Requests, o.AsJSON)
		return a.Finish(o.AsJSON, doc, &doc.JSONResult)
	}
	res, err := r.Mesh(ctx, s, out)
	if err != nil {
		return a.genFail(doc, err, o.AsJSON)
	}
	doc.Outputs = []gen.Output{*res}
	if s.Format == "GLB" {
		if ds, err := climesh.ConvertToGLB(out, ""); err != nil {
			doc.Diagnostics = ds
			doc.Error = fmt.Sprintf("kiln cannot load the generated model %s: %v", out, err)
		}
	}
	if !o.AsJSON && doc.Error == "" {
		fmt.Fprintf(a.Stdout, "%s (%s)\n", res.Path, res.State)
	}
	return a.Finish(o.AsJSON, doc, &doc.JSONResult)
}

func (a *App) PrintWarnings(cmd string, ws []string, asJSON bool) {
	if asJSON {
		return
	}
	for _, w := range ws {
		fmt.Fprintf(a.Stderr, "kiln %s: %s\n", cmd, w)
	}
}

// genKeys runs keys set, list, remove and base. Like kiln assets key, none of them runs under kiln mcp and a key is never an argument or printed.
func (a *App) genKeys(op string, rest []string, o *clicore.GenOpts) error {
	_, x := a.GenRunner(o, "")
	st := &gen.Settings{Creds: x.Creds, Getenv: x.Term.Getenv}
	if x.Term.Getenv(climesh.McpEnv) != "" {
		return fmt.Errorf("gen %s is for a person at a terminal, not kiln mcp", op)
	}
	doc := clicore.GenKeysResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "gen"}, Keys: []clicore.GenKeyStatus{}}
	if op == "keys list" {
		if len(rest) != 0 {
			return clicore.Usagef("gen keys list takes no arguments")
		}
		for i := range gen.Providers {
			p := &gen.Providers[i]
			k, from := st.Key(p)
			base, baseFrom := st.Base(p)
			s := clicore.GenKeyStatus{Provider: p.Name, Env: p.KeyEnv, Set: k != "", From: from, Base: base, BaseFrom: baseFrom, KeyPage: p.KeyPage}
			if k != "" {
				s.Masked = assets.Mask(k)
			}
			doc.Keys = append(doc.Keys, s)
		}
		if !o.AsJSON {
			tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
			for _, k := range doc.Keys {
				state := "not set"
				if k.Set {
					state = k.Masked + " from " + k.From
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s (%s)\n", k.Provider, state, k.Env, k.Base, k.BaseFrom)
			}
			_ = tw.Flush()
		}
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	if len(rest) == 0 {
		return clicore.Usagef("gen %s takes a provider: %s", op, strings.Join(gen.ProviderNames(), ", "))
	}
	p := gen.LookupProvider(rest[0])
	if p == nil {
		return clicore.Usagef("unknown provider %q: want %s", rest[0], strings.Join(gen.ProviderNames(), ", "))
	}
	switch op {
	case "keys base":
		if len(rest) != 2 {
			return clicore.Usagef("gen keys base takes a provider and a base URL, or default to forget it")
		}
		base := rest[1]
		if base == "default" {
			base = ""
		} else if !strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://") {
			return clicore.Usagef("the base URL must start with https:// or http://, got %q", base)
		}
		if err := st.SetBase(p, base); err != nil {
			return err
		}
		if !o.AsJSON {
			b, from := st.Base(p)
			fmt.Fprintf(a.Stdout, "%s base URL: %s (%s)\n", p.Name, b, from)
		}
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	case "keys remove":
		if len(rest) != 1 {
			return clicore.Usagef("gen keys remove takes one provider")
		}
		from, err := st.RemoveKey(p)
		if err != nil {
			return err
		}
		if !o.AsJSON {
			if len(from) == 0 {
				fmt.Fprintf(a.Stdout, "no stored %s key\n", p.Name)
			} else {
				fmt.Fprintf(a.Stdout, "removed the %s key from the %s\n", p.Name, strings.Join(from, " and the "))
			}
		}
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	if len(rest) != 1 {
		return clicore.Usagef("gen keys set takes one provider and never the key itself, which it reads from the terminal or stdin")
	}
	if o.OpenPage && o.NoOpen {
		return clicore.Usagef("-open and -no-open are mutually exclusive")
	}
	interactive := x.Interactive(o.AsJSON)
	fmt.Fprintf(a.Stderr, "Get a %s key at %s\n", p.Title, p.KeyPage)
	if interactive && !o.NoOpen && (o.OpenPage || a.confirm(x, "Open it in the browser?")) {
		if err := x.Term.Open(p.KeyPage); err != nil {
			fmt.Fprintf(a.Stderr, "Could not open a browser (%v); open the link above.\n", err)
		}
	}
	var key string
	var err error
	if interactive {
		fmt.Fprint(a.Stderr, "Paste the key (input hidden): ")
		key, err = x.Term.ReadSecret()
		fmt.Fprintln(a.Stderr)
	} else {
		key, err = x.Term.ReadLine()
	}
	if err != nil {
		doc.Error = "reading the key: " + err.Error()
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	if key = strings.TrimSpace(key); key == "" {
		doc.Error = "no key given"
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	where, err := st.SetKey(p, key)
	if err != nil {
		return err
	}
	if where == assets.FromFile {
		fmt.Fprintf(a.Stderr, "Saved %s key %s to %s. No keychain is available, so it is stored as plain text, readable only by you.\n", p.Name, assets.Mask(key), x.Creds.CredentialsFile())
	} else {
		fmt.Fprintf(a.Stderr, "Saved %s key %s to the system keychain.\n", p.Name, assets.Mask(key))
	}
	return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
}
