package cli

import (
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

// formatNames are the authoring formats kiln schema and kiln spec describe, in the order they list them: kiln's own, then NSGo Game's.
var formatNames = authoruv.Formats()

const formatArgs = "[cad|sculpt|assembly|reference|texture|character|batch|scene|material|animation|cutscene]"

// schemaCommand writes the JSON Schema of one authoring format: the scene format (NSGo Game's built-in scene schema) by default, or another of NSGo Game's or kiln's formats.
var schemaCommand = &command{
	name:    "schema",
	args:    formatArgs,
	summary: "Write the JSON Schema of an authoring format to stdout: NSGo Game's scene (the default), material, animation or cutscene files, or kiln's *.cad.yaml, *.sculpt.yaml, *.assembly.yaml, *.reference.yaml, *.texture.yaml or kiln batch files",
	define:  defineSchema,
}

// specCommand prints the language reference of one authoring format.
var specCommand = &command{
	name:    "spec",
	args:    formatArgs,
	summary: "Print a compact language reference of an authoring format, generated from its parser's tables: every key, type, default and unit, and an example; without a format, list the formats",
	define:  defineSpec,
}

func defineSchema(a *app, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		name, err := formatArg("schema", args, "scene")
		if err != nil {
			return err
		}
		data, err := formatSchema(name)
		if err != nil {
			return err
		}
		_, err = a.stdout.Write(data)
		return err
	}
}

func defineSpec(a *app, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		name, err := formatArg("spec", args, "")
		if err != nil {
			return err
		}
		var text string
		if name == "" {
			text, err = specIndex()
		} else {
			text, err = formatSpec(name)
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(a.stdout, text)
		return err
	}
}

// formatArg returns the format args name, or def when there is none.
func formatArg(cmd string, args []string, def string) (string, error) {
	switch {
	case len(args) == 0:
		return def, nil
	case len(args) > 1:
		return "", usagef("%s takes at most one format, got %d arguments", cmd, len(args))
	case !slices.Contains(formatNames, args[0]):
		return "", usagef("%s: unknown format %q (want %s)", cmd, args[0], strings.Join(formatNames, ", "))
	}
	return args[0], nil
}

func kilnFormat(name string) (*formspec.Format, error) { return authoruv.KilnFormat(name) }
func formatSchema(name string) ([]byte, error)         { return authoruv.Schema(name) }
func formatSpec(name string) (string, error)           { return authoruv.Spec(name) }
func specIndex() (string, error)                       { return authoruv.SpecIndex() }
