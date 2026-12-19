// Command modelview demonstrates embedding 3D models in an NSGo interface with
// github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview.
//
// Run from apps/kiln:
//
//	go run ./examples/modelview
//	go run ./examples/modelview -mode canvas
//	go run ./examples/modelview -mode grid
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview"
)

//go:embed assets/*
var embeddedAssets embed.FS

type sampleModel struct {
	title  string
	source string
	bg     core.Color
	angle  modelview.Angle
}

var fourFormats = []sampleModel{
	{title: "CAD", source: "dial.cad.yaml", bg: core.RGB(0xfde68a), angle: modelview.Angle{Azimuth: 35, Elevation: 24}},
	{title: "Sculpt", source: "clay_bird.sculpt.yaml", bg: core.RGB(0xbae6fd), angle: modelview.Angle{Azimuth: 42, Elevation: 18}},
	{title: "Assembly", source: "totem.assembly.yaml", bg: core.RGB(0xbbf7d0), angle: modelview.Angle{Azimuth: 32, Elevation: 20}},
	{title: "GLB", source: "goggles.glb", bg: core.RGB(0xfbcfe8), angle: modelview.Angle{Azimuth: 28, Elevation: 16}},
}

func main() {
	modeFlag := flag.String("mode", "formats", "view mode: formats, canvas, or grid")
	spinFlag := flag.Bool("spin", false, "enable spinning on live showcase models")
	scaleFlag := flag.Float64("scale", 1.15, "initial zoom scale for -mode canvas")
	flag.Parse()

	assetFS, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		fmt.Fprintf(os.Stderr, "modelview example: %v\n", err)
		os.Exit(1)
	}
	cacheDir := filepath.Join(os.TempDir(), "kiln-modelview-example-cache")

	nsgo.Run(
		func(cx *core.Scope) core.Node {
			desktop.SetTitle(cx, "Kiln modelview example")
			modeSig := core.NewSignal(cx, *modeFlag)
			spinSig := core.NewSignal(cx, *spinFlag)
			angleSig := core.NewSignal(cx, "")
			scaleSig := core.NewSignal(cx, float32(*scaleFlag))
			panXSig := core.NewSignal(cx, float32(28))
			panYSig := core.NewSignal(cx, float32(16))

			header := core.View{
				Style: core.Style{
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifySpaceBetween,
					FlexShrink:     core.NoShrink,
					Background:     core.RGB(0x181c24),
					Padding:        core.Edges{Top: 10, Right: 16, Bottom: 10, Left: 16},
					Gap:            8,
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, Gap: 8},
						Children: []core.Node{
							navButton("Formats", func() bool { return modeSig.Get() == "formats" }, func() { modeSig.Set("formats") }),
							navButton("Scaled & Clipped", func() bool { return modeSig.Get() == "canvas" }, func() { modeSig.Set("canvas") }),
							navButton("20 Models", func() bool { return modeSig.Get() == "grid" }, func() { modeSig.Set("grid") }),
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return angleSig.Get() },
								Style:       core.Style{FontSize: 12, Color: core.RGB(0x94a3b8)},
							},
							navButton("Spin", func() bool { return spinSig.Get() }, func() { spinSig.Set(!spinSig.GetUntracked()) }),
						},
					},
				},
			}

			body := core.View{
				Style: core.Style{FlexGrow: 1, Background: core.RGB(0x0f172a)},
				Children: []core.Node{
					core.Show{
						When: func() bool { return modeSig.Get() == "formats" },
						Then: func(*core.Scope) core.Node {
							return formatsView(assetFS, cacheDir, spinSig, angleSig)
						},
					},
					core.Show{
						When: func() bool { return modeSig.Get() == "canvas" },
						Then: func(*core.Scope) core.Node {
							return scaledClippedCanvasView(assetFS, cacheDir, spinSig, scaleSig, panXSig, panYSig)
						},
					},
					core.Show{
						When: func() bool { return modeSig.Get() == "grid" },
						Then: func(*core.Scope) core.Node {
							return twentyModelsGridView(assetFS, cacheDir)
						},
					},
				},
			}

			return core.View{
				Style: core.Style{
					FlexGrow:   1,
					Direction:  core.Column,
					Background: core.RGB(0x0f172a),
				},
				Children: []core.Node{header, body},
			}
		},
		nsgo.WindowSize(1040, 680),
	)
}

func formatsView(assetFS fs.FS, cacheDir string, spinSig *core.Signal[bool], angleSig *core.Signal[string]) core.Node {
	cards := make([]core.Node, 0, len(fourFormats))
	for _, m := range fourFormats {
		item := m
		a := item.angle
		cards = append(cards, core.View{
			Style: core.Style{
				Width:        core.Pt(220),
				Height:       core.Pt(270),
				Direction:    core.Column,
				Background:   item.bg,
				CornerRadius: 24,
				Overflow:     core.Hidden,
				Padding:      core.Edges{Top: 12, Right: 12, Bottom: 12, Left: 12},
			},
			Children: []core.Node{
				core.Text{
					Content: item.title,
					Style: core.Style{
						FontSize:   14,
						FontWeight: core.FontWeightSemibold,
						Color:      core.RGB(0x1e293b),
					},
				},
				modelview.Props{
					FS:          assetFS,
					Source:      item.source,
					Angle:       &a,
					SpinFunc:    func() bool { return spinSig.Get() },
					Interactive: true,
					CacheDir:    cacheDir,
					Style:       core.Style{FlexGrow: 1},
					OnDragEnd: func(ang modelview.Angle) {
						angleSig.Set(fmt.Sprintf("%s: az=%.0f° el=%.0f°", item.title, ang.Azimuth, ang.Elevation))
					},
				},
			},
		})
	}
	return core.View{
		Style: core.Style{
			FlexGrow:       1,
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Gap:            24,
			Padding:        core.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24},
		},
		Children: cards,
	}
}

func scaledClippedCanvasView(
	assetFS fs.FS,
	cacheDir string,
	spinSig *core.Signal[bool],
	scaleSig, panXSig, panYSig *core.Signal[float32],
) core.Node {
	controls := core.View{
		Style: core.Style{
			Direction:  core.Row,
			Gap:        8,
			Padding:    core.Edges{Top: 10, Right: 16, Bottom: 10, Left: 16},
			FlexShrink: core.NoShrink,
		},
		Children: []core.Node{
			navButton("Zoom 0.8×", func() bool { return scaleSig.Get() < 0.9 }, func() { scaleSig.Set(0.8) }),
			navButton("Zoom 1.15×", func() bool { return scaleSig.Get() >= 0.9 && scaleSig.Get() <= 1.25 }, func() { scaleSig.Set(1.15) }),
			navButton("Zoom 1.4×", func() bool { return scaleSig.Get() > 1.25 && scaleSig.Get() < 2.2 }, func() { scaleSig.Set(1.4) }),
			navButton("Zoom 3×", func() bool { return scaleSig.Get() >= 2.2 }, func() { scaleSig.Set(3.0) }),
			navButton("Pan +", func() bool { return false }, func() {
				panXSig.Set(panXSig.GetUntracked() + 30)
				panYSig.Set(panYSig.GetUntracked() + 15)
			}),
			navButton("Reset", func() bool { return false }, func() {
				scaleSig.Set(1.15)
				panXSig.Set(28)
				panYSig.Set(16)
			}),
		},
	}

	// Clipped rounded cards inside a scaled and panned canvas parent, mixing
	// resting still models and live spinning models. The last two cards scale
	// the modelview larger than the rounded frame so the clipped corners visibly
	// trim both still and live GPU surfaces.
	makeCard := func(m sampleModel, liveSpin, cropCorner bool) core.Node {
		a := m.angle
		mvStyle := core.Style{FlexGrow: 1}
		if cropCorner {
			mvStyle = core.Style{
				Position: core.Absolute,
				Top:      core.Pt(-45),
				Left:     core.Pt(-45),
				Width:    core.Pt(290),
				Height:   core.Pt(290),
			}
		}
		return core.View{
			Style: core.Style{
				Width:        core.Pt(200),
				Height:       core.Pt(200),
				Background:   m.bg,
				CornerRadius: 56,
				Overflow:     core.Hidden,
			},
			Children: []core.Node{
				modelview.Props{
					FS:               assetFS,
					Source:           m.source,
					Angle:            &a,
					SpinFunc:         func() bool { return liveSpin || spinSig.Get() },
					DisplayScaleFunc: func() float32 { return scaleSig.Get() },
					Interactive:      true,
					CacheDir:         cacheDir,
					Style:            mvStyle,
				},
			},
		}
	}

	viewport := core.View{
		Style: core.Style{
			FlexGrow:     1,
			Overflow:     core.Hidden,
			Background:   core.RGB(0x1e293b),
			Margin:       core.Edges{Top: 0, Right: 16, Bottom: 16, Left: 16},
			CornerRadius: 16,
		},
		Children: []core.Node{
			core.View{
				StyleFunc: func() core.Style {
					s := scaleSig.Get()
					return core.Style{
						Position:  core.Absolute,
						Top:       core.Pt(40),
						Left:      core.Pt(40),
						Direction: core.Row,
						Gap:       24,
						Transform: core.Transform{
							TranslateX: core.Points(panXSig.Get()),
							TranslateY: core.Points(panYSig.Get()),
							ScaleX:     s,
							ScaleY:     s,
						},
					}
				},
				Children: []core.Node{
					makeCard(fourFormats[0], false, false),
					makeCard(fourFormats[1], true, false),
					makeCard(fourFormats[2], false, true),
					makeCard(fourFormats[3], true, true),
				},
			},
		},
	}

	return core.View{
		Style:    core.Style{FlexGrow: 1, Direction: core.Column},
		Children: []core.Node{controls, viewport},
	}
}

func twentyModelsGridView(assetFS fs.FS, cacheDir string) core.Node {
	palette := []core.Color{
		core.RGB(0xfde68a),
		core.RGB(0xbae6fd),
		core.RGB(0xbbf7d0),
		core.RGB(0xfbcfe8),
		core.RGB(0xddd6fe),
	}
	cards := make([]core.Node, 0, 20)
	for i := range 20 {
		m := fourFormats[i%len(fourFormats)]
		a := modelview.Angle{
			Azimuth:   float32(20 + i*18),
			Elevation: float32(14 + (i%4)*6),
		}
		cards = append(cards, core.View{
			Style: core.Style{
				Width:        core.Pt(180),
				Height:       core.Pt(190),
				Background:   palette[i%len(palette)],
				CornerRadius: 20,
				Overflow:     core.Hidden,
				Padding:      core.Edges{Top: 8, Right: 8, Bottom: 8, Left: 8},
			},
			Children: []core.Node{
				modelview.Props{
					FS:          assetFS,
					Source:      m.source,
					Angle:       &a,
					Interactive: true,
					CacheDir:    cacheDir,
					Style:       core.Style{FlexGrow: 1},
				},
			},
		})
	}
	return core.Scroll{
		Style: core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Direction: core.Row,
					Wrap:      core.Wrap,
					Gap:       16,
					Padding:   core.Edges{Top: 20, Right: 20, Bottom: 20, Left: 20},
				},
				Children: cards,
			},
		},
	}
}

func navButton(label string, active func() bool, onPress func()) core.Node {
	return base.Button{
		NoFocus:  true,
		Selected: active,
		OnPress:  func(core.PressEvent) { onPress() },
		StyleFunc: func() core.Style {
			bg := core.RGB(0x334155)
			if active() {
				bg = core.RGB(0x3b82f6)
			}
			return core.Style{
				Background:   bg,
				CornerRadius: 6,
				Padding:      core.Edges{Top: 6, Right: 12, Bottom: 6, Left: 12},
			}
		},
		Children: []core.Node{
			core.Text{
				Content: label,
				Style:   core.Style{FontSize: 13, FontWeight: core.FontWeightMedium, Color: core.RGB(0xf8fafc)},
			},
		},
	}
}
