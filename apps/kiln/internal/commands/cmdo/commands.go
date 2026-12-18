// Package cmdo holds kiln's other commands whose names start with o. Package cli lists them in its command table through Commands; a new one whose name starts with o goes here.
package cmdo

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	ObservatoryCommand,
	OceanCommand,
	OfficeCommand,
	OilrigCommand,
	OrchardCommand,
	Outline3dCommand,
	OutpostCommand,
}
