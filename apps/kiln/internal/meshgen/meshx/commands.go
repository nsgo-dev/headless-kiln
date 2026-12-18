// Package meshx holds kiln's mesh generator commands whose names start with meshx. Package cli lists them in its command table through Commands; a new generator whose name starts with meshx goes here.
package meshx

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshxrayCommand,
	MeshxrayscannerCommand,
}
