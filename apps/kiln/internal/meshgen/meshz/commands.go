// Package meshz holds kiln's mesh generator commands whose names start with meshz. Package cli lists them in its command table through Commands; a new generator whose name starts with meshz goes here.
package meshz

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshzamboniCommand,
	MeshzeppelinCommand,
	MeshzeppelinhangarCommand,
	MeshzigguratCommand,
}
