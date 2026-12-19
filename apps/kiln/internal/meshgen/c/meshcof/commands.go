// Package meshcof holds kiln's mesh generator commands whose names start with meshcof. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshcof

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshcoffeetableCommand,
	MeshcoffinCommand,
}
