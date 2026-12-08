package viewport

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/kiln-app/apps/preview/internal/camera"
)

type dragMode int

const (
	dragNone dragMode = iota
	dragOrbit
	dragPan
)

type gestureState struct {
	mode      dragMode
	button    core.MouseButton
	lastPos   core.Point
	pinchLast float32
}

var (
	barBgColor       = core.RGB(0x1f232b)
	barBorderColor   = core.RGB(0x323844)
	btnBgColor       = core.RGB(0x2b303b)
	btnHoverColor    = core.RGB(0x353c4a)
	btnActiveColor   = core.RGB(0x3b6ea8)
	btnTextColor     = core.RGB(0xd8dee9)
	btnActiveText    = core.RGB(0xffffff)
	dividerColor     = core.RGB(0x3a4150)
	timeTextColor    = core.RGB(0xa8b2c3)
	maxAnimStepDelta = 100 * time.Millisecond
)

// View mounts the interactive 3D viewport and minimal inspection controls for state.
func View(cx *core.Scope, state *State) core.Node {
	if state != nil && state.Asset != nil {
		desktop.SetTitle(cx, state.Asset.DisplayName()+" — kiln-preview")
	}

	// Keyboard shortcuts.
	cx.OnKey("r", func() { state.ResetCamera() })
	cx.OnKey("f", func() { state.ResetCamera() })
	for _, p := range camera.AllPresets {
		preset := p
		cx.OnKey(preset.Key(), func() { state.ApplyPreset(preset) })
	}
	cx.OnKey("o", func() { state.ToggleOrthographic() })
	cx.OnKey("g", func() { state.ToggleGrid() })
	cx.OnKey("l", func() { state.ToggleStudioLighting() })
	if state.HasAnimation() {
		cx.OnKey("space", func() { state.TogglePlayback() })
	}

	initPreset, initOrtho, initOpts, initPlay := state.UISnapshot()
	presetSig := core.NewSignal(cx, initPreset)
	orthoSig := core.NewSignal(cx, initOrtho)
	shadingSig := core.NewSignal(cx, initOpts.Shading)
	gridSig := core.NewSignal(cx, initOpts.ShowGrid)
	studioSig := core.NewSignal(cx, initOpts.StudioLighting)
	playingSig := core.NewSignal(cx, initPlay.Playing)
	animTimeSig := core.NewSignal(cx, initPlay.Time)

	softRev := core.NewSignal(cx, uint64(0))
	softMode := core.NewSignal(cx, !cx.Env().SupportsGPU())
	if !cx.Env().SupportsGPU() {
		state.SetSoftwareFallback(true)
	}

	state.SetUpdateHook(func() {
		if cx.Disposed() {
			return
		}
		_, rev, soft := state.Snapshot()
		p, ortho, opts, play := state.UISnapshot()
		cx.Batch(func() {
			presetSig.Set(p)
			orthoSig.Set(ortho)
			shadingSig.Set(opts.Shading)
			gridSig.Set(opts.ShowGrid)
			studioSig.Set(opts.StudioLighting)
			playingSig.Set(play.Playing)
			animTimeSig.Set(play.Time)
			softMode.Set(soft)
			if soft {
				softRev.Set(rev)
			}
		})
	})

	// Drive animation playback via RequestAnimationFrame while playing.
	if state.HasAnimation() {
		cx.Effect(func() {
			if !playingSig.Get() {
				return
			}
			var (
				lastFrame time.Time
				stopRAF   func()
				loop      func(at time.Time)
			)
			loop = func(at time.Time) {
				if cx.Disposed() || !playingSig.Get() {
					return
				}
				if !lastFrame.IsZero() {
					dt := at.Sub(lastFrame)
					if dt > maxAnimStepDelta {
						dt = maxAnimStepDelta
					}
					if dt > 0 {
						state.StepAnimation(dt)
					}
				}
				lastFrame = at
				if !cx.Disposed() && playingSig.Get() {
					stopRAF = cx.RequestAnimationFrame(loop)
				}
			}
			stopRAF = cx.RequestAnimationFrame(loop)
			cx.Cleanup(func() {
				if stopRAF != nil {
					stopRAF()
					stopRAF = nil
				}
			})
		})
	}

	var (
		gpuR  *GPURenderer
		softR *SoftwareRenderer
		gest  gestureState
	)
	if state != nil && state.Asset != nil && state.Asset.Scene != nil {
		softR = NewSoftwareRenderer(state.Asset.Scene)
	}

	dropGPU := func(fallback bool) {
		_ = gpuR.Close()
		gpuR = nil
		if fallback {
			state.SetSoftwareFallback(true)
		}
	}

	cx.Cleanup(func() {
		state.SetUpdateHook(nil)
		_ = gpuR.Close()
		gpuR = nil
		_ = softR.Close()
		softR = nil
	})

	overlayStyle := core.Style{
		Position: core.Absolute,
		Top:      core.Pt(0),
		Right:    core.Pt(0),
		Bottom:   core.Pt(0),
		Left:     core.Pt(0),
	}

	softwareCanvas := core.Canvas{
		TestID: "kiln-preview-software-canvas",
		Label:  "3D Preview Software Fallback",
		Style:  overlayStyle,
		Draw: func(d *core.Drawing, size core.Size) {
			if !softMode.Get() || softR == nil {
				return
			}
			_ = softRev.Get()
			w, h := int(size.Width), int(size.Height)
			if w <= 0 || h <= 0 {
				return
			}
			cam, rev, opts := state.RenderSnapshot(float32(size.Width), float32(size.Height))
			img, ver, err := softR.Render(cam, rev, w, h, opts)
			if err != nil || img == nil {
				return
			}
			d.DrawImageIn(core.ImageSource{Pixels: img, Version: ver}, 0, 0, float32(size.Width), float32(size.Height))
		},
	}

	inputOverlay := core.View{
		TestID: "kiln-preview-input",
		Style:  overlayStyle,
		OnLayout: func(b core.Bounds) {
			state.SetSize(float32(b.Size.Width), float32(b.Size.Height))
		},
		OnMouseDown: func(ev core.MouseButtonEvent) {
			switch ev.Button {
			case core.MouseButtonLeft:
				if ev.Modifiers.Shift {
					gest.mode = dragPan
				} else {
					gest.mode = dragOrbit
				}
				gest.button = ev.Button
				gest.lastPos = ev.Position
			case core.MouseButtonMiddle, core.MouseButtonRight:
				gest.mode = dragPan
				gest.button = ev.Button
				gest.lastPos = ev.Position
			}
		},
		OnMouseMove: func(ev core.MouseEvent) {
			if gest.mode == dragNone {
				return
			}
			if ev.PressedButton != gest.button {
				gest.mode = dragNone
				return
			}
			dx := float32(ev.Position.X - gest.lastPos.X)
			dy := float32(ev.Position.Y - gest.lastPos.Y)
			gest.lastPos = ev.Position
			switch gest.mode {
			case dragOrbit:
				state.OrbitPixels(dx, dy)
			case dragPan:
				state.PanPixels(dx, dy)
			}
		},
		OnMouseUp: func(ev core.MouseButtonEvent) {
			if ev.Button == gest.button {
				gest.mode = dragNone
			}
		},
		OnWheel: func(ev core.WheelEvent) {
			if ev.Touchpad {
				if ev.Modifiers.Control || ev.Modifiers.Platform {
					state.ZoomWheel(float32(ev.Delta.Y))
				} else {
					state.PanPixels(float32(ev.Delta.X), float32(ev.Delta.Y))
				}
				return
			}
			state.ZoomWheel(float32(ev.Delta.Y))
		},
		OnPinch: func(ev core.GestureEvent) {
			switch ev.Phase {
			case core.GestureBegan:
				gest.pinchLast = ev.Value
			case core.GestureChanged, core.GestureEnded:
				if gest.pinchLast > 0 && ev.Value > 0 {
					state.ZoomBy(ev.Value / gest.pinchLast)
				}
				gest.pinchLast = ev.Value
				if ev.Phase == core.GestureEnded {
					gest.pinchLast = 0
				}
			default:
				gest.pinchLast = 0
			}
		},
	}

	gpuViewport := gpu.View(cx, gpu.ViewProps{
		TestID:      "kiln-preview-gpu",
		Label:       "3D Preview Viewport",
		DepthFormat: depthFormat,
		Style:       core.Style{FlexGrow: 1, Background: defaultClearColor},
		Children:    []core.Node{softwareCanvas, inputOverlay},
		OnReady: func(dev *gpu.Device) {
			_ = gpuR.Close()
			gpuR = nil
			if state == nil || state.Asset == nil || state.Asset.Scene == nil {
				return
			}
			r, err := NewGPURenderer(dev, state.Asset.Scene.Built())
			if err != nil {
				dropGPU(true)
				return
			}
			gpuR = r
			state.SetSoftwareFallback(false)
		},
		OnFrame: func(f *gpu.Frame) {
			if gpuR == nil || f == nil {
				return
			}
			w, h := f.Size()
			if w <= 0 || h <= 0 {
				return
			}
			cam, rev, opts := state.RenderSnapshot(float32(w), float32(h))
			if _, err := gpuR.Render(f, cam, rev, w, h, opts); err != nil {
				dropGPU(true)
			}
		},
		OnDeviceLost: func(gpu.DeviceLostEvent) {
			dropGPU(true)
		},
		OnError: func(err gpu.Error) {
			if err.Code == gpu.ErrUnsupported || gpuR == nil {
				dropGPU(true)
			}
		},
	})

	toolbar := buildToolbar(state, presetSig, orthoSig, shadingSig, gridSig, studioSig)

	children := []core.Node{toolbar, gpuViewport}
	if state.HasAnimation() {
		children = append(children, buildPlaybackBar(state, playingSig, animTimeSig, initPlay.Duration))
	}

	return core.View{
		TestID: "kiln-preview-root",
		Style: core.Style{
			FlexGrow:   1,
			Direction:  core.Column,
			Background: defaultClearColor,
		},
		Children: children,
	}
}

func buildToolbar(
	state *State,
	presetSig *core.Signal[camera.Preset],
	orthoSig *core.Signal[bool],
	shadingSig *core.Signal[ShadingMode],
	gridSig *core.Signal[bool],
	studioSig *core.Signal[bool],
) core.Node {
	var left []core.Node
	for _, p := range camera.AllPresets {
		preset := p
		left = append(left, toolbarButton(
			"kiln-preview-view-"+strings.ToLower(strings.ReplaceAll(preset.Label(), "/", "")),
			func() string { return preset.Label() },
			func() bool { return presetSig.Get() == preset },
			func() { state.ApplyPreset(preset) },
		))
	}
	left = append(left, toolbarDivider())
	left = append(left, toolbarButton(
		"kiln-preview-projection",
		func() string {
			if orthoSig.Get() {
				return "Ortho"
			}
			return "Persp"
		},
		func() bool { return orthoSig.Get() },
		func() { state.ToggleOrthographic() },
	))

	var right []core.Node
	for _, m := range AllShadingModes {
		mode := m
		right = append(right, toolbarButton(
			"kiln-preview-shading-"+strings.ToLower(mode.Label()),
			func() string { return mode.Label() },
			func() bool { return shadingSig.Get() == mode },
			func() { state.SetShading(mode) },
		))
	}
	right = append(right, toolbarDivider())
	right = append(right, toolbarButton(
		"kiln-preview-grid",
		func() string { return "Grid" },
		func() bool { return gridSig.Get() },
		func() { state.ToggleGrid() },
	))
	right = append(right, toolbarButton(
		"kiln-preview-studio",
		func() string { return "Studio" },
		func() bool { return studioSig.Get() },
		func() { state.ToggleStudioLighting() },
	))

	return core.View{
		TestID: "kiln-preview-toolbar",
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			FlexShrink:     core.NoShrink,
			Background:     barBgColor,
			Padding:        core.Edges{Top: 6, Right: 10, Bottom: 6, Left: 10},
			Gap:            8,
			Borders:        core.Edges{Bottom: 1},
			BorderColors:   core.EdgeColors{Bottom: barBorderColor},
		},
		Children: []core.Node{
			core.View{
				Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4},
				Children: left,
			},
			core.View{
				Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4},
				Children: right,
			},
		},
	}
}

func buildPlaybackBar(
	state *State,
	playingSig *core.Signal[bool],
	animTimeSig *core.Signal[time.Duration],
	duration time.Duration,
) core.Node {
	durSec := duration.Seconds()
	if durSec <= 0 {
		durSec = 1
	}
	return core.View{
		TestID: "kiln-preview-playback",
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			FlexShrink:   core.NoShrink,
			Background:   barBgColor,
			Padding:      core.Edges{Top: 6, Right: 12, Bottom: 6, Left: 12},
			Gap:          10,
			Borders:      core.Edges{Top: 1},
			BorderColors: core.EdgeColors{Top: barBorderColor},
		},
		Children: []core.Node{
			toolbarButton(
				"kiln-preview-anim-toggle",
				func() string {
					if playingSig.Get() {
						return "Pause"
					}
					return "Play"
				},
				func() bool { return playingSig.Get() },
				func() { state.TogglePlayback() },
			),
			ui.Slider{
				TestID: "kiln-preview-anim-scrub",
				Label:  "Animation Timeline",
				Min:    0,
				Max:    durSec,
				Value:  func() float64 { return animTimeSig.Get().Seconds() },
				OnChange: func(v float64) {
					state.SeekAnimation(time.Duration(v * float64(time.Second)))
				},
				Style: core.Style{FlexGrow: 1},
			},
			ui.Tabular(core.Text{
				TestID: "kiln-preview-anim-time",
				ContentFunc: func() string {
					return fmt.Sprintf("%.2fs / %.2fs", animTimeSig.Get().Seconds(), duration.Seconds())
				},
				Style: core.Style{
					FontSize:   12,
					Color:      timeTextColor,
					FlexShrink: core.NoShrink,
				},
			}),
		},
	}
}

func toolbarButton(testID string, label func() string, active func() bool, onPress func()) core.Node {
	return base.Button{
		TestID:   testID,
		NoFocus:  true,
		Selected: active,
		OnPress:  func(core.PressEvent) { onPress() },
		StyleFunc: func() core.Style {
			bg := btnBgColor
			if active() {
				bg = btnActiveColor
			}
			return core.Style{
				Background:   bg,
				CornerRadius: 4,
				Padding:      core.Edges{Top: 4, Right: 8, Bottom: 4, Left: 8},
				AlignItems:   core.AlignCenter,
				Hover:        &core.Style{Background: btnHoverColor},
			}
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: label,
				StyleFunc: func() core.Style {
					col := btnTextColor
					if active() {
						col = btnActiveText
					}
					return core.Style{
						FontSize:   12,
						FontWeight: core.FontWeightMedium,
						Color:      col,
					}
				},
			},
		},
	}
}

func toolbarDivider() core.Node {
	return core.View{
		Style: core.Style{
			Width:      core.Pt(1),
			Height:     core.Pt(16),
			Background: dividerColor,
			Margin:     core.Edges{Left: 2, Right: 2},
		},
	}
}
