package viewport

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/gpu"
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

// View mounts the interactive 3D viewport for state using NSGo's GPU view,
// automatically falling back to CPU software rendering when hardware GPU is unavailable.
func View(cx *core.Scope, state *State) core.Node {
	if state != nil && state.Asset != nil {
		desktop.SetTitle(cx, state.Asset.DisplayName()+" — kiln-preview")
	}

	cx.OnKey("r", func() { state.ResetCamera() })
	cx.OnKey("f", func() { state.ResetCamera() })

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
		softMode.Set(soft)
		if soft {
			softRev.Set(rev)
		}
	})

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
			cam, rev := state.SceneCamera(float32(size.Width), float32(size.Height))
			img, ver, err := softR.Render(cam, rev, w, h)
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

	return gpu.View(cx, gpu.ViewProps{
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
			cam, rev := state.SceneCamera(float32(w), float32(h))
			if _, err := gpuR.Render(f, cam, rev, w, h); err != nil {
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
}
