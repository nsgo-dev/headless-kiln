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

// apply convolves the planes of parts, one after another, with l, and drops what is negative with relu.
func (l *layer) apply(relu bool, parts ...*tensor) *tensor {
	w, h := parts[0].w, parts[0].h
	out := newTensor(l.out, w, h)
	parallel(h, func(y int) {
		for o := range l.out {
			dst := out.row(o, y)[1 : w+1]
			b := l.bias[o]
			for x := range dst {
				dst[x] = b
			}
			k := l.weights[o*l.in*l.size*l.size:]
			for _, p := range parts {
				for c := range p.c {
					if l.size == 1 {
						addScaled(dst, p.row(c, y)[1:], k[0])
						k = k[1:]
						continue
					}
					addConvolved(dst, p.row(c, y-1), p.row(c, y), p.row(c, y+1), (*[9]float32)(k))
					k = k[9:]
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

func addScaled(dst, src []float32, k float32) {
	src = src[:len(dst)]
	for x := range dst {
		dst[x] += src[x] * k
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
func (t *tensor) halved() *tensor {
	out := newTensor(t.c, t.w/2, t.h/2)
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
func (t *tensor) doubled() *tensor {
	out := newTensor(t.c, 2*t.w, 2*t.h)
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
func (t *tensor) unshuffled() *tensor {
	out := newTensor(4*t.c, t.w/2, t.h/2)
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
func (t *tensor) shuffled() *tensor {
	out := newTensor(t.c/4, 2*t.w, 2*t.h)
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

// run returns the outputs of n for every level, the full size first.
func (n *network) run(x *tensor) [levels]*tensor {
	x = x.unshuffled()
	var skips [levels - 1]*tensor
	for i := range n.encode {
		if i > 0 {
			x = x.halved()
		}
		x = n.encode[i][1].apply(true, n.encode[i][0].apply(true, x))
		skips[i] = x
	}
	var out [levels]*tensor
	out[levels-1] = n.heads[levels-1].apply(false, x)
	for i := range n.decode {
		at := len(skips) - 2 - i
		x = n.decode[i][1].apply(true, n.decode[i][0].apply(true, x.doubled(), skips[at]))
		out[at+1] = n.heads[at+1].apply(false, x)
	}
	out[0] = n.heads[0].apply(false, x).shuffled()
	return out
}

func sigmoid(x float32) float32 {
	return float32(1 / (1 + math.Exp(-float64(x))))
}
