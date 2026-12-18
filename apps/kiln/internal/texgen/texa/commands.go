// Package texa holds kiln's texture commands whose names start with texa. Package cli lists them in its command table through Commands; a new one whose name starts with texa goes here.
package texa

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexacousticCommand,
	TexacousticfoamCommand,
	TexacoustictileCommand,
	TexagedconcreteCommand,
	TexanodizedCommand,
	TexaoCommand,
	TexashgroundCommand,
	TexasphaltCommand,
	TexasphaltstripeCommand,
	TexastroturfCommand,
	TexauditCommand,
	TexazulejoCommand,
}
