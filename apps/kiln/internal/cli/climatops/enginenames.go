package climatops

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var EnginenamesCommand = &cliassemble2.Command{
	Name:    "enginenames",
	Args:    "<model.glb>",
	Summary: "Rename a GLB's collision meshes and sockets to a game engine's import naming convention: Unreal's UCX_, UBX_, USP_ and UCP_ collision meshes and SOCKET_ sockets, or the -convcolonly, -boxcolonly, -spherecolonly and -capsulecolonly suffixes Godot and NSGo Game read",
	Define:  defineEngineNames,
}

type EnginenamesResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	authorglb.EngineNamesReport
}

func defineEngineNames(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		engine string
		asset  string
		out    string
		asJSON bool
	)
	fs.StringVar(&engine, "engine", "", "target naming `convention`: "+strings.Join(authorglb.EngineNamingEngines, " or ")+" (required)")
	fs.StringVar(&asset, "asset", "", "unreal: render mesh `name` every collision mesh is named after (UCX_<name>_NN), the static mesh's name when Unreal combines the file's meshes into one (default each collider's own base name)")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-<engine>.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("enginenames takes one .glb file, got %d arguments", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("enginenames takes a .glb file, got %q", in)
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		if engine == "" {
			return clicore.Usagef("-engine is required: %s", strings.Join(authorglb.EngineNamingEngines, " or "))
		}
		if engine != "unreal" && engine != "godot" {
			return clicore.Usagef("-engine must be %s, got %q", strings.Join(authorglb.EngineNamingEngines, " or "), engine)
		}
		if asset != "" && engine != "unreal" {
			return clicore.Usagef("-asset applies to -engine unreal only")
		}
		if out == "" {
			stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
			out = filepath.Join("out", stem+"-"+engine+".glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		glb, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		outGLB, rep, err := authorglb.EngineNamesGLB(glb, authorglb.EngineNamesOptions{Engine: engine, Asset: asset})
		if err != nil {
			return fmt.Errorf("enginenames: %w", err)
		}
		doc := EnginenamesResult{
			JSONResult:        clicore.JSONResult{Version: clicore.JsonVersion, Command: "enginenames"},
			Input:             in,
			EngineNamesReport: rep,
		}
		for _, l := range rep.Losses {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeExportAttributeDropped,
				Stage:    diag.StageExport,
				File:     in,
				Message:  l.Message,
			})
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outGLB); err != nil {
			return err
		}
		doc.Output = out
		doc.Bytes = len(outGLB)
		if !asJSON {
			for _, r := range rep.Renamed {
				fmt.Fprintf(a.Stdout, "  %s %q -> %q\n", r.Role, r.From, r.To)
			}
			for _, r := range rep.Added {
				fmt.Fprintf(a.Stdout, "  + %s %q (mesh of %q)\n", r.Role, r.To, r.From)
			}
			fmt.Fprintf(a.Stdout, "%s (%s: %d colliders, %d sockets, %d renamed, %d added, %d bytes)\n", out, engine, rep.Colliders, rep.Sockets, len(rep.Renamed), len(rep.Added), doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
