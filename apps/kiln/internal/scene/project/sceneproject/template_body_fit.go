package sceneproject

import (
	"errors"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentfit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// conceptSkin is the concept's skin in fg: the pixels whose colour matches the skin's, read round the forearms' and the knees' places as fr lays them on the image, by hue and chroma (partClassifier.matches), in the connected parts the skeleton's bones, segs, cross; a brooch, a pearl or a button in a skin-like colour lies off them.
func conceptSkin(img image.Image, fg mediacore.Mask, fr scenecore3.ViewFrame, at [][3]float64, segs [][2][3]float64) (mediacore.Mask, [3]float64, error) {
	b := img.Bounds()
	lab := func(x, y int) [3]float64 {
		r, g, bb, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
		return scenecore3.LinearToOklab([3]float64{scenecore1.SrgbToLinear(float64(r) / 65535), scenecore1.SrgbToLinear(float64(g) / 65535), scenecore1.SrgbToLinear(float64(bb) / 65535)})
	}
	var cs [][3]float64
	for _, p := range at {
		u, v, _ := fr.Pixel(p, 1)
		for dy := -3; dy <= 3; dy++ {
			for dx := -3; dx <= 3; dx++ {
				x, y := int(u)+dx, int(v)+dy
				if x >= 0 && y >= 0 && x < fg.W && y < fg.H && fg.Bits[y*fg.W+x] {
					cs = append(cs, lab(x, y))
				}
			}
		}
	}
	if len(cs) < 20 {
		return mediacore.Mask{}, [3]float64{}, errors.New("template body: the concept shows no skin where the rig's forearms and knees lie")
	}
	var seed [3]float64
	for k := range 3 {
		ch := make([]float64, len(cs))
		for i, c := range cs {
			ch[i] = c[k]
		}
		slices.Sort(ch)
		seed[k] = ch[len(ch)/2]
	}
	pc := partClassifier{skin: seed}
	m := mediacore.NewMask(fg.W, fg.H)
	for y := range fg.H {
		for x := range fg.W {
			i := y*fg.W + x
			m.Bits[i] = fg.Bits[i] && pc.matches(lab(x, y), seed)
		}
	}
	sceneassembly.KeepCrossed(m, fr, segs)
	return m, seed, nil
}

// fitBodyToConcept sizes the body's visible skin from the concept's views: it registers each view on the model's silhouette, reads the concept's skin, measures the hands' length and every visible ring of the neck and limbs across the view, and then searches the arms', legs' and neck's widths and the hands' size and turn for the views' best skin IoU. It returns the skeleton and tubes to build, and the views it read.
func FitBodyToConcept(lm map[string]basebody.V3, parts []sceneassembly.MvPart, o sceneassembly.TemplateBodyOptions) (*basebody.Skeleton, []basebody.Tube, *sceneassembly.BodyFitReport, []*scenegarmentfit.ConceptView, error) {
	rep := &sceneassembly.BodyFitReport{}
	sk, err := basebody.NewSkeletonFor(o.Template, lm)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var views []*scenegarmentfit.ConceptView
	for vi, img := range []image.Image{o.Front, o.Back} {
		b := img.Bounds()
		fg, _ := mediacore.ReferenceMask(img, b, nil)
		mediacore.DropSmallParts(fg, 0.01)
		fr, iou, err := sceneassembly.RegisterConceptView(fg, parts, vi == 1)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rep.Silhouette[vi] = scenecore3.Round4Topo(iou)
		at := [][3]float64{}
		for _, s := range []string{"L", "R"} {
			e, w := lm["elbow."+s], lm["wrist."+s]
			at = append(at, scenecore1.Add3(e, scenesculpt.Scale3(scenecore3.Sub3(w, e), 0.6)), lm["knee."+s])
		}
		var segs [][2][3]float64
		for _, s := range []string{"L", "R"} {
			chain := []string{"shoulder." + s, "elbow." + s, "wrist." + s, "handTip." + s}
			for _, leg := range [][]string{chain, {"hip." + s, "knee." + s, "ankle." + s}} {
				for k := 0; k+1 < len(leg); k++ {
					segs = append(segs, [2][3]float64{lm[leg[k]], lm[leg[k+1]]})
				}
			}
		}
		segs = append(segs, [2][3]float64{lm["neck"], lm["head"]})
		skin, _, err := conceptSkin(img, fg, fr, at, segs)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		views = append(views, &scenegarmentfit.ConceptView{Img: img, W: b.Dx(), H: b.Dy(), Fr: fr, Fg: fg, Skin: skin})
	}
	top := lm["head"][1]
	// The hands' length: from the wrist along the forearm's line to the end of the skin, in either view, and no shorter than handPerHead of the head's height, as long as the face is high: a hanging hand's fingers curl off the forearm's line, and the skin read along it stops short.
	handPerHead := sceneassembly.HandPerHead
	if o.Template == basebody.TemplateAnimeChibi {
		handPerHead = sceneassembly.ChibiHandPerHead
	}
	least := handPerHead * (lm["headTop"][1] - lm["neck"][1])
	for k, s := range []string{"L", "R"} {
		w, e := lm["wrist."+s], lm["elbow."+s]
		dir := scenesculpt.Unit3(scenecore3.Sub3(w, e))
		var best float64
		for _, cv := range views {
			step := 0.5 * cv.Fr.S
			t := 0.0
			for t < 0.25 {
				p := scenecore1.Add3(w, scenesculpt.Scale3(dir, t+step))
				u, v, _ := cv.Fr.Pixel(p, 1)
				x, y := int(u), int(v)
				if x < 0 || y < 0 || x >= cv.W || y >= cv.H || !cv.Skin.Bits[y*cv.W+x] {
					break
				}
				t += step
			}
			best = max(best, t)
		}
		_ = k
		lm["handTip."+s] = scenecore1.Add3(w, scenesculpt.Scale3(dir, max(best, least)))
	}
	// The rings' measures, by tube and station, on the skeleton the hands' length gives.
	sk, err = basebody.NewSkeletonFor(o.Template, lm)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	base := basebody.Layout(sk)
	meas := make([][]sceneassembly.RingMeasure, len(base))
	for ti, t := range base {
		meas[ti] = make([]sceneassembly.RingMeasure, len(t.Stations))
		if !sceneassembly.MeasuredTube(t.Name) {
			continue
		}
		for si := range t.Stations {
			s := t.Stations[si]
			if s.Bone == "UpperChest" || s.Bone == "LeftShoulder" || s.Bone == "RightShoulder" || si == 0 || si == len(t.Stations)-1 || (len(s.Bone) > 4 && s.Bone[len(s.Bone)-4:] == "Hand") {
				continue
			}
			rep.Rings++
			var halves []float64
			var off, across [3]float64
			for _, cv := range views {
				if s.C[1] > top {
					continue
				}
				h, d, a, ok := sceneassembly.MeasureRing(s, t.Stations[si-1], t.Stations[si+1], cv.Skin, cv.Fr)
				if ok {
					halves = append(halves, h)
					off = scenecore1.Add3(off, d)
					// The two views measure along mirrored directions across the same line.
					if scenecore3.Dot3(a, across) < 0 {
						a = scenesculpt.Scale3(a, -1)
					}
					across = scenecore1.Add3(across, a)
				}
			}
			if len(halves) == 0 {
				continue
			}
			sum := 0.0
			for _, h := range halves {
				sum += h
			}
			meas[ti][si] = sceneassembly.RingMeasure{Ok: true, Half: sum / float64(len(halves)), Offset: scenesculpt.Scale3(off, 1/float64(len(halves))), Across: scenesculpt.Unit3(across)}
			rep.Measured++
		}
		// A ring between two measured ones that could not be read takes their mean, so one fold of cloth across a limb leaves no dent.
		for si := 1; si+1 < len(meas[ti]); si++ {
			a, b := meas[ti][si-1], meas[ti][si+1]
			if !meas[ti][si].Ok && a.Ok && b.Ok {
				meas[ti][si] = sceneassembly.RingMeasure{Ok: true, Half: (a.Half + b.Half) / 2, Offset: scenesculpt.Scale3(scenecore1.Add3(a.Offset, b.Offset), 0.5), Across: scenesculpt.Unit3(scenecore1.Add3(a.Across, b.Across))}
			}
		}
	}
	// The search's resolution: half the concept's.
	const f = 2
	type prepared struct {
		ref   mediacore.Mask
		cover *sceneassembly.BodyRaster
	}
	var prep []prepared
	for _, cv := range views {
		ref := sceneassembly.Below(sceneassembly.Downsample(cv.Skin, f), cv.Fr, f, top)
		r := sceneassembly.NewBodyRaster(cv.Fr, cv.W/f, cv.H/f, f)
		r.DrawParts(parts, false)
		prep = append(prep, prepared{ref: ref, cover: r})
	}
	build := func(x []float64) (*basebody.Skeleton, []basebody.Tube, error) {
		l2 := map[string]basebody.V3{}
		for k, v := range lm {
			l2[k] = v
		}
		for k, s := range []string{"L", "R"} {
			w := l2["wrist."+s]
			d := scenesculpt.Scale3(scenecore3.Sub3(l2["handTip."+s], w), x[3])
			// The wrist bends the hand toward the body by x[5], about the axis out of the front.
			a := x[5] * [2]float64{-1, 1}[k]
			d = [3]float64{d[0]*math.Cos(a) - d[1]*math.Sin(a), d[0]*math.Sin(a) + d[1]*math.Cos(a), d[2]}
			l2["handTip."+s] = scenecore1.Add3(w, d)
		}
		sk, err := basebody.NewSkeletonWith(l2, basebody.SkeletonOptions{HandTurn: x[4], Template: o.Template})
		if err != nil {
			return nil, nil, err
		}
		tubes := basebody.Layout(sk)
		for ti := range tubes {
			t := &tubes[ti]
			if len(t.Stations) != len(meas[ti]) {
				return nil, nil, errors.New("template body: the layout changed under the fit")
			}
			w := 1.0
			switch t.Name {
			case "armL", "armR":
				w = x[0]
			case "legL", "legR":
				w = x[1]
			case basebody.TubeNeck:
				w = x[2]
			}
			for si := range t.Stations {
				s := &t.Stations[si]
				m := meas[ti][si]
				if !m.Ok {
					continue
				}
				// The section's half extent across the view, an ellipse's, is the measured half width, its depth kept in proportion.
				ratio := s.B / s.A
				pu, pv := scenecore3.Dot3(s.U, m.Across), scenecore3.Dot3(s.V, m.Across)
				s.A = m.Half * w / math.Max(math.Sqrt(pu*pu+ratio*ratio*pv*pv), 0.3)
				s.B = s.A * ratio
				s.C = scenecore1.Add3(s.C, m.Offset)
			}
		}
		for ti := range tubes {
			t := &tubes[ti]
			if t.Name != "armL" && t.Name != "armR" {
				continue
			}
			// A forearm tapers from its middle to the wrist, whatever a bracelet or a cuff made of the concept's width there; the wrist's ring carries on from the forearm's last one.
			for i := 1; i < len(t.Stations); i++ {
				a, b := &t.Stations[i-1], &t.Stations[i]
				if b.Bone == a.Bone && strings.HasSuffix(b.Bone, "LowerArm") && b.T >= 0.5 {
					b.A, b.B = math.Min(b.A, a.A), math.Min(b.B, a.B)
				}
				if b.Bone != a.Bone && strings.HasSuffix(a.Bone, "LowerArm") {
					b.A, b.B = 0.94*a.A, 0.94*a.B
					// The palm narrows from the wrist without a ledge.
					if i+1 < len(t.Stations) {
						n := &t.Stations[i+1]
						n.A, n.B = math.Max(n.A, 0.9*b.A), math.Max(n.B, 0.75*b.B)
					}
					break
				}
			}
		}
		return sk, tubes, nil
	}
	score := func(x []float64) (float64, [2]float64) {
		_, tubes, err := build(x)
		if err != nil {
			return math.Inf(1), [2]float64{}
		}
		body, err := basebody.Build(tubes)
		if err != nil {
			return math.Inf(1), [2]float64{}
		}
		var ious [2]float64
		for vi, p := range prep {
			r := p.cover.Clone()
			r.DrawBody(body, nil)
			ious[vi] = mediacore.CompareMasks(r.Skin(top), p.ref, 1).IoU
		}
		return 2 - ious[0] - ious[1], ious
	}
	start := []float64{1, 1, 1, 1, basebody.HandTurn, 0}
	_, s0 := score(start)
	rep.StartFront, rep.StartBack = scenecore3.Round4Topo(s0[0]), scenecore3.Round4Topo(s0[1])
	x := start
	if o.Fit != nil {
		lo := []float64{0.8, 0.8, 0.8, 0.9, 0, -0.3}
		hi := []float64{1.2, 1.2, 1.3, 1.15, 1.4, 0.8}
		step := []float64{0.08, 0.08, 0.1, 0.05, 0.3, 0.15}
		x = o.Fit(func(v []float64) float64 {
			rep.Evals++
			c, _ := score(v)
			return c
		}, start, lo, hi, step)
	}
	rep.Params = make([]float64, len(x))
	for k, v := range x {
		rep.Params[k] = scenecore3.Round4Topo(v)
	}
	sk, tubes, err := build(x)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return sk, tubes, rep, views, nil
}
