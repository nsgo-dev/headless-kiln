package meshtr

import (
	"io"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

const (
	ExitOK     = clikit.ExitOK
	ExitFailed = clikit.ExitFailed
	ExitUsage  = clikit.ExitUsage
)

// Run runs the package's commands as kiln does.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return clikit.Run(slices.Concat(Generators, Tools, []*clikit.Command{MeshtreeCommand, MeshtrainCommand}), args, stdin, stdout, stderr)
}
