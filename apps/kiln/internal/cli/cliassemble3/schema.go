package cliassemble3

import (
	"flag"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
)

// schemaCommand writes the JSON Schema of one authoring format: the scene format (NSGo Game's built-in scene schema) by default, or another of NSGo Game's or kiln's formats.
var SchemaCommand = &cliassemble2.Command{
	Name:    "schema",
	Args:    clibakemaps.FormatArgs,
	Summary: "Write the JSON Schema of an authoring format to stdout: NSGo Game's scene (the default), material, animation or cutscene files, or kiln's *.cad.yaml, *.sculpt.yaml, *.assembly.yaml, *.reference.yaml, *.texture.yaml or kiln batch files",
	Define:  defineSchema,
}

// specCommand prints the language reference of one authoring format.
var SpecCommand = &cliassemble2.Command{
	Name:    "spec",
	Args:    clibakemaps.FormatArgs,
	Summary: "Print a compact language reference of an authoring format, generated from its parser's tables: every key, type, default and unit, and an example; without a format, list the formats",
	Define:  defineSpec,
}

func defineSchema(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		name, err := clibakemaps.FormatArg("schema", args, "scene")
		if err != nil {
			return err
		}
		data, err := clibakemaps.FormatSchema(name)
		if err != nil {
			return err
		}
		_, err = a.Stdout.Write(data)
		return err
	}
}

func defineSpec(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		name, err := clibakemaps.FormatArg("spec", args, "")
		if err != nil {
			return err
		}
		var text string
		if name == "" {
			text, err = clibakemaps.SpecIndex()
		} else {
			text, err = clibakemaps.FormatSpec(name)
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(a.Stdout, text)
		return err
	}
}
