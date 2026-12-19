// Package meshgr holds kiln's mesh generator commands whose names start with meshgr. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshgr

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshgraderCommand,
	MeshgrainmillCommand,
	MeshgramophoneCommand,
	MeshgranaryCommand,
	MeshgrandfatherCommand,
	MeshgrandfatherclockCommand,
	MeshgrandpianoCommand,
	MeshgrappleCommand,
	MeshgraveCommand,
	MeshgraveyardCommand,
	MeshgravitywellCommand,
	MeshgreatswordCommand,
	MeshgreenhouseCommand,
	MeshgreenhousebenchCommand,
	MeshgrenadeCommand,
	MeshgridCommand,
	MeshgrillCommand,
	MeshgrindstoneCommand,
	MeshgroundCommand,
}
