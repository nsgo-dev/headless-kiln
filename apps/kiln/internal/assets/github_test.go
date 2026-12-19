package assets_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
)

const githubSecret = "ghp_secret-token-0004"

// nasaSearch searches NASA for a dish through c.
func nasaSearch(c *assets.Client) (*assets.Found, error) {
	return assets.Search(context.Background(), c, []assets.Source{assets.NASA{}}, assets.Query{Words: []string{"dish"}, Limit: 5})
}

// TestNASASendsGitHubToken checks that NASA's file list is read with the token in GITHUB_TOKEN, or GH_TOKEN when that is unset.
func TestNASASendsGitHubToken(t *testing.T) {
	for _, tt := range []struct{ github, gh, want string }{
		{"", "", ""},
		{githubSecret, "other", "Bearer " + githubSecret},
		{"", githubSecret, "Bearer " + githubSecret},
	} {
		t.Setenv("GITHUB_TOKEN", tt.github)
		t.Setenv("GH_TOKEN", tt.gh)
		s := server(t)
		if _, err := nasaSearch(s.Client("", nil)); err != nil {
			t.Fatal(err)
		}
		if got := s.Seen("/nasa/")[0].Header.Get("Authorization"); got != tt.want {
			t.Errorf("GITHUB_TOKEN %q, GH_TOKEN %q: Authorization %q, want %q", tt.github, tt.gh, got, tt.want)
		}
	}
}

// TestNASARateLimitIsActionable checks that a spent GitHub rate limit, a 429 or a 403 with no requests remaining, says to set a token or retry later, and that neither GitHub's message, which names the caller's IP, nor the token appears in it.
func TestNASARateLimitIsActionable(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		http.Error(w, `{"message":"API rate limit exceeded for 192.0.2.1."}`, http.StatusForbidden)
	}))
	t.Cleanup(gh.Close)
	limited := func(t *testing.T) *assets.Client {
		c := server(t).Client("", nil)
		c.Base["https://api.github.com/repos/nasa/"] = gh.URL + "/"
		return c
	}
	t.Run("403", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("GH_TOKEN", "")
		_, err := nasaSearch(limited(t))
		if err == nil || !strings.Contains(err.Error(), "set GITHUB_TOKEN") || !strings.Contains(err.Error(), "retry later") || strings.Contains(err.Error(), "192.0.2.1") {
			t.Errorf("error %v", err)
		}
	})
	t.Run("429", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("GH_TOKEN", "")
		s := server(t)
		s.Fail["/nasa/NASA-3D-Resources/git/trees/master"] = []int{429, 429, 429, 429}
		if _, err := nasaSearch(s.Client("", nil)); err == nil || !strings.Contains(err.Error(), "set GITHUB_TOKEN") {
			t.Errorf("error %v", err)
		}
	})
	t.Run("with a token", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("GH_TOKEN", githubSecret)
		_, err := nasaSearch(limited(t))
		if err == nil || !strings.Contains(err.Error(), "token in GH_TOKEN") || !strings.Contains(err.Error(), "retry later") || strings.Contains(err.Error(), githubSecret) {
			t.Errorf("error %v", err)
		}
	})
	t.Run("a cached list is used", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("GH_TOKEN", "")
		s := server(t)
		c := s.Client(t.TempDir(), nil)
		if _, err := nasaSearch(c); err != nil {
			t.Fatal(err)
		}
		c.Refresh = true
		c.Base["https://api.github.com/repos/nasa/"] = gh.URL + "/"
		if found, err := nasaSearch(c); err != nil || len(found.Assets) != 1 {
			t.Errorf("stale list: %v %v", found, err)
		}
	})
}
