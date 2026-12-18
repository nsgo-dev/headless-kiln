// Package texb holds kiln's texture commands whose names start with texb. Package cli lists them in its command table through Commands; a new one whose name starts with texb goes here.
package texb

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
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
	TexbevelCommand,
	TexbilateralCommand,
	TexbirchCommand,
	TexbleedCommand,
	TexbloomCommand,
	Texblur2dCommand,
	TexblurCommand,
	TexboneCommand,
	TexborderCommand,
	TexboundsCommand,
	TexbraidCommand,
	TexbrassplateCommand,
	TexbrickCommand,
	TexbrickherringboneCommand,
	TexbrickwallCommand,
	TexbrushedsteelCommand,
	TexbrushedtitaniumCommand,
	TexburlapCommand,
}
