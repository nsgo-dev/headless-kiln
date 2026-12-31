package clipose

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/d/meshde"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/d/meshdi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/d/meshdo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/e/meshe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/f/meshfl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/f/meshfo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/g/meshgr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/j/meshj"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/l/meshle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/l/meshlo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/n/meshn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/o/mesho"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/q/meshq"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/s/meshsc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/s/meshsh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/s/meshsk"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/s/meshst"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/t/meshta"
)

// The mesh tools of the internal/meshgen packages, as commands of kiln's table; the packages' generators are in the gen catalog (internal/cli/cligen).
var (
	MeshdecimateCommand  = cliassemble2.FromKit(meshde.MeshdecimateCommand)
	MeshdirtskirtCommand = cliassemble2.FromKit(meshdi.MeshdirtskirtCommand)
	MeshdoubleCommand    = cliassemble2.FromKit(meshdo.MeshdoubleCommand)
	MeshexplodeCommand   = cliassemble2.FromKit(meshe.MeshexplodeCommand)
	MeshextrudeCommand   = cliassemble2.FromKit(meshe.MeshextrudeCommand)
	MeshflattenCommand   = cliassemble2.FromKit(meshfl.MeshflattenCommand)
	MeshflipCommand      = cliassemble2.FromKit(meshfl.MeshflipCommand)
	MeshformulaCommand   = cliassemble2.FromKit(meshfo.MeshformulaCommand)
	MeshgroundCommand    = cliassemble2.FromKit(meshgr.MeshgroundCommand)
	MeshjitterCommand    = cliassemble2.FromKit(meshj.MeshjitterCommand)
	MeshletsCommand      = cliassemble2.FromKit(meshle.MeshletsCommand)
	MeshlodcheckCommand  = cliassemble2.FromKit(meshlo.MeshlodcheckCommand)
	MeshnodesCommand     = cliassemble2.FromKit(meshn.MeshnodesCommand)
	MeshoutlineCommand   = cliassemble2.FromKit(mesho.MeshoutlineCommand)
	MeshquantizeCommand  = cliassemble2.FromKit(meshq.MeshquantizeCommand)
	MeshsculptCommand    = cliassemble2.FromKit(meshsc.MeshsculptCommand)
	MeshshadowCommand    = cliassemble2.FromKit(meshsh.MeshshadowCommand)
	MeshskinfixCommand   = cliassemble2.FromKit(meshsk.MeshskinfixCommand)
	MeshskirtCommand     = cliassemble2.FromKit(meshsk.MeshskirtCommand)
	MeshstripCommand     = cliassemble2.FromKit(meshst.MeshstripCommand)
	MeshtangentCommand   = cliassemble2.FromKit(meshta.MeshtangentCommand)
)
