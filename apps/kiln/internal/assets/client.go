package assets

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
)

// UserAgent names kiln on every request, as Poly Haven's API terms require of each client; it carries no user or machine details.
const UserAgent = "kiln-assets/1 (+https://github.com/nsgo-dev/headless-kiln)"

// Defaults of a Client.
const (
	DefaultSearchTTL = 24 * time.Hour
	DefaultMaxBytes  = 512 << 20
	requestTimeout   = 30 * time.Second
	maxJSONBytes     = 64 << 20
	maxAttempts      = 4
	maxRetryWait     = 30 * time.Second
	parallel         = 4
)

// Client is how sources reach the network: one User-Agent, a few requests at a time, polite retries, and a cache of search responses and downloads.
type Client struct {
	HTTP *http.Client
	// CacheDir holds cached responses and files; "" disables the cache.
	CacheDir string
	// SearchTTL is how long a cached API response is reused.
	SearchTTL time.Duration
	// Refresh ignores cached API responses, still caching the new ones.
	Refresh bool
	// Backoff is the first retry's wait, doubling after each.
	Backoff time.Duration
	// Base overrides a source's API or file host, keyed by the default base URL, so tests can serve recorded responses.
	Base map[string]string
	// Key returns a source's API key, or "" when none is set; nil means none is.
	Key func(source string) string
	Now func() time.Time

	once sync.Once
	sem  chan struct{}
}

// DefaultCacheDir is <user cache dir>/kiln/assets, or "" when there is no user cache dir.
func DefaultCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "kiln", "assets")
}

// NewClient returns a Client with kiln's defaults.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: requestTimeout, TLSHandshakeTimeout: 10 * time.Second}},
		CacheDir:  DefaultCacheDir(),
		SearchTTL: DefaultSearchTTL,
		Backoff:   time.Second,
	}
}

func (c *Client) init() {
	c.once.Do(func() {
		c.sem = make(chan struct{}, parallel)
		if c.HTTP == nil {
			c.HTTP = http.DefaultClient
		}
	})
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// key returns source's API key or a NeedsKeyError.
func (c *Client) key(source string) (string, error) {
	if c.Key != nil {
		if k := strings.TrimSpace(c.Key(source)); k != "" {
			return k, nil
		}
	}
	return "", &NeedsKeyError{Source: source}
}

// url rewrites a default base URL prefix of u when the client overrides it.
func (c *Client) url(u string) string {
	for from, to := range c.Base {
		if rest, ok := strings.CutPrefix(u, from); ok {
			return to + rest
		}
	}
	return u
}

// statusError is a response kiln does not retry or retries no more.
type statusError struct {
	URL    string
	Status int
	Body   string
	// RateLimited is a 429, or a 403 that GitHub sends for a spent limit: X-RateLimit-Remaining 0, or a body naming a secondary rate limit.
	RateLimited bool
}

func (e *statusError) Error() string {
	msg := fmt.Sprintf("%s: HTTP %d", e.URL, e.Status)
	if e.Body != "" {
		msg += ": " + e.Body
	}
	return msg
}

// IsNotFound reports whether err is a 404 from a source.
func IsNotFound(err error) bool {
	se, ok := errors.AsType[*statusError](err)
	return ok && se.Status == http.StatusNotFound
}

// do sends a GET and returns a 200 response, retrying network errors, 429 and 5xx with backoff and honouring Retry-After. The caller closes the body.
func (c *Client) do(ctx context.Context, rawURL string, auth *Auth) (*http.Response, error) {
	c.init()
	u := c.url(rawURL)
	full := u
	if auth != nil && len(auth.Query) > 0 {
		pu, err := url.Parse(u)
		if err != nil {
			return nil, err
		}
		q := pu.Query()
		for k, v := range auth.Query {
			q.Set(k, v)
		}
		pu.RawQuery = q.Encode()
		full = pu.String()
	}
	wait := c.Backoff
	var last error
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
		if err != nil {
			return nil, fmt.Errorf("%s: bad request", redactQuery(u))
		}
		req.Header.Set("User-Agent", UserAgent)
		if auth != nil {
			for k, v := range auth.Header {
				req.Header.Set(k, v)
			}
		}
		select {
		case c.sem <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		resp, err := c.HTTP.Do(req)
		retryAfter := time.Duration(0)
		switch {
		case err != nil:
			<-c.sem
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// A url.Error repeats the URL, which may carry a key in its query; report the URL without it.
			if ue, ok := errors.AsType[*url.Error](err); ok {
				err = ue.Err
			}
			last = fmt.Errorf("%s: %w", redactQuery(u), err)
		case resp.StatusCode == http.StatusOK:
			// The slot is released when the body is closed, so a download counts against the limit while it streams.
			resp.Body = &releaseBody{ReadCloser: resp.Body, release: func() { <-c.sem }}
			return resp, nil
		default:
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			<-c.sem
			limited := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden && (resp.Header.Get("X-RateLimit-Remaining") == "0" || strings.Contains(strings.ToLower(string(body)), "rate limit"))
			last = &statusError{URL: redactQuery(u), Status: resp.StatusCode, Body: strings.TrimSpace(string(body)), RateLimited: limited}
			if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
				return nil, last
			}
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
				retryAfter = time.Duration(s) * time.Second
			}
		}
		if attempt == maxAttempts {
			return nil, last
		}
		d := max(wait, retryAfter)
		if d > maxRetryWait {
			d = maxRetryWait
		}
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		wait *= 2
	}
}

type releaseBody struct {
	io.ReadCloser
	release func()
	once    sync.Once
}

func (b *releaseBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(b.release)
	return err
}

// getJSON decodes the JSON at u into v. With cache it reuses a response younger than the TTL; the cache is keyed by u, which never holds the auth.
func (c *Client) getJSON(ctx context.Context, u string, auth *Auth, cache bool, v any) error {
	key := cacheKey("json", u)
	path := ""
	if c.CacheDir != "" && cache {
		path = filepath.Join(c.CacheDir, "search", key+".json")
		if st, err := os.Stat(path); err == nil && !c.Refresh && c.now().Sub(st.ModTime()) < c.SearchTTL {
			if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, v) == nil {
				return nil
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*requestTimeout)
	defer cancel()
	resp, err := c.do(ctx, u, auth)
	if err != nil {
		// A stale answer beats none when the source is down or rate limits kiln.
		if data, rerr := os.ReadFile(path); path != "" && rerr == nil && json.Unmarshal(data, v) == nil && !IsNotFound(err) {
			return nil
		}
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxJSONBytes {
		return fmt.Errorf("%s: response larger than %d bytes", redactQuery(u), maxJSONBytes)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", redactQuery(u), err)
	}
	if path != "" {
		_ = writeAtomic(path, data)
	}
	return nil
}

// cacheKey names a cache entry for parts.
func cacheKey(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:16])
}

// ErrTooLarge reports a download over the size cap.
var ErrTooLarge = errors.New("larger than the size cap")

// fetch downloads r into a file of its own and returns its path: a cached copy when one matches what the source states, else a fresh download written atomically into the cache (or into tmpDir without a cache). budget is the bytes still allowed and shrinks by the file's size.
func (c *Client) fetch(ctx context.Context, key string, r Remote, tmpDir string, budget *int64) (string, error) {
	if r.Size > 0 && r.Size > *budget {
		return "", fmt.Errorf("%s: %d bytes: %w", redactQuery(r.URL), r.Size, ErrTooLarge)
	}
	dir := tmpDir
	if c.CacheDir != "" {
		dir = filepath.Join(c.CacheDir, "files")
		cached := filepath.Join(dir, key)
		if st, err := os.Stat(cached); err == nil && st.Mode().IsRegular() && (r.Size <= 0 || st.Size() == r.Size) && st.Size() <= *budget {
			if r.MD5 == "" || fileMD5(cached) == r.MD5 {
				*budget -= st.Size()
				return cached, nil
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	resp, err := c.do(ctx, r.URL, r.Auth)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.ContentLength > *budget {
		return "", fmt.Errorf("%s: %d bytes: %w", redactQuery(r.URL), resp.ContentLength, ErrTooLarge)
	}
	f, err := atomicfile.CreateTemp(dir, ".part-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	m := md5.New()
	n, err := io.Copy(io.MultiWriter(f, m), io.LimitReader(resp.Body, *budget+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", redactQuery(r.URL), err)
	}
	if n > *budget {
		return "", fmt.Errorf("%s: over %d bytes: %w", redactQuery(r.URL), *budget, ErrTooLarge)
	}
	if r.Size > 0 && n != r.Size {
		return "", fmt.Errorf("%s: got %d bytes, the source states %d", redactQuery(r.URL), n, r.Size)
	}
	if got := hex.EncodeToString(m.Sum(nil)); r.MD5 != "" && got != r.MD5 {
		return "", fmt.Errorf("%s: MD5 %s, the source states %s", redactQuery(r.URL), got, r.MD5)
	}
	dst := filepath.Join(dir, key)
	if err := os.Rename(f.Name(), dst); err != nil {
		return "", err
	}
	*budget -= n
	return dst, nil
}

func fileMD5(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// FileSHA256 returns the hex SHA-256 of the file at path.
func FileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// writeAtomic writes data to path through a sibling temporary file.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := atomicfile.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if err := errors.Join(werr, f.Close()); err != nil {
		os.Remove(f.Name())
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		os.Remove(f.Name())
		return err
	}
	return nil
}

// maxThumbBytes caps a preview image.
const maxThumbBytes = 32 << 20

// Thumbnail downloads a's preview image.
func (c *Client) Thumbnail(ctx context.Context, a *Asset) ([]byte, error) {
	if a.Thumbnail == "" {
		return nil, fmt.Errorf("%s has no preview image", a.Ref())
	}
	ctx, cancel := context.WithTimeout(ctx, 2*requestTimeout)
	defer cancel()
	resp, err := c.do(ctx, a.Thumbnail, a.thumbAuth)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxThumbBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxThumbBytes {
		return nil, fmt.Errorf("%s: preview image over %d bytes: %w", redactQuery(a.Thumbnail), maxThumbBytes, ErrTooLarge)
	}
	return data, nil
}

// IsAuthError reports whether err is a source refusing a key (HTTP 401 or 403).
func IsAuthError(err error) bool {
	se, ok := errors.AsType[*statusError](err)
	return ok && (se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden)
}
