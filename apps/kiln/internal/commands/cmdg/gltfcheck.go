package cmdg

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
)

var GltfcheckCommand = &clikit.Command{
	Name:    "gltfcheck",
	Args:    "<file.glb | file.gltf>...",
	Summary: "Validate glTF 2.0 files strictly against the specification and the ratified extensions Kiln writes, reporting the Khronos glTF-Validator's issue codes and report shape; exit 1 on any error",
	Define:  gltfcheckDefine,
}

type gltfcheckResult struct {
	clikit.Result
	// Files holds one report per input, in the Khronos validator's shape.
	Files []gltfvalidate.Report `json:"files"`
}

func gltfcheckDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		maxSeverity string
		ignore      string
		asJSON      bool
	)
	report := clireport.Define(fs)
	fs.StringVar(&maxSeverity, "max-severity", "hint", "report issues up to this `severity`: error, warning, info or hint")
	fs.StringVar(&ignore, "ignore", "", "comma-separated issue `codes` to leave out of the report and the exit status")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clikit.Usagef("gltfcheck takes one or more .glb or .gltf files")
		}
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		maxSev, err := gltfvalidate.ParseSeverity(maxSeverity)
		if err != nil {
			return clikit.Usagef("-max-severity: %v", err)
		}
		var ignored []string
		for _, code := range strings.Split(ignore, ",") {
			code = strings.TrimSpace(code)
			if code == "" {
				continue
			}
			if _, ok := gltfvalidate.DefaultSeverity(code); !ok {
				return clikit.Usagef("-ignore: unknown issue code %q", code)
			}
			ignored = append(ignored, code)
		}

		doc := gltfcheckResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "gltfcheck"}}
		errors, failed := 0, 0
		for _, path := range args {
			rep := gltfvalidate.ValidateFile(path, gltfvalidate.Options{}).Filter(maxSev, ignored)
			doc.Files = append(doc.Files, rep)
			if n := rep.Issues.NumErrors; n > 0 {
				errors += n
				failed++
			}
		}
		if errors > 0 {
			doc.Error = fmt.Sprintf("%d error(s) in %d of %d file(s)", errors, failed, len(args))
		}
		stdout := a.Stdout
		if err := report.Write(stdout, gltfcheckRun(args, doc.Files)); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			for _, rep := range doc.Files {
				gltfvalidate.WriteText(w, rep)
			}
		})
	}
}
