// Package meshk holds kiln's mesh generator commands whose names start with meshk. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshk

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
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
