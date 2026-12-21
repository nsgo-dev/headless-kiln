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

const FormatArgs = "[cad|sculpt|assembly|reference|texture|character|batch|strokes|localize|scatter|soundscape|curve|skin|kitbash|trim|pose|ragdoll|lattice|hooks|rigidbody|joints|soundmap|tween|rbf|ikchain|drivers|matanim|roadnet|hairguides|texlayer|surfacetype|namelint|budgetfit|captions|statesmap|skeleton2d|spriteshape|tilemap3d|palette|cuekit|foliagerules|rigremap|scene|material|animation|cutscene|pattern|landmarks]"

// formatArg returns the format args name, or def when there is none.
func FormatArg(cmd string, args []string, def string) (string, error) {
	switch {
	case len(args) == 0:
		return def, nil
	case len(args) > 1:
		return "", clicore.Usagef("%s takes at most one format, got %d arguments", cmd, len(args))
	case !slices.Contains(FormatNames, args[0]):
		return "", clicore.Usagef("%s: unknown format %q (want %s)", cmd, args[0], strings.Join(FormatNames, ", "))
	}
	return args[0], nil
}

func KilnFormat(name string) (*formspec.Format, error) { return authoruv.KilnFormat(name) }

func FormatSchema(name string) ([]byte, error) { return authoruv.Schema(name) }

func FormatSpec(name string) (string, error) { return authoruv.Spec(name) }

func SpecIndex() (string, error) { return authoruv.SpecIndex() }
