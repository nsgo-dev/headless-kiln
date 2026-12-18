package gen

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Tripo returns the Tripo client for the key's region; with needKey a missing key is an error.
func (r *Runner) Tripo(needKey bool) (*TripoClient, error) {
	p := LookupProvider(Tripo)
	if _, _, err := r.Settings.TripoRegion(); err != nil {
		return nil, err
	}
	t := &TripoClient{Client: r.Client, Base: strings.TrimSuffix(r.base(p), "/v3"), KeyUnread: r.DryRun}
	if r.DryRun {
		return t, nil
	}
	t.Key, _ = r.Settings.Key(p)
	if t.Key == "" && needKey {
		return nil, &NeedsKeyError{Provider: p}
	}
	return t, nil
}

// TripoPendingError is a Tripo task kiln created but stopped waiting for: it is still running, or finished, at Tripo, and kiln tripo task fetches it without paying again.
type TripoPendingError struct {
	TaskID string
	Out    string
	Err    error
}

func (e *TripoPendingError) Error() string {
	return fmt.Sprintf("%v; task %s is still at Tripo: rerun the same command, or kiln tripo task %s -wait -o %s, to fetch it without paying again", e.Err, e.TaskID, e.TaskID, e.Out)
}

func (e *TripoPendingError) Unwrap() error { return e.Err }

// TripoModel makes the model s describes at out: it reuses out or the cache, resumes a task an earlier run created, or uploads the local images, creates a task and waits for it. The written path may differ from out in its extension when Tripo sends another format than out names, as FBX for an H series quad mesh.
func (r *Runner) TripoModel(ctx context.Context, s *TripoSpec, out string) (*Output, *TripoTask, error) {
	t, err := r.Tripo(false)
	if err != nil {
		return nil, nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, nil, err
	}
	endpoint := t.Endpoint(s.Operation)
	key := TripoKey(endpoint, s)
	res := &Output{Path: out, Sidecar: out + ProvenanceSuffix, RequestKey: key}
	if !r.Force && Current(out, key) {
		p, _ := ReadProvenance(out)
		res.State, res.SHA256, res.RequestID, res.JobID = StateReused, p.SHA256, p.RequestID, p.JobID
		return res, nil, nil
	}
	prov := Provenance{Provider: Tripo, Model: s.Model, Endpoint: redactEndpoint(endpoint), Operation: s.Operation, Prompt: s.Prompt, RequestKey: key, Terms: LookupProvider(Tripo).Terms,
		Params: tripoParams(s)}
	for _, in := range s.Inputs {
		pi := ProvenanceInput{Role: in.Role, URL: RedactURL(in.URL)}
		if in.URL == "" {
			pi.Name, pi.SHA256 = in.File.Name, in.File.SHA256
		}
		prov.Inputs = append(prov.Inputs, pi)
	}
	if e, cached := r.Cache.Load(key); cached != nil && !r.Force {
		res.State, res.RequestID, res.JobID = StateCached, e.RequestID, e.JobID
		prov.RequestID, prov.JobID, prov.Generated, prov.Cost = e.RequestID, e.JobID, e.Created, e.Cost
		r.log("%s: reused the cached result of the same request", out)
		res, err := r.writeTripo(res, prov, cached, nil)
		return res, nil, err
	}
	if t.Key == "" {
		return nil, nil, &NeedsKeyError{Provider: LookupProvider(Tripo)}
	}
	job := r.Cache.PendingJob(key, r.now())
	if r.Force {
		job = nil
	}
	if job == nil {
		var inputs []string
		for _, in := range s.Inputs {
			if in.URL != "" {
				inputs = append(inputs, in.URL)
				continue
			}
			tok, err := t.Upload(ctx, in.File)
			if err != nil {
				return nil, nil, err
			}
			inputs = append(inputs, tok)
		}
		id, rid, err := t.Create(ctx, s, inputs)
		if err != nil {
			if _, answered := errors.AsType[*Error](err); !answered {
				// No answer means the request may still have created a task, which kiln cannot name; sending it again could pay twice.
				err = fmt.Errorf("%w; the request may have reached Tripo and created a task anyway: check the frozen credits with kiln tripo balance before running it again", err)
			}
			return nil, nil, err
		}
		job = &Job{Provider: Tripo, Model: s.Model, ID: id, RequestID: rid, Submitted: r.now().UTC().Format(time.RFC3339)}
		if err := r.Cache.SetPendingJob(key, *job); err != nil {
			r.log("could not record task %s; an interrupted run would create it again: %v", id, err)
		}
		r.log("%s: created %s task %s", out, s.Model, id)
	} else {
		r.log("%s: resuming %s task %s created %s", out, s.Model, job.ID, job.Submitted)
	}
	task, data, preview, err := r.fetchTripo(ctx, t, job.ID, out)
	if err != nil {
		if ended(task) {
			// A failed or cancelled task released its credits; the next run creates a new one.
			_ = r.Cache.ClearPendingJob(key)
		}
		return nil, task, err
	}
	res.State, res.RequestID, res.JobID = StateGenerated, job.RequestID, job.ID
	prov.RequestID, prov.JobID, prov.Generated, prov.Cost = job.RequestID, job.ID, tripoCreated(task, r.now()), task.Cost()
	if err := r.Cache.Store(key, Entry{Provider: Tripo, Model: s.Model, RequestID: job.RequestID, JobID: job.ID, Created: prov.Generated, Cost: prov.Cost, File: "model" + ModelExt(data)}, data); err != nil {
		r.log("could not cache the result: %v", err)
	}
	res, err = r.writeTripo(res, prov, data, preview)
	return res, task, err
}

func ended(t *TripoTask) bool {
	if t == nil {
		return false
	}
	done, err := t.Done()
	return done && err != nil
}

// TripoFetch waits for a task made elsewhere, or by an earlier run, and writes its model at out.
func (r *Runner) TripoFetch(ctx context.Context, id, out string) (*Output, *TripoTask, error) {
	t, err := r.Tripo(true)
	if err != nil {
		return nil, nil, err
	}
	task, data, preview, err := r.fetchTripo(ctx, t, id, out)
	if err != nil {
		return nil, task, err
	}
	key := RequestKey(map[string]any{"v": 1, "provider": Tripo, "task": id})
	res := &Output{Path: out, RequestKey: key, State: StateGenerated, JobID: id}
	prov := Provenance{Provider: Tripo, Model: "unknown", Endpoint: redactEndpoint(t.url("/tasks/" + id)), Operation: strings.ReplaceAll(orDefault(task.Type, "task"), "_", "-"),
		JobID: id, RequestKey: key, Terms: LookupProvider(Tripo).Terms, Generated: tripoCreated(task, r.now()), Cost: task.Cost()}
	res, err = r.writeTripo(res, prov, data, preview)
	return res, task, err
}

// fetchTripo waits for task id and downloads its model and preview. An error while the task may still finish is a TripoPendingError naming it.
func (r *Runner) fetchTripo(ctx context.Context, t *TripoClient, id, out string) (*TripoTask, []byte, []byte, error) {
	last := ""
	task, err := t.Wait(ctx, id, r.pollInterval(), func(task *TripoTask) {
		if s := fmt.Sprintf("%s %d%%", task.Status, task.Progress); s != last {
			r.log("%s: task %s %s", out, id, s)
			last = s
		}
	})
	if err != nil {
		e, isAPI := errors.AsType[*Error](err)
		if ended(task) || isAPI && (e.Status == http.StatusNotFound || e.Code == "2001") {
			return task, nil, nil, err
		}
		return task, nil, nil, &TripoPendingError{TaskID: id, Out: out, Err: err}
	}
	if task.ModelURL == "" {
		return task, nil, nil, &Error{Provider: Tripo, Message: fmt.Sprintf("task %s succeeded without a model_url", id)}
	}
	// The links are signed and short-lived, so the files are fetched now; re-querying the task refreshes them while Tripo keeps the files.
	data, err := t.Download(ctx, Tripo, task.ModelURL)
	if err != nil {
		return task, nil, nil, &TripoPendingError{TaskID: id, Out: out, Err: err}
	}
	var preview []byte
	if task.PreviewURL != "" {
		if img, err := t.Download(ctx, Tripo, task.PreviewURL); err == nil {
			preview = img
		}
	}
	return task, data, preview, nil
}

// writeTripo writes the model, with the extension of the format it is in, its provenance and its preview image.
func (r *Runner) writeTripo(res *Output, prov Provenance, data, preview []byte) (*Output, error) {
	if ext := ModelExt(data); !strings.EqualFold(extOf(res.Path), ext) {
		fixed := strings.TrimSuffix(res.Path, extOf(res.Path)) + ext
		r.log("%s: Tripo sent a %s file, so it is written as %s", res.Path, strings.TrimPrefix(ext, "."), fixed)
		res.Path = fixed
	}
	side, err := WriteOutput(res.Path, data, prov)
	if err != nil {
		return nil, err
	}
	res.Sidecar, res.SHA256 = side, SHA256Hex(data)
	if preview != nil {
		pp := prov
		pp.Operation += "-preview"
		res.Preview = strings.TrimSuffix(res.Path, extOf(res.Path)) + ".preview" + imageExt(preview)
		if _, err := WriteOutput(res.Preview, preview, pp); err != nil {
			r.log("could not save the preview image: %v", err)
			res.Preview = ""
		}
	}
	return res, nil
}

// tripoCreated is when Tripo says the task was created, else now.
func tripoCreated(t *TripoTask, now time.Time) string {
	if t != nil && t.CreatedAt != "" {
		return t.CreatedAt
	}
	return now.UTC().Format(time.RFC3339)
}

// tripoParams are a request's parameters for its provenance.
func tripoParams(s *TripoSpec) map[string]string {
	m := map[string]string{"negative_prompt": s.Negative, "texture_quality": s.TextureQuality, "geometry_quality": s.GeometryQuality, "face_limit": intOrEmpty(s.FaceLimit)}
	for k, v := range map[string]*bool{"texture": s.Texture, "pbr": s.PBR} {
		if v != nil {
			m[k] = strconv.FormatBool(*v)
		}
	}
	for k, v := range map[string]bool{"quad": s.Quad, "smart_low_poly": s.SmartLowPoly, "auto_size": s.AutoSize, "enable_image_autofix": s.Autofix} {
		if v {
			m[k] = "true"
		}
	}
	for k, v := range map[string]*int{"model_seed": s.ModelSeed, "texture_seed": s.TextureSeed, "image_seed": s.ImageSeed} {
		if v != nil {
			m[k] = strconv.Itoa(*v)
		}
	}
	return compact(m)
}

// TripoPreview is the create request s would send, for -dry-run; nothing is uploaded and no key is read.
func (r *Runner) TripoPreview(s *TripoSpec) (RequestPreview, error) {
	t, err := r.Tripo(false)
	if err != nil {
		return RequestPreview{}, err
	}
	if err := s.Validate(); err != nil {
		return RequestPreview{}, err
	}
	return t.Preview(s), nil
}

// TripoRequestKey is the cache key TripoModel gives s, found without looking up a key.
func (r *Runner) TripoRequestKey(s *TripoSpec) string {
	t := &TripoClient{Base: strings.TrimSuffix(r.base(LookupProvider(Tripo)), "/v3")}
	return TripoKey(t.Endpoint(s.Operation), s)
}
