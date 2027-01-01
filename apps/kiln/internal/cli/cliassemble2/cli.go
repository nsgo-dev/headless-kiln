// Package cli implements the kiln command line: a table of subcommands, each with its own flag set, writing to the streams of an app so tests can capture them.
package cliassemble2

import (
	"cmp"
	"context"
	"flag"
	"io"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// app is what the subcommands read from and write to, and the parts a test replaces.
type App struct {
	// ClipLine receives what kiln clip would print of the clip it made, for a run that makes several.
	ClipLine       *string   `json:"-" yaml:"-" xml:"-"`
	Stdin          io.Reader `json:"-" yaml:"-" xml:"-"`
	Stdout, Stderr io.Writer `json:"-" yaml:"-" xml:"-"`
	// lookPath finds an external program such as ffmpeg; nil means exec.LookPath.
	LookPath func(file string) (string, error) `json:"-" yaml:"-" xml:"-"`
	// probeBakeOpts optionally overrides scene.ProbeBakeOptions in tests (e.g. cache dir and bake counters).
	ProbeBakeOpts *scenelighting.ProbeBakeOptions `json:"-" yaml:"-" xml:"-"`
	// executable returns the running kiln's path, next to which kiln preview looks for kiln-preview; nil means os.Executable.
	Executable func() (string, error) `json:"-" yaml:"-" xml:"-"`
	// previewDir is the preview endpoint directory; empty means previewipc.DefaultDir.
	PreviewDir string `json:"-" yaml:"-" xml:"-"`
	// assetsClient reaches the asset libraries; nil means assets.NewClient, and tests point it at recorded responses.
	AssetsClient *assets.Client `json:"-" yaml:"-" xml:"-"`
	// assetsCreds finds and stores asset source keys; nil means assets.DefaultCredentials.
	AssetsCreds *assets.Credentials `json:"-" yaml:"-" xml:"-"`
	// assetsTerm is the terminal kiln assets prompts through; nil means the real one.
	AssetsTerm *climesh.AssetsTerm `json:"-" yaml:"-" xml:"-"`
	// clock is the time kiln assets get and kiln gen record; nil means time.Now.
	Clock func() time.Time `json:"-" yaml:"-" xml:"-"`
	// genClient reaches the generative providers; nil means gen.NewClient, and tests point it at fakes.
	GenClient *gen.Client `json:"-" yaml:"-" xml:"-"`
	// genCache holds paid results; nil means gen.DefaultCache.
	GenCache *gen.Cache `json:"-" yaml:"-" xml:"-"`
	// genUpload runs the KILN_GEN_UPLOAD_CMD command line; nil runs it through the shell.
	GenUpload func(ctx context.Context, line string) ([]byte, error) `json:"-" yaml:"-" xml:"-"`
	// Generator is the catalog entry, such as mesh/backhoe, of the generator the app runs as kiln gen <family> <kind>; empty for every other command. See clikit.IO.
	Generator string `json:"-" yaml:"-" xml:"-"`
	// Full is whether the run has -full; see clikit.IO.
	Full bool `json:"-" yaml:"-" xml:"-"`
	// OnResult, when set, sees the result of every document Finish and FinishReport end a command with, as -report collects a command's diagnostics.
	OnResult func(r *clikit.Result) `json:"-" yaml:"-" xml:"-"`
	// ForCache is set on the app LoadModelGLB runs a build command with: it keeps the build in the cache itself, when it may.
	ForCache bool `json:"-" yaml:"-" xml:"-"`
}

// command is one subcommand of kiln.
type Command struct {
	// name is the word after kiln that runs it.
	Name string `json:"-" yaml:"-" xml:"-"`
	// args is what follows [flags] in its usage line, if anything.
	Args string `json:"-" yaml:"-" xml:"-"`
	// summary is the one line kiln help shows for it.
	Summary string `json:"-" yaml:"-" xml:"-"`
	// Note is a paragraph kiln help shows after the summary, such as when to use another command instead; see clikit.Command.
	Note string `json:"-" yaml:"-" xml:"-"`
	// define adds the command's flags to fs and returns what runs once they are parsed; args are the positional arguments, which may come before, between or after the flags.
	Define func(a *App, fs *flag.FlagSet) func(args []string) error `json:"-" yaml:"-" xml:"-"`
	// noStep is why kiln pipeline cannot run the command as a step, such as a server that never returns; empty when it can, in its own process or, outside the pipeline's directory, as a kiln process started there.
	NoStep string `json:"-" yaml:"-" xml:"-"`
	// OutExts lists the extensions a mesh generator's -o takes; see clikit.Command.
	OutExts []string `json:"-" yaml:"-" xml:"-"`
	// Out is what a texture generator's -o names; see clikit.Command.
	Out clikit.OutKind `json:"-" yaml:"-" xml:"-"`
}

// kit returns c as a clikit command running against a's streams; the copy of a the command gets carries the streams Exec hands it.
func (c *Command) Kit(a *App) *clikit.Command {
	return &clikit.Command{Name: c.Name, Args: c.Args, Summary: c.Summary, Note: c.HelpNote(), NoStep: c.NoStep, OutExts: c.OutExts, Out: c.Out, Guide: clicore.Guides[c.Name],
		Define: func(io *clikit.IO, fs *flag.FlagSet) func([]string) error {
			ca := *a
			ca.Stdin, ca.Stdout, ca.Stderr, ca.Generator, ca.Full = io.Stdin, io.Stdout, io.Stderr, io.Generator, io.Full
			return c.Define(&ca, fs)
		}}
}

// kitIO returns a's streams.
func (a *App) KitIO() *clikit.IO {
	return &clikit.IO{Stdin: a.Stdin, Stdout: a.Stdout, Stderr: a.Stderr, Generator: a.Generator, Full: a.Full, ImportModel: climesh.ImportModelGLB, ExportModel: clibakemaps.ExportModelGLB}
}

// fromKit returns a command a generator package defines with clikit as a command of the table.
func FromKit(k *clikit.Command) *Command {
	return &Command{Name: k.Name, Args: k.Args, Summary: k.Summary, Note: k.Note, NoStep: k.NoStep, OutExts: k.OutExts, Out: k.Out,
		Define: func(a *App, fs *flag.FlagSet) func([]string) error {
			return k.Define(a.KitIO(), fs)
		}}
}

// OutDirShort makes c answer to -o as every other command does when it writes only a folder: a command that defines -out-dir and no -o takes -o as another name for it.
func (c *Command) OutDirShort() {
	define := c.Define
	c.Define = func(a *App, fs *flag.FlagSet) func([]string) error {
		run := define(a, fs)
		if fs.Lookup("out-dir") != nil && fs.Lookup("o") == nil {
			// The value is called dir, by which kiln plan tells a folder from a file.
			fs.Var(outDirAlias{fs}, "o", "short for -out-dir: the output `dir`")
		}
		return run
	}
}

// outDirAlias sets its flag set's -out-dir, so a command sees that flag as given.
type outDirAlias struct{ fs *flag.FlagSet }

func (o outDirAlias) Set(s string) error { return o.fs.Set("out-dir", s) }

func (o outDirAlias) String() string {
	if o.fs == nil {
		return ""
	}
	return o.fs.Lookup("out-dir").Value.String()
}

// HelpNote returns the paragraph kiln help shows after c's summary: the command to prefer when it duplicates another, or its Note.
func (c *Command) HelpNote() string { return cmp.Or(clicore.PreferenceNote(c.Name), c.Note) }

// newFlagSet returns the flag set for c, writing errors and usage to w: every command's usage is its usage line, its summary, the command to prefer when it duplicates another and its flags.
func NewFlagSet(c *Command, w io.Writer) *flag.FlagSet {
	return clikit.NewFlagSet(&clikit.Command{Name: c.Name, Args: c.Args, Summary: c.Summary, Note: c.HelpNote()}, w)
}

// usage returns how c is called, its usage line without the "usage: " in front; fs holds the command's flags.
func (c *Command) Usage(fs *flag.FlagSet) string {
	return clikit.UsageLine(&clikit.Command{Name: c.Name, Args: c.Args}, fs)
}
