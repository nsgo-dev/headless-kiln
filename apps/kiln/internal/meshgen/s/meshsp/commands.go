// Package meshsp holds kiln's mesh generator commands whose names start with meshsp. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshsp

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshspacepodCommand,
	MeshspaceportCommand,
	MeshspaceprobeCommand,
	MeshspacesuitCommand,
	MeshspeakerstackCommand,
	MeshspearCommand,
	MeshspeedboatCommand,
	MeshspellbookCommand,
	MeshspellcircleCommand,
	MeshsphinxCommand,
	MeshspikewallCommand,
	MeshspinningwheelCommand,
	MeshsplitCommand,
	MeshspotlightCommand,
	MeshsprinklerheadCommand,
	MeshspyglassCommand,
}
