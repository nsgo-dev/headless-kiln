package clipose

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/a/meshal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/d/meshde"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/d/meshdi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/d/meshdo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/e/meshe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/f/meshfl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/g/meshgr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/i/meshi"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/s/meshsu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/t/meshta"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/t/meshtr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/u/meshu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/v/meshv"
)

// The mesh tools of the internal/meshgen packages, as commands of kiln's table; the packages' generators are in the gen catalog (internal/cli/cligen).
var (
	MeshalignCommand     = cliassemble2.FromKit(meshal.MeshalignCommand)
	MeshdecimateCommand  = cliassemble2.FromKit(meshde.MeshdecimateCommand)
	MeshdirtskirtCommand = cliassemble2.FromKit(meshdi.MeshdirtskirtCommand)
	MeshdoubleCommand    = cliassemble2.FromKit(meshdo.MeshdoubleCommand)
	MeshexplodeCommand   = cliassemble2.FromKit(meshe.MeshexplodeCommand)
	MeshextrudeCommand   = cliassemble2.FromKit(meshe.MeshextrudeCommand)
	MeshflattenCommand   = cliassemble2.FromKit(meshfl.MeshflattenCommand)
	MeshflipCommand      = cliassemble2.FromKit(meshfl.MeshflipCommand)
	MeshgroundCommand    = cliassemble2.FromKit(meshgr.MeshgroundCommand)
	MeshinflateCommand   = cliassemble2.FromKit(meshi.MeshinflateCommand)
	MeshinfoCommand      = cliassemble2.FromKit(meshi.MeshinfoCommand)
	MeshinstCommand      = cliassemble2.FromKit(meshi.MeshinstCommand)
	MeshjitterCommand    = cliassemble2.FromKit(meshj.MeshjitterCommand)
	MeshletsCommand      = cliassemble2.FromKit(meshle.MeshletsCommand)
	MeshlodcheckCommand  = cliassemble2.FromKit(meshlo.MeshlodcheckCommand)
	MeshnormalCommand    = cliassemble2.FromKit(meshn.MeshnormalCommand)
	MeshnormalizeCommand = cliassemble2.FromKit(meshn.MeshnormalizeCommand)
	MeshoutlineCommand   = cliassemble2.FromKit(mesho.MeshoutlineCommand)
	MeshquantizeCommand  = cliassemble2.FromKit(meshq.MeshquantizeCommand)
	MeshsculptCommand    = cliassemble2.FromKit(meshsc.MeshsculptCommand)
	MeshshadowCommand    = cliassemble2.FromKit(meshsh.MeshshadowCommand)
	MeshshearCommand     = cliassemble2.FromKit(meshsh.MeshshearCommand)
	MeshskinfixCommand   = cliassemble2.FromKit(meshsk.MeshskinfixCommand)
	MeshskirtCommand     = cliassemble2.FromKit(meshsk.MeshskirtCommand)
	MeshstripCommand     = cliassemble2.FromKit(meshst.MeshstripCommand)
	MeshsubmeshCommand   = cliassemble2.FromKit(meshsu.MeshsubmeshCommand)
	MeshtangentCommand   = cliassemble2.FromKit(meshta.MeshtangentCommand)
	MeshtransformCommand = cliassemble2.FromKit(meshtr.MeshtransformCommand)
	MeshuvcopyCommand    = cliassemble2.FromKit(meshu.MeshuvcopyCommand)
	MeshuvpackCommand    = cliassemble2.FromKit(meshu.MeshuvpackCommand)
	MeshuvtileCommand    = cliassemble2.FromKit(meshu.MeshuvtileCommand)
	MeshvcolorCommand    = cliassemble2.FromKit(meshv.MeshvcolorCommand)
)
