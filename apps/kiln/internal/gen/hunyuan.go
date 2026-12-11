package gen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The TokenHub 3D endpoints, as documented at https://cloud.tencent.com/document/product/1823/137181: submit returns a job id valid for 24 hours, query takes the model and that id. KILN_HUNYUAN_SUBMIT_PATH and KILN_HUNYUAN_QUERY_PATH override them for a gateway that maps them elsewhere.
const (
	HunyuanSubmitPath = "/v1/api/3d/submit"
	HunyuanQueryPath  = "/v1/api/3d/query"
)

// HunyuanModels are the image-to-3D models; only the 3.x ones take multi-view images and a face count.
var HunyuanModels = []string{"hy-3d-3.1", "hy-3d-3.0", "hy-3d-express"}

// View is one extra view of a mesh job: a public URL, since Hunyuan's multi_view_images takes no inline image.
type View struct {
	Type   string `json:"view_type"`
	URL    string `json:"view_image_url"`
	SHA256 string `json:"-"`
}

// MeshRequest asks Hunyuan 3D for a model from a front image and optional other views.
type MeshRequest struct {
	Model     string
	Front     Input
	Views     []View
	EnablePBR bool
	// FaceCount is the target face count, 0 for the provider's default.
	FaceCount int
	// Format is the result_format, such as GLB.
	Format string
}

// Validate checks what the provider would refuse, before anything is billed.
func (r *MeshRequest) Validate() error {
	if !slices.Contains(HunyuanModels, r.Model) {
		return fmt.Errorf("model must be %s, got %q", strings.Join(HunyuanModels, ", "), r.Model)
	}
	if len(r.Front.Data) == 0 {
		return fmt.Errorf("no front image")
	}
	if len(r.Front.Data) > 6<<20 {
		return fmt.Errorf("the front image is %d MiB; Hunyuan takes at most 6 MiB inline", len(r.Front.Data)>>20)
	}
	express := r.Model == "hy-3d-express"
	if express && len(r.Views) > 0 {
		return fmt.Errorf("%s takes no multi-view images; use hy-3d-3.1 or hy-3d-3.0", r.Model)
	}
	if express && r.FaceCount != 0 {
		return fmt.Errorf("%s takes no face count", r.Model)
	}
	if r.FaceCount != 0 && (r.FaceCount < 3000 || r.FaceCount > 1500000) {
		return fmt.Errorf("face count must be between 3000 and 1500000, got %d", r.FaceCount)
	}
	seen := map[string]bool{}
	for _, v := range r.Views {
		if !ValidHunyuanView(v.Type) {
			return fmt.Errorf("view %q: Hunyuan views are %s", v.Type, strings.Join(HunyuanViews, ", "))
		}
		if seen[v.Type] {
			return fmt.Errorf("view %q given twice", v.Type)
		}
		seen[v.Type] = true
		if !strings.HasPrefix(v.URL, "https://") && !strings.HasPrefix(v.URL, "http://") {
			return fmt.Errorf("view %q: Hunyuan needs a public http(s) URL, got %q", v.Type, v.URL)
		}
	}
	return nil
}

// body is the submit JSON; with preview the front image is replaced by its size and hash.
func (r *MeshRequest) body(preview bool) map[string]any {
	b := map[string]any{"model": r.Model, "enable_pbr": r.EnablePBR}
	if preview {
		b["image_base64"] = fmt.Sprintf("<%s, %d bytes, sha256 %s>", r.Front.Name, len(r.Front.Data), short(r.Front.SHA256))
	} else {
		b["image_base64"] = base64.StdEncoding.EncodeToString(r.Front.Data)
	}
	if len(r.Views) > 0 {
		views := slices.Clone(r.Views)
		if preview {
			for i := range views {
				views[i].URL = RedactURL(views[i].URL)
			}
		}
		b["multi_view_images"] = views
	}
	if r.FaceCount > 0 {
		b["face_count"] = r.FaceCount
	}
	if r.Format != "" {
		b["result_format"] = r.Format
	}
	return b
}

// HunyuanClient talks to TokenHub at Base.
type HunyuanClient struct {
	*Client
	Base, Key             string
	SubmitPath, QueryPath string
	// KeyUnread marks a client built for -dry-run, which never looks up the key.
	KeyUnread bool
}

func (h *HunyuanClient) submitURL() string {
	return h.Base + orDefault(h.SubmitPath, HunyuanSubmitPath)
}
func (h *HunyuanClient) queryURL() string { return h.Base + orDefault(h.QueryPath, HunyuanQueryPath) }

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// Preview describes the submit request for -dry-run.
func (h *HunyuanClient) Preview(r *MeshRequest) RequestPreview {
	return RequestPreview{
		Provider: Hunyuan, Method: http.MethodPost, URL: h.submitURL(), Authorization: maskBearer(h.Key, h.KeyUnread),
		ContentType: "application/json", Body: r.body(true),
		Then: fmt.Sprintf("POST %s {model, id} until status is completed or failed, then download the %s file", h.queryURL(), strings.ToLower(orDefault(r.Format, "GLB"))),
	}
}

// Submit starts the job and returns its id.
func (h *HunyuanClient) Submit(ctx context.Context, r *MeshRequest) (id, requestID string, err error) {
	data, rid, err := h.postJSON(ctx, Hunyuan, h.submitURL(), h.Key, r.body(false))
	if err != nil {
		return "", rid, err
	}
	var v struct {
		ID     any    `json:"id"`
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return "", rid, fmt.Errorf("%s: unreadable submit response: %w", Hunyuan, err)
	}
	id = codeString(v.ID)
	if id == "" {
		id = v.TaskID
	}
	if id == "" {
		return "", rid, apiError(Hunyuan, 0, data, rid)
	}
	return id, rid, nil
}

// Job states.
const (
	JobQueued    = "queued"
	JobRunning   = "running"
	JobCompleted = "completed"
	JobFailed    = "failed"
)

// ResultFile is one file a finished job made.
type ResultFile struct {
	Type    string `json:"type"`
	URL     string `json:"url"`
	Preview string `json:"preview_image_url"`
}

// JobStatus is one answer of the query endpoint.
type JobStatus struct {
	State   string
	Files   []ResultFile
	Credits int
	Err     error
}

// jobStates maps the status words TokenHub's jobs use to kiln's four states; an unknown word counts as running, so a new intermediate state does not end the wait.
var jobStates = map[string]string{
	"queued": JobQueued, "pending": JobQueued, "submitted": JobQueued, "created": JobQueued, "waiting": JobQueued,
	"in_progress": JobRunning, "running": JobRunning, "processing": JobRunning,
	"completed": JobCompleted, "succeeded": JobCompleted, "success": JobCompleted, "done": JobCompleted,
	"failed": JobFailed, "fail": JobFailed, "cancelled": JobFailed, "canceled": JobFailed, "expired": JobFailed, "timeout": JobFailed,
}

// Query asks for the job's state once.
func (h *HunyuanClient) Query(ctx context.Context, model, id string) (*JobStatus, error) {
	data, rid, err := h.postJSON(ctx, Hunyuan, h.queryURL(), h.Key, map[string]any{"model": model, "id": id})
	if err != nil {
		return nil, err
	}
	var v struct {
		Status  string       `json:"status"`
		Data    []ResultFile `json:"data"`
		Credits int          `json:"result_credit_consumed"`
		Error   *struct {
			Code    any    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("%s: unreadable query response: %w", Hunyuan, err)
	}
	st := &JobStatus{Files: v.Data, Credits: v.Credits}
	st.State = jobStates[strings.ToLower(strings.TrimSpace(v.Status))]
	if st.State == "" {
		st.State = JobRunning
	}
	if v.Error != nil && (v.Error.Message != "" || codeString(v.Error.Code) != "" && codeString(v.Error.Code) != "0") {
		st.State = JobFailed
	}
	if st.State == JobFailed {
		e := &Error{Provider: Hunyuan, Message: v.Message, RequestID: rid}
		if v.Error != nil {
			e.Message, e.Code = v.Error.Message, codeString(v.Error.Code)
		}
		if e.Message == "" {
			e.Message = "status " + v.Status
		}
		st.Err = e
	}
	return st, nil
}

// maxQueryFailures is how many queries in a row may fail before Wait gives up; a query bills nothing, so a passing network or server error is waited out.
const maxQueryFailures = 5

// Wait polls the job every interval until it completes or fails, or ctx ends; progress, when set, sees each state.
func (h *HunyuanClient) Wait(ctx context.Context, model, id string, interval time.Duration, progress func(*JobStatus)) (*JobStatus, error) {
	failures := 0
	for {
		st, err := h.Query(ctx, model, id)
		if err != nil {
			e, isAPI := errors.AsType[*Error](err)
			if ctx.Err() != nil || IsAuth(err) || isAPI && e.Status >= 400 && e.Status < 500 && e.Status != http.StatusTooManyRequests {
				return nil, err
			}
			if failures++; failures >= maxQueryFailures {
				return nil, err
			}
			if serr := h.sleep(ctx, interval); serr != nil {
				return nil, err
			}
			continue
		}
		failures = 0
		if progress != nil {
			progress(st)
		}
		switch st.State {
		case JobCompleted:
			return st, nil
		case JobFailed:
			return st, st.Err
		}
		if err := h.sleep(ctx, interval); err != nil {
			return nil, fmt.Errorf("%s: job %s still %s: %w", Hunyuan, id, st.State, err)
		}
	}
}

// PickFile returns the result file of the given type (glb, obj, ...), matched by its type or its URL's extension.
func PickFile(files []ResultFile, typ string) (ResultFile, bool) {
	typ = strings.ToLower(typ)
	for _, f := range files {
		if strings.EqualFold(f.Type, typ) {
			return f, true
		}
	}
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(RedactURL(f.URL)), "."+typ) {
			return f, true
		}
	}
	return ResultFile{}, false
}
