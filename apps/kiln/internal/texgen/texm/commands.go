// Package texm holds kiln's texture commands whose names start with texm. Package cli lists them in its command table through Commands; a new one whose name starts with texm goes here.
package texm

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexmacrameCommand,
	TexmagicCommand,
	TexmarbleCommand,
	TexmarbleslabCommand,
	TexmarbletileCommand,
	TexmarbleveinCommand,
	TexmaskCommand,
	TexmatcapCommand,
	TexmedianCommand,
	Texmetal2specCommand,
	TexmetalCommand,
	TexmetalgridCommand,
	TexmetallicCommand,
	TexmetalplateCommand,
	TexminimapCommand,
	TexmipCommand,
	TexmosaicCommand,
	TexmosaicglassCommand,
	TexmossCommand,
	TexmossrockCommand,
	TexmossybarkCommand,
	TexmossyrockCommand,
	TexmossystoneCommand,
	TexmudCommand,
	TexmudcrackCommand,
	TexmuddygroundCommand,
}
