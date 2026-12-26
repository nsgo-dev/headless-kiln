package clipose

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var NamelintCommand = &cliassemble2.Command{
	Name:    "namelint",
	OutExts: []string{".glb", ""},
	Args:    "<model.glb | directory>...",
	Summary: "Lint the asset names in .glb files against a game engine's naming convention (Unreal's SM_, SK_, SKEL_, AS_, M_ and T_ prefixes with texture suffixes, Unity PascalCase, Godot snake_case, or NSGo Game's addressable node names), including texture suffixes against how the materials sample each texture, and with -fix write renamed copies; exit 1 on any error",
	Define:  defineNamelint,
}

type NamelintResult struct {
	clicore.JSONResult
	Engine string         `json:"engine"`
	Files  []namelintFile `json:"files"`
}

// namelintFile is one linted file; with -fix, its findings are those left in Output.
type namelintFile struct {
	File     string                 `json:"file"`
	Output   string                 `json:"output,omitempty"`
	OK       bool                   `json:"ok"`
	Errors   int                    `json:"errors"`
	Warnings int                    `json:"warnings"`
	Renames  []authorglb.NameRename `json:"renames,omitempty"`
}

// namelintInput is a .glb to lint and, with -fix, where its renamed copy goes.
type namelintInput struct {
	path, out string
}

func defineNamelint(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		engine string
		rules  string
		fix    bool
		out    string
		strict bool
		asJSON bool
	)
	fs.StringVar(&engine, "engine", "", "naming `convention`: "+strings.Join(authorglb.NameLintEngines, ", ")+" (required)")
	fs.StringVar(&rules, "rules", "", "YAML `file` overriding the engine's rules: maxLength, invalidChars, nodeInvalidChars, kinds.<kind>.prefixes, extraPrefixes and case, textureSuffixes.<role>, and remove")
	fs.BoolVar(&fix, "fix", false, "write a copy of each file with its names fixed to -o; only names (and the uris of images beside the file) change")
	fs.StringVar(&out, "o", "", "with -fix, the output `.glb` for one input file, else a directory the files keep their paths under (required with -fix)")
	fs.BoolVar(&strict, "strict", false, "report warnings as errors, so any finding exits 1")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)
	return func(args []string) error {
		if err := report.Validate(asJSON); err != nil {
			return clicore.Usagef("%v", err)
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		if engine == "" {
			return clicore.Usagef("-engine is required: %s", strings.Join(authorglb.NameLintEngines, ", "))
		}
		r, err := authorglb.NameRulesFor(engine)
		if err != nil {
			return clicore.Usagef("-engine must be one of %s, got %q", strings.Join(authorglb.NameLintEngines, ", "), engine)
		}
		if rules != "" {
			data, err := os.ReadFile(rules)
			if err != nil {
				return err
			}
			if r, err = authorglb.ApplyNameRulesYAML(r, data); err != nil {
				return clicore.Usagef("-rules %s: %v", rules, err)
			}
		}
		if fix != (out != "") {
			return clicore.Usagef("-fix and -o go together: -fix -o <file.glb | directory>")
		}
		inputs, err := namelintInputs(args, out)
		if err != nil {
			return err
		}
		doc := NamelintResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "namelint", Diagnostics: []diag.Diagnostic{}}, Engine: engine, Files: []namelintFile{}}
		for _, in := range inputs {
			glb, err := os.ReadFile(in.path)
			if err != nil {
				return err
			}
			fr := namelintFile{File: in.path}
			linted, file := glb, in.path
			if fix {
				fixed, renames, err := authorglb.FixGLBNames(glb, r)
				if err != nil {
					return fmt.Errorf("namelint %s: %w", in.path, err)
				}
				if err := os.MkdirAll(filepath.Dir(in.out), 0o755); err != nil {
					return err
				}
				if err := copyNamelintImages(in, fixed, renames); err != nil {
					return err
				}
				if err := mediaexr.WriteFile(in.out, fixed); err != nil {
					return err
				}
				fr.Output, fr.Renames = in.out, renames
				linted, file = fixed, in.out
			}
			ds, err := authorglb.LintGLBNames(linted, file, r)
			if err != nil {
				return fmt.Errorf("namelint %s: %w", file, err)
			}
			for i := range ds {
				if strict && ds[i].Severity == diag.Warning {
					ds[i].Severity = diag.Error
				}
				switch ds[i].Severity {
				case diag.Error:
					fr.Errors++
				case diag.Warning:
					fr.Warnings++
				}
			}
			fr.OK = fr.Errors == 0
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			doc.Files = append(doc.Files, fr)
		}
		checked := make([]string, 0, len(doc.Files))
		for _, f := range doc.Files {
			checked = append(checked, cmp.Or(f.Output, f.File))
		}
		stdout := a.Stdout
		if err := report.Write(stdout, &clireport.Run{Command: "namelint", Inputs: checked, Findings: clireport.Diagnostics(doc.Diagnostics)}); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) { writeNamelintSummary(w, &doc) })
	}
}

func writeNamelintSummary(w io.Writer, doc *NamelintResult) {
	errs, warns, renamed := 0, 0, 0
	for _, f := range doc.Files {
		for _, rn := range f.Renames {
			fmt.Fprintf(w, "  %s: %s %q -> %q\n", f.File, rn.Field, rn.From, rn.To)
		}
		errs += f.Errors
		warns += f.Warnings
		renamed += len(f.Renames)
	}
	fmt.Fprintf(w, "namelint %s: %d files, %d errors, %d warnings", doc.Engine, len(doc.Files), errs, warns)
	if renamed > 0 {
		fmt.Fprintf(w, ", %d renamed", renamed)
	}
	fmt.Fprintln(w)
}

// namelintInputs expands the arguments, a .glb standing for itself and a directory for every .glb under it in lexical order (skipping directories whose names start with a dot), and with out places each copy: at out itself for one file named by a .glb out, else under out at the file's path below the directory argument, or at its base name.
func namelintInputs(args []string, out string) ([]namelintInput, error) {
	if len(args) == 0 {
		return nil, clicore.Usagef("namelint takes .glb files or directories")
	}
	var inputs []namelintInput
	toFile := false
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if !strings.EqualFold(filepath.Ext(arg), ".glb") {
				return nil, clicore.Usagef("namelint takes .glb files, got %q", arg)
			}
			inputs = append(inputs, namelintInput{path: arg, out: filepath.Join(out, filepath.Base(arg))})
			toFile = len(args) == 1
			continue
		}
		var found []namelintInput
		err = filepath.WalkDir(arg, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p != arg && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(p), ".glb") {
				rel, err := filepath.Rel(arg, p)
				if err != nil {
					return err
				}
				found = append(found, namelintInput{path: p, out: filepath.Join(out, rel)})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, clicore.Usagef("%s holds no .glb file", arg)
		}
		inputs = append(inputs, found...)
	}
	if out == "" {
		return inputs, nil
	}
	if strings.EqualFold(filepath.Ext(out), ".glb") {
		if !toFile {
			return nil, clicore.Usagef("-o %q names one file, but there are %d inputs; give a directory", out, len(inputs))
		}
		inputs[0].out = out
	} else if err := clikit.CheckFolderFlag("o", out); err != nil {
		return nil, err
	}
	seen := map[string]string{}
	for _, in := range inputs {
		key := filepath.Clean(in.out)
		if prev, ok := seen[key]; ok {
			return nil, clicore.Usagef("%s and %s would both be written to %s", prev, in.path, in.out)
		}
		seen[key] = in.path
	}
	return inputs, nil
}

// copyNamelintImages copies the image files fixed references beside in.out from beside in.path, under their new names where -fix renamed them, so the copy keeps its textures.
func copyNamelintImages(in namelintInput, fixed []byte, renames []authorglb.NameRename) error {
	from := map[string]string{}
	for _, rn := range renames {
		if strings.HasSuffix(rn.Field, ".uri") {
			from[rn.To] = rn.From
		}
	}
	uris, err := authorglb.GLBImageFileURIs(fixed)
	if err != nil {
		return err
	}
	for _, uri := range uris {
		src := uri
		if f, ok := from[uri]; ok {
			src = f
		}
		srcPath := filepath.Join(filepath.Dir(in.path), filepath.FromSlash(uriPath(src)))
		dstPath := filepath.Join(filepath.Dir(in.out), filepath.FromSlash(uriPath(uri)))
		if filepath.Clean(srcPath) == filepath.Clean(dstPath) {
			continue
		}
		data, err := os.ReadFile(srcPath)
		if err != nil {
			return fmt.Errorf("namelint %s: image %s: %w", in.path, src, err)
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(dstPath, data); err != nil {
			return err
		}
	}
	return nil
}

// uriPath is the file path a relative glTF uri names, percent-decoded.
func uriPath(u string) string {
	if p, err := url.PathUnescape(u); err == nil {
		return p
	}
	return u
}
