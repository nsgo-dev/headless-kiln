// Package clikit is what a kiln subcommand needs to run outside package cli: the command and its streams, the JSON document every command starts with, usage errors, and running one command with kiln's flag parsing, exit codes and -json failure envelope. Package cli lists the commands; the generator packages under internal/meshgen define theirs with clikit, so cli no longer has to compile them as part of itself.
package clikit

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
)

// Exit codes a command run returns.
const (
	ExitOK      = 0 // success, or help that was asked for
	ExitFailed  = 1 // the command failed or reported an error-severity diagnostic
	ExitUsage   = 2 // the command was called wrongly
	JSONVersion = 1 // version of every JSON document kiln writes to stdout
)

// IO holds the streams a command reads from and writes to.
type IO struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// Generator is the catalog entry, such as mesh/backhoe, of a generator run as kiln gen <family> <kind>: Finish and FinishReport then report command gen and this generator. It is empty for every other command.
	Generator string
	// Full is whether the run has -full, which every command takes: Finish and FinishReport then write every finding on a line of its own, notes included, instead of a summary.
	Full bool
	// ImportModel converts a model file other than a .glb, such as an .fbx or a .blend, to .glb bytes as kiln import reads it; ok is false for a file it does not convert. The command table sets it, so a command outside internal/cli reads every model format (ModelGLB) without compiling the importers.
	ImportModel func(path string) (glb []byte, ok bool, err error)
	// ExportModel writes the .glb file glb to out in the mesh format out's extension names, any but .glb, and returns the files it wrote beside out and what the format leaves out. The command table sets it, so a command outside internal/cli writes every mesh format (ModelOut) without compiling the exporters.
	ExportModel func(glb, out string) (sidecars []string, ds []diag.Diagnostic, err error)
}

// Command is one subcommand of kiln.
type Command struct {
	// Name is the word after kiln that runs it.
	Name string
	// Args is what follows [flags] in its usage line, if anything.
	Args string
	// Summary is the one line kiln help shows for it.
	Summary string
	// Note is a paragraph kiln help shows after the summary, such as the command to run instead of this one; empty for most commands.
	Note string
	// Guide is what -h shows when the full help is long; nil shows every flag on one line.
	Guide *Guide
	// Define adds the command's flags to fs and returns what runs once they are parsed; args are the positional arguments, which may come before, between or after the flags.
	Define func(io *IO, fs *flag.FlagSet) func(args []string) error
	// NoStep is why kiln pipeline cannot run the command as a step, such as a server that never returns; empty when it can.
	NoStep string
	// Generator is the catalog entry, family/kind such as mesh/backhoe, of a generator Exec runs as kiln gen <family> <kind>, which AsGenerator sets; empty for a command of kiln's table.
	Generator string
	// OutExts lists the extensions the -o file may end with, such as .glb, an empty one standing for a folder some mode of the command writes instead. Exec refuses any other name before the command runs. When OutExts is empty, a texture generator takes .png alone and every other command the extensions the usage of -o names, see OutExtsOf.
	OutExts []string
	// Out is what the -o of a texture generator names, one image unless it says otherwise.
	Out OutKind
}

// GenCommand is the command kiln's generators run under: every JSON document a generator writes says command gen and names the generator.
const GenCommand = "gen"

// AsGenerator returns the generator c as kiln gen runs it, kiln gen <family> <kind>: its usage, errors and JSON documents name it so, while its flags and what it does stay c's.
func AsGenerator(c *Command, family, kind string) *Command {
	g := *c
	g.Name = GenCommand + " " + family + " " + kind
	g.Generator = family + "/" + kind
	return &g
}

// BuildCacheUse says whether the .glb of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml argument came from the build cache.
type BuildCacheUse string

// Result is the smallest JSON document a command writes with -json: every document kiln writes starts with these fields.
type Result struct {
	Version int    `json:"version"`
	Command string `json:"command"`
	// Generator is the generator a kiln gen run ran, family/kind such as mesh/backhoe; Command is then gen. It is absent for every other command.
	Generator string `json:"generator,omitempty"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	// BuildCache says whether the .glb of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml argument came from the build cache: hit, miss or off. It is absent when the command built no model.
	BuildCache BuildCacheUse `json:"buildCache,omitempty"`
	// NotWritten is the output file the command did not write because it failed. A command sets it before its first finding, and it is absent once the command succeeds.
	NotWritten  string            `json:"notWritten,omitempty"`
	Diagnostics []diag.Diagnostic `json:"diagnostics"`
}

// UsageError is a mistake in how a command was called: it exits 2 and shows the command's usage. The engine packages return it with diag.Usagef for what they check themselves, such as the extension of an output.
type UsageError = diag.UsageError

// Usagef returns a UsageError with a formatted message, or, when an argument is an error of reading or writing a file, a plain error that exits 1: the call was right and the file is what failed.
func Usagef(format string, args ...any) error {
	for _, arg := range args {
		if err, ok := arg.(error); ok {
			if _, ok := errors.AsType[*fs.PathError](err); ok {
				return fmt.Errorf(format, args...)
			}
		}
	}
	return diag.Usagef(format, args...)
}

// IsUsage reports whether err is a UsageError or wraps one.
func IsUsage(err error) bool {
	_, ok := errors.AsType[*UsageError](err)
	return ok
}

// UnknownNameError is the UsageError of a name that is no command or generator of kiln, with what to run instead when kiln knows: the -json failure document holds both fields.
type UnknownNameError struct {
	UsageError
	// Replacement is the one command to run instead, as kiln help names it, such as remesh or gen mesh barrel; empty when kiln knows none.
	Replacement string
	// Suggestions are the names closest to the one given, best first, when none of them is certain.
	Suggestions []string
}

// Unwrap returns the UsageError, so every check for one finds it.
func (e *UnknownNameError) Unwrap() error { return &e.UsageError }

// unknownNameResult is the -json failure document of an UnknownNameError.
type unknownNameResult struct {
	Result
	Replacement string   `json:"replacement,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
}

// ErrReported is returned by a command that already wrote why it failed (its diagnostics, or a JSON document with ok false): the run exits 1 without adding a message.
var ErrReported = errors.New("failure already reported")

// ErrSeeStderr is the error of the -json failure envelope of a command that reported why it failed on stderr only.
const ErrSeeStderr = "the command failed; see stderr"

// WriteJSON writes v to w as one JSON document indented by two spaces with a trailing newline, without HTML escaping.
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// countingWriter counts the bytes a command writes to stdout, so Exec knows whether a JSON document is already there.
type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// Exec runs c with rest, the arguments after its name: it parses the flags, runs the command and returns the exit code, writing the usage on a mistake and, with -json, the failure envelope when the command wrote nothing to stdout.
func Exec(c *Command, rest []string, streams IO) int {
	out := &countingWriter{w: streams.Stdout}
	cio := streams
	cio.Stdout = out
	cio.Generator = c.Generator
	rest, cio.Full = FullArgument(rest)
	fs := NewFlagSet(c, streams.Stderr)
	exec := c.Define(&cio, fs)
	// The flag package calls Usage on every parse error; a mistake gets only a pointer to the help.
	fs.Usage = func() {}
	rest = splitFlagWords(fs, rest)
	positional, err := ParseInterspersed(fs, rest)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeRequestedHelp(streams.Stderr, c, fs, rest, cio.Full)
			return ExitOK
		}
		failJSON(c, fs, rest, false, nil, out, err)
		shortUsage(c, fs, rest, false, err, streams.Stderr)
		return ExitUsage
	}
	if strings.HasPrefix(c.Generator, "tex/") {
		err = checkTextureOuts(c, fs)
	}
	if err == nil {
		err = checkFolderOuts(fs)
	}
	if err == nil {
		err = checkFileOuts(c, fs, positional)
	}
	if err == nil {
		err = exec(positional)
	}
	if err != nil {
		// An input that is an unfetched Git LFS pointer is what went wrong, whatever error its decoder gave.
		inputs := inputFiles(fs, positional)
		pointer := lfsguard.Find(err, inputs)
		if errors.Is(err, ErrReported) {
			if pointer != nil {
				fmt.Fprintf(streams.Stderr, "kiln %s: %v\n", c.Name, pointer)
			}
			failJSON(c, fs, rest, true, inputs, out, err)
			return ExitFailed
		}
		if pointer != nil {
			err = pointer
		}
		fmt.Fprintf(streams.Stderr, "kiln %s: %v\n", c.Name, err)
		if hint := callHint(c, fs, positional, err); hint != "" {
			fmt.Fprintln(streams.Stderr, hint)
			failJSON(c, fs, rest, true, inputs, out, err)
			if IsUsage(err) {
				return ExitUsage
			}
			return ExitFailed
		}
		failJSON(c, fs, rest, true, inputs, out, err)
		if IsUsage(err) {
			shortUsage(c, fs, rest, true, err, streams.Stderr)
			return ExitUsage
		}
		return ExitFailed
	}
	return ExitOK
}

// splitFlagWords splits each argument that starts with one of fs's flags and a space, such as "-size 640x480 -msaa 4", into its words, as most shells do with an unquoted variable but zsh does not. No flag's name has a space in it, so the argument could only fail.
func splitFlagWords(fs *flag.FlagSet, args []string) []string {
	out := make([]string, 0, len(args))
	for i, arg := range args {
		if arg == "--" {
			return append(out, args[i:]...)
		}
		words := strings.Fields(arg)
		if len(words) > 1 && strings.HasPrefix(arg, "-") && fs.Lookup(strings.TrimPrefix(strings.TrimPrefix(words[0], "-"), "-")) != nil {
			out = append(out, words...)
			continue
		}
		out = append(out, arg)
	}
	return out
}

// inputFiles lists what a failed command may have read: its positional arguments and the values of the flags that were set, except outputs (-o, flags whose name ends in out or output and those that write a file), each comma-separated part of a value too. They are only candidates; lfsguard.Find stats each and reads none larger than a pointer.
func inputFiles(fs *flag.FlagSet, positional []string) []string {
	out := slices.Clone(positional)
	fs.Visit(func(f *flag.Flag) {
		name := strings.ToLower(f.Name)
		if name == "o" || strings.HasSuffix(name, "out") || strings.HasSuffix(name, "output") || WritesFile(f) {
			return
		}
		v := f.Value.String()
		out = append(out, v)
		if strings.Contains(v, ",") {
			out = append(out, strings.Split(v, ",")...)
		}
	})
	return out
}

// Run runs the command of cmds that args[0] names with the rest of args, as kiln does, a generator of cmds as kiln gen <family> <kind> runs it, and "help <name>" as kiln help does; the generator packages' tests run their commands through it.
func Run(cmds []*Command, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: kiln <command> [flags] [arguments]")
		return ExitUsage
	}
	if args[0] == "help" && len(args) > 1 {
		if c, rest := lookupRun(cmds, args[1:]); c != nil {
			fs := NewFlagSet(c, stdout)
			c.Define(&IO{Stdin: stdin, Stdout: stdout, Stderr: stderr, Generator: c.Generator}, fs)
			rest, full := FullArgument(rest)
			if WriteHelp(stdout, c, fs, full, rest) {
				return ExitOK
			}
		}
	}
	c, rest := lookupRun(cmds, args)
	if c == nil {
		name := args[0]
		if name == GenCommand {
			name = strings.Join(args[:min(len(args), 3)], " ")
		}
		fmt.Fprintf(stderr, "kiln: unknown command %q\nRun 'kiln help' for the commands.\n", name)
		return ExitUsage
	}
	return Exec(c, rest, IO{Stdin: stdin, Stdout: stdout, Stderr: stderr})
}

// lookupRun returns the command of cmds that args start with and the arguments after its name: args[0] names a command, or args is gen <family> <kind> naming the generator <family><kind>, or <kind> for one not named after its family.
func lookupRun(cmds []*Command, args []string) (*Command, []string) {
	if args[0] == GenCommand && len(args) >= 3 {
		for _, name := range []string{args[1] + args[2], args[2]} {
			if c := lookup(cmds, name); c != nil {
				return AsGenerator(c, args[1], args[2]), args[3:]
			}
		}
		return nil, nil
	}
	return lookup(cmds, args[0]), args[1:]
}

func lookup(cmds []*Command, name string) *Command {
	for _, c := range cmds {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// flagNameChars are the characters of a flag's name.
const flagNameChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-"

// shortUsage follows a usage error on stderr: the usage line, the description of the flag the error names, if any, and where the full flag list is. With -json the error is already in the JSON document, so it writes nothing.
func shortUsage(c *Command, fs *flag.FlagSet, rest []string, parsed bool, err error, w io.Writer) {
	if jsonRequested(fs, rest, parsed) {
		return
	}
	fmt.Fprintf(w, "usage: %s\n", shortLists(UsageLine(c, fs), 6, 3, false))
	named := flagNamed(err.Error())
	if r, ok := errors.AsType[*RenamedFlagError](err); ok {
		named = r.New
	}
	if f := fs.Lookup(named); f != nil {
		name, usage := flag.UnquoteUsage(f)
		fmt.Fprintf(w, "  -%s %s\n    \t%s\n", f.Name, name, errorUsage(c, f.Name, usage))
	}
	if c.Generator != "" {
		fmt.Fprintf(w, "Run 'kiln %s -h' for its flags.\n", c.Name)
		return
	}
	fmt.Fprintf(w, "Run 'kiln help %s' for its flags.\n", c.Name)
}

// errorUsage is what an error tells of the flag it is about: all of a usage of a line or two, else what the guide says or the first clause, which kiln help completes.
func errorUsage(c *Command, name, usage string) string {
	if len(usage) <= 240 {
		return strings.ReplaceAll(usage, "\n", " ")
	}
	if text := c.Guide.common(name); text != "" {
		return text
	}
	return ShortUsage(usage)
}

// flagNamed returns the name of the flag an error message is about, such as size in the flag package's `invalid value "big" for flag -size: ...` or a command's `-size "big" ...`, or "" when it names none.
func flagNamed(msg string) string {
	if after, ok := strings.CutPrefix(msg, "-"); ok {
		return after[:len(after)-len(strings.TrimLeft(after, flagNameChars))]
	}
	for _, marker := range []string{" for flag -", " for -", "flag needs an argument: -"} {
		if _, after, ok := strings.Cut(msg, marker); ok {
			name, _, _ := strings.Cut(after, ":")
			return name
		}
	}
	return ""
}

// failJSON keeps the -json promise that stdout carries exactly one JSON document, also on failure: when the command has a -json flag that was asked for and the command wrote nothing to stdout, it writes a document with ok false, the error and the diagnostics of a diag.FailedError. inputs are the files the command may have read.
func failJSON(c *Command, fs *flag.FlagSet, rest []string, parsed bool, inputs []string, out *countingWriter, err error) {
	if out.n > 0 || !jsonRequested(fs, rest, parsed) {
		return
	}
	msg := err.Error()
	if errors.Is(err, ErrReported) {
		msg = ErrSeeStderr
	}
	r := Result{Version: JSONVersion, Command: c.Name, OK: false, Error: msg, Diagnostics: []diag.Diagnostic{}}
	if failed, ok := errors.AsType[*diag.FailedError](err); ok {
		r.Diagnostics = nameInputs(failed.Diagnostics, inputs)
	}
	if c.Generator != "" {
		r.Command, r.Generator = GenCommand, c.Generator
	}
	writeFailure(out, r, err)
}

// nameInputs returns ds with every file that is the bare name of one of inputs, as a loader reading from the input's folder reports it, as the path the caller gave.
func nameInputs(ds []diag.Diagnostic, inputs []string) []diag.Diagnostic {
	named := slices.Clone(ds)
	for i := range named {
		for _, in := range inputs {
			if named[i].File != "" && named[i].File == filepath.Base(in) {
				named[i].File = in
				break
			}
		}
	}
	return named
}

// writeFailure writes r, the document of a run that failed with err, to w, with what to run instead when err knows it.
func writeFailure(w io.Writer, r Result, err error) {
	if u, ok := errors.AsType[*UnknownNameError](err); ok {
		_ = WriteJSON(w, unknownNameResult{Result: r, Replacement: u.Replacement, Suggestions: u.Suggestions})
		return
	}
	_ = WriteJSON(w, r)
}

// FailUnknown reports that args, the arguments after kiln, name no command or generator, as Exec reports a usage error: the error on stderr and, with -json among args, the failure document. It returns the exit code.
func FailUnknown(args []string, err error, streams IO) int {
	prefix := "kiln"
	if args[0] == GenCommand {
		prefix += " " + GenCommand
	}
	fmt.Fprintf(streams.Stderr, "%s: %v\n", prefix, err)
	if jsonArgument(args) {
		writeFailure(streams.Stdout, Result{Version: JSONVersion, Command: args[0], Error: err.Error(), Diagnostics: []diag.Diagnostic{}}, err)
	}
	return ExitUsage
}

// jsonRequested reports whether -json is on: from the parsed flag when parsing succeeded, otherwise by looking for it in the raw arguments, since a failed parse leaves later flags unset.
func jsonRequested(fs *flag.FlagSet, rest []string, parsed bool) bool {
	f := fs.Lookup("json")
	if f == nil {
		return false
	}
	if parsed {
		on, _ := strconv.ParseBool(f.Value.String())
		return on
	}
	return jsonArgument(rest)
}

// jsonArgument reports whether the raw arguments args turn -json on.
func jsonArgument(args []string) bool {
	on := false
	for _, arg := range args {
		if arg == "--" {
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if !strings.HasPrefix(arg, "-") || name != "json" {
			continue
		}
		if !hasValue {
			on = true
			continue
		}
		if v, err := strconv.ParseBool(value); err == nil {
			on = v
		}
	}
	return on
}

// ParseInterspersed parses args with fs, allowing flags after positional arguments (kiln check scene.yaml -json), and returns the positional arguments in order. A "--" ends the flags: everything after it is positional.
func ParseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	args = wholeRate(fs, args)
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, wholeNumber(fs, renamedFlag(fs, err))
		}
		consumed := len(args) - fs.NArg()
		rest := fs.Args()
		if consumed > 0 && args[consumed-1] == "--" {
			// The flag package stops at "--" and drops it; a flag whose value is "--" would also end here, which kiln's flags never need.
			return append(positional, rest...), nil
		}
		if len(rest) == 0 {
			return positional, nil
		}
		positional = append(positional, rest[0])
		if len(positional) == 1 {
			// Before the flags after it, which went with the operation, fail as unknown.
			if err := removedOperation(fs, rest[0]); err != nil {
				return nil, err
			}
		}
		args = rest[1:]
	}
}

// RenamedFlags maps each flag name kiln gave up before its first release to the name that replaced it. A command that defines the new name answers the old one with a pointer to it rather than only an unknown-flag error; one that still defines the old name, such as the -columns of a building generator, keeps it.
var RenamedFlags = map[string]string{
	"color-1":           "color1",
	"color-2":           "color2",
	"color-a":           "color1",
	"color-b":           "color2",
	"columns":           "cols",
	"export":            "engine",
	"freq":              "frequency",
	"glow":              "lit",
	"max-triangles":     "max-tris",
	"out":               "o",
	"pot":               "pow2",
	"preserve-borders":  "pin-boundaries",
	"preset":            "style",
	"recompute-normals": "recalc-normals",
	"res":               "resolution",
	"segs":              "segments",
	"strip-uv2":         "strip-uv1",
	"subdivisions":      "subdiv",
	"texture-size":      "tex-size",
	"tol":               "tolerance",
	"uv-channel":        "channel",
	"weld-eps":          "weld-tol",
}

// CommandRenamedFlags maps a command to the flags it alone renamed, from old name to new, when other commands still take the old name in another sense, such as softbody's -drop, now -drop-height, next to parts filter's -drop. The command answers the old name as RenamedFlags does.
var CommandRenamedFlags = map[string]map[string]string{
	"animbreakdown":          {"time": "t"},
	"animclamp":              {"mask": "joints"},
	"animfilter":             {"include": "joints", "exclude": "joints-exclude", "include-descendants": "joints-descendants", "exclude-descendants": "joints-exclude-descendants", "paths": "channels"},
	"animmerge":              {"keep-base-clips": "append"},
	"animmirror":             {"keep-original": "append"},
	"animpose":               {"time": "t"},
	"animpropagate":          {"time": "t"},
	"animscale":              {"node": "joints"},
	"animshift":              {"mask": "joints"},
	"animsnap":               {"dedup": "merge-keys"},
	"animsplit":              {"keep-source": "append"},
	"animstagger":            {"mask": "joints"},
	"animtraj":               {"nodes": "joints"},
	"bbone":                  {"bones": "joints"},
	"bevel":                  {"solidify": "thickness", "fill-rim": "rim"},
	"boids":                  {"report": "report-out"},
	"buildmod":               {"anim": "bake-morphs"},
	"colorcycle":             {"format": "atlas-format"},
	"corrective":             {"time": "t", "pin-boundary": "pin-boundaries"},
	"cursor":                 {"bg": "bg-color"},
	"decalstamp":             {"origin": "pos", "roll": "rot", "backface-cutoff": "max-angle", "decal": "texture"},
	"dilate":                 {"bg": "bg-color"},
	"dqs":                    {"time": "t"},
	"driver":                 {"export": "store", "export-json": "store-json"},
	"fcurve":                 {"node": "joints", "path": "channels"},
	"flashcheck":             {"bg": "bg-color"},
	"gen kit dungeon":        {"scene-out": "scene"},
	"gen tex causticloop":    {"out-dir": "o"},
	"gen tex decalgen":       {"out-dir": "o"},
	"gen tex sky":            {"format": "layout", "out-dir": "o"},
	"gen tex trimpack":       {"out-dir": "o"},
	"gen tex carpet":         {"preset": "finish"},
	"gen tex caustic":        {"bg": "bg-color"},
	"gen tex circuitry":      {"preset": "board"},
	"gen tex concrete":       {"preset": "finish"},
	"gen tex dots":           {"bg": "bg-color"},
	"gen tex fabric":         {"preset": "finish"},
	"gen tex fire":           {"mode": "style"},
	"gen tex flow":           {"flip-y": "directx"},
	"gen tex fur":            {"preset": "finish"},
	"gen tex gem":            {"preset": "finish"},
	"gen tex gold":           {"preset": "finish"},
	"gen tex grass":          {"preset": "finish"},
	"gen tex grid":           {"bg": "bg-color"},
	"gen tex ice":            {"mode": "style"},
	"gen tex knurl":          {"preset": "finish"},
	"gen tex lava":           {"mode": "style"},
	"gen tex leather":        {"mode": "style", "preset": "finish"},
	"gen tex marble":         {"preset": "finish"},
	"gen tex mud":            {"preset": "finish"},
	"gen tex paper":          {"preset": "finish"},
	"gen tex plaster":        {"preset": "finish"},
	"gen tex roof":           {"preset": "finish"},
	"gen tex rune":           {"bg": "bg-color"},
	"gen tex sand":           {"preset": "finish"},
	"gen tex skin":           {"preset": "finish"},
	"gen tex slime":          {"preset": "finish"},
	"gen tex snow":           {"preset": "finish"},
	"gen tex stone":          {"preset": "finish"},
	"gen tex water":          {"flip-y": "directx", "preset": "wave-normal"},
	"gen tex wood":           {"preset": "finish"},
	"glbtex":                 {"dir": "tex-dir"},
	"helperbone":             {"bones": "joints"},
	"mask":                   {"group": "vgroup", "bones": "joints"},
	"mesh":                   {"report": "report-out"},
	"meshclean":              {"uv-eps": "uv-tol", "weld": "weld-tol"},
	"meshdeform":             {"anim": "bake-morphs"},
	"meshflatten":            {"strength": "mix"},
	"meshshadow":             {"weld": "weld-tol"},
	"navmesh":                {"glb": "debug-mesh", "glb-lift": "debug-lift", "glb-color": "debug-color", "glb-material": "debug-material"},
	"pivot":                  {"z-up-to-y-up": "axis-convert"},
	"portrait":               {"bg": "bg-color"},
	"pose":                   {"time": "t"},
	"prompts":                {"bg": "bg-color"},
	"retargetmap":            {"map": "pair-map", "bonemap": "map-out"},
	"facescore":              {"dir": "renders-dir"},
	"settle":                 {"restitution": "bounciness"},
	"gen tex shader":         {"out-dir": "o", "preset": "finish"},
	"shape":                  {"time": "t"},
	"smear":                  {"bones": "joints"},
	"softbody":               {"drop": "drop-height", "impulse": "velocity"},
	"spawns":                 {"report": "report-out"},
	"spring":                 {"bones": "joints"},
	"spriteframes":           {"format": "atlas-format"},
	"spriteshape":            {"background": "bg-color"},
	"texao":                  {"gamma": "exponent", "tile": "wrap"},
	"texatlas":               {"format": "atlas-format"},
	"texblend":               {"factor": "mix"},
	"texblur":                {"tile": "wrap"},
	"texchannel":             {"invert": "invert-channels", "flip-normal-y": "flip-y"},
	"texcolorize":            {"sat-scale": "saturation"},
	"texcrop":                {"bg": "bg-color"},
	"texcurvature":           {"tile": "wrap"},
	"texdelight":             {"tile": "wrap"},
	"texedge":                {"bg": "bg-color"},
	"texemboss":              {"tile": "wrap", "angle": "light-angle", "elevation": "light-elevation"},
	"texheight2normal":       {"flip-y": "directx"},
	"texheightbake":          {"tile": "wrap"},
	"texlut":                 {"layout": "format", "strength": "mix"},
	"texmetallic":            {"tile": "wrap"},
	"texnormal2ao":           {"flip-y": "directx"},
	"texnormal2height":       {"flip-y": "directx"},
	"texnormalblend":         {"flip-base-y": "base-directx", "flip-detail-y": "detail-directx", "flip-out-y": "directx"},
	"texoutline":             {"alpha-cutoff": "alpha-threshold"},
	"texpaletteswap":         {"strength": "mix"},
	"texroughness":           {"gamma": "exponent", "tile": "wrap"},
	"texsdf":                 {"tile": "wrap"},
	"texsheet":               {"bg": "bg-color"},
	"texspritelight":         {"flip-y": "directx"},
	"texspritetint":          {"strength": "mix"},
	"texsrgb":                {"gamma": "exponent"},
	"texstamp":               {"tile": "wrap"},
	"texstats":               {"require-pot": "require-pow2"},
	"texthreshold":           {"bg": "bg-color"},
	"texunpack":              {"invert": "invert-channels"},
	"texweather":             {"tile": "wrap"},
	"touchkit":               {"bg": "bg-color", "preset": "layout"},
	"views":                  {"dir": "tiles-dir"},
	"vweight":                {"group-b": "vgroup-b", "group": "vgroup"},
	"warp":                   {"group": "vgroup"},
	"weld":                   {"normal-deg": "normal-angle", "dist": "weld-tol"},
	"gen mesh arch":          {"color": "body-color"},
	"gen mesh ballista":      {"elevation": "elev"},
	"gen mesh billboard":     {"color": "base-color"},
	"gen mesh cannon":        {"elevation": "elev"},
	"gen mesh canoe":         {"depth": "hull-depth"},
	"gen mesh cranetruck":    {"slew": "yaw"},
	"gen mesh crate":         {"color": "body-color"},
	"gen mesh door":          {"color": "leaf-color"},
	"gen mesh dronepad":      {"lights": "lit"},
	"gen mesh fence":         {"color": "panel-color"},
	"gen mesh grid":          {"color": "base-color"},
	"gen mesh ioncannon":     {"elevation": "elev", "azimuth": "yaw"},
	"gen mesh kayak":         {"depth": "hull-depth"},
	"gen mesh lasercannon":   {"pitch": "elev"},
	"gen mesh lift":          {"elevation": "lift"},
	"gen mesh mininglaser":   {"elevation": "elev"},
	"gen mesh missiletruck":  {"slew": "yaw"},
	"gen mesh pergola":       {"lights": "lit"},
	"gen mesh pillar":        {"color": "shaft-color"},
	"gen mesh radar":         {"elevation": "elev"},
	"gen mesh radarvan":      {"azimuth": "yaw"},
	"gen mesh railgun":       {"elevation": "elev"},
	"gen mesh rock":          {"color": "base-color", "detail": "subdiv", "preset": "type", "roughness": "roughness-geo", "style": "type"},
	"gen mesh roof":          {"color": "base-color"},
	"gen mesh satellitedish": {"elevation": "elev", "azimuth": "yaw"},
	"gen mesh sign":          {"style": "type"},
	"gen mesh train":         {"style": "type"},
	"gen mesh tree":          {"species": "style"},
	"gen mesh stairs":        {"color": "base-color", "style": "finish", "layout": "type", "depth": "step-depth", "solid": "support", "spiral-deg": "turns"},
	"gen mesh mech":          {"style": "type"},
	"gen tex flipbook":       {"cols": "grid", "rows": "grid"},
	"gen mesh pier":          {"lights": "lit"},
	"gen mesh submarine":     {"lights": "lit"},
	"gen mesh submarinedock": {"lights": "lit"},
	"gen mesh telescope":     {"elevation": "elev"},
	"gen mesh turret":        {"pitch": "elev", "style": "type"},
	"gen kit forum":          {"style": "finish"},
	"gen kit police":         {"kind": "type"},
	"gen kit skatepark":      {"kind": "type"},
	"gen kit viking":         {"kind": "type"},
	"gen kit worksite":       {"kind": "type"},
	"gen mesh controlpanel":  {"open": "open-angle"},
	"gen mesh stasis":        {"lid-open": "open"},
	"gen mesh supplydrop":    {"lid-open": "open"},
	"gen mesh seedcabinet":   {"open": "open-drawers"},
	"gen mesh serverrack":    {"door-open": "door-open-angle"},
	"gen mesh checkpoint":    {"preset": "finish"},
	"gen kit airport":        {"style": "finish"},
	"gen kit alchemist":      {"style": "finish"},
	"gen kit apiary":         {"style": "finish"},
	"gen kit aquarium":       {"style": "finish"},
	"gen kit armory":         {"style": "finish"},
	"gen kit auction":        {"style": "finish"},
	"gen kit bakery":         {"style": "finish"},
	"gen kit bank":           {"style": "finish"},
	"gen kit barbershop":     {"style": "finish"},
	"gen kit bathhouse":      {"style": "finish"},
	"gen kit bazaar":         {"style": "finish"},
	"gen kit boathouse":      {"style": "finish"},
	"gen kit bookstore":      {"style": "finish"},
	"gen kit botanical":      {"style": "finish"},
	"gen kit bowling":        {"style": "finish"},
	"gen kit boxing":         {"style": "finish"},
	"gen kit brewery":        {"style": "finish"},
	"gen kit broadcast":      {"style": "finish"},
	"gen kit bunker":         {"style": "finish"},
	"gen kit butcher":        {"style": "finish"},
	"gen kit canyon":         {"style": "finish"},
	"gen kit carnival":       {"style": "finish"},
	"gen kit carpenter":      {"style": "finish"},
	"gen kit casino":         {"style": "finish"},
	"gen kit castle":         {"style": "finish"},
	"gen kit catacomb":       {"style": "finish"},
	"gen kit chalet":         {"style": "finish"},
	"gen kit circus":         {"style": "finish"},
	"gen kit clinic":         {"style": "finish"},
	"gen kit clocktower":     {"style": "finish"},
	"gen kit courtroom":      {"style": "finish"},
	"gen kit datacenter":     {"style": "finish"},
	"gen kit dentist":        {"style": "finish"},
	"gen kit diner":          {"style": "finish"},
	"gen kit distillery":     {"style": "finish"},
	"gen kit dyehouse":       {"style": "finish"},
	"gen kit excavation":     {"style": "finish"},
	"gen kit factory":        {"style": "finish"},
	"gen kit farm":           {"style": "finish"},
	"gen kit firestation":    {"style": "finish"},
	"gen kit floristry":      {"style": "finish"},
	"gen kit forge":          {"style": "finish"},
	"gen kit foundry":        {"style": "finish"},
	"gen kit gasstation":     {"style": "finish"},
	"gen kit glassworks":     {"style": "finish"},
	"gen kit greenhouse":     {"style": "finish"},
	"gen kit gym":            {"style": "finish"},
	"gen kit hangar":         {"style": "finish"},
	"gen kit helipad":        {"style": "finish"},
	"gen kit izakaya":        {"style": "finish"},
	"gen kit jazzclub":       {"style": "finish"},
	"gen kit jungle":         {"style": "finish"},
	"gen kit laundromat":     {"style": "finish"},
	"gen kit library":        {"style": "finish"},
	"gen kit lighthouse":     {"style": "finish"},
	"gen kit magicshop":      {"style": "finish"},
	"gen kit mall":           {"style": "finish"},
	"gen kit marina":         {"style": "finish"},
	"gen kit monastery":      {"style": "finish"},
	"gen kit museum":         {"style": "finish"},
	"gen kit newsroom":       {"style": "finish"},
	"gen kit newsstand":      {"style": "finish"},
	"gen kit observatory":    {"style": "finish"},
	"gen kit office":         {"style": "finish"},
	"gen kit oilrig":         {"style": "finish"},
	"gen kit orchard":        {"style": "finish"},
	"gen kit outpost":        {"style": "finish"},
	"gen kit pagoda":         {"style": "finish"},
	"gen kit patisserie":     {"style": "finish"},
	"gen kit pharmacy":       {"style": "finish"},
	"gen kit planetarium":    {"style": "finish"},
	"gen kit postoffice":     {"style": "finish"},
	"gen kit pottery":        {"style": "finish"},
	"gen kit powerplant":     {"style": "finish"},
	"gen kit printshop":      {"style": "finish"},
	"gen kit prison":         {"style": "finish"},
	"gen kit pyramid":        {"style": "finish"},
	"gen kit quarry":         {"style": "finish"},
	"gen kit ranger":         {"style": "finish"},
	"gen kit recordshop":     {"style": "finish"},
	"gen kit sawmill":        {"style": "finish"},
	"gen kit school":         {"style": "finish"},
	"gen kit sewer":          {"style": "finish"},
	"gen kit shipyard":       {"style": "finish"},
	"gen kit shogun":         {"style": "finish"},
	"gen kit ski":            {"style": "finish"},
	"gen kit solarfarm":      {"style": "finish"},
	"gen kit spaceport":      {"style": "finish"},
	"gen kit stable":         {"style": "finish"},
	"gen kit submarine":      {"style": "finish"},
	"gen kit subway":         {"style": "finish"},
	"gen kit tailor":         {"style": "finish"},
	"gen kit tannery":        {"style": "finish"},
	"gen kit tavern":         {"style": "finish"},
	"gen kit temple":         {"style": "finish"},
	"gen kit theater":        {"style": "finish"},
	"gen kit tollbooth":      {"style": "finish"},
	"gen kit toyshop":        {"style": "finish"},
	"gen kit trainstation":   {"style": "finish"},
	"gen kit vetclinic":      {"style": "finish"},
	"gen kit watchmaker":     {"style": "finish"},
	"gen kit windfarm":       {"style": "finish"},
	"gen kit windmill":       {"style": "finish"},
	"gen kit winery":         {"style": "finish"},
}

// RenamedFlagNotes adds to the hint of a CommandRenamedFlags rename, keyed "<command> -<old name>", what changed besides the name, such as a -mask of substrings that became -joints, which takes globs.
var RenamedFlagNotes = map[string]string{
	"animclamp -mask":             jointsSubstringNote,
	"animscale -node":             jointsSubstringNote,
	"animshift -mask":             jointsSubstringNote,
	"animstagger -mask":           jointsSubstringNote,
	"pivot -z-up-to-y-up":         "write -axis-convert z-up-to-y-up",
	"gen mesh stairs -layout":     "l-turn and u-turn are l-shaped and u-shaped with -turn left, and a spiral takes its width W as -radius 1.18*W",
	"gen mesh rock -style":        "boulder, cliff and crystal are the fractured rocks, and the plain ones are smooth-boulder, layered-cliff and crystal-cluster",
	"gen mesh sign -style":        "roadsign, tavern and noticeboard are blank-road-sign, blank-tavern-sign and blank-notice-board",
	"gen mesh train -style":       "boxcar is steel-boxcar and tram is streetcar",
	"gen mesh tree -species":      "add -build solid for the solid pine, oak and birch, whose names the leaf-card trees have",
	"gen mesh stairs -solid":      "write -support solid, or -support none for the floating treads of -solid=false",
	"gen mesh stairs -spiral-deg": "it counts full turns, so 360 degrees are -turns 1, and -turn left goes the other way",
	"gen mesh mech -style":        "loader is industrial and spider is spider-walker",
	"gen tex flipbook -cols":      "write the columns and rows as -grid CxR",
	"gen tex flipbook -rows":      "write the columns and rows as -grid CxR",
	"corrective -time":            frameNote,
	"dqs -time":                   frameNote,
	"pose -time":                  frameNote,
	"texemboss -angle":            "it counts clockwise from the top as texbevel's -light-angle does, so the old -angle A is -light-angle 90-A and the old default 135, top-left, is 315",
}

const (
	jointsSubstringNote = "it takes comma-separated case-insensitive globs, so write *arm* to match names containing arm"
	texsheetUnpackNote  = "it was for -mode unpack, which is kiln texslice now"
	layerDeltaNote      = "run kiln clip layer <model.glb> -clip <base> -overlay <delta> -mode add -add-ref delta -weight <w> -name <base>_plus_<delta> -hold -overlay-events=false -springs off -o <out.glb>"
	frameNote           = "-frame now counts from 1, as on render, so the old -frame N is -frame N+1"
)

// RemovedOperation is what took over an operation a command lost.
type RemovedOperation struct {
	// Into is the command to run instead.
	Into string
	// How says how to get what the operation did from Into: a clause that follows "kiln <command> <operation> was merged into kiln <Into>: ".
	How string
}

// RemovedOperations maps a command to the operations, its first argument, that were merged into another command. The command answers one of them, whatever flags follow it, with what to run instead.
var RemovedOperations = map[string]map[string]RemovedOperation{
	"clip": {
		"mirror": {"animmirror", "run kiln animmirror <model.glb> -clip <clip> -name <new clip> -append -replace -from-rest -o <out.glb>, with -map as before; without -from-rest it keeps the clip's own keys, and -append=false mirrors the clip itself. kiln clip springs -clip <new clip> bakes a rig's springs into the result and kiln clip face -clip <new clip> -expressions <file> face tracks"},
		"loop":   {"animloop", "run kiln animloop <model.glb> -clip <clip> -mode stride -o <out.glb>, with -blend-sec for -blend and -anchor and -map as before; it closes the clip in place, so run kiln animcopy -clone <clip>=<new clip> first to keep the original, and kiln clip springs -clip <clip> -spring-loop yes to bake a rig's springs or kiln clip face -clip <clip> -expressions <file> to bake face tracks"},
		"join":   {"animconcat", "run kiln animconcat <model.glb> -clips <clip>,<next clip> -anchor hips -name <new clip> -replace -o <out.glb>, with -blend-sec for -blend and -anchor, -match and -map as before; kiln clip springs -clip <new clip> bakes a rig's springs into the result and kiln clip face -clip <new clip> -expressions <file> face tracks"},
		"curve":  {"fcurve", "run kiln fcurve <model.glb> -clip <clip> -mod <modifier> -o <out.glb>, with -mod stepped:step=N for -step, noise:strength=A,scale=S,depth=2 for -noise and -noise-freq, where A is 0.035 for each degree and S is -fps over the frequency, smooth:iterations=N,window=W for -smooth, limits:minx=,maxx=,... for -limit-rot, cycles:after=repeat, offset or mirror and -end <seconds> for -cycles and -cycle-count and envelope:keys=frame:weight/... for -envelope, and -mask as before; kiln animcompress -rot-tol and -pos-tol drop keys as -simplify did and kiln animquatfix unwraps flips as -fix-flips did. It edits the clip in place, so run kiln animcopy -clone <clip>=<new clip> first to keep the original"},
	},
	"matops": {
		"list": {"matswap", "run kiln matswap <model> -list, which adds each slot's triangles, parts and textures, the draw calls and the warnings under audit in the -json report"},
		"edit": {"matswap", "run kiln matswap <model> -o <out.glb>, which requires -o; -match is -slot, which ignores case and takes a name, a glob or an index, -alpha is -alpha-mode, as matswap's -alpha is the opacity, -emissive-intensity is -emissive-strength, which multiplies the emissive colour, where the old flag without -emissive made its brightest channel that value, and lights a slot without an emissive colour only with -emissive, and -color, -roughness, -metallic, -emissive, -double-sided, -rename, -basecolor-tex, -normal-tex and -orm-tex keep their names"},
	},
	"parts": {
		"merge": {"merge", "run kiln merge <a.glb> <b.glb> ... -keep-parts -o <out.glb>, which requires -o; -join-same-material is -merge-by-material"},
	},
}

// removedOperation returns the usage error for op, the first argument of fs's command, when RemovedOperations has it, after writing it to fs's output as the flag package does its own errors.
func removedOperation(fs *flag.FlagSet, op string) error {
	cmd := strings.TrimPrefix(fs.Name(), "kiln ")
	r, ok := RemovedOperations[cmd][strings.ToLower(op)]
	if !ok {
		return nil
	}
	err := Usagef("kiln %s %s was merged into kiln %s: %s", cmd, strings.ToLower(op), r.Into, r.How)
	fmt.Fprintln(fs.Output(), err)
	return err
}

// RemovedFlags maps a command to the flags it dropped or gave up to another command, each with why or what to run instead: a clause that follows "-<old name> was removed: ".
var RemovedFlags = map[string]map[string]string{
	"animadd": {
		"mode":        "animadd only extracts a delta, so drop -mode extract; for -mode apply " + layerDeltaNote,
		"add-clip":    layerDeltaNote,
		"weight":      layerDeltaNote,
		"joints":      layerDeltaNote + ", with the globs as -mask and -mask-children=false",
		"mask-prefix": layerDeltaNote + ", with each prefix as a glob, Spine* for Spine, in -mask and -mask-children=false",
	},
	"animspeed": {"reverse": "run kiln animreverse <model.glb> -clip <clip> -o <out.glb>, before or after kiln animspeed"},
	"clip":      {"speed": "only clip retime took it, which was merged into kiln animspeed: run kiln animspeed <model.glb> -clip <clip> -speed <factor> -name <name> -append -replace -o <out.glb>"},
	"morph": {
		"list":  "run kiln shape list <model>, which prints the same counts, deltas and ratios and each target's default weight",
		"audit": "run kiln shape check <model>, which adds the same audit to the check against a shape set, or kiln shape check -set none for the audit alone",
	},
	"parts": {
		"by":           "parts split is now kiln split, where -by part and material keep their names and -by island is -by loose",
		"out-dir":      "parts split is now kiln split, which takes it",
		"center-pivot": "parts split is now kiln split, where it is -recenter",
	},
	"pivot": {
		"apply-transforms": "it did nothing, since pivot always bakes node transforms into the vertices, except in a skinned or animated model written as .glb, .fbx, .dae, .usda, .usdc or .usdz, which keeps its nodes, bones and clips",
	},
	"rigcheck": {
		"fix": "rigcheck only checks; run kiln meshskinfix <model> -o <out.glb>, adding -prune 0 -sort=false to repair no more than rigcheck did",
		"o":   "it was the output of -fix, and rigcheck only checks; run kiln meshskinfix <model> -o <out.glb>",
	},
	"texcolorize": {
		"shadow":    "-mode duotone and tritone are kiln texgradientmap -stops now, where it is the first color: '#shadow,#highlight' or '#shadow,#midtone,#highlight'",
		"midtone":   "-mode tritone is kiln texgradientmap -stops now, where it is the second of three colors: '#shadow,#midtone,#highlight'",
		"highlight": "-mode duotone and tritone are kiln texgradientmap -stops now, where it is the last color: '#shadow,#highlight' or '#shadow,#midtone,#highlight'",
	},
	"texmask": {
		"softness": "it was for -mode threshold, which is kiln texthreshold now, where it counts the whole width of the fade, twice as much",
		"spread":   "it was for -mode sdf, which is kiln texsdf now",
	},
	"texpack": {
		"flip-y":          "run kiln texnormalfix <normal.png> -flip-y -o <out.png>, which also renormalizes, or kiln texchannel <normal.png> -flip-y -o <out.png> for the inverted green channel alone",
		"normal-strength": "run kiln texnormalfix <normal.png> -strength <factor> -o <out.png>, with -keep-alpha to keep an alpha channel",
		"renormalize":     "run kiln texnormalfix <normal.png> -o <out.png>, which renormalizes by default, with -keep-alpha to keep an alpha channel",
	},
	"texsheet": {
		"max-frames": texsheetUnpackNote,
		"mode":       "texsheet only packs, so drop -mode pack; for -mode unpack run kiln texslice -in SHEET -out-dir DIR -cols N -rows N, with -spacing for -padding",
		"out-dir":    texsheetUnpackNote,
		"rows":       texsheetUnpackNote,
	},
}

// RenamedFlagError is an unknown flag the command takes under another name or dropped: one of CommandRenamedFlags or RenamedFlags on a command that defines its new name, one of RemovedFlags, -width or -height on a command whose -size takes WxH (sizeFlagFor), or a name close to the command's own flags (nearFlags).
type RenamedFlagError struct {
	// New is empty for a flag of RemovedFlags.
	Old, New string
	// Hint replaces "-Old is now -New" when the flag was removed or the old name was never kiln's, such as -width for -size WxH.
	Hint string
}

func (e *RenamedFlagError) Error() string {
	return "flag provided but not defined: -" + e.Old + "; " + e.hint()
}

func (e *RenamedFlagError) hint() string {
	if e.Hint != "" {
		return e.Hint
	}
	return "-" + e.Old + " is now -" + e.New
}

// renamedFlag returns err, the flag package's parse error, as a RenamedFlagError when it is about an unknown flag of fs's command in CommandRenamedFlags, or of RenamedFlags, whose new name fs defines, or in RemovedFlags, or close to flags fs defines, after adding the hint to the error the flag package wrote to fs's output.
func renamedFlag(fs *flag.FlagSet, err error) error {
	old, ok := strings.CutPrefix(err.Error(), "flag provided but not defined: -")
	if !ok {
		return err
	}
	var e *RenamedFlagError
	cmd := strings.TrimPrefix(fs.Name(), "kiln ")
	name, renamed := CommandRenamedFlags[cmd][old]
	if !renamed {
		name, renamed = RenamedFlags[old]
	}
	if renamed && fs.Lookup(name) != nil {
		e = &RenamedFlagError{Old: old, New: name}
		if note := RenamedFlagNotes[cmd+" -"+old]; note != "" {
			e.Hint = "-" + old + " is now -" + name + "; " + note
		}
	} else if why := RemovedFlags[cmd][old]; why != "" {
		e = &RenamedFlagError{Old: old, Hint: "-" + old + " was removed: " + why}
	} else if e = sizeFlagFor(fs, old); e == nil {
		if e = nearFlags(fs, old); e == nil {
			return err
		}
	}
	fmt.Fprintln(fs.Output(), e.hint())
	return e
}

// sizeFlagFor points -width and -height, the names other tools give an image's size, at -size on a command whose -size takes WxH, the pixels of the image it renders. It is nil for any other flag, and on a command whose -size is something else, such as a model's size in metres.
func sizeFlagFor(fs *flag.FlagSet, old string) *RenamedFlagError {
	if old != "width" && old != "height" {
		return nil
	}
	f := fs.Lookup("size")
	if f == nil {
		return nil
	}
	if name, _ := flag.UnquoteUsage(f); !strings.Contains(name, "WxH") {
		return nil
	}
	return &RenamedFlagError{Old: old, New: "size", Hint: "-" + old + ": this command takes -size WxH, such as -size 640x360"}
}

// maxNearFlags is the most flags nearFlags suggests.
const maxNearFlags = 3

// nearFlags suggests the flags of fs an unknown name may mean: the ones it is a small typo of, else the ones other tools call that (foreignFlagHint), else the ones that share a word with it. It is nil when there are none, or too many to tell.
func nearFlags(fs *flag.FlagSet, old string) *RenamedFlagError {
	near := typoFlags(fs, old)
	if len(near) == 0 {
		if e := foreignFlagHint(fs, old); e != nil {
			return e
		}
		if near = sharedWordFlags(fs, old); len(near) > 0 {
			// A shared word is a weaker sign, so the usage error does not describe the flag.
			return &RenamedFlagError{Old: old, Hint: "the flags named like it: " + strings.Join(near, ", ")}
		}
	}
	if len(near) == 0 || len(near) > maxNearFlags {
		return nil
	}
	e := &RenamedFlagError{Old: old, Hint: "did you mean " + strings.Join(near, " or ") + "?"}
	if len(near) == 1 {
		// The usage error describes the one flag it names.
		e.New = near[0][1:]
	}
	return e
}

// NewFlagSet returns the flag set for c, writing errors and usage to w: every command's usage is its full help, which -h shortens (WriteHelp).
func NewFlagSet(c *Command, w io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
	fs.SetOutput(w)
	fs.Usage = func() { writeFullHelp(w, c, fs) }
	return fs
}

// UsageLine returns how c is called, its usage line without the "usage: " in front; fs holds the command's flags.
func UsageLine(c *Command, fs *flag.FlagSet) string {
	line := "kiln " + c.Name
	if hasFlags(fs) {
		line += " [flags]"
	}
	if c.Args != "" {
		line += " " + c.Args
	}
	return line
}

// Finish ends a command that writes a document: it sets r.OK, then with -json writes doc, whose embedded result is r, to stdout, and without it writes the findings to stderr as diag.Write does; r.Error goes to stderr either way. It returns ErrReported when any diagnostic is an error or r.Error is set.
func (s *IO) Finish(asJSON bool, doc any, r *Result) error {
	s.stamp(r)
	if r.Diagnostics == nil {
		r.Diagnostics = []diag.Diagnostic{}
	}
	failed := diag.HasErrors(r.Diagnostics) || r.Error != ""
	r.OK = !failed
	if !failed {
		r.NotWritten = ""
	}
	if asJSON {
		if err := WriteJSON(s.Stdout, doc); err != nil {
			return err
		}
	} else {
		if r.NotWritten != "" {
			fmt.Fprintln(s.Stderr, notWrittenLine(s.name(r), r.NotWritten))
		}
		diag.Write(s.Stderr, r.Diagnostics, s.Full)
	}
	if r.Error != "" {
		fmt.Fprintf(s.Stderr, "kiln %s: %s\n", s.name(r), r.Error)
	}
	if failed {
		return ErrReported
	}
	return nil
}

// Fail ends a command that failed with err, whose document doc embeds the result r: it writes doc with the error as Finish does, with -json also the diagnostics of a diag.FailedError, or returns a usage error, which Exec reports and exits 2 on.
func (s *IO) Fail(asJSON bool, doc any, r *Result, err error) error {
	if IsUsage(err) {
		return err
	}
	r.Error = err.Error()
	if failed, ok := errors.AsType[*diag.FailedError](err); ok && asJSON && len(r.Diagnostics) == 0 {
		r.Diagnostics = failed.Diagnostics
	}
	return s.Finish(asJSON, doc, r)
}

// FinishReport ends a command whose findings are its output, such as inspect and check: with -json it writes doc, whose embedded result is r, as Finish does; without it, it writes summary (when set) and then the findings, as diag.Write does, to stdout. r.Error goes to stderr either way. It returns ErrReported when any diagnostic is an error or r.Error is set.
func (s *IO) FinishReport(asJSON bool, doc any, r *Result, summary func(w io.Writer)) error {
	if asJSON {
		return s.Finish(true, doc, r)
	}
	s.stamp(r)
	if r.Diagnostics == nil {
		r.Diagnostics = []diag.Diagnostic{}
	}
	failed := diag.HasErrors(r.Diagnostics) || r.Error != ""
	r.OK = !failed
	if summary != nil {
		summary(s.Stdout)
	}
	diag.Write(s.Stdout, r.Diagnostics, s.Full)
	if r.Error != "" {
		fmt.Fprintf(s.Stderr, "kiln %s: %s\n", s.name(r), r.Error)
	}
	if failed {
		return ErrReported
	}
	return nil
}

// stamp makes r the result of the generator s runs, if any: command gen, naming the generator.
func (s *IO) stamp(r *Result) {
	if s.Generator != "" {
		r.Command, r.Generator = GenCommand, s.Generator
	}
}

// name is how messages name the command whose result r is: kiln gen <family> <kind> for a generator, else r's command.
func (s *IO) name(r *Result) string {
	if family, kind, ok := strings.Cut(s.Generator, "/"); ok {
		return GenCommand + " " + family + " " + kind
	}
	return r.Command
}
