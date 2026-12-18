// Package meshi holds kiln's mesh generator commands whose names start with meshi. Package cli lists them in its command table through Commands; a new generator whose name starts with meshi goes here.
package meshi

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshiceboxCommand,
	MeshicebreakerCommand,
	MeshicecreamcartCommand,
	MeshicecreamtruckCommand,
	MeshiglooCommand,
	MeshincubatorCommand,
	MeshinflateCommand,
	MeshinfoCommand,
	MeshinnCommand,
	MeshinstCommand,
	MeshioncannonCommand,
	MeshironmaidenCommand,
	MeshivstandCommand,
}
