package gen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
)

// Limits of one call.
const (
	// maxResponse caps a JSON response, which carries base64 images.
	maxResponse = 256 << 20
	// MaxDownload caps a downloaded result file.
	MaxDownload = 512 << 20
	// maxRateRetries is how often a 429 is retried; the provider refused the request, so retrying cannot bill twice.
	maxRateRetries = 3
	// maxRetryAfter caps how long one Retry-After may make kiln wait.
	maxRetryAfter = 2 * time.Minute
)

// Client sends the requests of every provider. Generation is billed, so a request that may have reached the provider is never retried: only a 429, which says it was refused, is.
type Client struct {
	HTTP *http.Client
	// Sleep waits between retries and polls; nil sleeps for real, honouring ctx.
	Sleep func(ctx context.Context, d time.Duration) error
}

// NewClient returns a client without a whole-request timeout, since generation takes minutes; callers bound each call with a context.
func NewClient() *Client {
	return &Client{HTTP: &http.Client{}}
}

func (c *Client) sleep(ctx context.Context, d time.Duration) error {
	if c.Sleep != nil {
		return c.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Error is a provider's refusal or failure, with what it said and the request id to quote to its support.
type Error struct {
	Provider  string
	Status    int
	Code      string
	Message   string
	RequestID string
	// Reason, when set, names the failure in place of what the HTTP status implies, such as a 403 that means an empty balance rather than a refused key.
	Reason string
	// Suggestion is the provider's own advice, when it gives one.
	Suggestion string
}

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: ", e.Provider)
	switch {
	case e.Reason != "":
		b.WriteString(e.Reason)
	case e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden:
		b.WriteString("the key was refused")
	case e.Status == http.StatusTooManyRequests:
		b.WriteString("rate limited or out of quota")
	case e.Status >= 500:
		b.WriteString("the provider failed")
	case e.Status >= 400:
		b.WriteString("the request was rejected")
	default:
		b.WriteString("the job failed")
	}
	if e.Status != 0 {
		fmt.Fprintf(&b, " (HTTP %d)", e.Status)
	}
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	if e.Code != "" {
		fmt.Fprintf(&b, " [%s]", e.Code)
	}
	if e.Suggestion != "" {
		fmt.Fprintf(&b, "; %s", e.Suggestion)
	}
	if e.RequestID != "" {
		fmt.Fprintf(&b, " (request id %s)", e.RequestID)
	}
	return b.String()
}

// IsAuth reports whether err is a provider refusing the key; a 403 the provider explains otherwise, such as an empty balance, is not.
func IsAuth(err error) bool {
	e, ok := errors.AsType[*Error](err)
	return ok && (e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden && e.Reason == "")
}

// call is one request: the method (POST when empty), the URL, its bearer key and a body with its content type.
type call struct {
	provider    string
	method      string
	url         string
	key         string
	contentType string
	body        []byte
}

// do sends c and returns the response body and request id. A 429 is retried after its Retry-After; nothing else is.
func (cl *Client) do(ctx context.Context, c call) ([]byte, string, error) {
	method := c.method
	if method == "" {
		method = http.MethodPost
	}
	for attempt := 0; ; attempt++ {
		var body io.Reader
		if c.body != nil {
			body = bytes.NewReader(c.body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.url, body)
		if err != nil {
			return nil, "", err
		}
		if c.contentType != "" {
			req.Header.Set("Content-Type", c.contentType)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", assets.UserAgent)
		if c.key != "" {
			req.Header.Set("Authorization", "Bearer "+c.key)
		}
		resp, err := cl.HTTP.Do(req)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %s", c.provider, redactErr(err, c.key))
		}
		data, rerr := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
		resp.Body.Close()
		rid := requestID(resp.Header, data)
		if rerr != nil {
			return nil, rid, fmt.Errorf("%s: reading the response: %w", c.provider, rerr)
		}
		if len(data) > maxResponse {
			return nil, rid, fmt.Errorf("%s: response larger than %d MiB", c.provider, maxResponse>>20)
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < maxRateRetries {
			if wait, ok := retryAfter(resp.Header); ok {
				if err := cl.sleep(ctx, wait); err != nil {
					return nil, rid, err
				}
				continue
			}
		}
		if resp.StatusCode/100 != 2 {
			return nil, rid, apiError(c.provider, resp.StatusCode, data, rid)
		}
		return data, rid, nil
	}
}

// postJSON sends v as JSON.
func (cl *Client) postJSON(ctx context.Context, provider, url, key string, v any) ([]byte, string, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, "", err
	}
	return cl.do(ctx, call{provider: provider, url: url, key: key, contentType: "application/json", body: body})
}

// Part is one field of a multipart form: a value, or a file when Filename is set.
type Part struct {
	Name     string
	Value    string
	Filename string
	MIME     string
	Data     []byte
}

// multipartBody encodes parts as multipart/form-data.
func multipartBody(parts []Part) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, p := range parts {
		if p.Filename == "" {
			if err := w.WriteField(p.Name, p.Value); err != nil {
				return nil, "", err
			}
			continue
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, p.Name, p.Filename))
		h.Set("Content-Type", p.MIME)
		pw, err := w.CreatePart(h)
		if err != nil {
			return nil, "", err
		}
		if _, err := pw.Write(p.Data); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), w.FormDataContentType(), nil
}

// Download fetches a result file of at most MaxDownload bytes. Result links are signed, so errors never show their query.
func (cl *Client) Download(ctx context.Context, provider, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", assets.UserAgent)
	resp, err := cl.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: downloading %s: %s", provider, RedactURL(url), redactErr(err, ""))
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s: downloading %s: HTTP %d", provider, RedactURL(url), resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("%s: downloading %s: %w", provider, RedactURL(url), err)
	}
	if len(data) > MaxDownload {
		return nil, fmt.Errorf("%s: %s is larger than %d MiB", provider, RedactURL(url), MaxDownload>>20)
	}
	return data, nil
}

// RedactURL drops a link's query, which signs or authorises it.
func RedactURL(u string) string {
	if i := strings.IndexByte(u, '?'); i >= 0 {
		return u[:i]
	}
	return u
}

// redactErr returns err's text with the key and any URL query removed.
func redactErr(err error, key string) string {
	msg := err.Error()
	if key != "" {
		msg = strings.ReplaceAll(msg, key, "****")
	}
	var b strings.Builder
	for _, f := range strings.SplitAfter(msg, " ") {
		if strings.Contains(f, "://") {
			trail := ""
			if strings.HasSuffix(f, " ") {
				trail = " "
			}
			f = RedactURL(strings.TrimSuffix(strings.TrimSuffix(f, " "), `"`)) + trail
		}
		b.WriteString(f)
	}
	return b.String()
}

// retryAfter reads a Retry-After of seconds, capped; a 429 without one is not retried, since it usually means the quota is spent.
func retryAfter(h http.Header) (time.Duration, bool) {
	s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After")))
	if err != nil || s < 0 {
		return 0, false
	}
	return min(time.Duration(s)*time.Second, maxRetryAfter), true
}

// requestID finds the id a provider gave the request, in a header or the body's request_id.
func requestID(h http.Header, body []byte) string {
	for _, k := range []string{"X-Request-Id", "X-Tc-Requestid", "Request-Id"} {
		if v := h.Get(k); v != "" {
			return v
		}
	}
	var v struct {
		RequestID string `json:"request_id"`
	}
	if json.Unmarshal(body, &v) == nil {
		return v.RequestID
	}
	return ""
}

// apiError reads the {"error": {"message", "code", "type"}} OpenAI and TokenHub answer with, Tripo's {"code", "message", "suggestion"}, or a short plain body.
func apiError(provider string, status int, body []byte, rid string) *Error {
	e := &Error{Provider: provider, Status: status, RequestID: rid}
	if provider == Tripo {
		defer tripoReason(e)
	}
	var v struct {
		Error      json.RawMessage `json:"error"`
		Message    string          `json:"message"`
		Code       any             `json:"code"`
		Suggestion string          `json:"suggestion"`
	}
	if json.Unmarshal(body, &v) == nil {
		e.Suggestion = v.Suggestion
		var inner struct {
			Message string `json:"message"`
			Code    any    `json:"code"`
			Type    string `json:"type"`
		}
		if json.Unmarshal(v.Error, &inner) == nil && inner.Message != "" {
			e.Message, e.Code = inner.Message, codeString(inner.Code)
			if e.Code == "" {
				e.Code = inner.Type
			}
			return e
		}
		var s string
		if json.Unmarshal(v.Error, &s) == nil && s != "" {
			e.Message = s
			return e
		}
		if v.Message != "" {
			e.Message, e.Code = v.Message, codeString(v.Code)
			return e
		}
	}
	text := strings.TrimSpace(string(body))
	if len(text) > 300 {
		text = text[:300] + "..."
	}
	e.Message = text
	return e
}

func codeString(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case float64:
		return strconv.FormatFloat(c, 'f', -1, 64)
	}
	return ""
}
