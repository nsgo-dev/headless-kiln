// Package texcu holds kiln's texture commands whose names start with texcu: the generators kiln gen runs as kiln gen tex <kind>, the name without tex, listed in Generators, and the tools that work on an input image, listed in Tools for kiln's command table. A new one goes in the package of this family whose name is the longest prefix of its own.
package texcu

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Tools are the package's commands that work on an input image; kiln's command table lists them.
var Tools = []*clikit.Command{
	TexcubemapCommand,
	TexcurvatureCommand,
	TexcurvesCommand,
}
