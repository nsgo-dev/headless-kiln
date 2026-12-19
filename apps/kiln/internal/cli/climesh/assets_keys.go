package climesh

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"golang.org/x/term"
)

// mcpEnv is set in the environment of every kiln process kiln mcp and kiln pipeline run, which then never prompts.
const McpEnv = "KILN_MCP"

// assetsTerm is how kiln assets talks to a person at a terminal; tests replace each part.
type AssetsTerm struct {
	// isTTY reports whether stdin and stdout are terminals.
	IsTTY func() bool `json:"-" yaml:"-" xml:"-"`
	// readLine reads one line of stdin.
	ReadLine func() (string, error) `json:"-" yaml:"-" xml:"-"`
	// readSecret reads one line of stdin without echoing it.
	ReadSecret func() (string, error) `json:"-" yaml:"-" xml:"-"`
	// open shows a URL in the browser.
	Open   func(url string) error `json:"-" yaml:"-" xml:"-"`
	Getenv func(string) string    `json:"-" yaml:"-" xml:"-"`
}

func DefaultAssetsTerm(stdin io.Reader) *AssetsTerm {
	in := bufio.NewReader(stdin)
	readLine := func() (string, error) {
		line, err := in.ReadString('\n')
		if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
	tty := func() bool {
		return stdin == os.Stdin && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
	}
	return &AssetsTerm{
		IsTTY:    tty,
		ReadLine: readLine,
		ReadSecret: func() (string, error) {
			if !tty() {
				return readLine()
			}
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			return strings.TrimSpace(string(b)), err
		},
		Open:   openBrowser,
		Getenv: os.Getenv,
	}
}

// openBrowser opens url, always one of kiln's own https key pages, with the platform's opener.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Run()
}

// interactive reports whether kiln may ask the person at the terminal: never for -json, under kiln mcp, in CI or without a terminal on both stdin and stdout.
func (x *AssetsEnv) Interactive(asJSON bool) bool {
	t := x.Term
	return !asJSON && t.Getenv("CI") == "" && t.Getenv(McpEnv) == "" && t.IsTTY()
}

// keyedSource returns the source called name if it takes a key.
func KeyedSource(name string) (assets.Source, error) {
	s := assets.Lookup(name)
	if s == nil || s.About().Key == nil {
		var keyed []string
		for _, s := range assets.Sources() {
			if s.About().Key != nil {
				keyed = append(keyed, assets.Name(s))
			}
		}
		return nil, clicore.Usagef("%q takes no key; sources with keys are %s", name, strings.Join(keyed, ", "))
	}
	return s, nil
}

type KeyStatus struct {
	Source string `json:"source"`
	Env    string `json:"env"`
	Set    bool   `json:"set"`
	// From is env, keychain or file.
	From    string `json:"from,omitempty"`
	Masked  string `json:"masked,omitempty"`
	KeyPage string `json:"keyPage"`
}

type KeyListResult struct {
	clicore.JSONResult
	Keys []KeyStatus `json:"keys"`
}

type SourceStatus struct {
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Available bool     `json:"available"`
	Types     []string `json:"types"`
	Licenses  string   `json:"licenses"`
	Terms     string   `json:"terms"`
	KeyEnv    string   `json:"keyEnv,omitempty"`
	KeyPage   string   `json:"keyPage,omitempty"`
	KeySet    bool     `json:"keySet,omitempty"`
	// Note says what works without the key.
	Note string `json:"note,omitempty"`
}

type SourcesResult struct {
	clicore.JSONResult
	Sources []SourceStatus `json:"sources"`
}
