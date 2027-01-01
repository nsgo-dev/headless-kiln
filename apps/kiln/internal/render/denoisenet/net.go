package denoisenet

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

//go:embed weights.bin
var weightData []byte

const (
	// taps is the number of weights in a 5x5 kernel, and lobeOutputs what the network says of a pixel for each of the two lobes: a kernel, the share of the next level and how far that level may trust the pixel.
	taps        = 25
	lobeOutputs = taps + 2
	outputs     = 2 * lobeOutputs
	// levels is how many sizes the network filters at, each half the one before.
	levels = 5
	// multiple is what the sides of the picture it works on are padded to.
	multiple = 1 << (levels - 1) * 2
)

// layer is a convolution of size x size kernels from in to out channels.
type layer struct {
	in, out, size int
	// weights has the kernels by output, input, row and column.
	weights, bias []float32
}

// network is the U-Net of train/model.py.
type network struct {
	widths [levels - 1]int
	encode [levels - 1][2]layer
	// decode goes from the coarsest level up.
	decode [levels - 2][2]layer
	// heads has the head of the full size first.
	heads [levels]layer
}

// weights parses the weights once.
var weights = sync.OnceValue(func() *network {
	n, err := parseNetwork(weightData)
	if err != nil {
		panic(err)
	}
	return n
})

func parseNetwork(data []byte) (*network, error) {
	n := &network{}
	head := 4 + 4*len(n.widths)
	if len(data) < head || string(data[:4]) != "KDN1" {
		return nil, fmt.Errorf("denoiser weights: no KDN1 header")
	}
	for i := range n.widths {
		n.widths[i] = int(binary.LittleEndian.Uint32(data[4+4*i:]))
		if n.widths[i] <= 0 || n.widths[i] > 1024 {
			return nil, fmt.Errorf("denoiser weights: %d channels at level %d", n.widths[i], i)
		}
	}
	data = data[head:]
	var short bool
	read := func(count int) []float32 {
		out := make([]float32, count)
		if len(data) < 2*count {
			short = true
			return out
		}
		for i := range out {
			out[i] = floatFromHalf(binary.LittleEndian.Uint16(data[2*i:]))
		}
		data = data[2*count:]
		return out
	}
	load := func(in, out, size int) layer {
		l := layer{in: in, out: out, size: size, weights: read(in * out * size * size)}
		l.bias = read(out)
		return l
	}
	w := n.widths
	before := guideChannels * 4
	for i, c := range w {
		n.encode[i] = [2]layer{load(before, c, 3), load(c, c, 3)}
		before = c
	}
	for i := range n.decode {
		c := w[len(w)-2-i]
		n.decode[i] = [2]layer{load(w[len(w)-1-i]+c, c, 3), load(c, c, 3)}
	}
	n.heads[0] = load(w[0], 4*outputs, 1)
	for i, c := range w {
		n.heads[i+1] = load(c, outputs, 1)
	}
	if short || len(data) != 0 {
		return nil, fmt.Errorf("denoiser weights: the file's size does not match its layers")
	}
	return n, nil
}

// tensor holds c planes of w x h values, each with a border of zeros one value wide.
type tensor struct {
	c, w, h int
	data    []float32
}

func newTensor(c, w, h int) *tensor {
	return &tensor{c: c, w: w, h: h, data: make([]float32, c*(w+2)*(h+2))}
}

// scratch lends the memory of tensors that are done with to new ones. The pictures of a run need the same sizes again and again. A nil one lends nothing.
type scratch struct {
	// free has the memory to lend by its length, and used the lengths the picture asked for.
	free map[int][][]float32
	used map[int]bool
}

var scratches = sync.Pool{New: func() any { return &scratch{free: map[int][][]float32{}, used: map[int]bool{}} }}

// tensor returns a tensor with a border of zeros whose other values are anything: the caller has to set them all.
func (s *scratch) tensor(c, w, h int) *tensor {
	n := c * (w + 2) * (h + 2)
	if s == nil || len(s.free[n]) == 0 {
		if s != nil {
			s.used[n] = true
		}
		return newTensor(c, w, h)
	}
	s.used[n] = true
	free := s.free[n]
	t := &tensor{c: c, w: w, h: h, data: free[len(free)-1]}
	s.free[n] = free[:len(free)-1]
	for c := range t.c {
		clear(t.row(c, -1))
		clear(t.row(c, h))
		for y := range h {
			row := t.row(c, y)
			row[0], row[w+1] = 0, 0
		}
	}
	return t
}

// release takes back the memory of ts, which nobody may read again.
func (s *scratch) release(ts ...*tensor) {
	if s == nil {
		return
	}
	for _, t := range ts {
		s.free[len(t.data)] = append(s.free[len(t.data)], t.data)
		t.data = nil
	}
}

// done keeps s for the next picture, without the sizes this one had no use for.
func (s *scratch) done() {
	for n := range s.free {
		if !s.used[n] {
			delete(s.free, n)
		}
	}
	clear(s.used)
	scratches.Put(s)
}

// row returns row y of plane c with its border, y from -1 to h.
func (t *tensor) row(c, y int) []float32 {
	stride := t.w + 2
	at := (c*(t.h+2) + y + 1) * stride
	return t.data[at : at+stride : at+stride]
}

// parallel calls f for 0 to n-1 on every processor.
func parallel(n int, f func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), n)
	if workers <= 1 {
		for i := range n {
			f(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}

// block is how many values of a row a layer skips at once when all they are computed from is zero, as half of what relu leaves is.
const block = 8

// span is a part of a row that has to be computed.
type span struct{ from, to int32 }

// liveSpans appends the parts of a row of n values whose 3x3 windows in the rows a, b and c, which begin a value before it, hold more than zeros.
func liveSpans(spans []span, a, b, c []float32, n int) []span {
	first := len(spans)
	for x := 0; x < n; x += block {
		end := min(x+block, n)
		if !(anyValue(b[x:end+2]) || anyValue(a[x:end+2]) || anyValue(c[x:end+2])) {
			continue
		}
		if last := len(spans) - 1; last >= first && spans[last].to == int32(x) {
			spans[last].to = int32(end)
		} else {
			spans = append(spans, span{int32(x), int32(end)})
		}
	}
	return spans
}

// anyValue reports whether row has more than zeros.
func anyValue(row []float32) bool {
	for _, v := range row {
		if v != 0 {
			return true
		}
	}
	return false
}

// source is an input plane's rows around the one a layer computes, and where its spans are.
type source struct {
	a, b, c  []float32
	from, to int
}

// rowScratch is what one row of a layer needs for its inputs.
type rowScratch struct {
	sources []source
	spans   []span
}

var rowScratches = sync.Pool{New: func() any { return new(rowScratch) }}

// apply convolves the planes of parts, one after another, with l, and drops what is negative with relu.
func (l *layer) apply(s *scratch, relu bool, parts ...*tensor) *tensor {
	w, h := parts[0].w, parts[0].h
	out := s.tensor(l.out, w, h)
	parallel(h, func(y int) {
		r := rowScratches.Get().(*rowScratch)
		defer rowScratches.Put(r)
		r.sources, r.spans = r.sources[:0], r.spans[:0]
		for _, p := range parts {
			for c := range p.c {
				in := source{b: p.row(c, y), from: len(r.spans)}
				if l.size != 1 {
					in.a, in.c = p.row(c, y-1), p.row(c, y+1)
					r.spans = liveSpans(r.spans, in.a, in.b, in.c, w)
				}
				in.to = len(r.spans)
				r.sources = append(r.sources, in)
			}
		}
		for o := range l.out {
			dst := out.row(o, y)[1 : w+1]
			for x := range dst {
				dst[x] = l.bias[o]
			}
			k := l.weights[o*l.in*l.size*l.size:]
			if l.size == 1 {
				addScaled(dst, r.sources, k)
			} else {
				for i := range r.sources {
					in := &r.sources[i]
					// Adding the zeros of the rest would change nothing: no sum here is a negative zero, which they could make a positive one.
					for _, at := range r.spans[in.from:in.to] {
						addConvolved(dst[at.from:at.to], in.a[at.from:], in.b[at.from:], in.c[at.from:], (*[9]float32)(k[9*i:]))
					}
				}
			}
			if relu {
				for x, v := range dst {
					dst[x] = max(v, 0)
				}
			}
		}
	})
	return out
}

// addScaled adds the middle rows of in, each times its weight, one after another.
func addScaled(dst []float32, in []source, k []float32) {
	n := len(dst)
	for ; len(in) >= 4; in, k = in[4:], k[4:] {
		a, b, c, d := in[0].b[1:][:n], in[1].b[1:][:n], in[2].b[1:][:n], in[3].b[1:][:n]
		k0, k1, k2, k3 := k[0], k[1], k[2], k[3]
		for x, v := range dst {
			v += a[x] * k0
			v += b[x] * k1
			v += c[x] * k2
			v += d[x] * k3
			dst[x] = v
		}
	}
	for i := range in {
		a, k := in[i].b[1:][:n], k[i]
		for x := range dst {
			dst[x] += a[x] * k
		}
	}
}

// addConvolved adds the rows a, b and c, which begin a value before dst, convolved with k.
func addConvolved(dst, a, b, c []float32, k *[9]float32) {
	n := len(dst)
	a0, a1, a2 := a[:n], a[1:][:n], a[2:][:n]
	b0, b1, b2 := b[:n], b[1:][:n], b[2:][:n]
	c0, c1, c2 := c[:n], c[1:][:n], c[2:][:n]
	k0, k1, k2, k3, k4, k5, k6, k7, k8 := k[0], k[1], k[2], k[3], k[4], k[5], k[6], k[7], k[8]
	for x := range dst {
		dst[x] += (a0[x]*k0 + a1[x]*k1 + a2[x]*k2) + (b0[x]*k3 + b1[x]*k4 + b2[x]*k5) + (c0[x]*k6 + c1[x]*k7 + c2[x]*k8)
	}
}

// halved returns the largest of each 2x2 values of t.
func (t *tensor) halved(s *scratch) *tensor {
	out := s.tensor(t.c, t.w/2, t.h/2)
	parallel(t.c, func(c int) {
		for y := range out.h {
			a, b, dst := t.row(c, 2*y)[1:], t.row(c, 2*y+1)[1:], out.row(c, y)[1:]
			for x := range out.w {
				dst[x] = max(a[2*x], a[2*x+1], b[2*x], b[2*x+1])
			}
		}
	})
	return out
}

// doubled returns t with every value four times.
func (t *tensor) doubled(s *scratch) *tensor {
	out := s.tensor(t.c, 2*t.w, 2*t.h)
	parallel(t.c, func(c int) {
		for y := range t.h {
			src, dst := t.row(c, y)[1:], out.row(c, 2*y)[1:]
			for x := range t.w {
				dst[2*x], dst[2*x+1] = src[x], src[x]
			}
			copy(out.row(c, 2*y+1), out.row(c, 2*y))
		}
	})
	return out
}

// unshuffled returns t at half the size with its 2x2 values in four planes after another.
func (t *tensor) unshuffled(s *scratch) *tensor {
	out := s.tensor(4*t.c, t.w/2, t.h/2)
	parallel(t.c, func(c int) {
		for y := range t.h {
			src := t.row(c, y)[1:]
			a, b := out.row(4*c+y%2*2, y/2)[1:], out.row(4*c+y%2*2+1, y/2)[1:]
			for x := range out.w {
				a[x], b[x] = src[2*x], src[2*x+1]
			}
		}
	})
	return out
}

// shuffled undoes unshuffled.
func (t *tensor) shuffled(s *scratch) *tensor {
	out := s.tensor(t.c/4, 2*t.w, 2*t.h)
	parallel(out.c, func(c int) {
		for y := range out.h {
			dst := out.row(c, y)[1:]
			a, b := t.row(4*c+y%2*2, y/2)[1:], t.row(4*c+y%2*2+1, y/2)[1:]
			for x := range t.w {
				dst[2*x], dst[2*x+1] = a[x], b[x]
			}
		}
	})
	return out
}

// run returns the outputs of n for every level, the full size first. It releases x.
func (n *network) run(s *scratch, x *tensor) [levels]*tensor {
	// then is f's result of the x before it, which nobody else reads.
	then := func(f func(x *tensor) *tensor) {
		y := f(x)
		s.release(x)
		x = y
	}
	then(func(x *tensor) *tensor { return x.unshuffled(s) })
	var skips [levels - 1]*tensor
	for i := range n.encode {
		if i > 0 {
			// The level before keeps x for the way back up.
			x = x.halved(s)
		}
		then(func(x *tensor) *tensor { return n.encode[i][0].apply(s, true, x) })
		then(func(x *tensor) *tensor { return n.encode[i][1].apply(s, true, x) })
		skips[i] = x
	}
	var out [levels]*tensor
	out[levels-1] = n.heads[levels-1].apply(s, false, x)
	for i := range n.decode {
		at := len(skips) - 2 - i
		then(func(x *tensor) *tensor { return x.doubled(s) })
		then(func(x *tensor) *tensor { return n.decode[i][0].apply(s, true, x, skips[at]) })
		s.release(skips[at])
		then(func(x *tensor) *tensor { return n.decode[i][1].apply(s, true, x) })
		out[at+1] = n.heads[at+1].apply(s, false, x)
	}
	then(func(x *tensor) *tensor { return n.heads[0].apply(s, false, x) })
	out[0] = x.shuffled(s)
	s.release(x)
	return out
}

func sigmoid(x float32) float32 {
	return float32(1 / (1 + math.Exp(-float64(x))))
}
