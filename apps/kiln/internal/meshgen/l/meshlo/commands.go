// Package meshlo holds kiln's mesh generator commands whose names start with meshlo. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshlo

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshloadingdockCommand,
	MeshlockerCommand,
	MeshlodCommand,
	MeshlodcheckCommand,
	MeshloggingtruckCommand,
	MeshlongshipCommand,
	MeshloomCommand,
	MeshlootboxCommand,
}
