package assets_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/zalando/go-keyring"
)

func creds(t *testing.T, env map[string]string) *assets.Credentials {
	return &assets.Credentials{Getenv: func(k string) string { return env[k] }, ConfigDir: filepath.Join(t.TempDir(), "kiln")}
}

func TestKeyPrecedence(t *testing.T) {
	keyring.MockInit()
	env := map[string]string{}
	c := creds(t, env)
	if k, from := c.Lookup("polypizza"); k != "" || from != "" {
		t.Fatalf("no key: %q from %q", k, from)
	}
	keyring.MockInitWithError(errors.New("no keychain"))
	if from, err := c.Set("polypizza", " file-key-000001\n"); err != nil || from != assets.FromFile {
		t.Fatalf("set without a keychain: %q %v", from, err)
	}
	if k, from := c.Lookup("polypizza"); k != "file-key-000001" || from != assets.FromFile {
		t.Errorf("file: %q from %q", k, from)
	}
	keyring.MockInit()
	if err := keyring.Set("kiln", "polypizza", "keychain-key-02"); err != nil {
		t.Fatal(err)
	}
	if k, from := c.Lookup("polypizza"); k != "keychain-key-02" || from != assets.FromKeychain {
		t.Errorf("keychain over file: %q from %q", k, from)
	}
	env["POLYPIZZA_API_KEY"] = "env-key-0000003"
	if k, from := c.Lookup("polypizza"); k != "env-key-0000003" || from != assets.FromEnv {
		t.Errorf("env over keychain: %q from %q", k, from)
	}
	if k, _ := c.Lookup("smithsonian"); k != "" {
		t.Errorf("another source's key leaked: %q", k)
	}
	delete(env, "POLYPIZZA_API_KEY")
	from, err := c.Remove("polypizza")
	if err != nil || strings.Join(from, ",") != "keychain,file" {
		t.Errorf("remove: %v %v", from, err)
	}
	if k, _ := c.Lookup("polypizza"); k != "" {
		t.Errorf("after remove: %q", k)
	}
	if _, err := os.Stat(c.CredentialsFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an empty credentials file stays: %v", err)
	}
}

func TestKeychainSetClearsFileCopy(t *testing.T) {
	keyring.MockInitWithError(errors.New("no keychain"))
	c := creds(t, nil)
	if _, err := c.Set("sketchfab", "file-key-000001"); err != nil {
		t.Fatal(err)
	}
	keyring.MockInit()
	if from, err := c.Set("sketchfab", "keychain-key-02"); err != nil || from != assets.FromKeychain {
		t.Fatalf("%q %v", from, err)
	}
	if _, err := os.Stat(c.CredentialsFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the plain-text copy lingers: %v", err)
	}
}

func TestCredentialsFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX file modes")
	}
	keyring.MockInitWithError(errors.New("no keychain"))
	c := creds(t, nil)
	if err := os.MkdirAll(c.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Set("smithsonian", "file-key-000001"); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{c.CredentialsFile(): 0o600, c.ConfigDir: 0o700} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode %o, want %o", p, got, want)
		}
	}
	if entries, _ := os.ReadDir(c.ConfigDir); len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
}

func TestMask(t *testing.T) {
	for key, want := range map[string]string{"": "****", "short-key": "****", "abcdefgh1234": "****1234", "a-much-longer-api-key-wxyz": "****wxyz"} {
		if got := assets.Mask(key); got != want {
			t.Errorf("Mask(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestDeclined(t *testing.T) {
	c := creds(t, nil)
	if c.Declined("polypizza") {
		t.Fatal("declined before asking")
	}
	if err := c.SetDeclined("polypizza", true); err != nil {
		t.Fatal(err)
	}
	if !c.Declined("polypizza") || c.Declined("smithsonian") {
		t.Error("decline not recorded for exactly one source")
	}
	if err := c.SetDeclined("polypizza", false); err != nil || c.Declined("polypizza") {
		t.Errorf("decline not cleared: %v", err)
	}
}

func TestKeyedSourcesNameHTTPSKeyPages(t *testing.T) {
	n := 0
	for _, s := range assets.Sources() {
		k := s.About().Key
		if k == nil {
			continue
		}
		n++
		if !strings.HasPrefix(k.Page, "https://") || k.Env == "" || k.Adds == "" {
			t.Errorf("%s key spec %+v", assets.Name(s), k)
		}
		if _, ok := s.(assets.KeyChecker); !ok {
			t.Errorf("%s cannot check a key", assets.Name(s))
		}
	}
	if n != 3 {
		t.Errorf("%d keyed sources, want 3", n)
	}
}
