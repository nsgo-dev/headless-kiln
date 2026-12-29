package cliassetgraph

import (
	"flag"
	"fmt"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// versionCommand is kiln version, which kiln --version and kiln -version run too.
var versionCommand = &cliassemble2.Command{
	Name:    "version",
	Summary: "Print which kiln this is: the version and revision it was built from, the NSGo Game version it links and the platform; kiln --version does the same",
	Define:  defineVersion,
}

// versionResult is kiln version's -json document; its version is the document's, as in every other one.
type versionResult struct {
	clicore.JSONResult
	// Kiln is the build as the manifest of kiln pipeline and the build cache record it: module version, revision and NSGo Game version.
	Kiln     string `json:"kiln"`
	Game     string `json:"game"`
	Go       string `json:"go"`
	Platform string `json:"platform"`
}

func defineVersion(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	asJSON := fs.Bool("json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("version takes no arguments, got %d", len(args))
		}
		doc := versionResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "version"}, Kiln: authorglb.BuildVersion(), Game: scenelighting.GameModuleVersion(), Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
		if !*asJSON {
			fmt.Fprintf(a.Stdout, "kiln %s %s\n", strings.ReplaceAll(doc.Kiln, "|", " "), doc.Platform)
		}
		return a.Finish(*asJSON, &doc, &doc.JSONResult)
	}
}
