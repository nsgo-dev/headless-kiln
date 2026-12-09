package assets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zalando/go-keyring"
	"go.yaml.in/yaml/v3"
)

// Where a key comes from, in the order Lookup tries them.
const (
	FromEnv      = "env"
	FromKeychain = "keychain"
	FromFile     = "file"
)

// keyringService is the keychain service kiln stores keys under, one account per source.
const keyringService = "kiln"

// Credentials finds and stores source API keys: the environment first, then the OS keychain, then a plain-text file for systems without a keychain. Keys are never written anywhere else.
type Credentials struct {
	// Getenv reads the environment; nil is os.Getenv.
	Getenv func(string) string
	// ConfigDir is <user config dir>/kiln, holding credentials.yaml and assets-state.yaml; "" disables both.
	ConfigDir string
}

// DefaultCredentials uses the process environment and the user config directory.
func DefaultCredentials() *Credentials {
	c := &Credentials{}
	if dir, err := os.UserConfigDir(); err == nil {
		c.ConfigDir = filepath.Join(dir, "kiln")
	}
	return c
}

func (c *Credentials) getenv(k string) string {
	if c.Getenv != nil {
		return c.Getenv(k)
	}
	return os.Getenv(k)
}

// CredentialsFile is the plain-text fallback store.
func (c *Credentials) CredentialsFile() string {
	if c.ConfigDir == "" {
		return ""
	}
	return filepath.Join(c.ConfigDir, "credentials.yaml")
}

// keySpec returns the KeySpec of source, or nil.
func keySpec(source string) *KeySpec {
	if s := Lookup(source); s != nil {
		return s.About().Key
	}
	return nil
}

// Lookup returns source's key and where it came from, or "" and "".
func (c *Credentials) Lookup(source string) (key, origin string) {
	if ks := keySpec(source); ks != nil {
		if k := strings.TrimSpace(c.getenv(ks.Env)); k != "" {
			return k, FromEnv
		}
	}
	if k, err := keyring.Get(keyringService, source); err == nil && k != "" {
		return k, FromKeychain
	}
	if m, err := c.readFile(); err == nil && m[source] != "" {
		return m[source], FromFile
	}
	return "", ""
}

// Key returns source's key, or "".
func (c *Credentials) Key(source string) string {
	k, _ := c.Lookup(source)
	return k
}

// Set stores key for source in the keychain, or, when there is none, in the plain-text credentials file, and returns which.
func (c *Credentials) Set(source, key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", errors.New("empty key")
	}
	if err := keyring.Set(keyringService, source, key); err == nil {
		// A key in the keychain supersedes a plain-text copy, which should not linger.
		_ = c.editFile(func(m map[string]string) { delete(m, source) })
		return FromKeychain, nil
	}
	if c.CredentialsFile() == "" {
		return "", errors.New("no keychain and no user config directory to store the key in")
	}
	if err := c.editFile(func(m map[string]string) { m[source] = key }); err != nil {
		return "", err
	}
	return FromFile, nil
}

// Remove deletes source's key from the keychain and the file and returns where it was.
func (c *Credentials) Remove(source string) ([]string, error) {
	var from []string
	err := keyring.Delete(keyringService, source)
	if err == nil {
		from = append(from, FromKeychain)
	}
	had := false
	if ferr := c.editFile(func(m map[string]string) { _, had = m[source]; delete(m, source) }); ferr != nil {
		return from, ferr
	}
	if had {
		from = append(from, FromFile)
	}
	return from, nil
}

func (c *Credentials) readFile() (map[string]string, error) {
	m := map[string]string{}
	p := c.CredentialsFile()
	if p == "" {
		return m, nil
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := yaml.Unmarshal(data, &m); err != nil {
		return map[string]string{}, fmt.Errorf("%s: %w", p, err)
	}
	return m, nil
}

// editFile rewrites credentials.yaml atomically, readable only by the user, in a directory only the user can enter; an empty map removes the file.
func (c *Credentials) editFile(edit func(map[string]string)) error {
	p := c.CredentialsFile()
	if p == "" {
		return nil
	}
	m, err := c.readFile()
	if err != nil {
		return err
	}
	before := len(m)
	edit(m)
	if len(m) == 0 {
		if before == 0 {
			return nil
		}
		return os.Remove(p)
	}
	return writePrivate(p, m)
}

// writePrivate writes v as YAML to path with mode 0600 in a 0700 directory.
func writePrivate(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	data, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		os.Remove(f.Name())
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

// Mask shows at most the last four characters of a key.
func Mask(key string) string {
	if len(key) < 12 {
		return "****"
	}
	return "****" + key[len(key)-4:]
}

// state is assets-state.yaml: the sources whose key setup the user declined, so kiln does not offer it again.
type state struct {
	Declined []string `yaml:"declined,omitempty"`
}

func (c *Credentials) statePath() string {
	if c.ConfigDir == "" {
		return ""
	}
	return filepath.Join(c.ConfigDir, "assets-state.yaml")
}

func (c *Credentials) readState() state {
	var s state
	if p := c.statePath(); p != "" {
		if data, err := os.ReadFile(p); err == nil {
			_ = yaml.Unmarshal(data, &s)
		}
	}
	return s
}

// Declined reports whether the user declined to set up source's key.
func (c *Credentials) Declined(source string) bool {
	return slices.Contains(c.readState().Declined, source)
}

// SetDeclined records or clears a declined key setup.
func (c *Credentials) SetDeclined(source string, declined bool) error {
	p := c.statePath()
	if p == "" {
		return nil
	}
	s := c.readState()
	s.Declined = slices.DeleteFunc(s.Declined, func(x string) bool { return x == source })
	if declined {
		s.Declined = append(s.Declined, source)
		slices.Sort(s.Declined)
	}
	return writePrivate(p, s)
}
