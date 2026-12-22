// Package meshdo holds kiln's mesh commands whose names start with meshdo: the generators kiln gen runs as kiln gen mesh <kind>, the name without mesh, listed in Generators, and the tools that work on an input model, listed in Tools for kiln's command table. A new one goes in the package of this family whose name is the longest prefix of its own.
package meshdo

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Generators are the package's mesh generators, which make a model from their flags alone; kiln gen runs them.
var Generators = []*clikit.Command{
	MeshdockCommand,
	MeshdockcraneCommand,
	MeshdoghouseCommand,
	MeshdolmenCommand,
	MeshdoorCommand,
	MeshdovecoteCommand,
}

// Tools are the package's commands that work on an input model; kiln's command table lists them.
var Tools = []*clikit.Command{
	MeshdoubleCommand,
}
