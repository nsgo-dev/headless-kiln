package cliassemble3

import (
	"flag"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
)

// schemaCommand writes the JSON Schema of one authoring format: the scene format (NSGo Game's built-in scene schema) by default, or another of NSGo Game's or kiln's formats.
var SchemaCommand = &cliassemble2.Command{
	Name:    "schema",
	Args:    clibakemaps.FormatArgs,
	Summary: "Write the JSON Schema of any YAML format kiln reads to stdout, such as NSGo Game's scene (the default), material or animation files or kiln's *.cad.yaml, *.sculpt.yaml, *.assembly.yaml or *.texture.yaml; kiln spec lists them",
	Define:  defineSchema,
}

// specCommand prints the language reference of one authoring format.
var SpecCommand = &cliassemble2.Command{
	Name:    "spec",
	Args:    "[<format> [<section or key>...]] [-full]",
	Summary: "Show how an authoring format is written: an example and the names of its keys; with a section, such as light of scene or tube of sculpt, the types, defaults and units of its keys; with -full the whole reference; without a format, list the formats",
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
		var text string
		var err error
		switch {
		case len(args) == 0:
			text, err = clibakemaps.SpecIndex(a.Full)
		case a.Full && len(args) == 1 && slices.Contains(clibakemaps.FormatNames, args[0]):
			text, err = clibakemaps.FormatSpec(args[0])
		default:
			text, err = clibakemaps.FormatSections(args[0], args[1:])
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(a.Stdout, text)
		return err
	}
}
