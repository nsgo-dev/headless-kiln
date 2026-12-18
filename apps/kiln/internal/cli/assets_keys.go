package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"text/tabwriter"

	"golang.org/x/term"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/assets"
)

// mcpEnv is set in the environment of every kiln process kiln mcp and kiln pipeline run, which then never prompts.
const mcpEnv = "KILN_MCP"

// assetsTerm is how kiln assets talks to a person at a terminal; tests replace each part.
type assetsTerm struct {
	// isTTY reports whether stdin and stdout are terminals.
	isTTY func() bool
	// readLine reads one line of stdin.
	readLine func() (string, error)
	// readSecret reads one line of stdin without echoing it.
	readSecret func() (string, error)
	// open shows a URL in the browser.
	open   func(url string) error
	getenv func(string) string
}

func defaultAssetsTerm(stdin io.Reader) *assetsTerm {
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
	return &assetsTerm{
		isTTY:    tty,
		readLine: readLine,
		readSecret: func() (string, error) {
			if !tty() {
				return readLine()
			}
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			return strings.TrimSpace(string(b)), err
		},
		open:   openBrowser,
		getenv: os.Getenv,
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
func (x *assetsEnv) interactive(asJSON bool) bool {
	t := x.term
	return !asJSON && t.getenv("CI") == "" && t.getenv(mcpEnv) == "" && t.isTTY()
}

// confirm asks a yes/no question whose default is yes.
func (a *app) confirm(x *assetsEnv, question string) bool {
	fmt.Fprintf(a.stderr, "%s [Y/n] ", question)
	ans, err := x.term.readLine()
	if err != nil {
		fmt.Fprintln(a.stderr)
		return false
	}
	ans = strings.ToLower(ans)
	return ans == "" || ans == "y" || ans == "yes"
}

// offerKey asks, in an interactive terminal and unless the user declined before, to set up src's key on the spot, and reports whether the key is now set.
func (a *app) offerKey(ctx context.Context, x *assetsEnv, src assets.Source, asJSON bool) bool {
	ab := src.About()
	if !x.interactive(asJSON) || x.creds.Declined(ab.Name) {
		return false
	}
	if !a.confirm(x, fmt.Sprintf("%s needs a free API key (adds %s). Set it up now?", ab.Title, ab.Key.Adds)) {
		if err := x.creds.SetDeclined(ab.Name, true); err != nil {
			fmt.Fprintf(a.stderr, "kiln assets: %v\n", err)
		}
		fmt.Fprintf(a.stderr, "Skipping %s; kiln will not ask again. Run kiln assets key set %s to add it later.\n", ab.Title, ab.Name)
		return false
	}
	if err := a.setKey(ctx, x, src, "ask", true); err != nil {
		fmt.Fprintf(a.stderr, "kiln assets: %v\n", err)
		return false
	}
	return true
}

// setKey runs key set for src: where to get the key, optionally the browser, the key itself (hidden at a terminal, else one line of stdin), a check with the source and storage. openMode is ask, always or never.
func (a *app) setKey(ctx context.Context, x *assetsEnv, src assets.Source, openMode string, interactive bool) error {
	ab := src.About()
	fmt.Fprintf(a.stderr, "Get a %s key at %s\n", ab.Title, ab.Key.Page)
	if interactive && openMode != "never" && (openMode == "always" || a.confirm(x, "Open it in the browser?")) {
		if err := x.term.open(ab.Key.Page); err != nil {
			fmt.Fprintf(a.stderr, "Could not open a browser (%v); open the link above.\n", err)
		}
	}
	var key string
	var err error
	if interactive {
		fmt.Fprint(a.stderr, "Paste the key (input hidden): ")
		key, err = x.term.readSecret()
		fmt.Fprintln(a.stderr)
	} else {
		key, err = x.term.readLine()
	}
	if err != nil {
		return fmt.Errorf("reading the key: %w", err)
	}
	if key = strings.TrimSpace(key); key == "" {
		return errors.New("no key given")
	}
	if kc, ok := src.(assets.KeyChecker); ok {
		if err := kc.CheckKey(ctx, x.client, key); assets.IsAuthError(err) {
			return fmt.Errorf("%s refused the key; nothing was saved", ab.Title)
		} else if err != nil {
			fmt.Fprintf(a.stderr, "Could not check the key with %s (%v); saving it anyway.\n", ab.Title, err)
		} else {
			fmt.Fprintf(a.stderr, "%s accepted the key.\n", ab.Title)
		}
	}
	where, err := x.creds.Set(ab.Name, key)
	if err != nil {
		return err
	}
	_ = x.creds.SetDeclined(ab.Name, false)
	if where == assets.FromFile {
		fmt.Fprintf(a.stderr, "Saved %s key %s to %s. No keychain is available, so it is stored as plain text, readable only by you.\n", ab.Name, assets.Mask(key), x.creds.CredentialsFile())
	} else {
		fmt.Fprintf(a.stderr, "Saved %s key %s to the system keychain.\n", ab.Name, assets.Mask(key))
	}
	return nil
}

// keyedSource returns the source called name if it takes a key.
func keyedSource(name string) (assets.Source, error) {
	s := assets.Lookup(name)
	if s == nil || s.About().Key == nil {
		var keyed []string
		for _, s := range assets.Sources() {
			if s.About().Key != nil {
				keyed = append(keyed, assets.Name(s))
			}
		}
		return nil, usagef("%q takes no key; sources with keys are %s", name, strings.Join(keyed, ", "))
	}
	return s, nil
}

type keyStatus struct {
	Source string `json:"source"`
	Env    string `json:"env"`
	Set    bool   `json:"set"`
	// From is env, keychain or file.
	From    string `json:"from,omitempty"`
	Masked  string `json:"masked,omitempty"`
	KeyPage string `json:"keyPage"`
}

type keyListResult struct {
	result
	Keys []keyStatus `json:"keys"`
}

// assetsKeys runs key set, key list, key remove and setup. None of them runs under kiln mcp, so an agent can neither set nor read a key.
func (a *app) assetsKeys(ctx context.Context, x *assetsEnv, op string, rest []string, openPage, noOpen, asJSON bool) error {
	if x.term.getenv(mcpEnv) != "" {
		return fmt.Errorf("assets %s is for a person at a terminal, not kiln mcp", op)
	}
	switch op {
	case "key list":
		if len(rest) != 0 {
			return usagef("assets key list takes no arguments")
		}
		doc := keyListResult{result: result{Version: jsonVersion, Command: "assets"}, Keys: []keyStatus{}}
		for _, s := range assets.Sources() {
			ab := s.About()
			if ab.Key == nil {
				continue
			}
			k, from := x.creds.Lookup(ab.Name)
			st := keyStatus{Source: ab.Name, Env: ab.Key.Env, Set: k != "", From: from, KeyPage: ab.Key.Page}
			if k != "" {
				st.Masked = assets.Mask(k)
			}
			doc.Keys = append(doc.Keys, st)
		}
		if !asJSON {
			tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
			for _, k := range doc.Keys {
				state := "not set"
				if k.Set {
					state = k.Masked + " from " + k.From
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", k.Source, state, k.Env, k.KeyPage)
			}
			_ = tw.Flush()
		}
		return a.finish(asJSON, &doc, &doc.result)
	case "key set", "key remove":
		if len(rest) != 1 {
			return usagef("assets %s takes one source and never the key itself, which it reads from the terminal or stdin", op)
		}
		src, err := keyedSource(rest[0])
		if err != nil {
			return err
		}
		doc := result{Version: jsonVersion, Command: "assets"}
		if op == "key remove" {
			from, err := x.creds.Remove(assets.Name(src))
			if err != nil {
				return err
			}
			if !asJSON {
				if len(from) == 0 {
					fmt.Fprintf(a.stdout, "no stored %s key\n", assets.Name(src))
				} else {
					fmt.Fprintf(a.stdout, "removed the %s key from the %s\n", assets.Name(src), strings.Join(from, " and the "))
				}
				if env := src.About().Key.Env; x.term.getenv(env) != "" {
					fmt.Fprintf(a.stderr, "kiln assets: %s is still set in the environment\n", env)
				}
			}
			return a.finish(asJSON, &doc, &doc)
		}
		mode := "ask"
		if openPage {
			mode = "always"
		} else if noOpen {
			mode = "never"
		}
		if err := a.setKey(ctx, x, src, mode, x.interactive(asJSON)); err != nil {
			doc.Error = err.Error()
		}
		return a.finish(asJSON, &doc, &doc)
	case "setup":
		if len(rest) != 0 {
			return usagef("assets setup takes no arguments")
		}
		if !x.interactive(asJSON) {
			return usagef("assets setup needs a terminal; set keys with kiln assets key set <source>, which also reads a key from stdin")
		}
		for _, s := range assets.Sources() {
			ab := s.About()
			if ab.Key == nil {
				fmt.Fprintf(a.stderr, "%-12s ready, no key needed\n", ab.Name)
				continue
			}
			if k, from := x.creds.Lookup(ab.Name); k != "" {
				fmt.Fprintf(a.stderr, "%-12s key %s from %s\n", ab.Name, assets.Mask(k), from)
				continue
			}
			fmt.Fprintf(a.stderr, "%-12s no key; it adds %s\n", ab.Name, ab.Key.Adds)
			if !a.confirm(x, "Set it up now?") {
				continue
			}
			if err := a.setKey(ctx, x, s, "ask", true); err != nil {
				fmt.Fprintf(a.stderr, "kiln assets: %v\n", err)
			}
		}
		return nil
	}
	return usagef("unknown assets operation %q", op)
}

type sourceStatus struct {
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

type sourcesResult struct {
	result
	Sources []sourceStatus `json:"sources"`
}

// assetsSources lists every source, whether it is usable now and what it offers; it reports whether a key is set, never the key.
func (a *app) assetsSources(x *assetsEnv, asJSON bool) error {
	doc := sourcesResult{result: result{Version: jsonVersion, Command: "assets"}}
	for _, s := range assets.Sources() {
		ab := s.About()
		st := sourceStatus{Name: ab.Name, Title: ab.Title, Available: true, Licenses: ab.Licenses, Terms: ab.Terms}
		for _, t := range ab.Types {
			st.Types = append(st.Types, string(t))
		}
		if ks := ab.Key; ks != nil {
			st.KeyEnv, st.KeyPage = ks.Env, ks.Page
			st.KeySet = x.client.Key(ab.Name) != ""
			st.Available = st.KeySet
			if !st.KeySet && ks.SearchFree {
				st.Available, st.Note = true, "search only until a key is set"
			}
		}
		doc.Sources = append(doc.Sources, st)
	}
	if !asJSON {
		tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
		for _, s := range doc.Sources {
			state := "ready"
			switch {
			case s.KeyEnv != "" && s.KeySet:
				state = "ready, key set"
			case s.Note != "":
				state = s.Note
			case !s.Available:
				state = "needs key: kiln assets key set " + s.Name
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.Name, state, strings.Join(s.Types, ","), s.Licenses, s.Terms)
		}
		_ = tw.Flush()
		fmt.Fprintln(a.stdout, "\nKey pages:")
		for _, s := range doc.Sources {
			if s.KeyPage != "" {
				fmt.Fprintf(a.stdout, "  %-12s %s (%s)\n", s.Name, s.KeyPage, s.KeyEnv)
			}
		}
	}
	return a.finish(asJSON, &doc, &doc.result)
}
