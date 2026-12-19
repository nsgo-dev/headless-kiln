package cliassemble3

import (
	"context"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
)

var TripoCommand = &cliassemble2.Command{
	Name:    "tripo",
	Args:    "text <prompt...> | image <file|url> | multiview <front> <left|-> [<back|-> [<right|->]] | task <task_id> | balance | login | logout",
	Summary: "Generate 3D models with Tripo from a prompt, an image or multiview images, cached and with a provenance sidecar like kiln gen, fetch a task by id, show the balance, and sign in by browser or with a pasted key",
	Define:  defineTripo,
}

func defineTripo(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	o := &clicore.TripoOpts{}
	fs.StringVar(&o.Out, "o", "", "text, image, multiview: .glb file (default out/tripo/<operation>-<request hash>.glb); task: where to write the task's model")
	fs.StringVar(&o.Model, "model", gen.TripoH31, "Tripo `model`: H series "+gen.TripoH31+" or "+gen.TripoH30+", or P series "+gen.TripoP2+" or "+gen.TripoP1+", which have clean low-poly topology")
	fs.StringVar(&o.Negative, "negative", "", "text: what the model should not show, at most 255 characters (negative_prompt)")
	fs.IntVar(&o.Seed, "seed", 0, "geometry seed (model_seed): the same seed and input give the same mesh")
	fs.IntVar(&o.TextureSeed, "texture-seed", 0, "texture seed (texture_seed)")
	fs.IntVar(&o.ImageSeed, "image-seed", 0, "text: seed of the image Tripo draws from the prompt first (image_seed)")
	fs.IntVar(&o.FaceLimit, "face-limit", 0, "maximum face `count` (face_limit), within the model's documented range; 0 leaves it to Tripo")
	fs.BoolVar(&o.Texture, "texture", true, "generate textures; -texture=false gives bare geometry and turns PBR off")
	fs.BoolVar(&o.Pbr, "pbr", true, "generate PBR material maps")
	fs.StringVar(&o.TextureQuality, "texture-quality", "", "texture `quality`: fast, standard, detailed or extreme (8K, billed extra); Tripo's default is standard")
	fs.StringVar(&o.GeometryQuality, "geometry-quality", "", "H series geometry `quality`: standard or detailed")
	fs.BoolVar(&o.Quad, "quad", false, "quad mesh; an H series quad mesh comes as FBX, which kiln writes with the .fbx extension and does not load back")
	fs.BoolVar(&o.SmartLowPoly, "smart-low-poly", false, "H series: hand-crafted style low-poly topology (smart_low_poly)")
	fs.BoolVar(&o.AutoSize, "auto-size", false, "scale the model to real-world size in metres (auto_size)")
	fs.BoolVar(&o.Autofix, "autofix", false, "image: let Tripo enhance a low-quality image first (enable_image_autofix)")
	fs.StringVar(&o.Region, "region", "", "Tripo `region` the key belongs to: ov (international, openapi.tripo3d.ai) or cn (China mainland, openapi.tripo3d.com); default KILN_TRIPO_REGION, TRIPO_REGION, the region stored at login, else ov")
	fs.StringVar(&o.BaseURL, "base-url", "", "API base `URL`, overriding KILN_TRIPO_BASE_URL, kiln gen keys base and the region's")
	fs.DurationVar(&o.Poll, "poll", 2*time.Second, "how often to poll the task at first (`duration`); kiln backs off to 15s while it does not change")
	fs.DurationVar(&o.Timeout, "timeout", 10*time.Minute, "stop waiting after this `duration`; the task stays at Tripo, and a rerun or kiln tripo task fetches it without paying again")
	fs.BoolVar(&o.Wait, "wait", false, "task: wait until the task ends")
	fs.BoolVar(&o.Key, "key", false, "login: read a key from the terminal or stdin instead of signing in in the browser")
	fs.BoolVar(&o.NoWait, "no-wait", false, "login: print the sign-in link and code and return; the next kiln tripo login finishes it")
	fs.BoolVar(&o.DryRun, "dry-run", false, "print the create request without uploading, sending it or reading a key")
	fs.BoolVar(&o.Force, "force", false, "create a new task even when the output or the cache already holds this request's result")
	fs.BoolVar(&o.AsJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) == 0 {
			return clicore.Usagef("tripo takes an operation: text, image, multiview, task, balance, login or logout")
		}
		op, rest := args[0], args[1:]
		allowed, ok := clicore.TripoFlags[op]
		if !ok {
			return clicore.Usagef("unknown tripo operation %q: want text, image, multiview, task, balance, login or logout", op)
		}
		o.Set = map[string]bool{}
		var wrong []string
		fs.Visit(func(f *flag.Flag) {
			o.Set[f.Name] = true
			if f.Name != "json" && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return clicore.Usagef("tripo %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if o.Region != "" && !slices.Contains(gen.TripoRegions, o.Region) {
			return clicore.Usagef("-region must be ov or cn, got %q", o.Region)
		}
		if o.Timeout <= 0 || o.Poll <= 0 {
			return clicore.Usagef("-timeout and -poll must be positive")
		}
		doc := &clicore.TripoResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "tripo"}, Operation: op}
		switch op {
		case "login":
			return a.TripoLogin(rest, o, doc)
		case "logout":
			return a.TripoLogout(rest, o, doc)
		}
		r, _ := a.GenRunner(&clicore.GenOpts{Force: o.Force, DryRun: o.DryRun, Poll: o.Poll, BaseURL: o.BaseURL}, gen.Tripo)
		r.Log = func(format string, args ...any) { fmt.Fprintf(a.Stderr, "kiln tripo: "+format+"\n", args...) }
		r.Settings.Region = o.Region
		region, _, err := r.Settings.TripoRegion()
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		doc.Region = region
		ctx, cancel := context.WithTimeout(context.Background(), o.Timeout)
		defer cancel()
		switch op {
		case "balance":
			return a.TripoBalance(ctx, r, rest, o, doc)
		case "task":
			return a.TripoTask(ctx, r, rest, o, doc)
		}
		return a.TripoGenerate(ctx, r, op, rest, o, doc)
	}
}
