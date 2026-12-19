package cliassemble2

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneinspect"
)

func (a *App) TripoGenerate(ctx context.Context, r *gen.Runner, op string, args []string, o *clicore.TripoOpts, doc *clicore.TripoResult) error {
	s, err := clicore.TripoSpecOf(op, args, o)
	if err != nil {
		return err
	}
	doc.Model = s.Model
	out := o.Out
	if out == "" {
		out = filepath.Join("out", "tripo", s.Operation+"-"+r.TripoRequestKey(s)[:12]+".glb")
	}
	if ext := strings.ToLower(filepath.Ext(out)); ext != ".glb" && ext != ".fbx" {
		return clicore.Usagef("-o %q must end with .glb (or .fbx for an H series -quad mesh)", out)
	}
	if o.DryRun {
		p, err := r.TripoPreview(s)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		doc.DryRun, doc.Request = true, &p
		a.PrintPreviews([]gen.RequestPreview{p}, o.AsJSON)
		return a.Finish(o.AsJSON, doc, &doc.JSONResult)
	}
	res, task, err := r.TripoModel(ctx, s, out)
	return a.tripoFinish(doc, res, task, err, o.AsJSON)
}

// tripoFinish reports a generated or fetched model, loading a .glb back to check that kiln reads it.
func (a *App) tripoFinish(doc *clicore.TripoResult, res *gen.Output, task *gen.TripoTask, err error, asJSON bool) error {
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
		sc, ds, lerr := climesh.LoadAssetScene(res.Path)
		if lerr != nil {
			doc.Diagnostics = ds
			doc.Error = fmt.Sprintf("kiln cannot load the model Tripo made, %s: %v", res.Path, lerr)
			return a.Finish(asJSON, doc, &doc.JSONResult)
		}
		if rep, _ := sceneinspect.Inspect(sc, scenescatter.InspectOptions{}); rep != nil {
			doc.Mesh = &clicore.TripoMesh{Vertices: rep.Counts.Vertices, Triangles: rep.Counts.Triangles, Meshes: rep.Counts.Meshes, Materials: rep.Counts.Materials}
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
		fmt.Fprintln(a.Stdout, line+")")
	}
	return a.Finish(asJSON, doc, &doc.JSONResult)
}

// tripoFail finishes a run that failed with err, telling how to give kiln a key when that is what is missing.
func (a *App) tripoFail(doc *clicore.TripoResult, err error, asJSON bool) error {
	if _, ok := errors.AsType[*gen.NeedsKeyError](err); ok {
		p := gen.LookupProvider(gen.Tripo)
		doc.NeedsKey = &clicore.GenNeedsKey{Provider: p.Name, Env: p.KeyEnv, KeyPage: gen.TripoSites[clicore.OrRegion(doc.Region)].KeyPage(), Command: p.SetupCommand()}
	}
	doc.Error = err.Error()
	return a.Finish(asJSON, doc, &doc.JSONResult)
}

func (a *App) TripoTask(ctx context.Context, r *gen.Runner, args []string, o *clicore.TripoOpts, doc *clicore.TripoResult) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return clicore.Usagef("tripo task takes one task id")
	}
	id := strings.TrimSpace(args[0])
	doc.TaskID = id
	if o.Out != "" {
		if ext := strings.ToLower(filepath.Ext(o.Out)); ext != ".glb" && ext != ".fbx" {
			return clicore.Usagef("-o %q must end with .glb or .fbx", o.Out)
		}
	}
	t, err := r.Tripo(true)
	if err != nil {
		return a.tripoFail(doc, err, o.AsJSON)
	}
	task, err := t.Task(ctx, id)
	if err != nil {
		return a.tripoFail(doc, err, o.AsJSON)
	}
	if done, _ := task.Done(); !done && o.Wait {
		task, err = t.Wait(ctx, id, o.Poll, func(task *gen.TripoTask) {
			fmt.Fprintf(a.Stderr, "kiln tripo: task %s %s %d%%\n", id, task.Status, task.Progress)
		})
		if err != nil && task == nil {
			return a.tripoFail(doc, err, o.AsJSON)
		}
	}
	done, terr := task.Done()
	if o.Out != "" && done && terr == nil {
		res, ft, err := r.TripoFetch(ctx, id, o.Out)
		if ft == nil {
			ft = task
		}
		return a.tripoFinish(doc, res, ft, err, o.AsJSON)
	}
	doc.Task = task
	if terr != nil {
		doc.Error = terr.Error()
	} else if err != nil {
		doc.Error = fmt.Sprintf("%v; task %s is %s", err, id, task.Status)
	}
	if !o.AsJSON {
		fmt.Fprintf(a.Stdout, "task %s: %s %d%%", id, task.Status, task.Progress)
		if c := task.Cost(); c != "" {
			fmt.Fprintf(a.Stdout, ", %s", c)
		}
		if task.FilesExpireAt != "" {
			fmt.Fprintf(a.Stdout, ", files kept until %s", task.FilesExpireAt)
		}
		fmt.Fprintln(a.Stdout)
		if done && terr == nil && o.Out == "" {
			fmt.Fprintf(a.Stdout, "kiln tripo task %s -o <file.glb> downloads its model\n", id)
		}
	}
	return a.Finish(o.AsJSON, doc, &doc.JSONResult)
}

func (a *App) TripoBalance(ctx context.Context, r *gen.Runner, args []string, o *clicore.TripoOpts, doc *clicore.TripoResult) error {
	if len(args) != 0 {
		return clicore.Usagef("tripo balance takes no arguments")
	}
	t, err := r.Tripo(true)
	if err != nil {
		return a.tripoFail(doc, err, o.AsJSON)
	}
	b, err := t.Balance(ctx)
	if err != nil {
		return a.tripoFail(doc, err, o.AsJSON)
	}
	doc.Balance = b
	if !o.AsJSON {
		fmt.Fprintf(a.Stdout, "balance %v credits (%s %s), frozen %v credits (%s %s)\n", b.Balance, b.BalanceAmount, b.Currency, b.Frozen, b.FrozenAmount, b.Currency)
	}
	return a.Finish(o.AsJSON, doc, &doc.JSONResult)
}

// tripoSettings are the gen settings of a login or logout run, with -region applied.
func (a *App) tripoSettings(o *clicore.TripoOpts) (*gen.Settings, *climesh.AssetsEnv, string, error) {
	_, x := a.GenRunner(&clicore.GenOpts{}, "")
	st := &gen.Settings{Creds: x.Creds, Getenv: x.Term.Getenv, Region: o.Region}
	region, _, err := st.TripoRegion()
	if err != nil {
		return nil, nil, "", clicore.Usagef("%v", err)
	}
	return st, x, region, nil
}

// tripoLogin stores a Tripo key: pasted with -key, else approved in the browser through Tripo's device sign-in.
func (a *App) TripoLogin(args []string, o *clicore.TripoOpts, doc *clicore.TripoResult) error {
	if len(args) != 0 {
		return clicore.Usagef("tripo login takes no arguments; -key reads the key from the terminal or stdin, never from an argument")
	}
	if o.Key && o.NoWait {
		return clicore.Usagef("-key and -no-wait are mutually exclusive")
	}
	st, x, region, err := a.tripoSettings(o)
	if err != nil {
		return err
	}
	p := gen.LookupProvider(gen.Tripo)
	site := gen.TripoSites[region]
	doc.Region = region
	doc.Login = &clicore.TripoLogin{KeyPage: site.KeyPage()}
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
			fmt.Fprintf(a.Stderr, "Saved Tripo key %s (region %s) to %s. No keychain is available, so it is stored as plain text, readable only by you.\n", assets.Mask(key), region, x.Creds.CredentialsFile())
		} else {
			fmt.Fprintf(a.Stderr, "Saved Tripo key %s (region %s) to the system keychain.\n", assets.Mask(key), region)
		}
		if env, _ := st.Key(p); env != key {
			fmt.Fprintf(a.Stderr, "%s or %s is set and still takes precedence over the stored key.\n", p.KeyEnv, p.FallbackKeyEnv)
		}
		return nil
	}
	interactive := x.Interactive(o.AsJSON)
	if o.Key {
		fmt.Fprintf(a.Stderr, "Create a Tripo key at %s\n", site.KeyPage())
		var key string
		if interactive {
			fmt.Fprint(a.Stderr, "Paste the key (input hidden): ")
			key, err = x.Term.ReadSecret()
			fmt.Fprintln(a.Stderr)
		} else {
			key, err = x.Term.ReadLine()
		}
		if err != nil {
			doc.Error = "reading the key: " + err.Error()
			return a.Finish(o.AsJSON, doc, &doc.JSONResult)
		}
		if key = strings.TrimSpace(key); key == "" {
			doc.Error = "no key given"
			return a.Finish(o.AsJSON, doc, &doc.JSONResult)
		}
		doc.Login.Status = "stored"
		if err := store(key); err != nil {
			return err
		}
		return a.Finish(o.AsJSON, doc, &doc.JSONResult)
	}
	client := a.GenClient
	if client == nil {
		client = gen.NewClient()
	}
	l, err := st.TripoLogin(client)
	if err != nil {
		return clicore.Usagef("%v", err)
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
				return a.Finish(o.AsJSON, doc, &doc.JSONResult)
			}
			return a.tripoFail(doc, err, o.AsJSON)
		}
		expires = a.now().Add(time.Duration(g.ExpiresIn) * time.Second)
	}
	doc.Login.VerificationURL, doc.Login.UserCode, doc.Login.Expires = g.VerificationURL, g.UserCode, expires.UTC().Format(time.RFC3339)
	fmt.Fprintf(a.Stderr, "Approve kiln's Tripo key at %s\nwith the code %s before %s.\n", g.VerificationURL, g.UserCode, expires.Local().Format("15:04"))
	if !resumed && interactive && a.confirm(x, "Open it in the browser?") {
		if err := x.Term.Open(g.VerificationURL); err != nil {
			fmt.Fprintf(a.Stderr, "Could not open a browser (%v); open the link above.\n", err)
		}
	}
	var status, key string
	if o.NoWait {
		status = gen.TripoPending
		if resumed {
			if status, key, err = l.Poll(ctx, g); err != nil {
				return a.tripoFail(doc, err, o.AsJSON)
			}
		}
		if status == gen.TripoPending || status == gen.TripoSlowDown {
			if err := st.SavePendingLogin(region, g, expires); err != nil {
				return err
			}
			doc.Login.Status = gen.TripoPending
			if !o.AsJSON {
				fmt.Fprintln(a.Stdout, "pending: run kiln tripo login again once the code is approved")
			}
			return a.Finish(o.AsJSON, doc, &doc.JSONResult)
		}
	} else {
		wctx, cancel := context.WithTimeout(ctx, expires.Sub(a.now()))
		defer cancel()
		status, key, err = l.Wait(wctx, g, expires, a.now)
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			_ = st.SavePendingLogin(region, g, expires)
			return a.tripoFail(doc, err, o.AsJSON)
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
	return a.Finish(o.AsJSON, doc, &doc.JSONResult)
}

// tripoLogout forgets the stored Tripo key, its region and any sign-in left pending.
func (a *App) TripoLogout(args []string, o *clicore.TripoOpts, doc *clicore.TripoResult) error {
	if len(args) != 0 {
		return clicore.Usagef("tripo logout takes no arguments")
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
	if !o.AsJSON {
		if len(from) == 0 {
			fmt.Fprintln(a.Stdout, "no stored Tripo key")
		} else {
			fmt.Fprintf(a.Stdout, "removed the Tripo key from the %s\n", strings.Join(from, " and the "))
		}
	}
	if k, origin := st.Key(p); k != "" && strings.HasPrefix(origin, assets.FromEnv) {
		fmt.Fprintf(a.Stderr, "kiln tripo: a key is still set in the environment (%s)\n", origin)
	}
	return a.Finish(o.AsJSON, doc, &doc.JSONResult)
}
