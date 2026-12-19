package meshopt

import (
	"encoding/binary"
	"math"
)

// The filter encoders turn float data into the integers a filter decoder reconstructs, losing precision as their bit counts choose. Each product is rounded to float32 on its own, by the explicit conversions, so no architecture fuses it into a multiply-add and the bytes match everywhere.

func abs32(v float32) float32 { return math.Float32frombits(math.Float32bits(v) &^ (1 << 31)) }

// QuantizeSnorm is meshopt_quantizeSnorm: v in [-1, 1] as an n-bit signed normalized integer, rounded half away from zero.
func QuantizeSnorm(v float32, n int) int {
	scale := float32(int(1)<<(n-1) - 1)
	round := float32(0.5)
	if v < 0 {
		round = -0.5
	}
	v = max(-1, min(1, v))
	return int(float32(v*scale) + round)
}

// QuantizeUnorm is meshopt_quantizeUnorm: v in [0, 1] as an n-bit unsigned normalized integer, rounded to nearest.
func QuantizeUnorm(v float32, n int) int {
	scale := float32(int(1)<<n - 1)
	v = max(0, min(1, v))
	return int(float32(v*scale) + 0.5)
}

func putComponent(dst []byte, i, stride int, v int) {
	if stride == 4 {
		dst[i] = byte(v)
	} else {
		binary.LittleEndian.PutUint16(dst[2*i:], uint16(v))
	}
}

// EncodeFilterOct writes count unit vectors, 4 floats each (x, y, z and a w kept as is, such as a tangent's sign), as the OCTAHEDRAL filter's input: 4 signed bytes (stride 4, bits at most 8) or 4 signed 16-bit integers (stride 8), with bits bits for the two octahedral coordinates.
func EncodeFilterOct(dst []byte, count, stride, bits int, data []float32) {
	if (stride != 4 && stride != 8) || bits < 2 || bits > 16 || (stride == 4 && bits > 8) || len(dst) < count*stride || len(data) < count*4 {
		panic("meshopt: invalid octahedral filter layout")
	}
	byteBits := stride * 2
	for i := 0; i < count; i++ {
		n := data[4*i : 4*i+4]
		nx, ny, nz, nw := n[0], n[1], n[2], n[3]
		nl := abs32(nx) + abs32(ny) + abs32(nz)
		ns := float32(0)
		if nl != 0 {
			ns = 1 / nl
		}
		nx = float32(nx * ns)
		ny = float32(ny * ns)
		u, v := nx, ny
		if nz < 0 {
			u = float32((1 - abs32(ny)) * sign32(nx))
			v = float32((1 - abs32(nx)) * sign32(ny))
		}
		e := dst[i*stride:]
		putComponent(e, 0, stride, QuantizeSnorm(u, bits))
		putComponent(e, 1, stride, QuantizeSnorm(v, bits))
		putComponent(e, 2, stride, QuantizeSnorm(1, bits))
		putComponent(e, 3, stride, QuantizeSnorm(nw, byteBits))
	}
}

func sign32(v float32) float32 {
	if v >= 0 {
		return 1
	}
	return -1
}

// EncodeFilterQuat writes count unit quaternions, 4 floats each in glTF order (x, y, z, w), as the QUATERNION filter's input: 4 signed 16-bit integers (stride 8) holding the three smallest components at bits bits (4 to 16) and the index of the largest.
func EncodeFilterQuat(dst []byte, count, stride, bits int, data []float32) {
	if stride != 8 || bits < 4 || bits > 16 || len(dst) < count*8 || len(data) < count*4 {
		panic("meshopt: invalid quaternion filter layout")
	}
	scaler := float32(math.Sqrt(2))
	for i := 0; i < count; i++ {
		q := data[4*i : 4*i+4]
		qc := 0
		for c := 1; c < 4; c++ {
			if abs32(q[c]) > abs32(q[qc]) {
				qc = c
			}
		}
		// The double cover lets the sign go.
		sign := sign32(q[qc])
		e := dst[8*i:]
		for c := 0; c < 3; c++ {
			v := float32(float32(q[(qc+1+c)&3]*scaler) * sign)
			binary.LittleEndian.PutUint16(e[2*c:], uint16(int16(QuantizeSnorm(v, bits))))
		}
		binary.LittleEndian.PutUint16(e[6:], uint16(int16(QuantizeSnorm(1, bits)&^3|qc)))
	}
}

// ExpMode chooses how EncodeFilterExp shares exponents.
type ExpMode int

const (
	// ExpSeparate gives every component its own exponent.
	ExpSeparate ExpMode = iota
	// ExpSharedVector shares one exponent among the components of each element.
	ExpSharedVector
	// ExpSharedComponent shares one exponent per component across all elements.
	ExpSharedComponent
	// ExpClamped is ExpSeparate with exponents clamped to at least 0, for values whose absolute precision matters.
	ExpClamped
)

// optlog2 is frexp's exponent from the float bits; zeros and denormals come out small and are clamped by the caller.
func optlog2(v float32) int { return int(math.Float32bits(v)>>23&0xff) - 127 + 1 }

func optexp2(e int) float32 { return math.Float32frombits(uint32(e+127) << 23) }

// EncodeFilterExp writes count elements of stride bytes, stride/4 floats each, as the EXPONENTIAL filter's input: an 8-bit exponent and a 24-bit signed mantissa with bits bits (1 to 24) of precision.
func EncodeFilterExp(dst []byte, count, stride, bits int, data []float32, mode ExpMode) {
	if stride <= 0 || stride%4 != 0 || stride > 256 || bits < 1 || bits > 24 || len(dst) < count*stride || len(data) < count*stride/4 {
		panic("meshopt: invalid exponential filter layout")
	}
	comps := stride / 4
	const minExp = -100
	var compExp [64]int
	for j := 0; j < comps; j++ {
		if mode != ExpSeparate {
			compExp[j] = minExp
		}
	}
	if mode == ExpSharedComponent {
		for i := 0; i < count; i++ {
			for j, v := range data[i*comps : (i+1)*comps] {
				compExp[j] = max(compExp[j], optlog2(v))
			}
		}
	}
	for i := 0; i < count; i++ {
		v := data[i*comps : (i+1)*comps]
		vectorExp := minExp
		switch mode {
		case ExpSharedVector:
			for _, x := range v {
				vectorExp = max(vectorExp, optlog2(x))
			}
		case ExpSeparate:
			for j, x := range v {
				// Zeros keep the last exponent, which compresses better.
				if x != 0 {
					compExp[j] = max(minExp, optlog2(x))
				}
			}
		case ExpClamped:
			for j, x := range v {
				compExp[j] = max(0, optlog2(x))
			}
		}
		for j, x := range v {
			exp := compExp[j]
			if mode == ExpSharedVector {
				exp = vectorExp
			}
			// The mantissa is scaled to a bits-bit signed integer.
			exp -= bits - 1
			const mmask = 1<<24 - 1
			const mmax = mmask >> 1
			round := float32(0.5)
			if x < 0 {
				round = -0.5
			}
			m := min(int(float32(float32(x*optexp2(-exp))+round)), mmax)
			binary.LittleEndian.PutUint32(dst[4*(i*comps+j):], uint32(m&mmask)|uint32(exp)<<24)
		}
	}
}

// EncodeFilterColor writes count RGBA colors, 4 floats each in [0, 1], as the COLOR filter's input (KHR_meshopt_compression only): YCoCg-R with bits bits (2 to 16; at most 8 for stride 4) in 4 unsigned bytes (stride 4) or 4 unsigned 16-bit integers (stride 8).
func EncodeFilterColor(dst []byte, count, stride, bits int, data []float32) {
	if (stride != 4 && stride != 8) || bits < 2 || bits > 16 || (stride == 4 && bits > 8) || len(dst) < count*stride || len(data) < count*4 {
		panic("meshopt: invalid color filter layout")
	}
	for i := 0; i < count; i++ {
		c := data[4*i : 4*i+4]
		r, g, b := QuantizeUnorm(c[0], bits), QuantizeUnorm(c[1], bits), QuantizeUnorm(c[2], bits)
		// Truncated Co and Cg let the decoder reconstruct with integers.
		co := (r - b) / 2
		tmp := b + co
		cg := (g - tmp) / 2
		y := tmp + cg
		// Alpha keeps bits-1 bits under a set high bit.
		a := QuantizeUnorm(c[3], bits)>>1 | 1<<(bits-1)
		e := dst[i*stride:]
		putComponent(e, 0, stride, y)
		putComponent(e, 1, stride, co)
		putComponent(e, 2, stride, cg)
		putComponent(e, 3, stride, a)
	}
}
