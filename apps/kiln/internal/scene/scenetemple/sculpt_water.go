package scenetemple

import (
	"context"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenewater"
)

// waters is how wet the whole sculpt is for its coats that grow where water runs, one entry for each material they take it from.
type waters struct {
	from []string
	wet  []*scenewater.Wet
}

// newWaters lets water run over the sculpt baked by at, or returns nil when no coat asks for it.
func newWaters(ctx context.Context, f *sceneclothedit2.SculptField, at *scenepagoda.AtlasBake, shader *sceneclothedit2.SurfaceShader) (*waters, error) {
	from := shader.Waters()
	if len(from) == 0 {
		return nil, nil
	}
	pieces := at.Pieces()
	m, err := scenewater.New(ctx, pieces, scenelook.ProcessReach(f.Span()), func(p [3]float64, tri int) int32 {
		w := make([]float64, len(f.Prims))
		f.SurfaceField(pieces[tri].Piece).BlendOf(nil, p[0], p[1], p[2], 0, w, nil, scenesculpt.BlendGround)
		best := 0
		for i := range w {
			if w[i] > w[best] {
				best = i
			}
		}
		return int32(f.Prims[best].Mat)
	})
	if err != nil {
		return nil, err
	}
	out := &waters{from: from}
	for _, name := range from {
		out.wet = append(out.wet, m.Run(shader.Wets(name)))
	}
	return out, nil
}

// at is how wet p is, where the surface faces n, written into buf.
func (w *waters) at(buf []scenelook.Water, p, n [3]float64) []scenelook.Water {
	if w == nil {
		return nil
	}
	buf = buf[:0]
	for i, name := range w.from {
		f := w.wet[i].At(p, n)
		buf = append(buf, scenelook.Water{From: name, Source: f.Source, Run: f.Run, Hang: f.Hang, Rub: f.Rub, Worn: f.Worn, At: p})
	}
	return buf
}
