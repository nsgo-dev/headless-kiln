package gen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
)

// Tripo's v3 API, as documented at https://developers.tripo3d.ai/en/docs/introduction.md: a task is created with a POST to a generation endpoint, polled with GET /v3/tasks/{task_id} and its files fetched from signed links that expire.

// Tripo regions: a key belongs to the site that issued it, and kiln never guesses which from the language or the network.
const (
	TripoOverseas = "ov"
	TripoChina    = "cn"
)

// TripoSite is one region's hosts: the API, the console a person signs in to, and the console's backend that serves the sign-in flow.
type TripoSite struct {
	API, Console, ConsoleAPI string
	// Lang is the locale segment the console nests its pages under.
	Lang string
}

// TripoSites are the international and China mainland sites, as the official CLI (npm tripo-cli 0.11.6, dist/config/config.js, MIT) lists them.
var TripoSites = map[string]TripoSite{
	TripoOverseas: {API: "https://openapi.tripo3d.ai", Console: "https://developers.tripo3d.ai", ConsoleAPI: "https://apiplatform.tripo3d.ai", Lang: "en"},
	TripoChina:    {API: "https://openapi.tripo3d.com", Console: "https://developers.tripo3d.com", ConsoleAPI: "https://apiplatform.tripo3d.com", Lang: "zh"},
}

// KeyPage is where a person creates a key on the site.
func (s TripoSite) KeyPage() string { return s.Console + "/" + s.Lang + "/keys" }

// TripoRegions lists the regions' names.
var TripoRegions = []string{TripoOverseas, TripoChina}

// TripoRegion returns the region Tripo's key belongs to and where that came from: -region, KILN_TRIPO_REGION, TRIPO_REGION (the official CLI's), the region stored with the key, else the international site.
func (s *Settings) TripoRegion() (region, from string, err error) {
	region, from = s.Region, "flag"
	for _, env := range []string{"KILN_TRIPO_REGION", "TRIPO_REGION"} {
		if region == "" {
			region, from = s.getenv(env), "env "+env
		}
	}
	if region == "" {
		region, from = s.readConfig().Regions[Tripo], "config"
	}
	if region == "" {
		return TripoOverseas, "default", nil
	}
	region = strings.ToLower(strings.TrimSpace(region))
	if _, ok := TripoSites[region]; !ok {
		return TripoOverseas, from, fmt.Errorf("unknown Tripo region %q (from %s): want ov (international) or cn (China mainland)", region, from)
	}
	return region, from, nil
}

// SetTripoRegion records the region of the stored Tripo key in gen.yaml; "" forgets it.
func (s *Settings) SetTripoRegion(region string) error {
	c := s.readConfig()
	if region == "" {
		delete(c.Regions, Tripo)
	} else {
		if c.Regions == nil {
			c.Regions = map[string]string{}
		}
		c.Regions[Tripo] = region
	}
	return s.writeConfig(c)
}

// The H series and P series models, per https://developers.tripo3d.ai/en/docs/models-and-versions.md.
const (
	TripoH31 = "v3.1-20260211"
	TripoH30 = "v3.0-20250812"
	TripoP2  = "P2-20260801"
	TripoP1  = "P1-20260311"
)

// TripoModels are the 3D generation models the text, image and multiview endpoints take.
var TripoModels = []string{TripoH31, TripoH30, TripoP2, TripoP1}

// TripoViews are the multiview slots in the order the API canonicalizes them to.
var TripoViews = []string{"front", "left", "back", "right"}

// Tripo generation operations, each its own endpoint under /v3/generation.
const (
	TripoText      = "text-to-model"
	TripoImage     = "image-to-model"
	TripoMultiview = "multiview-to-model"
)

// TripoInput is one image of a request: a public URL, or a local image uploaded for a file_token when the task is created.
type TripoInput struct {
	// Role is image, or a view of TripoViews.
	Role string
	URL  string
	File Input
}

// id is what the input contributes to the cache key: its URL, or its bytes' hash, so an upload's fresh token does not change the request.
func (in TripoInput) id() string {
	if in.URL != "" {
		return in.URL
	}
	return "sha256:" + in.File.SHA256
}

// TripoSpec is one generation request. Optional parameters left at their zero value, or nil, are not sent and take Tripo's defaults.
type TripoSpec struct {
	Operation string
	Model     string
	// Prompt and Negative are text-to-model's; Inputs are image-to-model's one image or multiview-to-model's views.
	Prompt, Negative string
	Inputs           []TripoInput

	FaceLimit                       int
	Texture, PBR                    *bool
	TextureQuality, GeometryQuality string
	Quad, SmartLowPoly, AutoSize    bool
	// Autofix is image-to-model's enable_image_autofix.
	Autofix                           bool
	ModelSeed, TextureSeed, ImageSeed *int
}

// P reports whether the model is a P series one, whose endpoints take fewer parameters.
func (s *TripoSpec) P() bool { return s.Model == TripoP1 || s.Model == TripoP2 }

// Image limits of the image endpoints and of POST /v3/files.
const tripoMaxImage = 20 << 20

// Validate checks what Tripo would refuse, before anything is uploaded or billed; the ranges are the documented ones of each endpoint and series.
func (s *TripoSpec) Validate() error {
	if !slices.Contains(TripoModels, s.Model) {
		return fmt.Errorf("model must be %s, got %q", strings.Join(TripoModels, ", "), s.Model)
	}
	switch s.Operation {
	case TripoText:
		if strings.TrimSpace(s.Prompt) == "" {
			return fmt.Errorf("no prompt")
		}
		if n := len([]rune(s.Prompt)); n > 1024 {
			return fmt.Errorf("the prompt is %d characters; Tripo takes at most 1024", n)
		}
		if n := len([]rune(s.Negative)); n > 255 {
			return fmt.Errorf("the negative prompt is %d characters; Tripo takes at most 255", n)
		}
	case TripoImage:
		if len(s.Inputs) != 1 {
			return fmt.Errorf("image-to-model takes one image")
		}
	case TripoMultiview:
		roles := map[string]bool{}
		for _, in := range s.Inputs {
			if !slices.Contains(TripoViews, in.Role) || roles[in.Role] {
				return fmt.Errorf("view %q: each of %s at most once", in.Role, strings.Join(TripoViews, ", "))
			}
			roles[in.Role] = true
		}
		if !roles["front"] || len(s.Inputs) < 2 {
			return fmt.Errorf("multiview-to-model needs the front view and at least one other")
		}
	default:
		return fmt.Errorf("unknown Tripo operation %q", s.Operation)
	}
	if s.Operation != TripoText && (s.Negative != "" || s.ImageSeed != nil) {
		return fmt.Errorf("a negative prompt and an image seed are text-to-model's")
	}
	if s.Operation != TripoImage && s.Autofix {
		return fmt.Errorf("image autofix is image-to-model's")
	}
	for _, in := range s.Inputs {
		if in.URL != "" {
			if !strings.HasPrefix(in.URL, "https://") && !strings.HasPrefix(in.URL, "http://") {
				return fmt.Errorf("%s: want an http(s) URL or a local file, got %q", in.Role, in.URL)
			}
			continue
		}
		if !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, in.File.MIME) {
			return fmt.Errorf("%s: %s is %s; Tripo takes PNG, JPEG or WebP", in.Role, in.File.Name, in.File.MIME)
		}
		if len(in.File.Data) > tripoMaxImage {
			return fmt.Errorf("%s: %s is %d MiB; Tripo takes images of at most 20 MiB", in.Role, in.File.Name, len(in.File.Data)>>20)
		}
	}
	if s.TextureQuality != "" && !slices.Contains([]string{"fast", "standard", "detailed", "extreme"}, s.TextureQuality) {
		return fmt.Errorf("texture quality must be fast, standard, detailed or extreme, got %q", s.TextureQuality)
	}
	if s.Texture != nil && !*s.Texture && s.PBR != nil && *s.PBR {
		return fmt.Errorf("PBR materials need a texture: Tripo turns the texture back on when pbr is true")
	}
	if s.P() {
		if s.GeometryQuality != "" || s.SmartLowPoly {
			return fmt.Errorf("%s is a P series model, which takes no geometry quality or smart low poly", s.Model)
		}
		if s.Quad && s.Model != TripoP2 {
			return fmt.Errorf("quad output is %s's among the P series", TripoP2)
		}
	} else if s.GeometryQuality != "" && !slices.Contains([]string{"standard", "detailed"}, s.GeometryQuality) {
		return fmt.Errorf("geometry quality must be standard or detailed, got %q", s.GeometryQuality)
	}
	if lo, hi := s.faceRange(); s.FaceLimit != 0 && (s.FaceLimit < lo || s.FaceLimit > hi) {
		return fmt.Errorf("face limit must be between %d and %d for %s with these options, got %d", lo, hi, s.Model, s.FaceLimit)
	}
	return nil
}

// faceRange is the documented face_limit range for the model and its options.
func (s *TripoSpec) faceRange() (int, int) {
	switch {
	case s.Model == TripoP1:
		return 50, 20000
	case s.Model == TripoP2 && s.Quad:
		return 48, 25000
	case s.Model == TripoP2:
		return 48, 50000
	case s.SmartLowPoly && s.Quad:
		return 500, 10000
	case s.SmartLowPoly:
		return 500, 20000
	case s.Quad:
		return 1, 150000
	case s.GeometryQuality == "detailed":
		return 1, 2000000
	case s.Model == TripoH30:
		return 1, 1000000
	}
	return 1, 1500000
}

// body is the create request's JSON with images standing as inputs gives them: file tokens or URLs when sent, the cache ids when keyed.
func (s *TripoSpec) body(inputs []string) map[string]any {
	b := map[string]any{"model": s.Model}
	switch s.Operation {
	case TripoText:
		b["prompt"] = s.Prompt
		if s.Negative != "" {
			b["negative_prompt"] = s.Negative
		}
	case TripoImage:
		b["input"] = inputs[0]
	case TripoMultiview:
		// The view-key form, which the docs recommend: one object per view, the server ordering them front, left, back, right.
		var views []map[string]string
		for i, in := range s.Inputs {
			views = append(views, map[string]string{in.Role: inputs[i]})
		}
		b["inputs"] = views
	}
	if s.FaceLimit > 0 {
		b["face_limit"] = s.FaceLimit
	}
	for k, v := range map[string]*bool{"texture": s.Texture, "pbr": s.PBR} {
		if v != nil {
			b[k] = *v
		}
	}
	for k, v := range map[string]string{"texture_quality": s.TextureQuality, "geometry_quality": s.GeometryQuality} {
		if v != "" {
			b[k] = v
		}
	}
	for k, v := range map[string]bool{"quad": s.Quad, "smart_low_poly": s.SmartLowPoly, "auto_size": s.AutoSize, "enable_image_autofix": s.Autofix} {
		if v {
			b[k] = true
		}
	}
	for k, v := range map[string]*int{"model_seed": s.ModelSeed, "texture_seed": s.TextureSeed, "image_seed": s.ImageSeed} {
		if v != nil {
			b[k] = *v
		}
	}
	return b
}

func (s *TripoSpec) inputIDs() []string {
	var ids []string
	for _, in := range s.Inputs {
		ids = append(ids, in.id())
	}
	return ids
}

// TripoKey is the cache key of a generation request at endpoint.
func TripoKey(endpoint string, s *TripoSpec) string {
	return RequestKey(map[string]any{"v": 1, "provider": Tripo, "endpoint": endpoint, "body": s.body(s.inputIDs())})
}

// TripoClient talks to Tripo's API at Base.
type TripoClient struct {
	*Client
	Base, Key string
	// KeyUnread marks a client built for -dry-run, which never looks up the key.
	KeyUnread bool
}

func (t *TripoClient) url(path string) string { return t.Base + "/v3" + path }

// Endpoint is the create URL of an operation.
func (t *TripoClient) Endpoint(op string) string { return t.url("/generation/" + op) }

// envelope is Tripo's {"code": 0, "data": ...} answer; a non-zero code is an error even under HTTP 200.
func (t *TripoClient) envelope(data []byte, rid string, v any) error {
	var env struct {
		Code any             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("%s: unreadable response: %w", Tripo, err)
	}
	if c := codeString(env.Code); c != "" && c != "0" {
		return apiError(Tripo, 0, data, rid)
	}
	if err := json.Unmarshal(env.Data, v); err != nil {
		return fmt.Errorf("%s: unreadable response data: %w", Tripo, err)
	}
	return nil
}

func (t *TripoClient) get(ctx context.Context, path string, v any) error {
	data, rid, err := t.do(ctx, call{provider: Tripo, method: http.MethodGet, url: t.url(path), key: t.Key})
	if err != nil {
		return err
	}
	return t.envelope(data, rid, v)
}

func (t *TripoClient) post(ctx context.Context, path string, body any, v any) (string, error) {
	data, rid, err := t.postJSON(ctx, Tripo, t.url(path), t.Key, body)
	if err != nil {
		return rid, err
	}
	return rid, t.envelope(data, rid, v)
}

// Upload sends a local image and returns its file_token: PNG and JPEG through POST /v3/files, the formats that endpoint lists, and WebP through POST /v3/files/presign and a PUT to the signed URL it returns, which takes WebP. Neither bills.
func (t *TripoClient) Upload(ctx context.Context, in Input) (string, error) {
	var v struct {
		FileToken    string `json:"file_token"`
		PresignedURL string `json:"presigned_url"`
	}
	if in.MIME == "image/png" || in.MIME == "image/jpeg" {
		body, ct, err := multipartBody([]Part{{Name: "file", Filename: in.Name, MIME: in.MIME, Data: in.Data}})
		if err != nil {
			return "", err
		}
		data, rid, err := t.do(ctx, call{provider: Tripo, url: t.url("/files"), key: t.Key, contentType: ct, body: body})
		if err != nil {
			return "", err
		}
		if err := t.envelope(data, rid, &v); err != nil {
			return "", err
		}
	} else {
		if _, err := t.post(ctx, "/files/presign", map[string]string{"format": strings.TrimPrefix(in.MIME, "image/")}, &v); err != nil {
			return "", err
		}
		if v.PresignedURL == "" {
			return "", fmt.Errorf("%s: the presign answer has no upload URL", Tripo)
		}
		if err := t.put(ctx, v.PresignedURL, in.Data); err != nil {
			return "", err
		}
	}
	if v.FileToken == "" {
		return "", fmt.Errorf("%s: uploading %s returned no file_token", Tripo, in.Name)
	}
	return v.FileToken, nil
}

// put uploads data to a presigned storage URL, which carries its own signature, so no key goes with it.
func (t *TripoClient) put(ctx context.Context, signed string, data []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, signed, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("User-Agent", assets.UserAgent)
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%s: uploading to %s: %s", Tripo, RedactURL(signed), redactErr(err, ""))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s: uploading to %s: HTTP %d", Tripo, RedactURL(signed), resp.StatusCode)
	}
	return nil
}

// Create starts a generation task and returns its id. It is sent once: a lost answer may still have created a billed task.
func (t *TripoClient) Create(ctx context.Context, s *TripoSpec, inputs []string) (id, requestID string, err error) {
	var v struct {
		TaskID string `json:"task_id"`
	}
	rid, err := t.post(ctx, "/generation/"+s.Operation, s.body(inputs), &v)
	if err != nil {
		return "", rid, err
	}
	if v.TaskID == "" {
		return "", rid, fmt.Errorf("%s: the create answer has no task_id", Tripo)
	}
	return v.TaskID, rid, nil
}

// Preview describes the create request for -dry-run; local images show as the upload that would precede it.
func (t *TripoClient) Preview(s *TripoSpec) RequestPreview {
	var inputs []string
	for _, in := range s.Inputs {
		if in.URL != "" {
			inputs = append(inputs, RedactURL(in.URL))
		} else {
			inputs = append(inputs, fmt.Sprintf("<file_token of %s, %d bytes, sha256 %s>", in.File.Name, len(in.File.Data), short(in.File.SHA256)))
		}
	}
	return RequestPreview{
		Provider: Tripo, Method: http.MethodPost, URL: t.Endpoint(s.Operation), Authorization: maskBearer(t.Key, t.KeyUnread),
		ContentType: "application/json", Body: s.body(inputs),
		Then: fmt.Sprintf("GET %s until the status is success, failed or cancelled, then download output.model_url", t.url("/tasks/{task_id}")),
	}
}

// TripoTask is a task as GET /v3/tasks/{task_id} reports it (https://developers.tripo3d.ai/en/docs/task-query.md), without its signed links.
type TripoTask struct {
	ID            string   `json:"taskId"`
	Type          string   `json:"type,omitempty"`
	Status        string   `json:"status"`
	Progress      int      `json:"progress"`
	ErrorCode     *int     `json:"errorCode,omitempty"`
	ErrorMessage  string   `json:"errorMessage,omitempty"`
	Credits       *float64 `json:"credits,omitempty"`
	CostAmount    string   `json:"costAmount,omitempty"`
	Currency      string   `json:"currency,omitempty"`
	FilesExpired  bool     `json:"filesExpired,omitempty"`
	FilesExpireAt string   `json:"filesExpireAt,omitempty"`
	CreatedAt     string   `json:"createdAt,omitempty"`
	CompletedAt   string   `json:"completedAt,omitempty"`
	// ModelURL and PreviewURL are output.model_url and output.rendered_image_url: signed, short-lived, and never printed.
	ModelURL   string `json:"-"`
	PreviewURL string `json:"-"`
}

// Cost renders what the task cost, such as "30 credits (0.30 USD)", or "" when Tripo did not say.
func (t *TripoTask) Cost() string {
	var parts []string
	if t.Credits != nil {
		parts = append(parts, strconv.FormatFloat(*t.Credits, 'f', -1, 64)+" credits")
	}
	if t.CostAmount != "" {
		parts = append(parts, "("+strings.TrimSpace(t.CostAmount+" "+t.Currency)+")")
	}
	return strings.Join(parts, " ")
}

// Task statuses. Tripo documents queued, running, success, failed and cancelled; banned and expired are older answers it now reports as failed, and any other word, unknown among them, means keep waiting.
const (
	TripoQueued    = "queued"
	TripoRunning   = "running"
	TripoSuccess   = "success"
	TripoFailed    = "failed"
	TripoCancelled = "cancelled"
)

// Done reports whether the task has ended, and its error when it ended without its files.
func (t *TripoTask) Done() (bool, error) {
	switch t.Status {
	case TripoSuccess:
		if t.FilesExpired {
			return true, &Error{Provider: Tripo, Reason: "the task's files have expired", Message: fmt.Sprintf("task %s succeeded, but Tripo deleted its files at %s", t.ID, t.FilesExpireAt)}
		}
		return true, nil
	case TripoFailed, TripoCancelled, "banned", "expired":
		e := &Error{Provider: Tripo, Reason: "task " + t.Status, Message: t.ErrorMessage}
		if t.ErrorCode != nil {
			e.Code = strconv.Itoa(*t.ErrorCode)
		}
		if e.Message == "" {
			e.Message = "task " + t.ID
		}
		return true, e
	}
	return false, nil
}

// Task asks for a task's state once.
func (t *TripoClient) Task(ctx context.Context, id string) (*TripoTask, error) {
	var v struct {
		TaskID       string   `json:"task_id"`
		Type         string   `json:"type"`
		Status       string   `json:"status"`
		Progress     int      `json:"progress"`
		ErrorCode    *int     `json:"error_code"`
		ErrorMessage string   `json:"error_message"`
		Credits      *float64 `json:"credits_consumed"`
		CostAmount   string   `json:"cost_amount"`
		Currency     string   `json:"currency"`
		FilesExpired bool     `json:"files_expired"`
		ExpireAt     string   `json:"files_expire_at"`
		CreatedAt    string   `json:"created_at"`
		CompletedAt  string   `json:"completed_at"`
		Output       *struct {
			ModelURL         string `json:"model_url"`
			RenderedImageURL string `json:"rendered_image_url"`
		} `json:"output"`
	}
	if err := t.get(ctx, "/tasks/"+url.PathEscape(id), &v); err != nil {
		return nil, err
	}
	task := &TripoTask{ID: orDefault(v.TaskID, id), Type: v.Type, Status: strings.ToLower(strings.TrimSpace(v.Status)), Progress: v.Progress,
		ErrorCode: v.ErrorCode, ErrorMessage: v.ErrorMessage, Credits: v.Credits, CostAmount: v.CostAmount, Currency: v.Currency,
		FilesExpired: v.FilesExpired, FilesExpireAt: v.ExpireAt, CreatedAt: v.CreatedAt, CompletedAt: v.CompletedAt}
	if v.Output != nil {
		task.ModelURL, task.PreviewURL = v.Output.ModelURL, v.Output.RenderedImageURL
	}
	return task, nil
}

// tripoMaxPoll caps the poll interval as it backs off while a task's state stays the same.
const tripoMaxPoll = 15 * time.Second

// Wait polls the task until it ends or ctx does, starting every interval and backing off to tripoMaxPoll while nothing changes; progress, when set, sees each answer. Polling is a GET, so a passing network or server error is waited out.
func (t *TripoClient) Wait(ctx context.Context, id string, interval time.Duration, progress func(*TripoTask)) (*TripoTask, error) {
	failures, wait, last := 0, interval, ""
	for {
		task, err := t.Task(ctx, id)
		if err != nil {
			e, isAPI := errors.AsType[*Error](err)
			if ctx.Err() != nil || IsAuth(err) || isAPI && e.Status >= 400 && e.Status < 500 && e.Status != http.StatusTooManyRequests {
				return nil, err
			}
			if failures++; failures >= maxQueryFailures {
				return nil, err
			}
		} else {
			failures = 0
			if progress != nil {
				progress(task)
			}
			if done, err := task.Done(); done {
				return task, err
			}
			if state := fmt.Sprint(task.Status, task.Progress); state != last {
				wait, last = interval, state
			} else {
				wait = min(wait*3/2, max(interval, tripoMaxPoll))
			}
		}
		if err := t.sleep(ctx, wait); err != nil {
			return task, err
		}
	}
}

// TripoBalance is GET /v3/account/balance: credits, and the same in USD at 1 credit = $0.01.
type TripoBalance struct {
	Balance       float64 `json:"balance"`
	Frozen        float64 `json:"frozen"`
	Currency      string  `json:"currency,omitempty"`
	BalanceAmount string  `json:"balanceAmount,omitempty"`
	FrozenAmount  string  `json:"frozenAmount,omitempty"`
}

// Balance asks for the account's balance.
func (t *TripoClient) Balance(ctx context.Context) (*TripoBalance, error) {
	var v struct {
		Balance       float64 `json:"balance"`
		Frozen        float64 `json:"frozen"`
		Currency      string  `json:"currency"`
		BalanceAmount string  `json:"balance_amount"`
		FrozenAmount  string  `json:"frozen_amount"`
	}
	if err := t.get(ctx, "/account/balance", &v); err != nil {
		return nil, err
	}
	return &TripoBalance{Balance: v.Balance, Frozen: v.Frozen, Currency: v.Currency, BalanceAmount: v.BalanceAmount, FrozenAmount: v.FrozenAmount}, nil
}

// tripoReasons name the documented request error codes (https://developers.tripo3d.ai/en/docs/error-handling.md) whose HTTP status alone would mislead.
var tripoReasons = map[string]string{
	"2":    "the key was refused",
	"1002": "the key was refused",
	"1007": "rate limited",
	"1008": "the service is temporarily unavailable",
	"2000": "the concurrency limit is reached: wait for a running task of the same kind to finish",
	"2001": "no such task",
	"2006": "the source task's files have expired",
	"2008": "the input was rejected by the content policy",
	"2010": "the balance is too low",
	"2015": "the model version is retired",
}

func tripoReason(e *Error) {
	if r := tripoReasons[e.Code]; r != "" {
		e.Reason = r
	}
}

// ModelExt is the extension of a downloaded model's format: .glb, .fbx (what Tripo sends for an H series quad mesh), .zip or .bin.
func ModelExt(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("glTF")):
		return ".glb"
	case bytes.HasPrefix(data, []byte("Kaydara FBX Binary")):
		return ".fbx"
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return ".zip"
	}
	return ".bin"
}
