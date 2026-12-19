// Package meshdr holds kiln's mesh generator commands whose names start with meshdr. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshdr

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshdragonstatueCommand,
	MeshdrawbridgeCommand,
	MeshdrillCommand,
	MeshdrillpressCommand,
	MeshdrillrigCommand,
	MeshdroneCommand,
	MeshdronepadCommand,
	MeshdronequadCommand,
	MeshdropcrateCommand,
	MeshdropshipCommand,
	MeshdrumkitCommand,
	MeshdrumwarCommand,
	MeshdrydockCommand,
}
