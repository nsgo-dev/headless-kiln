package cmdcu

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/cuekit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// CuesCommand gathers Kiln-made particles, sounds, shakes and flashes into an NSGo Game cue file.
var CuesCommand = &clikit.Command{
	Name:    "cues",
	OutExts: []string{".yaml"},
	Args:    "[manifest.cuekit.yaml]",
	Summary: "Write an NSGo Game cue file (*.cues.yaml) that maps gameplay events such as hit, pickup or death to presentation with no code, as Unreal's GameplayCue notifies and Unity's Feel feedbacks do: kiln emitter particles converted to NSGo Game's 2D emitter, kiln sfx sounds rendered beside their params, camera shakes, sprite flashes in kiln texspritetint's colours and animation states, from a *.cuekit.yaml manifest or the action preset pack, with every flash run through kiln flashcheck's photosensitivity analysis, every shake held to a comfort limit on NSGo Game's own cue runner, and a contact sheet",
	Define:  cuesDefine,
}

// CuesResult is cues' -json document.
type CuesResult struct {
	clikit.Result
	Input   string   `json:"input"`
	Output  string   `json:"output,omitempty"`
	Root    string   `json:"root,omitempty"`
	Files   []string `json:"files,omitempty"`
	Preview string   `json:"preview,omitempty"`
	*CuesFindings
}

// CuesFindings is what the cue set holds and the checks found, under a name of its own beside clikit.Result.
type CuesFindings = cuekit.Result

func cuesDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, preset, root, preview string
		maxShake                   float64
		maxShakeTime               time.Duration
		asJSON                     bool
	)
	fs.StringVar(&out, "o", "", "the cue `file` to write, with particles/ and sounds/ beside it (default the manifest's path with .cues.yaml, or <style>.cues.yaml)")
	fs.StringVar(&preset, "style", "", "preset `pack` to write without a manifest: "+strings.Join(cuekit.Packs, ", ")+" (hit, crit, heal, pickup, death and levelup)")
	fs.StringVar(&root, "root", "", "the game's asset root `dir`, which the cue file's paths are relative to and which must hold -o (default -o's directory)")
	fs.Float64Var(&maxShake, "max-shake", cuekit.DefaultMaxShake, "comfort limit: the largest camera offset in world `units` a shake may reach on NSGo Game's cue runner")
	fs.DurationVar(&maxShakeTime, "max-shake-time", cuekit.DefaultMaxShakeTime, "comfort limit: the longest `duration` a shake may last")
	fs.StringVar(&preview, "preview", "", "write a PNG `file` contact sheet: each cue's particles, flash and shake curve")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		var (
			f     *cuekit.File
			input string
		)
		switch {
		case len(args) > 1:
			return clikit.Usagef("cues takes one manifest, got %d arguments", len(args))
		case len(args) == 1 && preset != "":
			return clikit.Usagef("-style writes a pack without a manifest; name the pack in the manifest's preset key instead")
		case len(args) == 1:
			input = args[0]
			data, err := os.ReadFile(input)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			if f, err = cuekit.Parse(input, data); err != nil {
				return clikit.Usagef("%v", err)
			}
		case preset == "":
			return clikit.Usagef("cues takes a *.cuekit.yaml manifest, or -style %s", strings.Join(cuekit.Packs, "|"))
		case !slices.Contains(cuekit.Packs, preset):
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(cuekit.Packs, ", "), preset)
		default:
			input = "preset " + preset
			f = &cuekit.File{Version: cuekit.FormatVersion, Preset: preset}
		}
		if !(maxShake > 0) {
			return clikit.Usagef("-max-shake must be above 0, got %g", maxShake)
		}
		if maxShakeTime <= 0 {
			return clikit.Usagef("-max-shake-time must be above 0, got %v", maxShakeTime)
		}
		if out == "" {
			if len(args) == 1 {
				out = strings.TrimSuffix(strings.TrimSuffix(input, filepath.Ext(input)), ".cuekit") + ".cues.yaml"
			} else {
				out = preset + ".cues.yaml"
			}
		}
		if !strings.HasSuffix(strings.ToLower(out), ".yaml") {
			return clikit.Usagef("-o must end in .cues.yaml, got %q", out)
		}
		if preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png") {
			return clikit.Usagef("-preview must end in .png, got %q", preview)
		}
		manifest := ""
		if len(args) == 1 {
			manifest = input
		}
		res, err := cuekit.Build(f, cuekit.Options{Manifest: manifest, Out: out, Root: root, MaxShake: maxShake, MaxShakeTime: maxShakeTime})
		if err != nil {
			if errors.Is(err, cuekit.ErrOutsideRoot) {
				return clikit.Usagef("%v", err)
			}
			return err
		}
		doc := CuesResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "cues", Diagnostics: res.Diags}, Input: input, CuesFindings: res}
		if res.Data != nil {
			if root == "" {
				root = filepath.Dir(out)
			}
			for _, as := range res.Assets {
				if err := mkdirFor(as.Path); err != nil {
					return err
				}
				if err := mediaexr.WriteFile(as.Path, as.Data); err != nil {
					return err
				}
				doc.Files = append(doc.Files, as.Path)
			}
			if err := mkdirFor(out); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, res.Data); err != nil {
				return err
			}
			set, err := cuekit.Verify(root, out)
			if err != nil {
				return fmt.Errorf("cues: NSGo Game's cue runner cannot play %s: %w", out, err)
			}
			doc.Output, doc.Root = out, root
			if preview != "" {
				img, err := cuekit.Sheet(set, res, root)
				if err != nil {
					return err
				}
				if err := mkdirFor(preview); err != nil {
					return err
				}
				if err := mediaexr.WritePNG(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}
		run := &clireport.Run{Command: "cues", Inputs: []string{input}, Findings: clireport.Diagnostics(res.Diags)}
		stdout := a.Stdout
		if err := report.Write(stdout, run); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { cuesText(w, &doc) })
	}
}

// cuesText writes one line per cue, the unmapped tags and the files written.
func cuesText(w io.Writer, doc *CuesResult) {
	r := doc.CuesFindings
	fmt.Fprintf(w, "cues: %s: %s\n", doc.Input, plural(len(r.Cues), "cue"))
	for _, c := range r.Cues {
		var parts []string
		if p := c.Particles; p != nil {
			parts = append(parts, fmt.Sprintf("particles %s (%s)", p.File, p.Source))
		}
		if s := c.Sound; s != nil {
			parts = append(parts, fmt.Sprintf("sound %s (%s)", s.File, s.Source))
		}
		if s := c.Shake; s != nil {
			parts = append(parts, fmt.Sprintf("shake %g over %s, peak %g", s.Amplitude, s.Duration, s.Peak))
		}
		if f := c.Flash; f != nil {
			v := "pass"
			if !f.Pass {
				v = "FAIL"
			}
			parts = append(parts, fmt.Sprintf("flash %s %s at %g a second: %s", f.Color, f.Duration, f.Rate, v))
		}
		if c.Animation != "" {
			parts = append(parts, "animation "+c.Animation)
		}
		fmt.Fprintf(w, "  %s: %s\n", c.Tag, strings.Join(parts, ", "))
	}
	if len(r.Unmapped) > 0 {
		fmt.Fprintf(w, "no cue: %s\n", strings.Join(r.Unmapped, ", "))
	}
	if doc.Output != "" {
		fmt.Fprintf(w, "cue file -> %s (%s under %s)\n", doc.Output, plural(len(doc.Files), "asset"), doc.Root)
	}
	if doc.Preview != "" {
		fmt.Fprintf(w, "preview -> %s\n", doc.Preview)
	}
	if !diag.HasErrors(doc.Diagnostics) {
		return
	}
	fmt.Fprintln(w, "no cue file written")
}

func mkdirFor(path string) error {
	if dir := filepath.Dir(path); dir != "." {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
