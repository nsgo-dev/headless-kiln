package scenefbx

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"math"
	"math/rand/v2"
	"testing"
)

// fbxDoubles is the kind of data an FBX file holds: n doubles converted from float32, of which some repeat.
func fbxDoubles(seed uint64, n int) []byte {
	r := rand.New(rand.NewPCG(seed, 1))
	var out []byte
	for i := range n {
		v := float32(math.Sin(float64(i)*0.1) + r.NormFloat64()*0.01)
		if r.IntN(4) == 0 {
			v = float32(r.IntN(3))
		}
		out = binary.LittleEndian.AppendUint64(out, math.Float64bits(float64(v)))
	}
	return out
}

func TestDeflateFBXKeepsRunsApart(t *testing.T) {
	crossed := 0
	for seed := range uint64(1500) {
		raw := fbxDoubles(seed, 40+int(seed)%900)
		var plain bytes.Buffer
		zw, err := zlib.NewWriterLevel(&plain, zlib.BestSpeed)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := zw.Write(raw); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if runCrossesCodes(plain.Bytes()[2:]) {
			crossed++
		}
		z, err := deflateFBX(raw)
		if err != nil {
			t.Fatal(err)
		}
		if runCrossesCodes(z[2:]) {
			t.Fatalf("seed %d: a run of code lengths crosses from the literal to the distance codes", seed)
		}
	}
	if crossed == 0 {
		t.Error("compress/flate wrote no crossing run, so the test covers nothing")
	}
	t.Logf("%d of 1500 plain streams have a crossing run", crossed)
}

// TestDeflateFBXRoundTrip checks streams of one block and more, and that no flush leaves an empty stored block in them, which strict readers refuse as well.
func TestDeflateFBXRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 16, 17, 8190, 8191, 8192, 8193, 8194, 8195, 8196, 8197, 16383, 16386, 40000} {
		raw := fbxDoubles(uint64(n), n)
		z, err := deflateFBX(raw)
		if err != nil {
			t.Fatal(err)
		}
		r, err := zlib.NewReader(bytes.NewReader(z))
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, raw) {
			t.Errorf("%d doubles: read back %d of %d bytes, %v", n, len(got), len(raw), err)
		}
		if bytes.Contains(z, []byte{0, 0, 0xff, 0xff}) {
			t.Errorf("%d doubles: the stream has an empty stored block", n)
		}
		if n == 40000 && len(z) > len(raw)*3/4 {
			t.Errorf("%d doubles take %d of %d bytes", n, len(z), len(raw))
		}
	}
}
