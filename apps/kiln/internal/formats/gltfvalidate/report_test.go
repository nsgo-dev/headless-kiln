package gltfvalidate

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestSampleModels checks that the models the repository ships, written by other tools, have no errors.
func TestSampleModels(t *testing.T) {
	paths, err := filepath.Glob("../../../examples/*/models/*.glb")
	if err != nil {
		t.Fatal(err)
	}
	paths = append(paths, "../../../examples/modelview/assets/goggles.glb", "../../cli/testdata/assets-tiny.glb", "../../cli/testdata/retarget/knight.gltf")
	for _, p := range paths {
		t.Run(filepath.Base(p), func(t *testing.T) {
			r := ValidateFile(p, Options{})
			if r.Issues.NumErrors > 0 {
				var b strings.Builder
				WriteText(&b, r)
				t.Errorf("%s", b.String())
			}
			if r.Info == nil || r.Info.DrawCallCount == 0 {
				t.Errorf("%s: info %+v, want draw calls", p, r.Info)
			}
		})
	}
}

// TestReportShape holds the JSON to the Khronos validator's field names and numeric severities.
func TestReportShape(t *testing.T) {
	f := base()
	f.at("accessors", 0)["min"] = A{-1, 0, 0}
	r := Validate(f.glb(t), "model.glb", Options{})
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		URI      string `json:"uri"`
		MimeType string `json:"mimeType"`
		Issues   struct {
			NumErrors int `json:"numErrors"`
			Messages  []struct {
				Code     string `json:"code"`
				Severity int    `json:"severity"`
				Pointer  string `json:"pointer"`
				Message  string `json:"message"`
			} `json:"messages"`
		} `json:"issues"`
		Info struct {
			Version            string `json:"version"`
			DrawCallCount      int    `json:"drawCallCount"`
			TotalTriangleCount int    `json:"totalTriangleCount"`
		} `json:"info"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.MimeType != "model/gltf-binary" || doc.Issues.NumErrors != 1 || len(doc.Issues.Messages) != 1 {
		t.Fatalf("report = %s", b)
	}
	m := doc.Issues.Messages[0]
	if m.Code != "ACCESSOR_MIN_MISMATCH" || m.Severity != 0 || m.Pointer != "/accessors/0/min/0" || m.Message != "Declared minimum value for this component (-1) does not match actual minimum (0)." {
		t.Errorf("message = %+v", m)
	}
	if doc.Info.Version != "2.0" || doc.Info.DrawCallCount != 1 || doc.Info.TotalTriangleCount != 1 {
		t.Errorf("info = %+v", doc.Info)
	}
}

// TestReportDeterministic validates the same broken asset twice and expects byte-equal reports.
func TestReportDeterministic(t *testing.T) {
	var reports [][]byte
	for range 3 {
		f := base()
		skinned(f)
		animated(f, 1, 1)
		textured(f, pngBytes(3, 2))
		f.at("accessors", 0)["max"] = A{2, 2, 2}
		f.at("nodes", 0)["foo"] = true
		b, err := json.Marshal(Validate(f.glb(t), "x.glb", Options{}))
		if err != nil {
			t.Fatal(err)
		}
		reports = append(reports, b)
	}
	for _, r := range reports[1:] {
		if !bytes.Equal(r, reports[0]) {
			t.Fatalf("reports differ:\n%s\n%s", reports[0], r)
		}
	}
}

func TestFilter(t *testing.T) {
	f := base()
	f.at("accessors", 0)["min"] = A{-1, 0, 0}
	f.doc["materials"] = A{M{}}
	delete(f.at("bufferViews", 0), "target")
	r := Validate(f.glb(t), "x.glb", Options{})
	if r.Issues.NumErrors != 1 || r.Issues.NumInfos != 1 || r.Issues.NumHints != 1 {
		t.Fatalf("issues = %+v", r.Issues)
	}
	if got := r.Filter(SeverityWarning, nil).Issues; got.NumErrors != 1 || got.NumInfos != 0 || got.NumHints != 0 || len(got.Messages) != 1 {
		t.Errorf("filtered to warnings = %+v", got)
	}
	if got := r.Filter(SeverityHint, []string{"ACCESSOR_MIN_MISMATCH"}).Issues; got.NumErrors != 0 || len(got.Messages) != 2 {
		t.Errorf("ignored = %+v", got)
	}
	if r.Issues.NumErrors != 1 {
		t.Errorf("Filter changed the report it was called on")
	}
}

func TestMaxIssues(t *testing.T) {
	f := base()
	f.at("nodes", 0)["a"], f.at("nodes", 0)["b"], f.at("nodes", 0)["c"] = 1, 2, 3
	r := Validate(f.glb(t), "x.glb", Options{MaxIssues: 2})
	if len(r.Issues.Messages) != 2 || !r.Issues.Truncated {
		t.Errorf("issues = %+v", r.Issues)
	}
}

func TestImplicitAccessorDoesNotAllocateItsCount(t *testing.T) {
	f := base()
	f.push("accessors", M{"componentType": 5126, "count": 1 << 25, "type": "VEC4"})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	Validate(f.glb(t), "x.glb", Options{})
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > 64<<20 {
		t.Errorf("validating a 128M-component accessor without a buffer view allocated %d MiB", got>>20)
	}
}

func TestNULPaddedJSONChunk(t *testing.T) {
	js := []byte(`{"asset":{"version":"2.0"},"foo":1}`)
	for len(js)%4 != 0 {
		js = append(js, 0)
	}
	r := Validate(assembleGLB(glbChunk{chunkJSON, js}), "x.glb", Options{})
	if got := distinctCodes(r); len(got) != 2 || got[0] != "INVALID_JSON" || got[1] != "UNEXPECTED_PROPERTY" {
		t.Errorf("codes = %v, want INVALID_JSON for the padding and the rest of the JSON still checked", got)
	}
}

func TestWriteText(t *testing.T) {
	f := base()
	f.at("accessors", 0)["min"] = A{-1, 0, 0}
	var b strings.Builder
	WriteText(&b, Validate(f.glb(t), "x.glb", Options{}))
	want := "x.glb: 1 error, 0 warnings, 0 infos, 0 hints\n  error   ACCESSOR_MIN_MISMATCH /accessors/0/min/0: Declared minimum value for this component (-1) does not match actual minimum (0).\n"
	if b.String() != want {
		t.Errorf("text =\n%q\nwant\n%q", b.String(), want)
	}
}

func FuzzValidate(f *testing.F) {
	for _, build := range []func(*fixture, testing.TB) []byte{(*fixture).glb, (*fixture).gltf} {
		fx := base()
		skinned(fx)
		animated(fx, 0, 1)
		textured(fx, pngBytes(2, 2))
		f.Add(build(fx, f))
		f.Add(build(base(), f))
	}
	f.Add(assembleGLB(glbChunk{chunkJSON, assetOnly()}, glbChunk{chunkBIN, make([]byte, 8)}))
	f.Add([]byte(`{"asset":{"version":"2.0"},"accessors":[{"componentType":5126,"count":1,"type":"VEC3","sparse":{"count":1,"indices":{"bufferView":0,"componentType":5121},"values":{"bufferView":0}}}]}`))
	f.Add([]byte("glTF\x02\x00\x00\x00\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, data []byte) {
		a, _ := json.Marshal(Validate(data, "fuzz", Options{}))
		b, _ := json.Marshal(Validate(data, "fuzz", Options{}))
		if !bytes.Equal(a, b) {
			t.Fatalf("validating the same bytes twice differed")
		}
	})
}
