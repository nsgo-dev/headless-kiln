package sceneuvsparse

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

const (
	// rowChunk is how many rows are updated at a time, so that they stay in the cache.
	rowChunk = 32
	// lostPivot is the share of its diagonal entry below which a pivot is rounding.
	lostPivot = 1e-14
)

// cholesky eliminates the first p unknowns of a front of p+q. l holds the front's first p columns, row by row, and takes the factor, with the inverse of each pivot in its place; tail holds the lower triangle of the rest, q by q, and takes what is left of it. Both p and q are even.
func cholesky(l, tail []float64, p, q int) {
	diag := make([]float64, p)
	for i := range diag {
		diag[i] = l[i*p+i]
	}
	for c := 0; c < p; c += 4 {
		w := min(4, p-c)
		subtract(l[c:], p, l, l[c*p:], p, c, p, w, c)
		for i := c; i < c+w; i++ {
			row := l[i*p : i*p+p]
			for j := c; j < i; j++ {
				row[j] = (row[j] - dot(row[c:j], l[j*p+c:j*p+j])) * l[j*p+j]
			}
			d := row[i] - dot(row[c:i], row[c:i])
			row[i] = 0
			if d > lostPivot*diag[i] {
				row[i] = 1 / math.Sqrt(d)
			}
		}
		below(l, p, c, w, c+w, p)
	}
	if q == 0 {
		return
	}
	work := float64(p) * float64(q) * float64(p+q)
	eachChunk(q, work, func(lo, hi int) {
		for c := 0; c < p; c += 4 {
			w := min(4, p-c)
			subtract(l[c:], p, l, l[c*p:], p, p+lo, p+hi, w, c)
			below(l, p, c, w, p+lo, p+hi)
		}
	})
	rest := l[p*p:]
	eachChunk(q, work, func(lo, hi int) {
		for c := 0; c < hi; c += 4 {
			subtract(tail[c:], q, rest, rest[c*p:], p, max(lo, c), hi, min(4, q-c), p)
		}
	})
}

// below solves rows lo to hi of columns c to c+w against the triangle at c.
func below(l []float64, p, c, w, lo, hi int) {
	for i := lo; i < hi; i++ {
		row := l[i*p : i*p+p]
		for j := c; j < c+w; j++ {
			row[j] = (row[j] - dot(row[c:j], l[j*p+c:j*p+j])) * l[j*p+j]
		}
	}
}

// subtract takes the products of the first k numbers of rows lo to hi of a with those of the first w rows of b from the first w columns of the same rows of dst. The rows of a and b are p apart, those of dst stride; hi-lo is even and w is 2 or 4.
func subtract(dst []float64, stride int, a, b []float64, p, lo, hi, w, k int) {
	if k == 0 {
		return
	}
	b0, b1 := b[:k], b[p:p+k]
	if w < 4 {
		for i := lo; i < hi; i += 2 {
			a0, a1 := a[i*p:i*p+k], a[(i+1)*p:(i+1)*p+k]
			d0, d1 := dst[i*stride:], dst[(i+1)*stride:]
			d0[0] -= dot(a0, b0)
			d0[1] -= dot(a0, b1)
			d1[0] -= dot(a1, b0)
			d1[1] -= dot(a1, b1)
		}
		return
	}
	b2, b3 := b[2*p:2*p+k], b[3*p:3*p+k]
	for i := lo; i < hi; i += 2 {
		s00, s01, s02, s03, s10, s11, s12, s13 := dots(a[i*p:i*p+k], a[(i+1)*p:(i+1)*p+k], b0, b1, b2, b3)
		d0, d1 := dst[i*stride:i*stride+4], dst[(i+1)*stride:(i+1)*stride+4]
		d0[0] -= s00
		d0[1] -= s01
		d0[2] -= s02
		d0[3] -= s03
		d1[0] -= s10
		d1[1] -= s11
		d1[2] -= s12
		d1[3] -= s13
	}
}

// dots returns the products of two rows with four, all of one length. Nearly all the time of a factorization is spent here.
func dots(a0, a1, b0, b1, b2, b3 []float64) (s00, s01, s02, s03, s10, s11, s12, s13 float64) {
	a1, b0, b1, b2, b3 = a1[:len(a0)], b0[:len(a0)], b1[:len(a0)], b2[:len(a0)], b3[:len(a0)]
	for i, x := range a0 {
		y := a1[i]
		p, q := b0[i], b1[i]
		s00 += x * p
		s10 += y * p
		s01 += x * q
		s11 += y * q
		p, q = b2[i], b3[i]
		s02 += x * p
		s12 += y * p
		s03 += x * q
		s13 += y * q
	}
	return
}

func dot(a, b []float64) float64 {
	b = b[:len(a)]
	var s0, s1, s2, s3 float64
	for len(a) >= 4 && len(b) >= 4 {
		s0 += a[0] * b[0]
		s1 += a[1] * b[1]
		s2 += a[2] * b[2]
		s3 += a[3] * b[3]
		a, b = a[4:], b[4:]
	}
	for i, x := range a {
		s0 += x * b[i]
	}
	return (s0 + s1) + (s2 + s3)
}

// eachChunk calls f with runs of up to rowChunk rows that cover n, in parallel when work is worth it. The runs do not depend on the number of processors.
func eachChunk(n int, work float64, f func(lo, hi int)) {
	workers := min(runtime.GOMAXPROCS(0), (n+rowChunk-1)/rowChunk)
	if work < parallelWork || workers <= 1 {
		for lo := 0; lo < n; lo += rowChunk {
			f(lo, min(lo+rowChunk, n))
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				lo := int(next.Add(rowChunk)) - rowChunk
				if lo >= n {
					return
				}
				f(lo, min(lo+rowChunk, n))
			}
		})
	}
	wg.Wait()
}
