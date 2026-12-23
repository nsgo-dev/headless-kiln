package viewport

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/camera"
)

var (
	defaultClearColor = core.RGB(0x282c34)
	barBgColor        = core.RGB(0x1f232b)
	subBarBgColor     = core.RGB(0x1b1f27)
	barBorderColor    = core.RGB(0x323844)
	btnBgColor        = core.RGB(0x2b303b)
	btnHoverColor     = core.RGB(0x353c4a)
	btnActiveColor    = core.RGB(0x3b6ea8)
	btnTextColor      = core.RGB(0xd8dee9)
	btnActiveText     = core.RGB(0xffffff)
	dividerColor      = core.RGB(0x3a4150)
	timeTextColor     = core.RGB(0xa8b2c3)
	hudBgColor        = core.RGBA(0x161920, 0.84)
	hudBorderColor    = core.RGB(0x323844)
	hudTextColor      = core.RGB(0xd8dee9)
	errBgColor        = core.RGBA(0x3b161c, 0.92)
	errBorderColor    = core.RGB(0xa63c49)
	errTextColor      = core.RGB(0xf9d8dc)
	errBtnHoverColor  = core.RGB(0x6b242e)
	maxAnimStepDelta  = 100 * time.Millisecond
	statusAutoClear   = 3 * time.Second
)

// windowTitle names the asset state shows.
func windowTitle(state *State) string { return state.DisplayName() + " — kiln-preview" }

func isGPUCapableShading(m ShadingMode) bool {
	switch m {
	case ShadingMatCap, ShadingUV, ShadingFaceOrientation, ShadingAO, ShadingWeights:
		return false
	default:
		return true
	}
}

// View mounts the interactive 3D viewport (backed by pkg/modelview) and minimal
// inspection controls for state.
func View(cx *core.Scope, state *State) core.Node {
	title := ""
	if state != nil {
		title = windowTitle(state)
		desktop.SetTitle(cx, title)
	}

	var (
		statusTimer *time.Timer
		statusGen   atomic.Uint64
	)
	scheduleStatusClear := func() {
		gen := statusGen.Add(1)
		if statusTimer != nil {
			statusTimer.Stop()
		}
		statusTimer = time.AfterFunc(statusAutoClear, func() {
			if statusGen.Load() != gen {
				return
			}
			state.ClearStatus()
		})
	}
	triggerScreenshot := func() {
		go func() {
			_, err := state.CaptureScreenshot("")
			if err != nil {
				state.SetReloadError(err, nil)
				return
			}
			scheduleStatusClear()
		}()
	}

	// Keyboard shortcuts.
	cx.OnKey("r", func() { state.ResetCamera() })
	cx.OnKey("f", func() { state.ResetCamera() })
	for _, p := range camera.AllPresets {
		preset := p
		cx.OnKey(preset.Key(), func() { state.ApplyPreset(preset) })
	}
	cx.OnKey("o", func() { state.ToggleOrthographic() })
	cx.OnKey("t", func() { state.ToggleTurntable() })
	cx.OnKey("g", func() { state.ToggleGrid() })
	cx.OnKey("w", func() { state.ToggleWireframe() })
	cx.OnKey("b", func() { state.ToggleBounds() })
	cx.OnKey("k", func() { state.ToggleSkeleton() })
	cx.OnKey("c", func() { state.ToggleColliders() })
	cx.OnKey("i", func() { state.ToggleStats() })
	cx.OnKey("l", func() { state.ToggleStudioLighting() })
	cx.OnKey("z", func() { state.CycleShading() })
	cx.OnKey("m", func() { state.SelectOrCycleMatCap() })
	cx.OnKey("u", func() { state.SetShading(ShadingUV) })
	cx.OnKey("v", func() { state.SetShading(ShadingFaceOrientation) })
	cx.OnKey("n", func() { state.SetShading(ShadingNormal) })
	cx.OnKey("p", triggerScreenshot)
	cx.OnKey("space", func() { state.TogglePlayback() })
	cx.OnKey("left", func() { state.StepFrame(-1) })
	cx.OnKey("right", func() { state.StepFrame(1) })
	cx.OnKey("[", func() { state.PrevClip() })
	cx.OnKey("]", func() { state.NextClip() })
	cx.OnKey("escape", func() { state.DismissReloadError() })

	initPreset, initOrtho, initOpts, initPlay := state.UISnapshot()
	initErrLines, initErrVisible := state.ReloadErrorSnapshot()
	initStatus := state.StatusSnapshot()
	initStatsHUD := ""
	if initOpts.ShowStats {
		initStatsHUD = state.Stats().FormatHUD()
	}

	presetSig := core.NewSignal(cx, initPreset)
	orthoSig := core.NewSignal(cx, initOrtho)
	turntableSig := core.NewSignal(cx, initOpts.Turntable)
	shadingSig := core.NewSignal(cx, initOpts.Shading)
	matcapSig := core.NewSignal(cx, initOpts.MatCap)
	gridSig := core.NewSignal(cx, initOpts.ShowGrid)
	wireSig := core.NewSignal(cx, initOpts.ShowWireframe)
	boundsSig := core.NewSignal(cx, initOpts.ShowBounds)
	skelSig := core.NewSignal(cx, initOpts.ShowSkeleton)
	collSig := core.NewSignal(cx, initOpts.ShowColliders)
	statsSig := core.NewSignal(cx, initOpts.ShowStats)
	statsTextSig := core.NewSignal(cx, initStatsHUD)
	studioSig := core.NewSignal(cx, initOpts.StudioLighting)
	animAvailSig := core.NewSignal(cx, initPlay.Available)
	playingSig := core.NewSignal(cx, initPlay.Playing)
	animTimeSig := core.NewSignal(cx, initPlay.Time)
	animDurSig := core.NewSignal(cx, initPlay.Duration)
	animSpeedSig := core.NewSignal(cx, initPlay.Speed)
	animFrameSig := core.NewSignal(cx, initPlay.Frame)
	animTotalFramesSig := core.NewSignal(cx, initPlay.TotalFrames)
	clipNameSig := core.NewSignal(cx, initPlay.ClipName)
	clipIndexSig := core.NewSignal(cx, initPlay.ClipIndex)
	clipCountSig := core.NewSignal(cx, initPlay.ClipCount)
	statusSig := core.NewSignal(cx, initStatus)
	errTextSig := core.NewSignal(cx, strings.Join(initErrLines, "\n"))
	errVisibleSig := core.NewSignal(cx, initErrVisible)

	device := DeviceAuto
	if state != nil && state.Device != "" {
		device = state.Device
	}
	noGPU := !cx.Env().SupportsGPU()
	switch {
	case device == DeviceCPU:
		state.SetSoftwareFallback(true)
	case noGPU && device == DeviceGPU:
		state.SetReloadError(errors.New("-device gpu: this window has no hardware GPU view"), nil)
	case noGPU:
		fmt.Fprintln(os.Stderr, "kiln-preview: rendering on the software GPU: this window has no hardware GPU view")
		state.SetSoftwareFallback(true)
	}

	wantLive := func(shading ShadingMode) bool {
		if device == DeviceCPU || noGPU {
			return false
		}
		_, _, sw := state.Snapshot()
		if sw {
			return false
		}
		return isGPUCapableShading(shading)
	}

	initOrbit, _, _ := state.Snapshot()
	ctrl := modelview.NewController()
	ctrl.SetBackground(defaultClearColor)
	ctrl.SetShowSky(true)
	ctrl.SetShading(toModelViewShading(initOpts.Shading))
	ctrl.SetMatcap(string(initOpts.MatCap))
	ctrl.SetShowGrid(initOpts.ShowGrid)
	ctrl.SetShowWireframe(initOpts.ShowWireframe)
	ctrl.SetShowBounds(initOpts.ShowBounds)
	ctrl.SetShowSkeleton(initOpts.ShowSkeleton)
	ctrl.SetShowColliders(initOpts.ShowColliders)
	ctrl.SetLive(wantLive(initOpts.Shading))
	if initOpts.Scene != nil {
		ctrl.SetScene(initOpts.Scene, false)
	}
	ctrl.SetCamera(orbitToModelView(initOrbit))

	syncedSceneRev := initOpts.SceneRev
	syncedLightRev := initOpts.LightingRev
	syncedAnimRev := initOpts.AnimRev
	lastSyncedOrbit := initOrbit

	state.SetUpdateHook(func() {
		if cx.Disposed() {
			return
		}
		cx.Post(func() {
			if cx.Disposed() {
				return
			}
			p, ortho, opts, play := state.UISnapshot()
			errLines, errVisible := state.ReloadErrorSnapshot()
			status := state.StatusSnapshot()
			// kiln preview can switch the window to another asset.
			if t := windowTitle(state); t != title {
				title = t
				desktop.SetTitle(cx, title)
			}
			presetSig.Set(p)
			orthoSig.Set(ortho)
			turntableSig.Set(opts.Turntable)
			shadingSig.Set(opts.Shading)
			matcapSig.Set(opts.MatCap)
			gridSig.Set(opts.ShowGrid)
			wireSig.Set(opts.ShowWireframe)
			boundsSig.Set(opts.ShowBounds)
			skelSig.Set(opts.ShowSkeleton)
			collSig.Set(opts.ShowColliders)
			statsSig.Set(opts.ShowStats)
			if opts.ShowStats {
				statsTextSig.Set(state.Stats().FormatHUD())
			}
			studioSig.Set(opts.StudioLighting)
			animAvailSig.Set(play.Available)
			playingSig.Set(play.Playing)
			animTimeSig.Set(play.Time)
			animDurSig.Set(play.Duration)
			animSpeedSig.Set(play.Speed)
			animFrameSig.Set(play.Frame)
			animTotalFramesSig.Set(play.TotalFrames)
			clipNameSig.Set(play.ClipName)
			clipIndexSig.Set(play.ClipIndex)
			clipCountSig.Set(play.ClipCount)
			statusSig.Set(status)
			errTextSig.Set(strings.Join(errLines, "\n"))
			errVisibleSig.Set(errVisible)

			if opts.Scene != nil && opts.SceneRev != syncedSceneRev {
				ctrl.SetScene(opts.Scene, false)
				syncedSceneRev = opts.SceneRev
			}
			if opts.LightingRev != syncedLightRev {
				ctrl.NotifyLightingChanged()
				syncedLightRev = opts.LightingRev
			}
			if opts.AnimRev != syncedAnimRev {
				ctrl.NotifyPoseChanged()
				syncedAnimRev = opts.AnimRev
			}
			ctrl.SetShading(toModelViewShading(opts.Shading))
			ctrl.SetMatcap(string(opts.MatCap))
			ctrl.SetShowGrid(opts.ShowGrid)
			ctrl.SetShowWireframe(opts.ShowWireframe)
			ctrl.SetShowBounds(opts.ShowBounds)
			ctrl.SetShowSkeleton(opts.ShowSkeleton)
			ctrl.SetShowColliders(opts.ShowColliders)
			ctrl.SetLive(wantLive(opts.Shading))
			curOrbit, _, _ := state.Snapshot()
			if curOrbit != lastSyncedOrbit {
				lastSyncedOrbit = curOrbit
				ctrl.SetCamera(orbitToModelView(curOrbit))
			}
		})
	})

	// Drive animation playback via RequestAnimationFrame while playing.
	cx.Effect(func() {
		if !animAvailSig.Get() || !playingSig.Get() {
			return
		}
		var (
			lastFrame time.Time
			stopRAF   func()
			loop      func(at time.Time)
		)
		loop = func(at time.Time) {
			if cx.Disposed() || !animAvailSig.Get() || !playingSig.Get() {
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
			if !cx.Disposed() && animAvailSig.Get() && playingSig.Get() {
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

	// Drive turntable auto-spin via RequestAnimationFrame while enabled.
	cx.Effect(func() {
		if !turntableSig.Get() {
			return
		}
		var (
			lastFrame time.Time
			stopRAF   func()
			loop      func(at time.Time)
		)
		loop = func(at time.Time) {
			if cx.Disposed() || !turntableSig.Get() {
				return
			}
			if !lastFrame.IsZero() {
				dt := at.Sub(lastFrame)
				if dt > maxAnimStepDelta {
					dt = maxAnimStepDelta
				}
				if dt > 0 {
					state.StepTurntable(dt)
				}
			}
			lastFrame = at
			if !cx.Disposed() && turntableSig.Get() {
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

	cx.Cleanup(func() {
		statusGen.Add(1)
		if statusTimer != nil {
			statusTimer.Stop()
		}
		state.SetUpdateHook(nil)
	})

	errorOverlay := core.Show{
		When: func() bool { return errVisibleSig.Get() },
		Then: func(*core.Scope) core.Node {
			return buildErrorOverlay(state, errTextSig)
		},
	}
	statsOverlay := core.Show{
		When: func() bool { return statsSig.Get() },
		Then: func(*core.Scope) core.Node {
			return buildStatsOverlay(statsTextSig)
		},
	}
	statusOverlay := core.Show{
		When: func() bool { return statusSig.Get() != "" },
		Then: func(*core.Scope) core.Node {
			return buildStatusOverlay(statusSig)
		},
	}

	modelViewport := modelview.View(cx, modelview.Props{
		TestID:       "kiln-preview-viewport",
		Label:        "3D Preview Viewport",
		Controller:   ctrl,
		Interactive:  true,
		AllowPanZoom: true,
		Device:       device,
		Style:        core.Style{FlexGrow: 1, Background: defaultClearColor},
		Children:     []core.Node{statsOverlay, errorOverlay, statusOverlay},
		OnLayout: func(b core.Bounds) {
			state.SetSize(float32(b.Size.Width), float32(b.Size.Height))
		},
		OnCameraChange: func(cam modelview.OrbitCamera) {
			lastSyncedOrbit = modelViewToOrbit(cam)
			state.SyncFromModelViewCamera(cam)
		},
		OnError: func(ev modelview.ErrorEvent) {
			if ev.Err != nil {
				state.SetReloadError(ev.Err, ev.Diagnostics)
			}
		},
	})

	toolbar := buildToolbar(
		state,
		presetSig,
		orthoSig,
		turntableSig,
		gridSig,
		wireSig,
		boundsSig,
		skelSig,
		collSig,
		studioSig,
		statsSig,
		triggerScreenshot,
	)
	shadingBar := buildShadingBar(state, shadingSig, matcapSig)
	playbackBar := core.Show{
		When: func() bool { return animAvailSig.Get() },
		Then: func(*core.Scope) core.Node {
			return buildPlaybackBar(
				state,
				playingSig,
				animTimeSig,
				animDurSig,
				animSpeedSig,
				animFrameSig,
				animTotalFramesSig,
				clipNameSig,
				clipIndexSig,
				clipCountSig,
			)
		},
	}

	return core.View{
		TestID: "kiln-preview-root",
		Style: core.Style{
			FlexGrow:   1,
			Direction:  core.Column,
			Background: defaultClearColor,
		},
		Children: []core.Node{toolbar, shadingBar, modelViewport, playbackBar},
	}
}

func buildToolbar(
	state *State,
	presetSig *core.Signal[camera.Preset],
	orthoSig *core.Signal[bool],
	turntableSig *core.Signal[bool],
	gridSig *core.Signal[bool],
	wireSig *core.Signal[bool],
	boundsSig *core.Signal[bool],
	skelSig *core.Signal[bool],
	collSig *core.Signal[bool],
	studioSig *core.Signal[bool],
	statsSig *core.Signal[bool],
	onScreenshot func(),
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
	left = append(left, toolbarButton(
		"kiln-preview-turntable",
		func() string { return "Spin" },
		func() bool { return turntableSig.Get() },
		func() { state.ToggleTurntable() },
	))

	right := []core.Node{
		toolbarButton(
			"kiln-preview-grid",
			func() string { return "Grid" },
			func() bool { return gridSig.Get() },
			func() { state.ToggleGrid() },
		),
		toolbarButton(
			"kiln-preview-wire-overlay",
			func() string { return "Wire" },
			func() bool { return wireSig.Get() },
			func() { state.ToggleWireframe() },
		),
		toolbarButton(
			"kiln-preview-bounds",
			func() string { return "Bounds" },
			func() bool { return boundsSig.Get() },
			func() { state.ToggleBounds() },
		),
		toolbarButton(
			"kiln-preview-skeleton",
			func() string { return "Bones" },
			func() bool { return skelSig.Get() },
			func() { state.ToggleSkeleton() },
		),
		toolbarButton(
			"kiln-preview-colliders",
			func() string { return "Col" },
			func() bool { return collSig.Get() },
			func() { state.ToggleColliders() },
		),
		toolbarButton(
			"kiln-preview-studio",
			func() string { return "Studio" },
			func() bool { return studioSig.Get() },
			func() { state.ToggleStudioLighting() },
		),
		toolbarButton(
			"kiln-preview-stats",
			func() string { return "HUD" },
			func() bool { return statsSig.Get() },
			func() { state.ToggleStats() },
		),
		toolbarDivider(),
		toolbarButton(
			"kiln-preview-screenshot",
			func() string { return "Shot" },
			func() bool { return false },
			onScreenshot,
		),
	}

	return core.View{
		TestID: "kiln-preview-toolbar",
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			FlexShrink:     core.NoShrink,
			Background:     barBgColor,
			Padding:        core.Edges{Top: 5, Right: 10, Bottom: 5, Left: 10},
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

func buildShadingBar(
	state *State,
	shadingSig *core.Signal[ShadingMode],
	matcapSig *core.Signal[MatCapPreset],
) core.Node {
	var items []core.Node
	for _, m := range AllShadingModes {
		mode := m
		id := "kiln-preview-shading-" + strings.ToLower(mode.Label())
		if mode == ShadingMatCap {
			items = append(items, toolbarButton(
				id,
				func() string {
					if shadingSig.Get() == ShadingMatCap {
						return "MatCap:" + matcapSig.Get().Label()
					}
					return "MatCap"
				},
				func() bool { return shadingSig.Get() == ShadingMatCap },
				func() { state.SelectOrCycleMatCap() },
			))
			continue
		}
		items = append(items, toolbarButton(
			id,
			func() string { return mode.Label() },
			func() bool { return shadingSig.Get() == mode },
			func() { state.SetShading(mode) },
		))
	}

	return core.View{
		TestID: "kiln-preview-shading-bar",
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			FlexShrink:   core.NoShrink,
			Background:   subBarBgColor,
			Padding:      core.Edges{Top: 4, Right: 10, Bottom: 4, Left: 10},
			Gap:          4,
			Borders:      core.Edges{Bottom: 1},
			BorderColors: core.EdgeColors{Bottom: barBorderColor},
		},
		Children: items,
	}
}

func buildStatsOverlay(statsTextSig *core.Signal[string]) core.Node {
	return core.View{
		TestID: "kiln-preview-stats-hud",
		Style: core.Style{
			Position:     core.Absolute,
			Top:          core.Pt(10),
			Left:         core.Pt(12),
			Background:   hudBgColor,
			CornerRadius: 6,
			Padding:      core.Edges{Top: 6, Right: 10, Bottom: 6, Left: 10},
			Borders:      core.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1},
			BorderColors: core.EdgeColors{
				Top:    hudBorderColor,
				Right:  hudBorderColor,
				Bottom: hudBorderColor,
				Left:   hudBorderColor,
			},
		},
		Children: []core.Node{
			core.Text{
				TestID:      "kiln-preview-stats-text",
				ContentFunc: func() string { return statsTextSig.Get() },
				Style: core.Style{
					FontSize:    11,
					FontVariant: core.FontTabularNums,
					Color:       hudTextColor,
				},
			},
		},
	}
}

func buildStatusOverlay(statusSig *core.Signal[string]) core.Node {
	return core.View{
		TestID: "kiln-preview-status-toast",
		Style: core.Style{
			Position:     core.Absolute,
			Bottom:       core.Pt(10),
			Right:        core.Pt(12),
			Background:   hudBgColor,
			CornerRadius: 6,
			Padding:      core.Edges{Top: 5, Right: 10, Bottom: 5, Left: 10},
			Borders:      core.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1},
			BorderColors: core.EdgeColors{
				Top:    hudBorderColor,
				Right:  hudBorderColor,
				Bottom: hudBorderColor,
				Left:   hudBorderColor,
			},
		},
		Children: []core.Node{
			core.Text{
				TestID:      "kiln-preview-status-text",
				ContentFunc: func() string { return statusSig.Get() },
				Style: core.Style{
					FontSize: 11,
					Color:    hudTextColor,
				},
			},
		},
	}
}

func buildErrorOverlay(state *State, errTextSig *core.Signal[string]) core.Node {
	return core.View{
		TestID: "kiln-preview-error-overlay",
		Style: core.Style{
			Position:     core.Absolute,
			Top:          core.Pt(10),
			Left:         core.Pt(12),
			Right:        core.Pt(12),
			Direction:    core.Row,
			AlignItems:   core.AlignStart,
			Background:   errBgColor,
			CornerRadius: 6,
			Padding:      core.Edges{Top: 8, Right: 10, Bottom: 8, Left: 12},
			Gap:          10,
			Borders:      core.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1},
			BorderColors: core.EdgeColors{
				Top:    errBorderColor,
				Right:  errBorderColor,
				Bottom: errBorderColor,
				Left:   errBorderColor,
			},
		},
		Children: []core.Node{
			core.Text{
				TestID:      "kiln-preview-error-text",
				ContentFunc: func() string { return errTextSig.Get() },
				Style: core.Style{
					FlexGrow: 1,
					FontSize: 12,
					Color:    errTextColor,
				},
			},
			base.Button{
				TestID:  "kiln-preview-error-dismiss",
				Label:   "Dismiss",
				NoFocus: true,
				OnPress: func(core.PressEvent) { state.DismissReloadError() },
				Style: core.Style{
					CornerRadius: 4,
					Padding:      core.Edges{Top: 2, Right: 6, Bottom: 2, Left: 6},
					FlexShrink:   core.NoShrink,
					Hover:        &core.Style{Background: errBtnHoverColor},
				},
				Children: []core.Node{
					core.Text{
						Content: "×",
						Style: core.Style{
							FontSize:   14,
							FontWeight: core.FontWeightMedium,
							Color:      errTextColor,
						},
					},
				},
			},
		},
	}
}

func buildPlaybackBar(
	state *State,
	playingSig *core.Signal[bool],
	animTimeSig *core.Signal[time.Duration],
	animDurSig *core.Signal[time.Duration],
	animSpeedSig *core.Signal[float64],
	animFrameSig *core.Signal[int],
	animTotalFramesSig *core.Signal[int],
	clipNameSig *core.Signal[string],
	clipIndexSig *core.Signal[int],
	clipCountSig *core.Signal[int],
) core.Node {
	clipSwitcher := core.Show{
		When: func() bool { return clipCountSig.Get() > 1 },
		Then: func(*core.Scope) core.Node {
			return toolbarButton(
				"kiln-preview-anim-clip",
				func() string {
					name := clipNameSig.Get()
					if name == "" {
						name = "clip"
					}
					return fmt.Sprintf("%s (%d/%d)", name, clipIndexSig.Get()+1, clipCountSig.Get())
				},
				func() bool { return false },
				func() { state.NextClip() },
			)
		},
	}

	return core.View{
		TestID: "kiln-preview-playback",
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			FlexShrink:   core.NoShrink,
			Background:   barBgColor,
			Padding:      core.Edges{Top: 6, Right: 12, Bottom: 6, Left: 12},
			Gap:          8,
			Borders:      core.Edges{Top: 1},
			BorderColors: core.EdgeColors{Top: barBorderColor},
		},
		Children: []core.Node{
			toolbarButton(
				"kiln-preview-anim-prev-frame",
				func() string { return "◀" },
				func() bool { return false },
				func() { state.PauseAndStepFrame(-1) },
			),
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
			toolbarButton(
				"kiln-preview-anim-next-frame",
				func() string { return "▶" },
				func() bool { return false },
				func() { state.PauseAndStepFrame(1) },
			),
			clipSwitcher,
			ui.Slider{
				TestID: "kiln-preview-anim-scrub",
				Label:  "Animation Timeline",
				Min:    0,
				Max:    1,
				Value: func() float64 {
					dur := animDurSig.Get().Seconds()
					if dur <= 0 {
						return 0
					}
					return animTimeSig.Get().Seconds() / dur
				},
				OnChange: func(v float64) {
					dur := animDurSig.Get()
					if dur <= 0 {
						return
					}
					state.SeekAnimation(time.Duration(v * float64(dur)))
				},
				Style: core.Style{FlexGrow: 1},
			},
			core.Text{
				TestID: "kiln-preview-anim-time",
				ContentFunc: func() string {
					return fmt.Sprintf(
						"F%d/%d · %.2fs / %.2fs",
						animFrameSig.Get(),
						animTotalFramesSig.Get(),
						animTimeSig.Get().Seconds(),
						animDurSig.Get().Seconds(),
					)
				},
				Style: core.Style{
					FontSize:    12,
					FontVariant: core.FontTabularNums,
					Color:       timeTextColor,
					FlexShrink:  core.NoShrink,
				},
			},
			toolbarButton(
				"kiln-preview-anim-speed",
				func() string { return FormatPlaybackSpeed(animSpeedSig.Get()) },
				func() bool { return animSpeedSig.Get() != 1 },
				func() { state.CyclePlaybackSpeed() },
			),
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
