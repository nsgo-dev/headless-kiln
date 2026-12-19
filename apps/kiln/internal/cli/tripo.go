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
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/assets"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/gen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneinspect"
)

var tripoCommand = &command{
	name:    "tripo",
	args:    "text <prompt...> | image <file|url> | multiview <front> <left|-> [<back|-> [<right|->]] | task <task_id> | balance | login | logout",
	summary: "Generate 3D models with Tripo from a prompt, an image or multiview images, cached and with a provenance sidecar like kiln gen, fetch a task by id, show the balance, and sign in by browser or with a pasted key",
	define:  defineTripo,
}

// tripoGenFlags are the flags every generation operation takes; tripoFlags add each operation's own.
var tripoGenFlags = []string{"o", "model", "seed", "texture-seed", "face-limit", "texture", "pbr", "texture-quality", "geometry-quality", "quad", "smart-low-poly", "auto-size", "region", "base-url", "poll", "timeout", "dry-run", "force"}

var tripoFlags = map[string][]string{
	"text":      append(slices.Clone(tripoGenFlags), "negative", "image-seed"),
	"image":     append(slices.Clone(tripoGenFlags), "autofix"),
	"multiview": tripoGenFlags,
	"task":      {"o", "wait", "region", "base-url", "poll", "timeout"},
	"balance":   {"region", "base-url"},
	"login":     {"region", "key", "no-wait"},
	"logout":    {},
}

type tripoOpts struct {
	out, model, negative, textureQuality, geometryQuality, region, baseURL string
	seed, textureSeed, imageSeed, faceLimit                                int
	texture, pbr, quad, smartLowPoly, autoSize, autofix                    bool
	wait, key, noWait, dryRun, force, asJSON                               bool
	poll, timeout                                                          time.Duration
	set                                                                    map[string]bool
}

// tripoResult is the -json document of kiln tripo.
type tripoResult struct {
	result
	Operation string              `json:"operation"`
	Region    string              `json:"region,omitempty"`
	Model     string              `json:"model,omitempty"`
	TaskID    string              `json:"taskId,omitempty"`
	Task      *gen.TripoTask      `json:"task,omitempty"`
	Output    *gen.Output         `json:"output,omitempty"`
	Mesh      *tripoMesh          `json:"mesh,omitempty"`
	Balance   *gen.TripoBalance   `json:"balance,omitempty"`
	Login     *tripoLogin         `json:"login,omitempty"`
	DryRun    bool                `json:"dryRun,omitempty"`
	Request   *gen.RequestPreview `json:"request,omitempty"`
	NeedsKey  *genNeedsKey        `json:"needsKey,omitempty"`
}

// tripoMesh is what kiln measured on the model it loaded back.
type tripoMesh struct {
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
	Meshes    int `json:"meshes"`
	Materials int `json:"materials"`
}

// tripoLogin reports a sign-in. The device code and the key never appear in it.
type tripoLogin struct {
	// Status is approved, pending, denied, expired or unavailable, or stored for a pasted key.
	Status          string `json:"status"`
	VerificationURL string `json:"verificationUrl,omitempty"`
	UserCode        string `json:"userCode,omitempty"`
	Expires         string `json:"expires,omitempty"`
	Stored          string `json:"stored,omitempty"`
	Masked          string `json:"masked,omitempty"`
	KeyPage         string `json:"keyPage"`
}

func defineTripo(a *app, fs *flag.FlagSet) func(args []string) error {
	o := &tripoOpts{}
	fs.StringVar(&o.out, "o", "", "text, image, multiview: .glb file (default out/tripo/<operation>-<request hash>.glb); task: where to write the task's model")
	fs.StringVar(&o.model, "model", gen.TripoH31, "Tripo `model`: H series "+gen.TripoH31+" or "+gen.TripoH30+", or P series "+gen.TripoP2+" or "+gen.TripoP1+", which have clean low-poly topology")
	fs.StringVar(&o.negative, "negative", "", "text: what the model should not show, at most 255 characters (negative_prompt)")
	fs.IntVar(&o.seed, "seed", 0, "geometry seed (model_seed): the same seed and input give the same mesh")
	fs.IntVar(&o.textureSeed, "texture-seed", 0, "texture seed (texture_seed)")
	fs.IntVar(&o.imageSeed, "image-seed", 0, "text: seed of the image Tripo draws from the prompt first (image_seed)")
	fs.IntVar(&o.faceLimit, "face-limit", 0, "maximum face `count` (face_limit), within the model's documented range; 0 leaves it to Tripo")
	fs.BoolVar(&o.texture, "texture", true, "generate textures; -texture=false gives bare geometry and turns PBR off")
	fs.BoolVar(&o.pbr, "pbr", true, "generate PBR material maps")
	fs.StringVar(&o.textureQuality, "texture-quality", "", "texture `quality`: fast, standard, detailed or extreme (8K, billed extra); Tripo's default is standard")
	fs.StringVar(&o.geometryQuality, "geometry-quality", "", "H series geometry `quality`: standard or detailed")
	fs.BoolVar(&o.quad, "quad", false, "quad mesh; an H series quad mesh comes as FBX, which kiln writes with the .fbx extension and does not load back")
	fs.BoolVar(&o.smartLowPoly, "smart-low-poly", false, "H series: hand-crafted style low-poly topology (smart_low_poly)")
	fs.BoolVar(&o.autoSize, "auto-size", false, "scale the model to real-world size in metres (auto_size)")
	fs.BoolVar(&o.autofix, "autofix", false, "image: let Tripo enhance a low-quality image first (enable_image_autofix)")
	fs.StringVar(&o.region, "region", "", "Tripo `region` the key belongs to: ov (international, openapi.tripo3d.ai) or cn (China mainland, openapi.tripo3d.com); default KILN_TRIPO_REGION, TRIPO_REGION, the region stored at login, else ov")
	fs.StringVar(&o.baseURL, "base-url", "", "API base `URL`, overriding KILN_TRIPO_BASE_URL, kiln gen keys base and the region's")
	fs.DurationVar(&o.poll, "poll", 2*time.Second, "how often to poll the task at first (`duration`); kiln backs off to 15s while it does not change")
	fs.DurationVar(&o.timeout, "timeout", 10*time.Minute, "stop waiting after this `duration`; the task stays at Tripo, and a rerun or kiln tripo task fetches it without paying again")
	fs.BoolVar(&o.wait, "wait", false, "task: wait until the task ends")
	fs.BoolVar(&o.key, "key", false, "login: read a key from the terminal or stdin instead of signing in in the browser")
	fs.BoolVar(&o.noWait, "no-wait", false, "login: print the sign-in link and code and return; the next kiln tripo login finishes it")
	fs.BoolVar(&o.dryRun, "dry-run", false, "print the create request without uploading, sending it or reading a key")
	fs.BoolVar(&o.force, "force", false, "create a new task even when the output or the cache already holds this request's result")
	fs.BoolVar(&o.asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) == 0 {
			return usagef("tripo takes an operation: text, image, multiview, task, balance, login or logout")
		}
		op, rest := args[0], args[1:]
		allowed, ok := tripoFlags[op]
		if !ok {
			return usagef("unknown tripo operation %q: want text, image, multiview, task, balance, login or logout", op)
		}
		o.set = map[string]bool{}
		var wrong []string
		fs.Visit(func(f *flag.Flag) {
			o.set[f.Name] = true
			if f.Name != "json" && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return usagef("tripo %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if o.region != "" && !slices.Contains(gen.TripoRegions, o.region) {
			return usagef("-region must be ov or cn, got %q", o.region)
		}
		if o.timeout <= 0 || o.poll <= 0 {
			return usagef("-timeout and -poll must be positive")
		}
		doc := &tripoResult{result: result{Version: jsonVersion, Command: "tripo"}, Operation: op}
		switch op {
		case "login":
			return a.tripoLogin(rest, o, doc)
		case "logout":
			return a.tripoLogout(rest, o, doc)
		}
		r, _ := a.genRunner(&genOpts{force: o.force, dryRun: o.dryRun, poll: o.poll, baseURL: o.baseURL}, gen.Tripo)
		r.Log = func(format string, args ...any) { fmt.Fprintf(a.stderr, "kiln tripo: "+format+"\n", args...) }
		r.Settings.Region = o.region
		region, _, err := r.Settings.TripoRegion()
		if err != nil {
			return usagef("%v", err)
		}
		doc.Region = region
		ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
		defer cancel()
		switch op {
		case "balance":
			return a.tripoBalance(ctx, r, rest, o, doc)
		case "task":
			return a.tripoTask(ctx, r, rest, o, doc)
		}
		return a.tripoGenerate(ctx, r, op, rest, o, doc)
	}
}

// tripoSpecOf builds the request of a text, image or multiview run from its arguments and flags.
func tripoSpecOf(op string, args []string, o *tripoOpts) (*gen.TripoSpec, error) {
	s := &gen.TripoSpec{Operation: map[string]string{"text": gen.TripoText, "image": gen.TripoImage, "multiview": gen.TripoMultiview}[op], Model: o.model,
		FaceLimit: o.faceLimit, TextureQuality: o.textureQuality, GeometryQuality: o.geometryQuality, Quad: o.quad, SmartLowPoly: o.smartLowPoly, AutoSize: o.autoSize, Autofix: o.autofix}
	if o.set["texture"] {
		s.Texture = &o.texture
	}
	if o.set["pbr"] {
		s.PBR = &o.pbr
	} else if o.set["texture"] && !o.texture {
		// pbr defaults to true and would turn the texture back on.
		s.PBR = new(bool)
	}
	for name, dst := range map[string]**int{"seed": &s.ModelSeed, "texture-seed": &s.TextureSeed, "image-seed": &s.ImageSeed} {
		if o.set[name] {
			v := map[string]int{"seed": o.seed, "texture-seed": o.textureSeed, "image-seed": o.imageSeed}[name]
			*dst = &v
		}
	}
	switch op {
	case "text":
		s.Prompt, s.Negative = strings.TrimSpace(strings.Join(args, " ")), o.negative
		if s.Prompt == "" {
			return nil, usagef("tripo text takes a prompt")
		}
	case "image":
		if len(args) != 1 {
			return nil, usagef("tripo image takes one image file or URL")
		}
		in, err := tripoInput("image", args[0])
		if err != nil {
			return nil, err
		}
		s.Inputs = []gen.TripoInput{in}
	case "multiview":
		if len(args) < 2 || len(args) > len(gen.TripoViews) {
			return nil, usagef("tripo multiview takes the front, left, back and right views in that order, - for one it leaves out: at least the front and one other")
		}
		for i, arg := range args {
			if arg == "-" || arg == "" {
				continue
			}
			in, err := tripoInput(gen.TripoViews[i], arg)
			if err != nil {
				return nil, err
			}
			s.Inputs = append(s.Inputs, in)
		}
	}
	if err := s.Validate(); err != nil {
		return nil, usagef("%v", err)
	}
	return s, nil
}

// tripoInput is a URL as given, or a local image read for upload.
func tripoInput(role, arg string) (gen.TripoInput, error) {
	if strings.HasPrefix(arg, "https://") || strings.HasPrefix(arg, "http://") {
		return gen.TripoInput{Role: role, URL: arg}, nil
	}
	in, err := gen.ReadInput(arg, role)
	if err != nil {
		return gen.TripoInput{}, usagef("%s: %v", role, err)
	}
	return gen.TripoInput{Role: role, File: in}, nil
}

func (a *app) tripoGenerate(ctx context.Context, r *gen.Runner, op string, args []string, o *tripoOpts, doc *tripoResult) error {
	s, err := tripoSpecOf(op, args, o)
	if err != nil {
		return err
	}
	doc.Model = s.Model
	out := o.out
	if out == "" {
		out = filepath.Join("out", "tripo", s.Operation+"-"+r.TripoRequestKey(s)[:12]+".glb")
	}
	if ext := strings.ToLower(filepath.Ext(out)); ext != ".glb" && ext != ".fbx" {
		return usagef("-o %q must end with .glb (or .fbx for an H series -quad mesh)", out)
	}
	if o.dryRun {
		p, err := r.TripoPreview(s)
		if err != nil {
			return usagef("%v", err)
		}
		doc.DryRun, doc.Request = true, &p
		a.printPreviews([]gen.RequestPreview{p}, o.asJSON)
		return a.finish(o.asJSON, doc, &doc.result)
	}
	res, task, err := r.TripoModel(ctx, s, out)
	return a.tripoFinish(doc, res, task, err, o.asJSON)
}

// tripoFinish reports a generated or fetched model, loading a .glb back to check that kiln reads it.
func (a *app) tripoFinish(doc *tripoResult, res *gen.Output, task *gen.TripoTask, err error, asJSON bool) error {
	doc.Task = task
	if task != nil {
		doc.TaskID = task.ID
	}
	if pe, ok := errors.AsType[*gen.TripoPendingError](err); ok {
		doc.TaskID = pe.TaskID
	}
	if err != nil {
		return a.tripoFail(doc, err, asJSON)
	}
	doc.Output = res
	if doc.TaskID == "" {
		doc.TaskID = res.JobID
	}
	if strings.EqualFold(filepath.Ext(res.Path), ".glb") {
		sc, ds, lerr := loadAssetScene(res.Path)
		if lerr != nil {
			doc.Diagnostics = ds
			doc.Error = fmt.Sprintf("kiln cannot load the model Tripo made, %s: %v", res.Path, lerr)
			return a.finish(asJSON, doc, &doc.result)
		}
		if rep, _ := sceneinspect.Inspect(sc, scenescatter.InspectOptions{}); rep != nil {
			doc.Mesh = &tripoMesh{Vertices: rep.Counts.Vertices, Triangles: rep.Counts.Triangles, Meshes: rep.Counts.Meshes, Materials: rep.Counts.Materials}
		}
	}
	if !asJSON {
		line := fmt.Sprintf("%s (%s", res.Path, res.State)
		if doc.TaskID != "" {
			line += ", task " + doc.TaskID
		}
		if doc.Mesh != nil {
			line += fmt.Sprintf(", %d triangles, %d vertices", doc.Mesh.Triangles, doc.Mesh.Vertices)
		}
		if task != nil && task.Cost() != "" {
			line += ", " + task.Cost()
		}
		fmt.Fprintln(a.stdout, line+")")
	}
	return a.finish(asJSON, doc, &doc.result)
}

// tripoFail finishes a run that failed with err, telling how to give kiln a key when that is what is missing.
func (a *app) tripoFail(doc *tripoResult, err error, asJSON bool) error {
	if _, ok := errors.AsType[*gen.NeedsKeyError](err); ok {
		p := gen.LookupProvider(gen.Tripo)
		doc.NeedsKey = &genNeedsKey{Provider: p.Name, Env: p.KeyEnv, KeyPage: gen.TripoSites[orRegion(doc.Region)].KeyPage(), Command: p.SetupCommand()}
	}
	doc.Error = err.Error()
	return a.finish(asJSON, doc, &doc.result)
}

func orRegion(r string) string {
	if r == "" {
		return gen.TripoOverseas
	}
	return r
}

func (a *app) tripoTask(ctx context.Context, r *gen.Runner, args []string, o *tripoOpts, doc *tripoResult) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return usagef("tripo task takes one task id")
	}
	id := strings.TrimSpace(args[0])
	doc.TaskID = id
	if o.out != "" {
		if ext := strings.ToLower(filepath.Ext(o.out)); ext != ".glb" && ext != ".fbx" {
			return usagef("-o %q must end with .glb or .fbx", o.out)
		}
	}
	t, err := r.Tripo(true)
	if err != nil {
		return a.tripoFail(doc, err, o.asJSON)
	}
	task, err := t.Task(ctx, id)
	if err != nil {
		return a.tripoFail(doc, err, o.asJSON)
	}
	if done, _ := task.Done(); !done && o.wait {
		task, err = t.Wait(ctx, id, o.poll, func(task *gen.TripoTask) {
			fmt.Fprintf(a.stderr, "kiln tripo: task %s %s %d%%\n", id, task.Status, task.Progress)
		})
		if err != nil && task == nil {
			return a.tripoFail(doc, err, o.asJSON)
		}
	}
	done, terr := task.Done()
	if o.out != "" && done && terr == nil {
		res, ft, err := r.TripoFetch(ctx, id, o.out)
		if ft == nil {
			ft = task
		}
		return a.tripoFinish(doc, res, ft, err, o.asJSON)
	}
	doc.Task = task
	if terr != nil {
		doc.Error = terr.Error()
	} else if err != nil {
		doc.Error = fmt.Sprintf("%v; task %s is %s", err, id, task.Status)
	}
	if !o.asJSON {
		fmt.Fprintf(a.stdout, "task %s: %s %d%%", id, task.Status, task.Progress)
		if c := task.Cost(); c != "" {
			fmt.Fprintf(a.stdout, ", %s", c)
		}
		if task.FilesExpireAt != "" {
			fmt.Fprintf(a.stdout, ", files kept until %s", task.FilesExpireAt)
		}
		fmt.Fprintln(a.stdout)
		if done && terr == nil && o.out == "" {
			fmt.Fprintf(a.stdout, "kiln tripo task %s -o <file.glb> downloads its model\n", id)
		}
	}
	return a.finish(o.asJSON, doc, &doc.result)
}

func (a *app) tripoBalance(ctx context.Context, r *gen.Runner, args []string, o *tripoOpts, doc *tripoResult) error {
	if len(args) != 0 {
		return usagef("tripo balance takes no arguments")
	}
	t, err := r.Tripo(true)
	if err != nil {
		return a.tripoFail(doc, err, o.asJSON)
	}
	b, err := t.Balance(ctx)
	if err != nil {
		return a.tripoFail(doc, err, o.asJSON)
	}
	doc.Balance = b
	if !o.asJSON {
		fmt.Fprintf(a.stdout, "balance %v credits (%s %s), frozen %v credits (%s %s)\n", b.Balance, b.BalanceAmount, b.Currency, b.Frozen, b.FrozenAmount, b.Currency)
	}
	return a.finish(o.asJSON, doc, &doc.result)
}

// tripoSettings are the gen settings of a login or logout run, with -region applied.
func (a *app) tripoSettings(o *tripoOpts) (*gen.Settings, *assetsEnv, string, error) {
	_, x := a.genRunner(&genOpts{}, "")
	st := &gen.Settings{Creds: x.creds, Getenv: x.term.getenv, Region: o.region}
	region, _, err := st.TripoRegion()
	if err != nil {
		return nil, nil, "", usagef("%v", err)
	}
	return st, x, region, nil
}

// tripoLogin stores a Tripo key: pasted with -key, else approved in the browser through Tripo's device sign-in.
func (a *app) tripoLogin(args []string, o *tripoOpts, doc *tripoResult) error {
	if len(args) != 0 {
		return usagef("tripo login takes no arguments; -key reads the key from the terminal or stdin, never from an argument")
	}
	if o.key && o.noWait {
		return usagef("-key and -no-wait are mutually exclusive")
	}
	st, x, region, err := a.tripoSettings(o)
	if err != nil {
		return err
	}
	p := gen.LookupProvider(gen.Tripo)
	site := gen.TripoSites[region]
	doc.Region = region
	doc.Login = &tripoLogin{KeyPage: site.KeyPage()}
	store := func(key string) error {
		where, err := st.SetKey(p, key)
		if err != nil {
			return err
		}
		if err := st.SetTripoRegion(region); err != nil {
			return err
		}
		doc.Login.Stored, doc.Login.Masked = where, assets.Mask(key)
		if where == assets.FromFile {
			fmt.Fprintf(a.stderr, "Saved Tripo key %s (region %s) to %s. No keychain is available, so it is stored as plain text, readable only by you.\n", assets.Mask(key), region, x.creds.CredentialsFile())
		} else {
			fmt.Fprintf(a.stderr, "Saved Tripo key %s (region %s) to the system keychain.\n", assets.Mask(key), region)
		}
		if env, _ := st.Key(p); env != key {
			fmt.Fprintf(a.stderr, "%s or %s is set and still takes precedence over the stored key.\n", p.KeyEnv, p.FallbackKeyEnv)
		}
		return nil
	}
	interactive := x.interactive(o.asJSON)
	if o.key {
		fmt.Fprintf(a.stderr, "Create a Tripo key at %s\n", site.KeyPage())
		var key string
		if interactive {
			fmt.Fprint(a.stderr, "Paste the key (input hidden): ")
			key, err = x.term.readSecret()
			fmt.Fprintln(a.stderr)
		} else {
			key, err = x.term.readLine()
		}
		if err != nil {
			doc.Error = "reading the key: " + err.Error()
			return a.finish(o.asJSON, doc, &doc.result)
		}
		if key = strings.TrimSpace(key); key == "" {
			doc.Error = "no key given"
			return a.finish(o.asJSON, doc, &doc.result)
		}
		doc.Login.Status = "stored"
		if err := store(key); err != nil {
			return err
		}
		return a.finish(o.asJSON, doc, &doc.result)
	}
	client := a.genClient
	if client == nil {
		client = gen.NewClient()
	}
	l, err := st.TripoLogin(client)
	if err != nil {
		return usagef("%v", err)
	}
	ctx := context.Background()
	g, expires := st.PendingLogin(region, a.now())
	resumed := g != nil
	if g == nil {
		host, _ := os.Hostname()
		if g, err = l.Start(ctx, st.TripoKeyName(host)); err != nil {
			if errors.Is(err, gen.ErrTripoSignInUnavailable) {
				doc.Login.Status = "unavailable"
				doc.Error = fmt.Sprintf("Tripo's browser sign-in is not available for region %s; create a key at %s and run kiln tripo login -key, or set %s", region, site.KeyPage(), p.KeyEnv)
				return a.finish(o.asJSON, doc, &doc.result)
			}
			return a.tripoFail(doc, err, o.asJSON)
		}
		expires = a.now().Add(time.Duration(g.ExpiresIn) * time.Second)
	}
	doc.Login.VerificationURL, doc.Login.UserCode, doc.Login.Expires = g.VerificationURL, g.UserCode, expires.UTC().Format(time.RFC3339)
	fmt.Fprintf(a.stderr, "Approve kiln's Tripo key at %s\nwith the code %s before %s.\n", g.VerificationURL, g.UserCode, expires.Local().Format("15:04"))
	if !resumed && interactive && a.confirm(x, "Open it in the browser?") {
		if err := x.term.open(g.VerificationURL); err != nil {
			fmt.Fprintf(a.stderr, "Could not open a browser (%v); open the link above.\n", err)
		}
	}
	var status, key string
	if o.noWait {
		status = gen.TripoPending
		if resumed {
			if status, key, err = l.Poll(ctx, g); err != nil {
				return a.tripoFail(doc, err, o.asJSON)
			}
		}
		if status == gen.TripoPending || status == gen.TripoSlowDown {
			if err := st.SavePendingLogin(region, g, expires); err != nil {
				return err
			}
			doc.Login.Status = gen.TripoPending
			if !o.asJSON {
				fmt.Fprintln(a.stdout, "pending: run kiln tripo login again once the code is approved")
			}
			return a.finish(o.asJSON, doc, &doc.result)
		}
	} else {
		wctx, cancel := context.WithTimeout(ctx, expires.Sub(a.now()))
		defer cancel()
		status, key, err = l.Wait(wctx, g, expires, a.now)
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			_ = st.SavePendingLogin(region, g, expires)
			return a.tripoFail(doc, err, o.asJSON)
		}
		if err != nil {
			status = gen.TripoExpired
		}
	}
	st.ClearPendingLogin()
	doc.Login.Status = status
	switch status {
	case gen.TripoApproved:
		if err := store(key); err != nil {
			return err
		}
	case gen.TripoDenied:
		doc.Error = "the sign-in was denied in the browser"
	default:
		doc.Error = "the sign-in code expired before it was approved; run kiln tripo login again"
	}
	return a.finish(o.asJSON, doc, &doc.result)
}

// tripoLogout forgets the stored Tripo key, its region and any sign-in left pending.
func (a *app) tripoLogout(args []string, o *tripoOpts, doc *tripoResult) error {
	if len(args) != 0 {
		return usagef("tripo logout takes no arguments")
	}
	st, _, _, err := a.tripoSettings(o)
	if err != nil {
		return err
	}
	p := gen.LookupProvider(gen.Tripo)
	from, err := st.RemoveKey(p)
	if err != nil {
		return err
	}
	if err := st.SetTripoRegion(""); err != nil {
		return err
	}
	st.ClearPendingLogin()
	if !o.asJSON {
		if len(from) == 0 {
			fmt.Fprintln(a.stdout, "no stored Tripo key")
		} else {
			fmt.Fprintf(a.stdout, "removed the Tripo key from the %s\n", strings.Join(from, " and the "))
		}
	}
	if k, origin := st.Key(p); k != "" && strings.HasPrefix(origin, assets.FromEnv) {
		fmt.Fprintf(a.stderr, "kiln tripo: a key is still set in the environment (%s)\n", origin)
	}
	return a.finish(o.asJSON, doc, &doc.result)
}
