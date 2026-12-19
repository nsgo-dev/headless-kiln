package diag

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

func TestDiagnosticJSONShape(t *testing.T) {
	tests := []struct {
		name string
		d    Diagnostic
		want string
	}{
		{
			name: "minimal omits optional fields",
			d:    Diagnostic{Severity: Error, Code: CodeNoCamera, Stage: StageScene, Message: "the scene has no camera object"},
			want: `{"severity":"error","code":"no-camera","stage":"scene","message":"the scene has no camera object"}`,
		},
		{
			name: "every field",
			d: Diagnostic{
				Severity: Warning, Code: CodeFloatingPart, Stage: StageInspect,
				File: "a.scene.yaml", Line: 12, Column: 7, Field: "layers[0].objects[3]", Object: "hat",
				Frames: [][2]int{{1, 3}, {9, 9}}, Message: "m", Fix: "f",
				Suggest: &Suggest{Object: "hat", PosDelta: [3]float32{0, -0.25, 0}},
			},
			want: `{"severity":"warning","code":"floating-part","stage":"inspect","file":"a.scene.yaml","line":12,"column":7,"field":"layers[0].objects[3]","object":"hat","frames":[[1,3],[9,9]],"message":"m","fix":"f","suggest":{"object":"hat","posDelta":[0,-0.25,0]}}`,
		},
		{
			name: "empty message is still written",
			d:    Diagnostic{Severity: Info, Code: CodeObjectSkipped, Stage: StageBuild},
			want: `{"severity":"info","code":"object-skipped","stage":"build","message":""}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.d)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("Marshal =\n%s\nwant\n%s", got, tt.want)
			}
			var back Diagnostic
			if err := json.Unmarshal(got, &back); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(back, tt.d) {
				t.Errorf("round trip = %+v, want %+v", back, tt.d)
			}
		})
	}
}

func TestFromLoadErr(t *testing.T) {
	base := &loaderr.Error{File: "s.yaml", Line: 4, Column: 9, Field: "layers[0].objects[1].rotX", Problem: "must be a number", Expected: "float", Fix: "write a number"}
	tests := []struct {
		name   string
		err    error
		stage  string
		want   Diagnostic
		wantOK bool
	}{
		{
			name:  "parse",
			err:   base,
			stage: StageParse,
			want: Diagnostic{Severity: Error, Code: CodeParse, Stage: StageParse, File: "s.yaml", Line: 4, Column: 9,
				Field: "layers[0].objects[1].rotX", Message: "must be a number; expected float", Fix: "write a number"},
			wantOK: true,
		},
		{
			name:   "schema code follows stage",
			err:    &loaderr.Error{Field: "version", Problem: "required"},
			stage:  StageSchema,
			want:   Diagnostic{Severity: Error, Code: CodeSchema, Stage: StageSchema, Field: "version", Message: "required"},
			wantOK: true,
		},
		{
			name:   "anim code follows stage and wrapped errors are unwrapped",
			err:    fmt.Errorf("reading: %w", &loaderr.Error{Field: "tracks[2].clips[0].target", Err: errors.New("boom")}),
			stage:  StageAnim,
			want:   Diagnostic{Severity: Error, Code: CodeAnimParse, Stage: StageAnim, Field: "tracks[2].clips[0].target", Message: "boom"},
			wantOK: true,
		},
		{
			name:   "no problem and no cause",
			err:    &loaderr.Error{},
			stage:  StageParse,
			want:   Diagnostic{Severity: Error, Code: CodeParse, Stage: StageParse, Message: "invalid value"},
			wantOK: true,
		},
		{name: "plain error", err: errors.New("plain"), stage: StageParse},
		{name: "nil", err: nil, stage: StageParse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := FromLoadErr(tt.err, tt.stage)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestLocate(t *testing.T) {
	data := []byte("version: 4\nlayers:\n  - id: main\n    objects:\n      - id: a\n        rotX: 9\n")
	tests := []struct {
		name              string
		d                 Diagnostic
		wantLine, wantCol int
	}{
		{name: "field found", d: Diagnostic{Field: "layers[0].objects[0].rotX"}, wantLine: 6, wantCol: 9},
		{name: "missing field falls back to enclosing value", d: Diagnostic{Field: "layers[0].objects[0].nope"}, wantLine: 5, wantCol: 9},
		{name: "existing line kept", d: Diagnostic{Field: "layers[0].objects[0].rotX", Line: 2, Column: 1}, wantLine: 2, wantCol: 1},
		{name: "no field stays unplaced", d: Diagnostic{}, wantLine: 0, wantCol: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := tt.d
			d.Locate(data)
			if d.Line != tt.wantLine || d.Column != tt.wantCol {
				t.Errorf("Locate = %d:%d, want %d:%d", d.Line, d.Column, tt.wantLine, tt.wantCol)
			}
		})
	}
}

func TestString(t *testing.T) {
	tests := []struct {
		d    Diagnostic
		want string
	}{
		{Diagnostic{File: "a.yaml", Line: 3, Column: 5, Severity: Error, Code: CodeParse, Message: "bad", Fix: "fix it"}, "a.yaml:3:5: error parse: bad; fix: fix it"},
		{Diagnostic{File: "a.yaml", Line: 3, Severity: Warning, Code: CodeLoopSeam, Message: "seam"}, "a.yaml:3: warning loop-seam: seam"},
		{Diagnostic{File: "a.yaml", Severity: Info, Code: CodeObjectSkipped, Message: "skipped"}, "a.yaml: info object-skipped: skipped"},
		{Diagnostic{Line: 2, Severity: Error, Code: CodeSchema, Message: "x"}, "<input>:2: error schema: x"},
		{Diagnostic{Severity: Error, Code: CodeEmptyRender, Message: "nothing drawn"}, "error empty-render: nothing drawn"},
		{Diagnostic{Severity: Warning, Code: CodeIKFlip, Message: "knee flips", Frames: [][2]int{{3, 5}, {9, 9}}, Fix: "move the pole"}, "warning ik-flip: knee flips [frames 3-5,9]; fix: move the pole"},
	}
	for _, tt := range tests {
		if got := tt.d.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
	}
}

func TestSortIsDeterministic(t *testing.T) {
	want := []Diagnostic{
		{File: "", Line: 0, Code: CodeEmptyRender, Severity: Error},
		{File: "a.cutscene.yaml", Line: 2, Code: CodeAnimNodeMissing, Severity: Error},
		{File: "a.scene.yaml", Line: 0, Code: CodeNoLights, Severity: Warning},
		{File: "a.scene.yaml", Line: 3, Column: 1, Code: CodeParse, Severity: Error},
		{File: "a.scene.yaml", Line: 3, Column: 4, Code: CodeRadiansExpected, Object: "a", Severity: Warning},
		{File: "a.scene.yaml", Line: 3, Column: 4, Code: CodeRadiansExpected, Object: "b", Severity: Warning},
		{File: "a.scene.yaml", Line: 3, Column: 4, Code: CodeZIsDrawOrder, Object: "a", Severity: Error},
		{File: "a.scene.yaml", Line: 3, Column: 4, Code: CodeZIsDrawOrder, Object: "a", Severity: Warning},
		{File: "a.scene.yaml", Line: 3, Column: 4, Code: CodeZIsDrawOrder, Object: "a", Severity: Warning, Frames: [][2]int{{1, 2}}},
		{File: "a.scene.yaml", Line: 3, Column: 4, Code: CodeZIsDrawOrder, Object: "a", Severity: Warning, Frames: [][2]int{{1, 2}}, Message: "m"},
		{File: "a.scene.yaml", Line: 10, Code: CodeBuildFailed, Severity: Error},
	}
	r := rand.New(rand.NewPCG(1, 2))
	for range 50 {
		got := append([]Diagnostic(nil), want...)
		r.Shuffle(len(got), func(i, j int) { got[i], got[j] = got[j], got[i] })
		Sort(got)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Sort order differs:\n got %v\nwant %v", got, want)
		}
	}
}

func TestHasErrors(t *testing.T) {
	if HasErrors(nil) {
		t.Error("HasErrors(nil) = true")
	}
	if HasErrors([]Diagnostic{{Severity: Warning}, {Severity: Info}}) {
		t.Error("warnings and infos counted as errors")
	}
	if !HasErrors([]Diagnostic{{Severity: Info}, {Severity: Error}}) {
		t.Error("error not found")
	}
}

func TestRanges(t *testing.T) {
	tests := []struct {
		in   []int
		want [][2]int
		text string
	}{
		{nil, nil, ""},
		{[]int{4}, [][2]int{{4, 4}}, "4"},
		{[]int{1, 2, 3, 7, 9, 10}, [][2]int{{1, 3}, {7, 7}, {9, 10}}, "1-3,7,9-10"},
		{[]int{10, 9, 3, 1, 2, 2, 7}, [][2]int{{1, 3}, {7, 7}, {9, 10}}, "1-3,7,9-10"},
	}
	for _, tt := range tests {
		in := append([]int(nil), tt.in...)
		got := Ranges(tt.in)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Ranges(%v) = %v, want %v", tt.in, got, tt.want)
		}
		if !reflect.DeepEqual(in, tt.in) {
			t.Errorf("Ranges modified its input: %v", tt.in)
		}
		if s := FormatRanges(got); s != tt.text {
			t.Errorf("FormatRanges(%v) = %q, want %q", got, s, tt.text)
		}
	}
}
