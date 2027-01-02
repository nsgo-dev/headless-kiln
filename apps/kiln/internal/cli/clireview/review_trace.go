package clireview

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/beside"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// traceSamples are the light paths a pixel of the large picture takes before its noise is removed.
	traceSamples = 64
	// shaderWait is how long a review with its other pictures done waits for the path tracer's shaders. A driver that has them takes a fraction of it, and one that compiles them many times as long.
	shaderWait = 4 * time.Second
)

// tracedPicture is the large picture of a sheet, path-traced while the raster renderer draws the small ones.
type tracedPicture struct {
	// state goes from traceOpens to traceCompiles and traceRuns, or from either of the first two to traceGivenUp, so that the model is traced before the sheet poses it anew or not at all.
	state atomic.Int32
	done  chan *image.RGBA
}

const (
	traceOpens = iota // it may turn out that no GPU here traces
	traceCompiles
	traceRuns
	traceGivenUp
)

// traceBeside starts to trace b through cam where device is a GPU and b stands in the studio, whose shaders are the same for every model; nil says that it does not. id is the model's content for the cache, empty for none. b keeps its pose until wait has returned.
func traceBeside(id string, b *scenemodel.Built, cam *scene3d.Camera, size image.Point, device rendercore.DeviceInfo) *tracedPicture {
	if os.Getenv("KILN_NOTRACE") != "" || device.Device != rendercore.DeviceGPU || !scenecore7.StudioLit(b) {
		return nil
	}
	t := &tracedPicture{done: make(chan *image.RGBA, 1)}
	var slot *clicore.BuildCache
	if id != "" {
		slot = clicore.OpenContentCache("review traced", id, fmt.Sprint(size, traceSamples), fmt.Sprintf("%+v", device), fmt.Sprintf("%+v", *cam))
	}
	if raw, ok := slot.Kept(&struct{}{}); ok {
		if img, err := png.Decode(bytes.NewReader(raw)); err == nil {
			if img, ok := img.(*image.RGBA); ok {
				t.done <- img
				close(t.done)
				return t
			}
		}
	}
	// The path tracer changes the surroundings and, for a while, the materials of what it draws.
	own := *b
	own.Drawables = make([]*scenemodel.Drawable, len(b.Drawables))
	for i, d := range b.Drawables {
		if d != nil {
			c := *d
			c.Parts = slices.Clone(d.Parts)
			own.Drawables[i] = &c
			// A node works out where it is when it is first asked.
			d.Node.WorldMatrix()
			if d.Skin != nil {
				for _, j := range d.Skin.Joints {
					j.WorldMatrix()
				}
			}
		}
	}
	go func() {
		defer close(t.done)
		t.done <- t.trace(&own, cam, size, slot)
	}()
	return t
}

// trace is the picture as the path tracer shows it, where metal mirrors the room, glass bends what is behind it and the hairs of a coat shade each other, or nil when the raster renderer has to draw it.
func (t *tracedPicture) trace(b *scenemodel.Built, cam *scene3d.Camera, size image.Point, slot *clicore.BuildCache) *image.RGBA {
	stills, err := climesh.OpenStills()
	beside.Mark("  trace: opened")
	if err != nil {
		return nil
	}
	defer stills.Close()
	if !t.state.CompareAndSwap(traceOpens, traceCompiles) {
		return nil
	}
	err = stills.Compile(b)
	beside.Mark("  trace: compiled")
	if err != nil || !t.state.CompareAndSwap(traceCompiles, traceRuns) {
		return nil
	}
	img, err := stills.Trace(b, cam, size, traceSamples)
	if err != nil {
		return nil
	}
	var raw bytes.Buffer
	if slot != nil && img.Opaque() && png.Encode(&raw, img) == nil {
		slot.Keep(raw.Bytes(), struct{}{})
	}
	beside.Mark("  trace: traced")
	shadersCame()
	return img
}

// wait returns the picture, or nil when there is none. Late says that it lacks only shaders, which have not been compiled within patience: the model is not traced any more then. Once it has returned, it returns nil at once.
func (t *tracedPicture) wait(patience time.Duration) (img *image.RGBA, late bool) {
	if t == nil {
		return nil, false
	}
	select {
	case img = <-t.done:
		return img, false
	case <-time.After(patience):
	}
	if t.state.CompareAndSwap(traceOpens, traceGivenUp) {
		return nil, false
	}
	if t.state.CompareAndSwap(traceCompiles, traceGivenUp) {
		return nil, true
	}
	if t.state.Load() == traceGivenUp {
		return nil, false
	}
	return <-t.done, false
}
