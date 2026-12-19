// Package meshra holds kiln's mesh generator commands whose names start with meshra. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshra

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshradarCommand,
	MeshradararrayCommand,
	MeshradarconsoleCommand,
	MeshradarvanCommand,
	MeshradioCommand,
	MeshradiodishCommand,
	MeshradiotowerCommand,
	MeshraftCommand,
	MeshrailgunCommand,
	MeshrailswitchCommand,
	MeshraingaugeCommand,
	MeshraisedbedCommand,
}
