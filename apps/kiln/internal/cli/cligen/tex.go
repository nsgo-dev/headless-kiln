package cligen

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/a/texa"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/b/texba"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/b/texbi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/b/texbo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/b/texbr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/b/texbu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texca"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texce"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texch"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texci"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texcl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texco"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texcr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/d/texd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/f/texf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/g/texg"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/h/texh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/i/texi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/k/texk"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/l/texl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/m/texma"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/m/texme"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/m/texmo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/m/texmu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/n/texn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/o/texo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpa"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/q/texq"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/r/texr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsa"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texse"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsk"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texso"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texst"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/t/text"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/u/texu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/v/texv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/w/texw"
)

// texGenerators are the generators of the internal/texgen packages, each package's Generators in turn; a new package with generators joins the list.
var texGenerators = slices.Concat(
	texa.Generators,
	texba.Generators,
	texbi.Generators,
	texbo.Generators,
	texbr.Generators,
	texbu.Generators,
	texca.Generators,
	texce.Generators,
	texch.Generators,
	texci.Generators,
	texcl.Generators,
	texco.Generators,
	texcr.Generators,
	texd.Generators,
	texf.Generators,
	texg.Generators,
	texh.Generators,
	texi.Generators,
	texk.Generators,
	texl.Generators,
	texma.Generators,
	texme.Generators,
	texmo.Generators,
	texmu.Generators,
	texn.Generators,
	texo.Generators,
	texpa.Generators,
	texpe.Generators,
	texpi.Generators,
	texpl.Generators,
	texpo.Generators,
	texq.Generators,
	texr.Generators,
	texsa.Generators,
	texsc.Generators,
	texse.Generators,
	texsh.Generators,
	texsi.Generators,
	texsk.Generators,
	texsl.Generators,
	texsm.Generators,
	texsn.Generators,
	texso.Generators,
	texsp.Generators,
	texst.Generators,
	texsu.Generators,
	text.Generators,
	texu.Generators,
	texv.Generators,
	texw.Generators,
)

// texCommands are the texture generators package cli defines itself rather than with clikit.
func texCommands() []*cliassemble2.Command {
	return []*cliassemble2.Command{clitintmask.TexcobblewetCommand(), clitintmask.TexcookieCommand, cliuv.TexhaircardCommand, clitintmask.TexslateroofCommand(), clitintmask.TexterrazzotileCommand(), clitintmask.TexvolumeCommand}
}
