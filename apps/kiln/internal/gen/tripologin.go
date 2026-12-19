package gen

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
)

// Tripo's browser sign-in is an RFC 8628 device authorization against the console's backend, not the API. It is undocumented: Tripo's public API docs do not list it, and the console serves it only behind a feature flag, answering 404 while it is off. Kiln follows the protocol its official CLI speaks (npm tripo-cli 0.11.6, dist/core/device-auth.js, MIT, github.com/vast-enterprise/Tripo-API-CLI): POST /cli/device/code with the key's name, then POST /cli/device/token with the device code until it is approved, denied or expired. Neither call carries a key. A pasted key (kiln tripo login -key) works whether or not the flag is on.

// Device authorization codes of the console's {code, data} answers.
const (
	tripoDeviceExpired  = 4290
	tripoDeviceSlowDown = 4291
	tripoDeviceDenied   = 4292
)

// ErrTripoSignInUnavailable is the console answering that browser sign-in is not deployed.
var ErrTripoSignInUnavailable = errors.New("Tripo's browser sign-in is not available (its console answered 404); paste a key instead")

// TripoGrant is a device code a person approves in the browser. DeviceCode redeems the key, so it is never printed.
type TripoGrant struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url_complete"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

// TripoLogin runs the sign-in against one region's console backend.
type TripoLogin struct {
	*Client
	Region string
	// ConsoleAPI is the backend's base URL, the region's unless KILN_TRIPO_CONSOLE_URL moves it.
	ConsoleAPI string
}

// TripoLogin returns the sign-in client for the region s resolves to.
func (s *Settings) TripoLogin(cl *Client) (*TripoLogin, error) {
	region, _, err := s.TripoRegion()
	if err != nil {
		return nil, err
	}
	base := s.getenv("KILN_TRIPO_CONSOLE_URL")
	if base == "" {
		base = TripoSites[region].ConsoleAPI
	}
	return &TripoLogin{Client: cl, Region: region, ConsoleAPI: strings.TrimRight(base, "/")}, nil
}

// consolePost sends one JSON request and returns the {code, message, data} envelope whatever the HTTP status, since the device codes arrive as 400 and 429 answers.
func (l *TripoLogin) consolePost(ctx context.Context, path string, payload any) (int, json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.ConsoleAPI+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", assets.UserAgent)
	resp, err := l.HTTP.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s: reaching the sign-in service: %s", Tripo, redactErr(err, ""))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("%s: reading the sign-in answer: %w", Tripo, err)
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return 0, nil, ErrTripoSignInUnavailable
	}
	var env struct {
		Code      *int            `json:"code"`
		Message   string          `json:"message"`
		RequestID string          `json:"request_id"`
		Data      json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &env) != nil || env.Code == nil {
		return 0, nil, fmt.Errorf("%s: the sign-in service answered HTTP %d without its {code, data} envelope", Tripo, resp.StatusCode)
	}
	if resp.StatusCode >= 500 {
		return 0, nil, &Error{Provider: Tripo, Status: resp.StatusCode, Code: fmt.Sprint(*env.Code), Message: env.Message, RequestID: env.RequestID, Reason: "the sign-in service failed"}
	}
	return *env.Code, env.Data, nil
}

// Start asks for a device code for a key called name.
func (l *TripoLogin) Start(ctx context.Context, name string) (*TripoGrant, error) {
	code, data, err := l.consolePost(ctx, "/cli/device/code", map[string]string{"name": name})
	if err != nil {
		return nil, err
	}
	var g TripoGrant
	if code != 0 || json.Unmarshal(data, &g) != nil || g.DeviceCode == "" || g.UserCode == "" || g.VerificationURL == "" {
		return nil, fmt.Errorf("%s: the sign-in service gave no device code (code %d)", Tripo, code)
	}
	if g.ExpiresIn <= 0 {
		g.ExpiresIn = 900
	}
	if g.Interval <= 0 {
		g.Interval = 5
	}
	// The backend writes /en into the link; the console nests its pages under the region's locale.
	g.VerificationURL = enSegment.ReplaceAllString(g.VerificationURL, "${1}/"+TripoSites[l.Region].Lang+"${2}")
	return &g, nil
}

var (
	enSegment   = regexp.MustCompile(`^(https?://[^/]+)/en([/?#].*)?$`)
	keyNameChar = regexp.MustCompile(`[^a-zA-Z0-9 _.-]`)
	deviceID    = regexp.MustCompile(`^[0-9a-f]{4}$`)
)

// Sign-in outcomes of one poll.
const (
	TripoApproved = "approved"
	TripoPending  = "pending"
	TripoSlowDown = "slow_down"
	TripoDenied   = "denied"
	TripoExpired  = "expired"
)

// Poll asks once whether the grant was approved, and returns the key when it was.
func (l *TripoLogin) Poll(ctx context.Context, g *TripoGrant) (status, key string, err error) {
	code, data, err := l.consolePost(ctx, "/cli/device/token", map[string]string{"device_code": g.DeviceCode})
	if err != nil {
		return "", "", err
	}
	switch code {
	case 0:
		var v struct {
			Status string `json:"status"`
			APIKey string `json:"apikey"`
		}
		if json.Unmarshal(data, &v) == nil && v.Status == "approved" && v.APIKey != "" {
			return TripoApproved, v.APIKey, nil
		}
		return TripoPending, "", nil
	case tripoDeviceSlowDown:
		return TripoSlowDown, "", nil
	case tripoDeviceDenied:
		return TripoDenied, "", nil
	case tripoDeviceExpired:
		return TripoExpired, "", nil
	}
	return "", "", fmt.Errorf("%s: the sign-in service answered code %d", Tripo, code)
}

// Wait polls until the grant is approved, denied or expires at deadline, slowing down by 5 seconds whenever asked to; a poll that does not reach the service is tried again.
func (l *TripoLogin) Wait(ctx context.Context, g *TripoGrant, deadline time.Time, now func() time.Time) (status, key string, err error) {
	interval := time.Duration(g.Interval) * time.Second
	for now().Before(deadline) {
		if err := l.sleep(ctx, interval); err != nil {
			return "", "", err
		}
		status, key, err := l.Poll(ctx, g)
		switch {
		case err != nil:
			if errors.Is(err, ErrTripoSignInUnavailable) || ctx.Err() != nil {
				return "", "", err
			}
		case status == TripoSlowDown:
			interval += 5 * time.Second
		case status != TripoPending:
			return status, key, nil
		}
	}
	return TripoExpired, "", nil
}

// TripoKeyName names the key the sign-in creates: "kiln - <host> <id>", at most 32 of the characters the console allows. The console replaces a key of the same name, so the persistent device id keeps two machines with one host name from revoking each other's key.
func (s *Settings) TripoKeyName(host string) string {
	id := s.tripoDevice()
	host = strings.Join(strings.Fields(keyNameChar.ReplaceAllString(host, "")), " ")
	budget := 32 - len("kiln -  ") - len(id)
	if len(host) > budget {
		host = strings.TrimSpace(host[:max(budget, 0)])
	}
	return strings.Join(strings.Fields("kiln - "+host+" "+id), " ")
}

// tripoDevice is this machine's 4 hex digit id, made once and kept in gen.yaml; without a config directory it is made afresh.
func (s *Settings) tripoDevice() string {
	c := s.readConfig()
	if deviceID.MatchString(c.Device) {
		return c.Device
	}
	var b [2]byte
	_, _ = rand.Read(b[:])
	c.Device = hex.EncodeToString(b[:])
	_ = s.writeConfig(c)
	return c.Device
}

// pendingLogin is a grant kiln tripo login -no-wait left for the next run to finish, kept readable only by the user beside credentials.yaml, since its device code redeems a key.
type pendingLogin struct {
	Region  string     `json:"region"`
	Expires string     `json:"expires"`
	Grant   TripoGrant `json:"grant"`
}

func (s *Settings) pendingLoginPath() string {
	if s.Creds == nil || s.Creds.ConfigDir == "" {
		return ""
	}
	return filepath.Join(s.Creds.ConfigDir, "tripo-login.json")
}

// SavePendingLogin keeps g until it expires.
func (s *Settings) SavePendingLogin(region string, g *TripoGrant, expires time.Time) error {
	path := s.pendingLoginPath()
	if path == "" {
		return fmt.Errorf("no user config directory to keep the sign-in in")
	}
	data, err := json.Marshal(pendingLogin{Region: region, Expires: expires.UTC().Format(time.RFC3339), Grant: *g})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

// PendingLogin returns the grant kept for region and when it expires, or nil; an expired one is removed.
func (s *Settings) PendingLogin(region string, now time.Time) (*TripoGrant, time.Time) {
	path := s.pendingLoginPath()
	if path == "" {
		return nil, time.Time{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, time.Time{}
	}
	var p pendingLogin
	if json.Unmarshal(data, &p) != nil || p.Grant.DeviceCode == "" {
		s.ClearPendingLogin()
		return nil, time.Time{}
	}
	exp, err := time.Parse(time.RFC3339, p.Expires)
	if err != nil || !now.Before(exp) {
		s.ClearPendingLogin()
		return nil, time.Time{}
	}
	if p.Region != region {
		return nil, time.Time{}
	}
	return &p.Grant, exp
}

// ClearPendingLogin forgets a kept grant.
func (s *Settings) ClearPendingLogin() {
	if p := s.pendingLoginPath(); p != "" {
		_ = os.Remove(p)
	}
}
