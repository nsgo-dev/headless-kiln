// Package meshst holds kiln's mesh generator commands whose names start with meshst. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshst

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshstableCommand,
	MeshstadiumCommand,
	MeshstaffCommand,
	MeshstageCommand,
	MeshstagecoachCommand,
	MeshstagecurtainCommand,
	MeshstairsCommand,
	MeshstarfighterCommand,
	MeshstasisCommand,
	MeshstasisvatCommand,
	MeshstatueCommand,
	MeshsteamengineCommand,
	MeshsteamshipCommand,
	MeshstocksCommand,
	MeshstonearchCommand,
	MeshstonehengeCommand,
	MeshstreetbenchCommand,
	MeshstreetcarCommand,
	MeshstreetlampCommand,
	MeshstreetsweeperCommand,
	MeshstreetvendorCommand,
	MeshstrengthtesterCommand,
	MeshstripCommand,
}
