// Package texba holds kiln's texture commands whose names start with texba: the generators kiln gen runs as kiln gen tex <kind>, the name without tex, listed in Generators, and the tools that work on an input image, listed in Tools for kiln's command table. A new one goes in the package of this family whose name is the longest prefix of its own.
package texba

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Generators are the package's texture generators, which make a texture from their flags alone; kiln gen runs them.
var Generators = []*clikit.Command{
	TexbakeCommand,
	TexbambooCommand,
	TexbamboofloorCommand,
	TexbamboomatCommand,
	TexbarbedwireCommand,
	TexbarkCommand,
	TexbarkbirchCommand,
	TexbarkpineCommand,
	TexbasaltCommand,
	TexbasaltcolumnCommand,
}
