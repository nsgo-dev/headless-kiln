package clireview

import (
	"errors"
	"fmt"
	"image"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/parallel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// viewCores is how many cores NSGo's software GPU keeps busy with one view of a sheet: with more of them, as many views more are drawn at once.
const viewCores = 4

// reviewShot is a picture of the sheet: what is drawn through cam, where it goes and what is written on it.
type reviewShot struct {
	cam      *scene3d.Camera
	col, row int
	text     string
	// large is whether it is the large picture.
	large bool
	// by draws it when that is not any painter's to do: what shows another model.
	by *reviewPainter
	// moment is the moment of a clip it shows, nil for the model as it is.
	moment *reviewMoment
	img    *image.RGBA
	err    error
}

// reviewPainter draws shots with sessions of its own of one copy of the model, each opened when it is first needed.
type reviewPainter struct {
	b           *scenemodel.Built
	near, large *reviewView
	// clip is the clip of a moment on this copy, and posed the one that poses it now.
	clip  func(m *reviewMoment) (*animimport.Clip, error)
	posed *animimport.Clip
	open  []*renderanime.Session
}

// newReviewPainter draws b, whose content is id, with sessions that open makes.
func newReviewPainter(b *scenemodel.Built, id string, size, large image.Point, open func(*scenemodel.Built, image.Point) (*renderanime.Session, error), clip func(m *reviewMoment) (*animimport.Clip, error)) *reviewPainter {
	p := &reviewPainter{b: b, clip: clip}
	view := func(size image.Point) *reviewView {
		return &reviewView{id: id, size: size, session: sync.OnceValues(func() (*renderanime.Session, error) {
			s, err := open(b, size)
			if err == nil {
				p.open = append(p.open, s)
			}
			return s, err
		})}
	}
	p.near, p.large = view(size), view(large)
	return p
}

// use makes s, which is open already, the session of the small pictures.
func (p *reviewPainter) use(s *renderanime.Session) {
	p.open = append(p.open, s)
	p.near.session = func() (*renderanime.Session, error) { return s, nil }
}

// view draws and keeps s.
func (p *reviewPainter) view(s *reviewShot) *reviewView {
	if s.by != nil {
		p = s.by
	}
	if s.large {
		return p.large
	}
	return p.near
}

// draw draws s, posing the model when it shows a moment.
func (p *reviewPainter) draw(s *reviewShot, opts rendercore.Options, device rendercore.DeviceInfo) {
	v := p.view(s)
	if s.moment != nil {
		c, err := p.clip(s.moment)
		if err != nil {
			s.err = err
			return
		}
		p.pose(c)
		c.Pose(s.moment.at)
		// What a clip poses is not kept.
		v = &reviewView{session: v.session}
	}
	s.img, s.err = v.frame(s.cam, opts, device)
}

// pose puts the model at rest when another clip than c posed it, which need not move all that one did.
func (p *reviewPainter) pose(c *animimport.Clip) {
	if p.posed != nil && p.posed != c {
		p.posed.Reset()
	}
	p.posed = c
}

func (p *reviewPainter) close() {
	p.pose(nil)
	for _, s := range p.open {
		s.Close()
	}
}

// loadPainter is a painter of the model or scene at path, loaded anew and lit as the one of the review is.
func loadPainter(c *clicore.Common, path, id string, size, large image.Point, open func(*scenemodel.Built, image.Point) (*renderanime.Session, error)) (*reviewPainter, error) {
	in, err := cliassemble2.LoadRenderInputs(path, c)
	if err != nil {
		return nil, err
	}
	if in.Sc == nil {
		return nil, rendercore.ErrEmptyRender
	}
	studioLight(in.Sc.Built)
	if in.Clip != nil {
		t, err := c.PoseTime(in.Clip)
		if err != nil {
			return nil, err
		}
		in.Clip.Pose(t)
	}
	clips := map[string]*animimport.Clip{}
	return newReviewPainter(in.Sc.Built, id, size, large, open, func(m *reviewMoment) (*animimport.Clip, error) {
		if clips[m.name] == nil {
			cl, ok := reviewModelClip(path, in, c, m.name)
			if !ok {
				return nil, fmt.Errorf("clip %s cannot be read again", m.name)
			}
			clips[m.name] = cl.clip
		}
		return clips[m.name], nil
	}), nil
}

// failed is the error of s with its name, nil when it was drawn or shows nothing.
func (s *reviewShot) failed() error {
	if s.err == nil || errors.Is(s.err, rendercore.ErrEmptyRender) {
		return nil
	}
	return fmt.Errorf("%s: %w", strings.ToLower(s.text), s.err)
}

// viewsAtOnce is how many of n views are drawn at once on device. A GPU draws one after another: a view takes it milliseconds.
func viewsAtOnce(n int, device rendercore.DeviceInfo) int {
	if device.Device != rendercore.DeviceCPU {
		return 1
	}
	if v, err := strconv.Atoi(os.Getenv("KPAINT")); err == nil {
		return min(v, n)
	}
	return max(1, min(runtime.GOMAXPROCS(0)/viewCores, n, parallel.MaxReplicas))
}

// drawShots draws shots in the order they are in and returns the first error in that order, the earliest of them with main and, where there are cores for more at once, others with painters that more makes, each on a copy of the model. Nobody waits for a copy: a painter that is ready when nothing is left to draw draws nothing. What is drawn is the same either way.
func drawShots(shots []*reviewShot, main *reviewPainter, more func() (*reviewPainter, error), opts rendercore.Options, device rendercore.DeviceInfo) error {
	var mu sync.Mutex
	rest, failed := shots, false
	next := func() *reviewShot {
		mu.Lock()
		defer mu.Unlock()
		if len(rest) == 0 || failed {
			return nil
		}
		s := rest[0]
		rest = rest[1:]
		return s
	}
	work := func(p *reviewPainter) {
		for s := next(); s != nil; s = next() {
			p.draw(s, opts, device)
			if s.failed() != nil {
				mu.Lock()
				failed = true
				mu.Unlock()
			}
		}
	}
	var wg sync.WaitGroup
	for range viewsAtOnce(len(shots), device) - 1 {
		wg.Go(func() {
			p, err := more()
			if err != nil {
				// The others draw what it would have.
				return
			}
			defer p.close()
			work(p)
		})
	}
	work(main)
	wg.Wait()
	for _, s := range shots {
		if err := s.failed(); err != nil {
			return err
		}
	}
	return nil
}

// settle has n work out its places in the world now: it does so, and writes them down, when it is first asked for each.
func settle(n *scene3d.Node) {
	n.WorldMatrix()
	n.WorldTransform()
}

// drawingCopy is b for another renderer to draw at the same time: with its own surroundings, drawables and parts, which a renderer changes, and the meshes, textures and nodes of b, which nobody may pose meanwhile.
func drawingCopy(b *scenemodel.Built) *scenemodel.Built {
	own := *b
	own.Drawables = make([]*scenemodel.Drawable, len(b.Drawables))
	for i, d := range b.Drawables {
		if d != nil {
			c := *d
			c.Parts = slices.Clone(d.Parts)
			own.Drawables[i] = &c
			settle(d.Node)
			if d.Skin != nil {
				for _, j := range d.Skin.Joints {
					settle(j)
				}
			}
		}
	}
	for _, l := range b.Lights {
		settle(l.Node)
	}
	return &own
}
