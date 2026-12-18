// Package texn holds kiln's texture commands whose names start with texn. Package cli lists them in its command table through Commands; a new one whose name starts with texn goes here.
package texn

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexnebulaCommand,
	TexneonCommand,
	TexnoiseCommand,
	Texnormal2aoCommand,
	Texnormal2heightCommand,
	TexnormalblendCommand,
	TexnormalfixCommand,
}
