package cliassemble2

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
)

// confirm asks a yes/no question whose default is yes.
func (a *App) confirm(x *climesh.AssetsEnv, question string) bool {
	fmt.Fprintf(a.Stderr, "%s [Y/n] ", question)
	ans, err := x.Term.ReadLine()
	if err != nil {
		fmt.Fprintln(a.Stderr)
		return false
	}
	ans = strings.ToLower(ans)
	return ans == "" || ans == "y" || ans == "yes"
}

// offerKey asks, in an interactive terminal and unless the user declined before, to set up src's key on the spot, and reports whether the key is now set.
func (a *App) offerKey(ctx context.Context, x *climesh.AssetsEnv, src assets.Source, asJSON bool) bool {
	ab := src.About()
	if !x.Interactive(asJSON) || x.Creds.Declined(ab.Name) {
		return false
	}
	if !a.confirm(x, fmt.Sprintf("%s needs a free API key (adds %s). Set it up now?", ab.Title, ab.Key.Adds)) {
		if err := x.Creds.SetDeclined(ab.Name, true); err != nil {
			fmt.Fprintf(a.Stderr, "kiln assets: %v\n", err)
		}
		fmt.Fprintf(a.Stderr, "Skipping %s; kiln will not ask again. Run kiln assets key set %s to add it later.\n", ab.Title, ab.Name)
		return false
	}
	if err := a.setKey(ctx, x, src, "ask", true); err != nil {
		fmt.Fprintf(a.Stderr, "kiln assets: %v\n", err)
		return false
	}
	return true
}

// setKey runs key set for src: where to get the key, optionally the browser, the key itself (hidden at a terminal, else one line of stdin), a check with the source and storage. openMode is ask, always or never.
func (a *App) setKey(ctx context.Context, x *climesh.AssetsEnv, src assets.Source, openMode string, interactive bool) error {
	ab := src.About()
	fmt.Fprintf(a.Stderr, "Get a %s key at %s\n", ab.Title, ab.Key.Page)
	if interactive && openMode != "never" && (openMode == "always" || a.confirm(x, "Open it in the browser?")) {
		if err := x.Term.Open(ab.Key.Page); err != nil {
			fmt.Fprintf(a.Stderr, "Could not open a browser (%v); open the link above.\n", err)
		}
	}
	var key string
	var err error
	if interactive {
		fmt.Fprint(a.Stderr, "Paste the key (input hidden): ")
		key, err = x.Term.ReadSecret()
		fmt.Fprintln(a.Stderr)
	} else {
		key, err = x.Term.ReadLine()
	}
	if err != nil {
		return fmt.Errorf("reading the key: %w", err)
	}
	if key = strings.TrimSpace(key); key == "" {
		return errors.New("no key given")
	}
	if kc, ok := src.(assets.KeyChecker); ok {
		if err := kc.CheckKey(ctx, x.Client, key); assets.IsAuthError(err) {
			return fmt.Errorf("%s refused the key; nothing was saved", ab.Title)
		} else if err != nil {
			fmt.Fprintf(a.Stderr, "Could not check the key with %s (%v); saving it anyway.\n", ab.Title, err)
		} else {
			fmt.Fprintf(a.Stderr, "%s accepted the key.\n", ab.Title)
		}
	}
	where, err := x.Creds.Set(ab.Name, key)
	if err != nil {
		return err
	}
	_ = x.Creds.SetDeclined(ab.Name, false)
	if where == assets.FromFile {
		fmt.Fprintf(a.Stderr, "Saved %s key %s to %s. No keychain is available, so it is stored as plain text, readable only by you.\n", ab.Name, assets.Mask(key), x.Creds.CredentialsFile())
	} else {
		fmt.Fprintf(a.Stderr, "Saved %s key %s to the system keychain.\n", ab.Name, assets.Mask(key))
	}
	return nil
}

// assetsKeys runs key set, key list, key remove and setup. None of them runs under kiln mcp, so an agent can neither set nor read a key.
func (a *App) assetsKeys(ctx context.Context, x *climesh.AssetsEnv, op string, rest []string, openPage, noOpen, asJSON bool) error {
	if x.Term.Getenv(climesh.McpEnv) != "" {
		return fmt.Errorf("assets %s is for a person at a terminal, not kiln mcp", op)
	}
	switch op {
	case "key list":
		if len(rest) != 0 {
			return clicore.Usagef("assets key list takes no arguments")
		}
		doc := climesh.KeyListResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "assets"}, Keys: []climesh.KeyStatus{}}
		for _, s := range assets.Sources() {
			ab := s.About()
			if ab.Key == nil {
				continue
			}
			k, from := x.Creds.Lookup(ab.Name)
			st := climesh.KeyStatus{Source: ab.Name, Env: ab.Key.Env, Set: k != "", From: from, KeyPage: ab.Key.Page}
			if k != "" {
				st.Masked = assets.Mask(k)
			}
			doc.Keys = append(doc.Keys, st)
		}
		if !asJSON {
			tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
			for _, k := range doc.Keys {
				state := "not set"
				if k.Set {
					state = k.Masked + " from " + k.From
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", k.Source, state, k.Env, k.KeyPage)
			}
			_ = tw.Flush()
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	case "key set", "key remove":
		if len(rest) != 1 {
			return clicore.Usagef("assets %s takes one source and never the key itself, which it reads from the terminal or stdin", op)
		}
		src, err := climesh.KeyedSource(rest[0])
		if err != nil {
			return err
		}
		doc := clicore.JSONResult{Version: clicore.JsonVersion, Command: "assets"}
		if op == "key remove" {
			from, err := x.Creds.Remove(assets.Name(src))
			if err != nil {
				return err
			}
			if !asJSON {
				if len(from) == 0 {
					fmt.Fprintf(a.Stdout, "no stored %s key\n", assets.Name(src))
				} else {
					fmt.Fprintf(a.Stdout, "removed the %s key from the %s\n", assets.Name(src), strings.Join(from, " and the "))
				}
				if env := src.About().Key.Env; x.Term.Getenv(env) != "" {
					fmt.Fprintf(a.Stderr, "kiln assets: %s is still set in the environment\n", env)
				}
			}
			return a.Finish(asJSON, &doc, &doc)
		}
		mode := "ask"
		if openPage {
			mode = "always"
		} else if noOpen {
			mode = "never"
		}
		if err := a.setKey(ctx, x, src, mode, x.Interactive(asJSON)); err != nil {
			doc.Error = err.Error()
		}
		return a.Finish(asJSON, &doc, &doc)
	case "setup":
		if len(rest) != 0 {
			return clicore.Usagef("assets setup takes no arguments")
		}
		if !x.Interactive(asJSON) {
			return clicore.Usagef("assets setup needs a terminal; set keys with kiln assets key set <source>, which also reads a key from stdin")
		}
		for _, s := range assets.Sources() {
			ab := s.About()
			if ab.Key == nil {
				fmt.Fprintf(a.Stderr, "%-12s ready, no key needed\n", ab.Name)
				continue
			}
			if k, from := x.Creds.Lookup(ab.Name); k != "" {
				fmt.Fprintf(a.Stderr, "%-12s key %s from %s\n", ab.Name, assets.Mask(k), from)
				continue
			}
			fmt.Fprintf(a.Stderr, "%-12s no key; it adds %s\n", ab.Name, ab.Key.Adds)
			if !a.confirm(x, "Set it up now?") {
				continue
			}
			if err := a.setKey(ctx, x, s, "ask", true); err != nil {
				fmt.Fprintf(a.Stderr, "kiln assets: %v\n", err)
			}
		}
		return nil
	}
	return clicore.Usagef("unknown assets operation %q", op)
}

// assetsSources lists every source, whether it is usable now and what it offers; it reports whether a key is set, never the key.
func (a *App) assetsSources(x *climesh.AssetsEnv, asJSON bool) error {
	doc := climesh.SourcesResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "assets"}}
	for _, s := range assets.Sources() {
		ab := s.About()
		st := climesh.SourceStatus{Name: ab.Name, Title: ab.Title, Available: true, Licenses: ab.Licenses, Terms: ab.Terms}
		for _, t := range ab.Types {
			st.Types = append(st.Types, string(t))
		}
		if ks := ab.Key; ks != nil {
			st.KeyEnv, st.KeyPage = ks.Env, ks.Page
			st.KeySet = x.Client.Key(ab.Name) != ""
			st.Available = st.KeySet
			if !st.KeySet && ks.SearchFree {
				st.Available, st.Note = true, "search only until a key is set"
			}
		}
		doc.Sources = append(doc.Sources, st)
	}
	if !asJSON {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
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
		fmt.Fprintln(a.Stdout, "\nKey pages:")
		for _, s := range doc.Sources {
			if s.KeyPage != "" {
				fmt.Fprintf(a.Stdout, "  %-12s %s (%s)\n", s.Name, s.KeyPage, s.KeyEnv)
			}
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
