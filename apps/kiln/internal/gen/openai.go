package gen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

// Input is an image sent to a provider, with its SHA-256 for the cache key and provenance.
type Input struct {
	// Name is the file name sent with it, and Role what it stands for (reference, front, back, ...).
	Name   string `json:"name"`
	Role   string `json:"role,omitempty"`
	SHA256 string `json:"sha256"`
	MIME   string `json:"-"`
	Data   []byte `json:"-"`
}

// NewInput wraps image bytes read from path.
func NewInput(path, role string, data []byte) Input {
	return Input{Name: filepath.Base(path), Role: role, SHA256: SHA256Hex(data), MIME: http.DetectContentType(data), Data: data}
}

// ImageRequest asks an OpenAI-compatible images endpoint for one image: generated from Prompt, or, with Refs, edited from those reference images.
type ImageRequest struct {
	Model      string  `json:"model"`
	Prompt     string  `json:"prompt"`
	Size       string  `json:"size,omitempty"`
	Quality    string  `json:"quality,omitempty"`
	Background string  `json:"background,omitempty"`
	Refs       []Input `json:"refs,omitempty"`
}

// Operation is generate or edit.
func (r *ImageRequest) Operation() string {
	if len(r.Refs) > 0 {
		return "edit"
	}
	return "generate"
}

// ImageResult is what the endpoint returned.
type ImageResult struct {
	Image         []byte
	RevisedPrompt string
	RequestID     string
}

// OpenAIClient talks to an OpenAI-compatible images API at Base.
type OpenAIClient struct {
	*Client
	Base, Key string
	// KeyUnread marks a client built for -dry-run, which never looks up the key.
	KeyUnread bool
}

// Endpoint is the URL r goes to.
func (o *OpenAIClient) Endpoint(r *ImageRequest) string {
	if len(r.Refs) > 0 {
		return o.Base + "/v1/images/edits"
	}
	return o.Base + "/v1/images/generations"
}

// generationBody is the JSON of /v1/images/generations.
func generationBody(r *ImageRequest) map[string]any {
	body := map[string]any{"model": r.Model, "prompt": r.Prompt, "n": 1}
	if r.Size != "" {
		body["size"] = r.Size
	}
	if r.Quality != "" {
		body["quality"] = r.Quality
	}
	if r.Background != "" {
		body["background"] = r.Background
	}
	return body
}

// editParts are the multipart fields of /v1/images/edits: one image field per reference, named image[] when there are several, as OpenAI's own clients send them.
func editParts(r *ImageRequest) []Part {
	parts := []Part{{Name: "model", Value: r.Model}, {Name: "prompt", Value: r.Prompt}, {Name: "n", Value: "1"}}
	if r.Size != "" {
		parts = append(parts, Part{Name: "size", Value: r.Size})
	}
	if r.Quality != "" {
		parts = append(parts, Part{Name: "quality", Value: r.Quality})
	}
	if r.Background != "" {
		parts = append(parts, Part{Name: "background", Value: r.Background})
	}
	field := "image"
	if len(r.Refs) > 1 {
		field = "image[]"
	}
	for _, in := range r.Refs {
		parts = append(parts, Part{Name: field, Filename: in.Name, MIME: in.MIME, Data: in.Data})
	}
	return parts
}

// Preview describes r as it would be sent, for -dry-run: the URL, the masked key and the body, with images as their name, size and hash.
func (o *OpenAIClient) Preview(r *ImageRequest) RequestPreview {
	p := RequestPreview{Provider: OpenAI, Method: http.MethodPost, URL: o.Endpoint(r), Authorization: maskBearer(o.Key, o.KeyUnread)}
	if len(r.Refs) == 0 {
		p.ContentType = "application/json"
		p.Body = generationBody(r)
		return p
	}
	p.ContentType = "multipart/form-data"
	fields := map[string]any{}
	var files []string
	for _, part := range editParts(r) {
		if part.Filename == "" {
			fields[part.Name] = part.Value
		}
	}
	for _, in := range r.Refs {
		if in.Data == nil {
			files = append(files, fmt.Sprintf("%s (the %s image, once drawn)", in.Name, orDefault(in.Role, "reference")))
			continue
		}
		files = append(files, fmt.Sprintf("%s (%s, %d bytes, sha256 %s)", in.Name, orDefault(in.Role, "reference"), len(in.Data), short(in.SHA256)))
	}
	fields["files"] = files
	p.Body = fields
	return p
}

// Image sends r and returns the first image, decoded from b64_json or downloaded from url.
func (o *OpenAIClient) Image(ctx context.Context, r *ImageRequest) (*ImageResult, error) {
	var data []byte
	var rid string
	var err error
	if len(r.Refs) == 0 {
		data, rid, err = o.postJSON(ctx, OpenAI, o.Endpoint(r), o.Key, generationBody(r))
	} else {
		body, ctype, merr := multipartBody(editParts(r))
		if merr != nil {
			return nil, merr
		}
		data, rid, err = o.do(ctx, call{provider: OpenAI, url: o.Endpoint(r), key: o.Key, contentType: ctype, body: body})
	}
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data []struct {
			B64JSON       string `json:"b64_json"`
			URL           string `json:"url"`
			RevisedPrompt string `json:"revised_prompt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("%s: unreadable response: %w", OpenAI, err)
	}
	if len(resp.Data) == 0 {
		return nil, &Error{Provider: OpenAI, Message: "the response holds no image", RequestID: rid}
	}
	d := resp.Data[0]
	res := &ImageResult{RevisedPrompt: d.RevisedPrompt, RequestID: rid}
	switch {
	case d.B64JSON != "":
		res.Image, err = base64.StdEncoding.DecodeString(strings.TrimSpace(d.B64JSON))
		if err != nil {
			return nil, fmt.Errorf("%s: undecodable b64_json: %w", OpenAI, err)
		}
	case d.URL != "":
		if res.Image, err = o.Download(ctx, OpenAI, d.URL); err != nil {
			return nil, err
		}
	default:
		return nil, &Error{Provider: OpenAI, Message: "the image has neither b64_json nor url", RequestID: rid}
	}
	if ct := http.DetectContentType(res.Image); !strings.HasPrefix(ct, "image/") {
		return nil, fmt.Errorf("%s: the result is %s, not an image", OpenAI, ct)
	}
	return res, nil
}

// RequestPreview is a request as -dry-run prints it.
type RequestPreview struct {
	Provider      string `json:"provider"`
	Method        string `json:"method"`
	URL           string `json:"url"`
	Authorization string `json:"authorization"`
	ContentType   string `json:"contentType"`
	Body          any    `json:"body"`
	// Then is what follows the request, such as polling for a job.
	Then string `json:"then,omitempty"`
}

// KeyNotRead is a -dry-run preview's Authorization: a dry run reads no key, so it cannot prompt for the keychain or show any part of a key.
const KeyNotRead = "(key not read in a dry run)"

// maskBearer shows whether a key would be sent, never the key.
func maskBearer(key string, unread bool) string {
	if unread {
		return KeyNotRead
	}
	if key == "" {
		return "(no key set)"
	}
	return "Bearer " + maskKey(key)
}

func maskKey(key string) string {
	if len(key) < 12 {
		return "****"
	}
	return "****" + key[len(key)-4:]
}

// SquareImageSize returns s with a single side N written out as NxN, the form the images API takes; any other s is returned as it is.
func SquareImageSize(s string) string {
	if n, err := strconv.Atoi(s); err == nil {
		return s + "x" + strconv.Itoa(n)
	}
	return s
}

// ValidImageSize checks -size: auto or WxH.
func ValidImageSize(s string) error {
	if s == "" || s == "auto" {
		return nil
	}
	w, h, ok := strings.Cut(s, "x")
	wi, e1 := strconv.Atoi(w)
	hi, e2 := strconv.Atoi(h)
	if !ok || e1 != nil || e2 != nil || wi < 1 || hi < 1 {
		return fmt.Errorf("want auto, N or WxH such as 1024 or 1024x1536, got %q", s)
	}
	return nil
}

// short is the first 12 characters of a hash, for display.
func short(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}
