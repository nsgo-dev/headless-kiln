package clirestored

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/9/tex9"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/a/texa"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/b/texbe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/b/texbl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/b/texbo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texch"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texco"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texcr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/c/texcu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/d/texd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/e/texe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/f/texf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/g/texg"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/h/texh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/l/texl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/m/texma"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/m/texme"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/m/texmi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/m/texmo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/n/texn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/o/texo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpa"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/q/texq"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/r/texr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texse"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texst"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texsy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/t/text"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/u/texu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/v/texv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/w/texw"
)

// The texture tools of the internal/texgen packages, as commands of kiln's table; the packages' generators are in the gen catalog (internal/cli/cligen).
var (
	Tex9sliceCommand        = cliassemble2.FromKit(tex9.Tex9sliceCommand)
	TexaoCommand            = cliassemble2.FromKit(texa.TexaoCommand)
	TexauditCommand         = cliassemble2.FromKit(texa.TexauditCommand)
	texbevelCommand         = cliassemble2.FromKit(texbe.TexbevelCommand)
	TexbloomCommand         = cliassemble2.FromKit(texbl.TexbloomCommand)
	TexblurCommand          = cliassemble2.FromKit(texbl.TexblurCommand)
	TexborderCommand        = cliassemble2.FromKit(texbo.TexborderCommand)
	texboundsCommand        = cliassemble2.FromKit(texbo.TexboundsCommand)
	texchannelCommand       = cliassemble2.FromKit(texch.TexchannelCommand)
	TexchannelmixCommand    = cliassemble2.FromKit(texch.TexchannelmixCommand)
	TexchromaCommand        = cliassemble2.FromKit(texch.TexchromaCommand)
	TexcolorblindCommand    = cliassemble2.FromKit(texco.TexcolorblindCommand)
	TexcolorgradeCommand    = cliassemble2.FromKit(texco.TexcolorgradeCommand)
	TexcolorizeCommand      = cliassemble2.FromKit(texco.TexcolorizeCommand)
	TexcomicCommand         = cliassemble2.FromKit(texco.TexcomicCommand)
	TexcontactsheetCommand  = cliassemble2.FromKit(texco.TexcontactsheetCommand)
	TexcropCommand          = cliassemble2.FromKit(texcr.TexcropCommand)
	TexcrtCommand           = cliassemble2.FromKit(texcr.TexcrtCommand)
	TexcubemapCommand       = cliassemble2.FromKit(texcu.TexcubemapCommand)
	TexcurvatureCommand     = cliassemble2.FromKit(texcu.TexcurvatureCommand)
	TexcurvesCommand        = cliassemble2.FromKit(texcu.TexcurvesCommand)
	TexdelightCommand       = cliassemble2.FromKit(texd.TexdelightCommand)
	TexdetailCommand        = cliassemble2.FromKit(texd.TexdetailCommand)
	TexdiffCommand          = cliassemble2.FromKit(texd.TexdiffCommand)
	TexedgeCommand          = cliassemble2.FromKit(texe.TexedgeCommand)
	TexembossCommand        = cliassemble2.FromKit(texe.TexembossCommand)
	TexemissiveCommand      = cliassemble2.FromKit(texe.TexemissiveCommand)
	TexflipCommand          = cliassemble2.FromKit(texf.TexflipCommand)
	texgammaCommand         = cliassemble2.FromKit(texg.TexgammaCommand)
	TexglitchCommand        = cliassemble2.FromKit(texg.TexglitchCommand)
	texgradeCommand         = cliassemble2.FromKit(texg.TexgradeCommand)
	TexgradientmapCommand   = cliassemble2.FromKit(texg.TexgradientmapCommand)
	TexgrayscaleCommand     = cliassemble2.FromKit(texg.TexgrayscaleCommand)
	TexhaldCommand          = cliassemble2.FromKit(texh.TexhaldCommand)
	TexhalftoneCommand      = cliassemble2.FromKit(texh.TexhalftoneCommand)
	Texheight2normalCommand = cliassemble2.FromKit(texh.Texheight2normalCommand)
	TexheightbakeCommand    = cliassemble2.FromKit(texh.TexheightbakeCommand)
	TexheightblendCommand   = cliassemble2.FromKit(texh.TexheightblendCommand)
	texhistCommand          = cliassemble2.FromKit(texh.TexhistCommand)
	TexlayerCommand         = cliassemble2.FromKit(texl.TexlayerCommand)
	TexlevelsCommand        = cliassemble2.FromKit(texl.TexlevelsCommand)
	texlutCommand           = cliassemble2.FromKit(texl.TexlutCommand)
	texmaskCommand          = cliassemble2.FromKit(texma.TexmaskCommand)
	TexmedianCommand        = cliassemble2.FromKit(texme.TexmedianCommand)
	Texmetal2specCommand    = cliassemble2.FromKit(texme.Texmetal2specCommand)
	TexmetallicCommand      = cliassemble2.FromKit(texme.TexmetallicCommand)
	TexminimapCommand       = cliassemble2.FromKit(texmi.TexminimapCommand)
	TexmipCommand           = cliassemble2.FromKit(texmi.TexmipCommand)
	TexmosaicCommand        = cliassemble2.FromKit(texmo.TexmosaicCommand)
	Texnormal2aoCommand     = cliassemble2.FromKit(texn.Texnormal2aoCommand)
	Texnormal2heightCommand = cliassemble2.FromKit(texn.Texnormal2heightCommand)
	TexnormalblendCommand   = cliassemble2.FromKit(texn.TexnormalblendCommand)
	TexnormalfixCommand     = cliassemble2.FromKit(texn.TexnormalfixCommand)
	TexormpackCommand       = cliassemble2.FromKit(texo.TexormpackCommand)
	Texoutline2dCommand     = cliassemble2.FromKit(texo.Texoutline2dCommand)
	texoutlineCommand       = cliassemble2.FromKit(texo.TexoutlineCommand)
	TexpaletteswapCommand   = cliassemble2.FromKit(texpa.TexpaletteswapCommand)
	TexpixelateCommand      = cliassemble2.FromKit(texpi.TexpixelateCommand)
	TexpixelscaleCommand    = cliassemble2.FromKit(texpi.TexpixelscaleCommand)
	TexpremulCommand        = cliassemble2.FromKit(texpr.TexpremulCommand)
	texquantizeCommand      = cliassemble2.FromKit(texq.TexquantizeCommand)
	TexrotateCommand        = cliassemble2.FromKit(texr.TexrotateCommand)
	TexroughnessCommand     = cliassemble2.FromKit(texr.TexroughnessCommand)
	TexsdfCommand           = cliassemble2.FromKit(texsd.TexsdfCommand)
	texseamlessCommand      = cliassemble2.FromKit(texse.TexseamlessCommand)
	TexshadowCommand        = cliassemble2.FromKit(texsh.TexshadowCommand)
	texsheetCommand         = cliassemble2.FromKit(texsh.TexsheetCommand)
	TexsliceCommand         = cliassemble2.FromKit(texsl.TexsliceCommand)
	Texspec2metalCommand    = cliassemble2.FromKit(texsp.Texspec2metalCommand)
	TexspritetintCommand    = cliassemble2.FromKit(texsp.TexspritetintCommand)
	TexsrgbCommand          = cliassemble2.FromKit(texsr.TexsrgbCommand)
	texstampCommand         = cliassemble2.FromKit(texst.TexstampCommand)
	TexstatsCommand         = cliassemble2.FromKit(texst.TexstatsCommand)
	TexswirlCommand         = cliassemble2.FromKit(texsw.TexswirlCommand)
	TexsynthCommand         = cliassemble2.FromKit(texsy.TexsynthCommand)
	TexthresholdCommand     = cliassemble2.FromKit(text.TexthresholdCommand)
	TextransformCommand     = cliassemble2.FromKit(text.TextransformCommand)
	TextrimCommand          = cliassemble2.FromKit(text.TextrimCommand)
	TexunpackCommand        = cliassemble2.FromKit(texu.TexunpackCommand)
	TexvignetteCommand      = cliassemble2.FromKit(texv.TexvignetteCommand)
	TexwarpCommand          = cliassemble2.FromKit(texw.TexwarpCommand)
	TexweatherCommand       = cliassemble2.FromKit(texw.TexweatherCommand)
)
