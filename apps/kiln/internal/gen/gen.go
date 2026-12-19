// Package gen calls generative providers for Kiln: OpenAI-compatible image generation and editing, Tencent Hunyuan 3D through TokenHub for image-to-3D jobs, and Tripo for text-, image- and multiview-to-3D tasks. It holds their keys and base URLs, a content-addressed request cache so a rerun never bills twice, provenance sidecars for what they make, and the *.character.yaml format whose prompts drive them.
package gen

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
)

// Provider names.
const (
	OpenAI  = "openai"
	Hunyuan = "hunyuan"
	Tripo   = "tripo"
)

// Provider describes one generative service: where its key and base URL come from and whose terms cover what it makes.
type Provider struct {
	Name  string
	Title string
	// KeyEnv and BaseEnv are kiln's environment variables; FallbackKeyEnv and FallbackBaseEnv are the provider's own conventional ones, read when kiln's are unset.
	KeyEnv, FallbackKeyEnv   string
	BaseEnv, FallbackBaseEnv string
	DefaultBase              string
	DefaultModel             string
	KeyPage                  string
	Terms                    string
	// Setup is the command that stores the key; empty means kiln gen keys set <name>.
	Setup string
}

// SetupCommand is the command a person runs to give kiln p's key.
func (p *Provider) SetupCommand() string {
	if p.Setup != "" {
		return p.Setup
	}
	return "kiln gen keys set " + p.Name
}

// Providers are the services kiln gen knows, in the order it lists them.
var Providers = []Provider{
	{
		Name: OpenAI, Title: "OpenAI-compatible images",
		KeyEnv: "KILN_OPENAI_API_KEY", FallbackKeyEnv: "OPENAI_API_KEY",
		BaseEnv: "KILN_OPENAI_BASE_URL", FallbackBaseEnv: "OPENAI_BASE_URL",
		DefaultBase: "https://api.openai.com", DefaultModel: "gpt-image-2",
		KeyPage: "https://platform.openai.com/api-keys", Terms: "https://openai.com/policies/terms-of-use",
	},
	{
		Name: Hunyuan, Title: "Tencent Hunyuan 3D (TokenHub)",
		KeyEnv: "KILN_HUNYUAN_API_KEY", FallbackKeyEnv: "TOKENHUB_API_KEY",
		BaseEnv:     "KILN_HUNYUAN_BASE_URL",
		DefaultBase: "https://tokenhub.tencentmaas.com", DefaultModel: "hy-3d-3.1",
		KeyPage: "https://console.cloud.tencent.com/tokenhub", Terms: "https://cloud.tencent.com/document/product/1823",
	},
	{
		// The base URL and key page follow the key's region (TripoSites); these are the international site's.
		Name: Tripo, Title: "Tripo AI",
		KeyEnv: "KILN_TRIPO_API_KEY", FallbackKeyEnv: "TRIPO_API_KEY",
		BaseEnv:     "KILN_TRIPO_BASE_URL",
		DefaultBase: TripoSites[TripoOverseas].API, DefaultModel: "v3.1-20260211",
		KeyPage: TripoSites[TripoOverseas].KeyPage(), Terms: "https://developers.tripo3d.ai/en/terms",
		Setup: "kiln tripo login",
	},
}

// LookupProvider returns the provider called name, or nil.
func LookupProvider(name string) *Provider {
	for i := range Providers {
		if Providers[i].Name == name {
			return &Providers[i]
		}
	}
	return nil
}

// ProviderNames lists the providers' names.
func ProviderNames() []string {
	var out []string
	for _, p := range Providers {
		out = append(out, p.Name)
	}
	return out
}

// account is the keychain account and credentials.yaml key a provider's key is stored under, apart from the asset libraries' own.
func (p *Provider) account() string { return "gen-" + p.Name }

// Settings finds a provider's key and base URL: the key in kiln's environment variable, the provider's own, then the store kiln assets keys use (keychain, else credentials.yaml); the base URL in kiln's variable, the provider's own, gen.yaml, then the provider's default, which for Tripo is its region's API.
type Settings struct {
	Creds  *assets.Credentials
	Getenv func(string) string
	// Region is the Tripo region a -region flag chose; empty falls back to the environment, then gen.yaml.
	Region string
}

func (s *Settings) getenv(k string) string {
	if k == "" {
		return ""
	}
	if s.Getenv != nil {
		return strings.TrimSpace(s.Getenv(k))
	}
	return strings.TrimSpace(os.Getenv(k))
}

// Key returns p's key and where it came from: env, keychain or file.
func (s *Settings) Key(p *Provider) (key, from string) {
	for _, env := range []string{p.KeyEnv, p.FallbackKeyEnv} {
		if k := s.getenv(env); k != "" {
			return k, assets.FromEnv + " " + env
		}
	}
	if s.Creds == nil {
		return "", ""
	}
	return s.Creds.Lookup(p.account())
}

// SetKey stores p's key in the keychain or, without one, the private credentials file.
func (s *Settings) SetKey(p *Provider, key string) (string, error) {
	return s.Creds.Set(p.account(), key)
}

// RemoveKey deletes p's stored key.
func (s *Settings) RemoveKey(p *Provider) ([]string, error) { return s.Creds.Remove(p.account()) }

// Base returns p's base URL without a trailing slash or /v1, and where it came from: env, config or default.
func (s *Settings) Base(p *Provider) (string, string) {
	for _, env := range []string{p.BaseEnv, p.FallbackBaseEnv} {
		if b := s.getenv(env); b != "" {
			return NormalizeBase(b), "env " + env
		}
	}
	if b := s.readConfig().Bases[p.Name]; b != "" {
		return NormalizeBase(b), "config"
	}
	if p.Name == Tripo {
		if r, _, err := s.TripoRegion(); err == nil {
			return TripoSites[r].API, "region " + r
		}
	}
	return p.DefaultBase, "default"
}

// SetBase records p's base URL in gen.yaml; "" removes it.
func (s *Settings) SetBase(p *Provider, base string) error {
	path := s.configPath()
	if path == "" {
		return fmt.Errorf("no user config directory to store the base URL in")
	}
	c := s.readConfig()
	if c.Bases == nil {
		c.Bases = map[string]string{}
	}
	if base == "" {
		delete(c.Bases, p.Name)
	} else {
		c.Bases[p.Name] = NormalizeBase(base)
	}
	return s.writeConfig(c)
}

func (s *Settings) writeConfig(c config) error {
	path := s.configPath()
	if path == "" {
		return fmt.Errorf("no user config directory to store kiln gen settings in")
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

// NormalizeBase trims spaces, trailing slashes and a trailing /v1, since kiln adds the versioned path itself and gateways are written both ways.
func NormalizeBase(b string) string {
	b = strings.TrimRight(strings.TrimSpace(b), "/")
	b = strings.TrimSuffix(b, "/v1")
	return strings.TrimRight(b, "/")
}

// config is gen.yaml: the base URLs set with kiln gen keys base, the region of each provider's stored key and the device id Tripo's sign-in names its key after. It holds no secret.
type config struct {
	Bases   map[string]string `yaml:"bases,omitempty"`
	Regions map[string]string `yaml:"regions,omitempty"`
	Device  string            `yaml:"device,omitempty"`
}

func (s *Settings) configPath() string {
	if s.Creds == nil || s.Creds.ConfigDir == "" {
		return ""
	}
	return filepath.Join(s.Creds.ConfigDir, "gen.yaml")
}

func (s *Settings) readConfig() config {
	var c config
	if p := s.configPath(); p != "" {
		if data, err := os.ReadFile(p); err == nil {
			_ = yaml.Unmarshal(data, &c)
		}
	}
	return c
}

// writeFileAtomic writes data to a temporary file beside path, readable only by the user, and renames it into place.
func writeFileAtomic(path string, data []byte) error { return writeFileMode(path, data, 0o600) }

// writeOutput writes a file the user shares, such as a generated image or model, readable by everyone like the files of kiln's other commands.
func writeOutput(path string, data []byte) error { return writeFileMode(path, data, 0o644) }

func writeFileMode(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if werr == nil {
		werr = f.Chmod(mode)
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(f.Name(), path)
	}
	if werr != nil {
		os.Remove(f.Name())
	}
	return werr
}

// HunyuanViews are the view_type values Hunyuan's multi_view_images accepts.
var HunyuanViews = []string{"back", "left", "right", "top", "bottom", "left_front", "right_front"}

// ValidHunyuanView reports whether v is a view Hunyuan accepts as a multi-view image.
func ValidHunyuanView(v string) bool { return slices.Contains(HunyuanViews, v) }
