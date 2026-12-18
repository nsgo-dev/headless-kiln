// Package meshk holds kiln's mesh generator commands whose names start with meshk. Package cli lists them in its command table through Commands; a new generator whose name starts with meshk goes here.
package meshk

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshkatanaCommand,
	MeshkayakCommand,
	MeshkayakboatCommand,
	MeshkayakrackCommand,
	MeshkennelCommand,
	MeshkeyCommand,
	MeshkilnCommand,
	MeshkioskCommand,
	MeshkitchenCommand,
	MeshkitchenislandCommand,
	MeshkotatsuCommand,
}
