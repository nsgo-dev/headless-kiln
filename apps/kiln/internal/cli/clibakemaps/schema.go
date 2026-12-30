package clibakemaps

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// formatNames are the authoring formats kiln schema and kiln spec describe, in the order they list them: kiln's own, then NSGo Game's.
var FormatNames = authoruv.Formats()

// FormatArgs are the arguments of kiln schema and kiln spec, one of FormatNames.
var FormatArgs = "[" + strings.Join(FormatNames, "|") + "]"

// formatArg returns the format args name, or def when there is none.
func FormatArg(cmd string, args []string, def string) (string, error) {
	switch {
	case len(args) == 0:
		return def, nil
	case len(args) > 1:
		return "", clicore.Usagef("%s takes at most one format, got %d arguments", cmd, len(args))
	case !slices.Contains(FormatNames, args[0]):
		return "", clicore.Usagef("%s: %v", cmd, authoruv.UnknownFormat(args[0]))
	}
	return args[0], nil
}

func KilnFormat(name string) (*formspec.Format, error) { return authoruv.KilnFormat(name) }

func FormatSchema(name string) ([]byte, error) { return authoruv.Schema(name) }

func FormatSpec(name string) (string, error) { return authoruv.Spec(name) }

func SpecIndex(full bool) (string, error) { return authoruv.SpecIndex(full) }

// FormatSections returns the parts of the reference of format name that topics name, or the brief one without topics.
func FormatSections(name string, topics []string) (string, error) {
	var text string
	var err error
	if len(topics) == 0 {
		text, err = authoruv.SpecBrief(name)
	} else {
		text, err = authoruv.SpecSections(name, topics)
	}
	if err != nil {
		return "", clicore.Usagef("spec: %v", err)
	}
	return text, nil
}
