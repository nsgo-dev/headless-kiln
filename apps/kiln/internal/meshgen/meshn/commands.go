// Package meshn holds kiln's mesh generator commands whose names start with meshn. Package cli lists them in its command table through Commands; a new generator whose name starts with meshn goes here.
package meshn

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshnavmeshCommand,
	MeshneonpanelCommand,
	MeshnetshedCommand,
	MeshnewsstandCommand,
	MeshnormalCommand,
	MeshnormalizeCommand,
	MeshnoticeboardCommand,
	MeshnvgCommand,
}
