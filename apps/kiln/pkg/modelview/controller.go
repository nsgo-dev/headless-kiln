package modelview

import (
	"sync"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

// Controller lets an advanced host (such as kiln-preview) imperatively control
// a mounted modelview's scene, orbit camera, shading, grid, sky, and live
// animation playback without replacing the view tree.
//
// All methods are safe to call from any goroutine.
type Controller struct {
	mu sync.Mutex

	scene       *kiln.Scene
	sceneRev    uint64
	animRev     uint64
	lightingRev uint64
	hasScene    bool

	camera    OrbitCamera
	hasCamera bool

	shading       Shading
	matcap        string
	showGrid      bool
	showWireframe bool
	showBounds    bool
	showSkeleton  bool
	showColliders bool
	showSky       bool
	background    core.Color
	live          bool

	revision uint64
	hooks    map[uint64]func()
	nextHook uint64
}

// NewController creates a Controller ready to bind to Props.Controller.
func NewController() *Controller {
	return &Controller{
		camera:      DefaultCamera(),
		lightingRev: 1,
		animRev:     1,
		revision:    1,
	}
}

// SetScene installs an externally loaded *kiln.Scene (with optional bounds framing)
// and notifies any mounted views. When resetCamera is true and the scene has bounds,
// the camera is reframed at DefaultAngle (preserving Orthographic).
func (c *Controller) SetScene(sc *kiln.Scene, resetCamera bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.scene = sc
	c.hasScene = sc != nil
	c.sceneRev++
	c.animRev++
	if resetCamera && sc != nil {
		if b, ok, err := sc.Bounds(""); err == nil && ok {
			ortho := c.camera.Orthographic
			c.camera = FrameBounds(b, DefaultAngle)
			c.camera.Orthographic = ortho
			c.hasCamera = true
		}
	}
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetCamera replaces the orbit camera and notifies mounted views.
func (c *Controller) SetCamera(cam OrbitCamera) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.hasCamera && c.camera == cam {
		c.mu.Unlock()
		return
	}
	c.camera = cam
	c.hasCamera = true
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// Camera returns the controller's current orbit camera.
func (c *Controller) Camera() OrbitCamera {
	if c == nil {
		return DefaultCamera()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.camera
}

// SetShading sets the shading mode and notifies mounted views.
func (c *Controller) SetShading(s Shading) {
	if c == nil {
		return
	}
	s = normalizeShading(s)
	c.mu.Lock()
	if c.shading == s {
		c.mu.Unlock()
		return
	}
	c.shading = s
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetMatcap sets the MatCap preset used when Shading is ShadingMatcap.
func (c *Controller) SetMatcap(preset string) {
	if c == nil {
		return
	}
	preset = normalizeMatcap(preset)
	c.mu.Lock()
	if c.matcap == preset {
		c.mu.Unlock()
		return
	}
	c.matcap = preset
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetShowGrid toggles the Y=0 ground grid overlay.
func (c *Controller) SetShowGrid(on bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.showGrid == on {
		c.mu.Unlock()
		return
	}
	c.showGrid = on
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetShowWireframe toggles the wireframe-on-shaded overlay.
func (c *Controller) SetShowWireframe(on bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.showWireframe == on {
		c.mu.Unlock()
		return
	}
	c.showWireframe = on
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetShowBounds toggles the world-space AABB bounds overlay.
func (c *Controller) SetShowBounds(on bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.showBounds == on {
		c.mu.Unlock()
		return
	}
	c.showBounds = on
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetShowSkeleton toggles the skeleton/bones overlay for rigged models.
func (c *Controller) SetShowSkeleton(on bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.showSkeleton == on {
		c.mu.Unlock()
		return
	}
	c.showSkeleton = on
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetShowColliders toggles the collision geometry wireframe overlay.
func (c *Controller) SetShowColliders(on bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.showColliders == on {
		c.mu.Unlock()
		return
	}
	c.showColliders = on
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetShowSky toggles skybox drawing and opaque rendering.
func (c *Controller) SetShowSky(on bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.showSky == on {
		c.mu.Unlock()
		return
	}
	c.showSky = on
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetBackground sets the clear/backdrop color (0 for transparent), which may be a theme token such as core.ColorSurface.
func (c *Controller) SetBackground(bg core.Color) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.background == bg {
		c.mu.Unlock()
		return
	}
	c.background = bg
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// SetLive requests continuous live GPU rendering while true (for example during
// animation playback) and releases the GPU surface back to a still image when false.
func (c *Controller) SetLive(live bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.live == live {
		c.mu.Unlock()
		return
	}
	c.live = live
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// NotifyLightingChanged tells mounted views to rebuild GPU scene lighting pipelines.
func (c *Controller) NotifyLightingChanged() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.lightingRev++
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

// NotifyPoseChanged tells mounted views that the scene's animation pose changed.
func (c *Controller) NotifyPoseChanged() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.animRev++
	c.revision++
	hooks := c.copyHooksLocked()
	c.mu.Unlock()
	runHooks(hooks)
}

type controllerSnapshot struct {
	Scene         *kiln.Scene
	HasScene      bool
	SceneRev      uint64
	AnimRev       uint64
	LightingRev   uint64
	Camera        OrbitCamera
	HasCamera     bool
	Shading       Shading
	Matcap        string
	ShowGrid      bool
	ShowWireframe bool
	ShowBounds    bool
	ShowSkeleton  bool
	ShowColliders bool
	ShowSky       bool
	Background    core.Color
	Live          bool
	Revision      uint64
}

func (c *Controller) snapshot() controllerSnapshot {
	if c == nil {
		return controllerSnapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return controllerSnapshot{
		Scene:         c.scene,
		HasScene:      c.hasScene,
		SceneRev:      c.sceneRev,
		AnimRev:       c.animRev,
		LightingRev:   c.lightingRev,
		Camera:        c.camera,
		HasCamera:     c.hasCamera,
		Shading:       c.shading,
		Matcap:        c.matcap,
		ShowGrid:      c.showGrid,
		ShowWireframe: c.showWireframe,
		ShowBounds:    c.showBounds,
		ShowSkeleton:  c.showSkeleton,
		ShowColliders: c.showColliders,
		ShowSky:       c.showSky,
		Background:    c.background,
		Live:          c.live,
		Revision:      c.revision,
	}
}

func (c *Controller) subscribe(fn func()) func() {
	if c == nil || fn == nil {
		return func() {}
	}
	c.mu.Lock()
	if c.hooks == nil {
		c.hooks = make(map[uint64]func())
	}
	c.nextHook++
	id := c.nextHook
	c.hooks[id] = fn
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.hooks, id)
		c.mu.Unlock()
	}
}

func (c *Controller) copyHooksLocked() []func() {
	if len(c.hooks) == 0 {
		return nil
	}
	out := make([]func(), 0, len(c.hooks))
	for _, fn := range c.hooks {
		out = append(out, fn)
	}
	return out
}

func runHooks(hooks []func()) {
	for _, fn := range hooks {
		fn()
	}
}
