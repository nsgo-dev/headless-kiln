package gen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // providers may answer in JPEG
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/webp" // or WebP
)

// Runner runs billed requests at most once each: a request whose output file is unchanged since it was written is skipped, one whose result is in the cache is served from there, and only the rest reach the provider.
type Runner struct {
	Settings *Settings
	Client   *Client
	Cache    *Cache
	// Bases override the providers' base URLs, by name.
	Bases map[string]string
	// Force ignores existing outputs and the cache, and pays again.
	Force bool
	// DryRun builds clients without looking up their keys, for previews.
	DryRun bool
	// Uploader publishes local multi-view images; nil means none is configured.
	Uploader *Uploader
	// PollInterval is how often a mesh job is polled.
	PollInterval time.Duration
	Now          func() time.Time
	// Log reports progress, one line each; nil drops it.
	Log func(format string, args ...any)
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runner) log(format string, args ...any) {
	if r.Log != nil {
		r.Log(format, args...)
	}
}

// NeedsKeyError is a request for a provider whose key is not set.
type NeedsKeyError struct{ Provider *Provider }

func (e *NeedsKeyError) Error() string {
	p := e.Provider
	msg := fmt.Sprintf("%s needs an API key: run kiln gen keys set %s, or set %s", p.Title, p.Name, p.KeyEnv)
	if p.FallbackKeyEnv != "" {
		msg += " or " + p.FallbackKeyEnv
	}
	return msg
}

func (r *Runner) base(p *Provider) string {
	if b := r.Bases[p.Name]; b != "" {
		return NormalizeBase(b)
	}
	b, _ := r.Settings.Base(p)
	return b
}

// OpenAI returns the images client; with needKey a missing key is an error.
func (r *Runner) OpenAI(needKey bool) (*OpenAIClient, error) {
	p := LookupProvider(OpenAI)
	if r.DryRun {
		return &OpenAIClient{Client: r.Client, Base: r.base(p), KeyUnread: true}, nil
	}
	key, _ := r.Settings.Key(p)
	if key == "" && needKey {
		return nil, &NeedsKeyError{Provider: p}
	}
	return &OpenAIClient{Client: r.Client, Base: r.base(p), Key: key}, nil
}

// Hunyuan returns the 3D client; with needKey a missing key is an error.
func (r *Runner) Hunyuan(needKey bool) (*HunyuanClient, error) {
	p := LookupProvider(Hunyuan)
	h := &HunyuanClient{Client: r.Client, Base: r.base(p), KeyUnread: r.DryRun,
		SubmitPath: r.Settings.getenv("KILN_HUNYUAN_SUBMIT_PATH"), QueryPath: r.Settings.getenv("KILN_HUNYUAN_QUERY_PATH")}
	if r.DryRun {
		return h, nil
	}
	h.Key, _ = r.Settings.Key(p)
	if h.Key == "" && needKey {
		return nil, &NeedsKeyError{Provider: p}
	}
	return h, nil
}

// ImageRequestKey is the cache key Image gives req, found without looking up a key.
func (r *Runner) ImageRequestKey(req *ImageRequest) string {
	o := &OpenAIClient{Base: r.base(LookupProvider(OpenAI))}
	return ImageKey(o.Endpoint(req), req)
}

// MeshRequestKey is the cache key Mesh gives s, found without looking up a key.
func (r *Runner) MeshRequestKey(s *MeshSpec) string {
	h := &HunyuanClient{Base: r.base(LookupProvider(Hunyuan)), SubmitPath: r.Settings.getenv("KILN_HUNYUAN_SUBMIT_PATH")}
	return MeshKey(h.submitURL(), s)
}

// Output is a file a request made.
type Output struct {
	Path       string `json:"path"`
	Sidecar    string `json:"sidecar"`
	SHA256     string `json:"sha256"`
	RequestKey string `json:"requestKey"`
	RequestID  string `json:"requestId,omitempty"`
	JobID      string `json:"jobId,omitempty"`
	// State is reused (the file already held this request's output), cached (served from the cache) or generated (paid for now).
	State string `json:"state"`
	// Preview is the provider's preview image of a mesh, saved beside it when there is one.
	Preview string `json:"preview,omitempty"`
}

// Output states.
const (
	StateReused    = "reused"
	StateCached    = "cached"
	StateGenerated = "generated"
)

// ImageKey is the cache key of an image request at endpoint.
func ImageKey(endpoint string, req *ImageRequest) string {
	var refs []string
	for _, in := range req.Refs {
		refs = append(refs, in.SHA256)
	}
	return RequestKey(map[string]any{"v": 1, "provider": OpenAI, "endpoint": endpoint, "model": req.Model, "prompt": req.Prompt,
		"size": req.Size, "quality": req.Quality, "background": req.Background, "refs": refs})
}

// Image makes the image req describes at out.
func (r *Runner) Image(ctx context.Context, req *ImageRequest, out string) (*Output, error) {
	o, err := r.OpenAI(false)
	if err != nil {
		return nil, err
	}
	endpoint := o.Endpoint(req)
	key := ImageKey(endpoint, req)
	res := &Output{Path: out, Sidecar: out + ProvenanceSuffix, RequestKey: key}
	if !r.Force && Current(out, key) {
		p, _ := ReadProvenance(out)
		res.State, res.SHA256, res.RequestID = StateReused, p.SHA256, p.RequestID
		return res, nil
	}
	prov := Provenance{Provider: OpenAI, Model: req.Model, Endpoint: redactEndpoint(endpoint), Operation: req.Operation(), Prompt: req.Prompt,
		Params: compact(map[string]string{"size": req.Size, "quality": req.Quality, "background": req.Background}), RequestKey: key, Terms: LookupProvider(OpenAI).Terms}
	for _, in := range req.Refs {
		prov.Inputs = append(prov.Inputs, ProvenanceInput{Role: orDefault(in.Role, "reference"), Name: in.Name, SHA256: in.SHA256})
	}
	var data []byte
	if e, cached := r.Cache.Load(key); cached != nil && !r.Force {
		data, res.State = cached, StateCached
		res.RequestID, prov.RequestID, prov.RevisedPrompt, prov.Generated = e.RequestID, e.RequestID, e.RevisedPrompt, e.Created
		r.log("%s: reused the cached result of the same request", out)
	} else {
		if o.Key == "" {
			return nil, &NeedsKeyError{Provider: LookupProvider(OpenAI)}
		}
		r.log("%s: %s %s with %s ...", out, req.Operation(), "image", req.Model)
		ir, err := o.Image(ctx, req)
		if err != nil {
			return nil, err
		}
		img, err := asPNG(out, ir.Image)
		if err != nil {
			return nil, fmt.Errorf("%s: decoding the generated image: %w", OpenAI, err)
		}
		data, res.State, res.RequestID = img, StateGenerated, ir.RequestID
		prov.RequestID, prov.RevisedPrompt, prov.Generated = ir.RequestID, ir.RevisedPrompt, r.now().UTC().Format(time.RFC3339)
		if err := r.Cache.Store(key, Entry{Provider: OpenAI, Model: req.Model, RequestID: ir.RequestID, RevisedPrompt: ir.RevisedPrompt, Created: prov.Generated, File: "image" + imageExt(data)}, data); err != nil {
			r.log("could not cache the result: %v", err)
		}
	}
	side, err := WriteOutput(out, data, prov)
	if err != nil {
		return nil, err
	}
	res.Sidecar, res.SHA256 = side, SHA256Hex(data)
	return res, nil
}

// MeshView is one extra view of a mesh request: a public URL, or a local image the uploader publishes when the request is sent.
type MeshView struct {
	Type string
	URL  string
	// File and Data are the local image; its hash keys the cache, so uploading again does not change the request.
	File string
	Data []byte
}

// MeshSpec is a mesh request before its views are uploaded.
type MeshSpec struct {
	Model     string
	Front     Input
	Views     []MeshView
	EnablePBR bool
	FaceCount int
	Format    string
}

// MeshKey is the cache key of a mesh request at endpoint.
func MeshKey(endpoint string, s *MeshSpec) string {
	var views []string
	for _, v := range s.Views {
		id := v.URL
		if v.Data != nil {
			id = SHA256Hex(v.Data)
		}
		views = append(views, v.Type+"="+id)
	}
	return RequestKey(map[string]any{"v": 1, "provider": Hunyuan, "endpoint": endpoint, "model": s.Model, "front": s.Front.SHA256,
		"views": views, "pbr": s.EnablePBR, "faces": s.FaceCount, "format": s.Format})
}

// request is s as sent, with placeholders for views not yet uploaded when preview is set.
func (s *MeshSpec) request(ctx context.Context, up *Uploader, preview bool) (*MeshRequest, error) {
	req := &MeshRequest{Model: s.Model, Front: s.Front, EnablePBR: s.EnablePBR, FaceCount: s.FaceCount, Format: s.Format}
	for _, v := range s.Views {
		u := v.URL
		if u == "" {
			switch {
			case preview:
				u = "https://uploaded-by-" + strings.ToLower(UploadEnv) + "/" + v.Type
			case up == nil:
				return nil, fmt.Errorf("view %s is a local file (%s), but Hunyuan takes only URLs: pass a URL, or set %s to a command that uploads {file} and prints its URL", v.Type, v.File, UploadEnv)
			default:
				var err error
				if u, err = up.Upload(ctx, v.File); err != nil {
					return nil, err
				}
			}
		}
		req.Views = append(req.Views, View{Type: v.Type, URL: u})
	}
	return req, nil
}

// PreviewMesh is the submit request s would send, for -dry-run; nothing is uploaded.
func (r *Runner) PreviewMesh(s *MeshSpec) (RequestPreview, error) {
	h, err := r.Hunyuan(false)
	if err != nil {
		return RequestPreview{}, err
	}
	req, err := s.request(context.Background(), nil, true)
	if err != nil {
		return RequestPreview{}, err
	}
	if err := req.Validate(); err != nil {
		return RequestPreview{}, err
	}
	return h.Preview(req), nil
}

// Mesh makes the model s describes at out: it reuses out or the cache, resumes a job an earlier run submitted, or uploads the views, submits a job and waits for it.
func (r *Runner) Mesh(ctx context.Context, s *MeshSpec, out string) (*Output, error) {
	h, err := r.Hunyuan(false)
	if err != nil {
		return nil, err
	}
	// Check the request with placeholder view URLs before anything is uploaded, so a request Hunyuan would refuse publishes no art.
	preq, err := s.request(ctx, nil, true)
	if err != nil {
		return nil, err
	}
	if err := preq.Validate(); err != nil {
		return nil, err
	}
	endpoint := h.submitURL()
	key := MeshKey(endpoint, s)
	res := &Output{Path: out, Sidecar: out + ProvenanceSuffix, RequestKey: key}
	if !r.Force && Current(out, key) {
		p, _ := ReadProvenance(out)
		res.State, res.SHA256, res.RequestID, res.JobID = StateReused, p.SHA256, p.RequestID, p.JobID
		return res, nil
	}
	prov := Provenance{Provider: Hunyuan, Model: s.Model, Endpoint: redactEndpoint(endpoint), Operation: "image-to-3d", RequestKey: key, Terms: LookupProvider(Hunyuan).Terms,
		Params: compact(map[string]string{"enable_pbr": strconv.FormatBool(s.EnablePBR), "face_count": intOrEmpty(s.FaceCount), "result_format": s.Format})}
	prov.Inputs = append(prov.Inputs, ProvenanceInput{Role: "front", Name: s.Front.Name, SHA256: s.Front.SHA256})
	var data, preview []byte
	if e, cached := r.Cache.Load(key); cached != nil && !r.Force {
		data, res.State = cached, StateCached
		res.RequestID, res.JobID = e.RequestID, e.JobID
		prov.RequestID, prov.JobID, prov.Generated = e.RequestID, e.JobID, e.Created
		r.log("%s: reused the cached result of the same request", out)
	} else {
		if h.Key == "" {
			return nil, &NeedsKeyError{Provider: LookupProvider(Hunyuan)}
		}
		job := r.Cache.PendingJob(key, r.now())
		if r.Force {
			job = nil
		}
		if job == nil {
			req, err := s.request(ctx, r.Uploader, false)
			if err != nil {
				return nil, err
			}
			if err := req.Validate(); err != nil {
				return nil, err
			}
			id, rid, err := h.Submit(ctx, req)
			if err != nil {
				return nil, err
			}
			job = &Job{Provider: Hunyuan, Model: s.Model, ID: id, RequestID: rid, Submitted: r.now().UTC().Format(time.RFC3339)}
			if err := r.Cache.SetPendingJob(key, *job); err != nil {
				r.log("could not record job %s; an interrupted run would submit it again: %v", id, err)
			}
			r.log("%s: submitted %s job %s", out, s.Model, id)
		} else {
			r.log("%s: resuming %s job %s submitted %s", out, s.Model, job.ID, job.Submitted)
		}
		last := ""
		st, err := h.Wait(ctx, s.Model, job.ID, r.pollInterval(), func(st *JobStatus) {
			if st.State != last {
				r.log("%s: job %s %s", out, job.ID, st.State)
				last = st.State
			}
		})
		if err != nil {
			if st != nil && st.State == JobFailed {
				_ = r.Cache.ClearPendingJob(key)
			}
			return nil, err
		}
		f, ok := PickFile(st.Files, orDefault(s.Format, defaultMeshFormat))
		if !ok {
			return nil, &Error{Provider: Hunyuan, Message: fmt.Sprintf("job %s finished without a %s file", job.ID, orDefault(s.Format, defaultMeshFormat)), RequestID: job.RequestID}
		}
		if data, err = h.Download(ctx, Hunyuan, f.URL); err != nil {
			return nil, err
		}
		if f.Preview != "" {
			if img, err := h.Download(ctx, Hunyuan, f.Preview); err == nil {
				preview = img
			}
		}
		res.State, res.RequestID, res.JobID = StateGenerated, job.RequestID, job.ID
		prov.RequestID, prov.JobID, prov.Generated = job.RequestID, job.ID, r.now().UTC().Format(time.RFC3339)
		if err := r.Cache.Store(key, Entry{Provider: Hunyuan, Model: s.Model, RequestID: job.RequestID, JobID: job.ID, Created: prov.Generated, File: "model." + strings.ToLower(orDefault(s.Format, defaultMeshFormat))}, data); err != nil {
			r.log("could not cache the result: %v", err)
		}
	}
	for _, v := range s.Views {
		in := ProvenanceInput{Role: v.Type, URL: RedactURL(v.URL)}
		if v.Data != nil {
			in.Name, in.SHA256 = filepath.Base(v.File), SHA256Hex(v.Data)
		}
		prov.Inputs = append(prov.Inputs, in)
	}
	side, err := WriteOutput(out, data, prov)
	if err != nil {
		return nil, err
	}
	res.Sidecar, res.SHA256 = side, SHA256Hex(data)
	if preview != nil {
		// The preview is generated too, so it carries the same provenance and credit as the model.
		pp := prov
		pp.Operation = "image-to-3d-preview"
		res.Preview = strings.TrimSuffix(out, extOf(out)) + ".preview" + imageExt(preview)
		if _, err := WriteOutput(res.Preview, preview, pp); err != nil {
			r.log("could not save the preview image: %v", err)
			res.Preview = ""
		}
	}
	return res, nil
}

func (r *Runner) pollInterval() time.Duration {
	if r.PollInterval > 0 {
		return r.PollInterval
	}
	return 10 * time.Second
}

// redactEndpoint keeps a URL's host and path.
func redactEndpoint(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return RedactURL(s)
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

func compact(m map[string]string) map[string]string {
	for k, v := range m {
		if v == "" {
			delete(m, k)
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func intOrEmpty(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func extOf(p string) string {
	if i := strings.LastIndexByte(p, '.'); i > strings.LastIndexAny(p, `/\`) {
		return p[i:]
	}
	return ""
}

// imageExt is the extension of an image's format.
func imageExt(data []byte) string {
	switch {
	case len(data) > 8 && string(data[1:4]) == "PNG":
		return ".png"
	case len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8:
		return ".jpg"
	case len(data) > 12 && string(data[8:12]) == "WEBP":
		return ".webp"
	}
	return ".bin"
}

// asPNG re-encodes an image as PNG when out is a .png and the image is in another format, such as a provider's JPEG answer or a JPEG -front.
func asPNG(out string, data []byte) ([]byte, error) {
	if !strings.EqualFold(extOf(out), ".png") || imageExt(data) == ".png" {
		return data, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// ReadInput reads a local image for a request.
func ReadInput(path, role string) (Input, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Input{}, err
	}
	in := NewInput(path, role, data)
	if !strings.HasPrefix(in.MIME, "image/") {
		return Input{}, fmt.Errorf("%s is %s, not an image", path, in.MIME)
	}
	return in, nil
}

// IsNeedsKey reports whether err is a missing key.
func IsNeedsKey(err error) bool {
	_, ok := errors.AsType[*NeedsKeyError](err)
	return ok
}

// PNGBytes re-encodes an image as PNG unless it already is one.
func PNGBytes(data []byte) ([]byte, error) { return asPNG("image.png", data) }
