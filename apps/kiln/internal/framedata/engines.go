package framedata

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Engines are the engines frame data tables are written for.
var Engines = []string{"unity", "unreal", "godot", "nsgo"}

// UnrealHeader is the file name of the row struct an Unreal DataTable of UnrealCSV's rows is made from.
const UnrealHeader = "KilnFrameData.h"

// frameAxes maps glTF's right-handed Y-up metres into an engine's space as its glTF importer does: mirror is the axis change, its own inverse, det its determinant and scale the units per metre.
type frameAxes struct {
	mirror func([3]float64) [3]float64
	det    float64
	scale  float64
}

var (
	// glTFast and UnityGLTF mirror X into Unity's left-handed space.
	unityAxes = frameAxes{mirror: func(v [3]float64) [3]float64 { return [3]float64{-v[0], v[1], v[2]} }, det: -1, scale: 1}
	// Unreal's glTF importer swaps Y and Z into its left-handed Z-up space and imports metres as centimetres.
	unrealAxes = frameAxes{mirror: func(v [3]float64) [3]float64 { return [3]float64{v[0], v[2], v[1]} }, det: -1, scale: 100}
)

func (f frameAxes) point(p [3]float64) [3]float64 { return r6v(mul(f.mirror(p), f.scale)) }

// half maps half extents along a box's own axes, which the axis change permutes but never flips.
func (f frameAxes) half(h [3]float64) [3]float64 {
	m := f.mirror(h)
	return r6v(mul([3]float64{abs(m[0]), abs(m[1]), abs(m[2])}, f.scale))
}

func (f frameAxes) quat(q [4]float64) [4]float64 {
	v := mul(f.mirror([3]float64{q[0], q[1], q[2]}), f.det)
	return r6q([4]float64{v[0], v[1], v[2], q[3]})
}

// bounds maps an axis-aligned box, whose corners swap when an axis flips.
func (f frameAxes) bounds(lo, hi [3]float64) ([3]float64, [3]float64) {
	a, b := f.point(lo), f.point(hi)
	for j := range 3 {
		a[j], b[j] = min(a[j], b[j]), max(a[j], b[j])
	}
	return a, b
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// Unity returns the report as JSON for JsonUtility.FromJsonOverwrite into a ScriptableObject with the same fields: vectors and quaternions as Unity serializes them, bounds as a Bounds, in Unity's axes as glTFast and UnityGLTF import the model.
func Unity(rep *Report) ([]byte, error) {
	type vec struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
		Z float64 `json:"z"`
	}
	type quat struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
		Z float64 `json:"z"`
		W float64 `json:"w"`
	}
	type bounds struct {
		Center vec `json:"m_Center"`
		Extent vec `json:"m_Extent"`
	}
	type window struct {
		First int `json:"first"`
		Last  int `json:"last"`
	}
	type box struct {
		Frame       int    `json:"frame"`
		Volume      string `json:"volume"`
		Shape       string `json:"shape"`
		Center      vec    `json:"center"`
		HalfExtents vec    `json:"halfExtents"`
		Rotation    quat   `json:"rotation"`
	}
	type move struct {
		Clip                string   `json:"clip"`
		TotalFrames         int      `json:"totalFrames"`
		Startup             int      `json:"startup"`
		Active              int      `json:"active"`
		Recovery            int      `json:"recovery"`
		ActiveWindows       []window `json:"activeWindows"`
		InvulnerableWindows []window `json:"invulnerableWindows"`
		Reach               float64  `json:"reach"`
		ForwardReach        float64  `json:"forwardReach"`
		MinHeight           float64  `json:"minHeight"`
		MaxHeight           float64  `json:"maxHeight"`
		Bounds              bounds   `json:"bounds"`
		HitboxFrames        []box    `json:"hitboxFrames"`
	}
	type doc struct {
		Fps   int    `json:"fps"`
		Moves []move `json:"moves"`
	}
	v3 := func(p [3]float64) vec { return vec{p[0], p[1], p[2]} }
	windows := func(ws []Window) []window {
		out := make([]window, len(ws))
		for i, w := range ws {
			out[i] = window(w)
		}
		return out
	}
	a := unityAxes
	d := doc{Fps: rep.FPS, Moves: make([]move, 0, len(rep.Moves))}
	for _, m := range rep.Moves {
		mv := move{Clip: m.Clip, TotalFrames: m.Frames, Startup: m.Startup, Active: m.Active, Recovery: m.Recovery,
			ActiveWindows: windows(m.ActiveWindows), InvulnerableWindows: windows(m.Invulnerable), HitboxFrames: []box{}}
		if r := m.Reach; r != nil {
			mv.Reach, mv.ForwardReach, mv.MinHeight, mv.MaxHeight = r.Distance, r.Forward, r.MinHeight, r.MaxHeight
			lo, hi := a.bounds(r.Min, r.Max)
			mv.Bounds = bounds{v3(r6v(mul(add(lo, hi), 0.5))), v3(r6v(mul(sub(hi, lo), 0.5)))}
		}
		for _, b := range m.Boxes {
			q := a.quat(b.Rotation)
			mv.HitboxFrames = append(mv.HitboxFrames, box{b.Frame, b.Volume, b.Shape, v3(a.point(b.Center)), v3(a.half(b.HalfExtents)), quat{q[0], q[1], q[2], q[3]}})
		}
		d.Moves = append(d.Moves, mv)
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// UnrealCSV returns the report as an Unreal DataTable CSV of UnrealHeaderSource's FKilnFrameDataRow, one row per move named after its clip, in Unreal's axes and centimetres as its glTF importer brings the model in.
func UnrealCSV(rep *Report) ([]byte, error) {
	a := unrealAxes
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	rows := [][]string{{"---", "Clip", "TotalFrames", "Startup", "Active", "Recovery", "ActiveWindows", "InvulnerableWindows", "Reach", "ForwardReach", "MinHeight", "MaxHeight", "Bounds", "HitboxFrames"}}
	vec := func(p [3]float64) string { return fmt.Sprintf("(X=%s,Y=%s,Z=%s)", num(p[0]), num(p[1]), num(p[2])) }
	windows := func(ws []Window) string {
		parts := make([]string, len(ws))
		for i, w := range ws {
			parts[i] = fmt.Sprintf("(First=%d,Last=%d)", w.First, w.Last)
		}
		return "(" + strings.Join(parts, ",") + ")"
	}
	for _, m := range rep.Moves {
		row := []string{rowName(m.Clip), m.Clip, strconv.Itoa(m.Frames), strconv.Itoa(m.Startup), strconv.Itoa(m.Active), strconv.Itoa(m.Recovery), windows(m.ActiveWindows), windows(m.Invulnerable)}
		bounds := "(Min=(X=0,Y=0,Z=0),Max=(X=0,Y=0,Z=0),IsValid=False)"
		reach := []string{"0", "0", "0", "0"}
		if r := m.Reach; r != nil {
			// Unreal's up is glTF's Y, so heights scale but keep their axis.
			reach = []string{num(r6(r.Distance * a.scale)), num(r6(r.Forward * a.scale)), num(r6(r.MinHeight * a.scale)), num(r6(r.MaxHeight * a.scale))}
			lo, hi := a.bounds(r.Min, r.Max)
			bounds = fmt.Sprintf("(Min=%s,Max=%s,IsValid=True)", vec(lo), vec(hi))
		}
		row = append(row, reach...)
		row = append(row, bounds)
		boxes := make([]string, len(m.Boxes))
		for i, b := range m.Boxes {
			q := a.quat(b.Rotation)
			boxes[i] = fmt.Sprintf("(Frame=%d,Volume=%q,Center=%s,HalfExtents=%s,Rotation=(X=%s,Y=%s,Z=%s,W=%s))", b.Frame, b.Volume, vec(a.point(b.Center)), vec(a.half(b.HalfExtents)), num(q[0]), num(q[1]), num(q[2]), num(q[3]))
		}
		row = append(row, "("+strings.Join(boxes, ",")+")")
		rows = append(rows, row)
	}
	if err := w.WriteAll(rows); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// rowName makes a clip name an Unreal row name, which may not hold spaces or the characters Unreal reserves in names.
func rowName(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(" \"',/.:|&!~\n\r\t@#(){}[]=;^%$`", r) {
			return '_'
		}
		return r
	}, s)
}

// UnrealHeaderSource is the C++ row struct UnrealCSV's columns fill, to add to a game module before importing the CSV as a DataTable.
const UnrealHeaderSource = `// Row struct of the DataTable kiln framedata writes. Add it to a game module, then import the CSV as a DataTable of FKilnFrameDataRow.
#pragma once

#include "CoreMinimal.h"
#include "Engine/DataTable.h"
#include "KilnFrameData.generated.h"

// Frames First to Last, both included, numbered from 0.
USTRUCT(BlueprintType)
struct FKilnFrameWindow
{
	GENERATED_BODY()

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	int32 First = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	int32 Last = 0;
};

// One hitbox on one active frame, in the mesh's component space: an oriented box of HalfExtents around Center.
USTRUCT(BlueprintType)
struct FKilnHitboxFrame
{
	GENERATED_BODY()

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	int32 Frame = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	FName Volume;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	FVector Center = FVector::ZeroVector;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	FVector HalfExtents = FVector::ZeroVector;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	FQuat Rotation = FQuat::Identity;
};

// One move: frame counts at the table's frame rate, its windows, its reach in centimetres from the root at frame 0, and its hitbox on every active frame.
USTRUCT(BlueprintType)
struct FKilnFrameDataRow : public FTableRowBase
{
	GENERATED_BODY()

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	FString Clip;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	int32 TotalFrames = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	int32 Startup = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	int32 Active = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	int32 Recovery = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	TArray<FKilnFrameWindow> ActiveWindows;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	TArray<FKilnFrameWindow> InvulnerableWindows;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	float Reach = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	float ForwardReach = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	float MinHeight = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	float MaxHeight = 0;

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	FBox Bounds = FBox(ForceInit);

	UPROPERTY(EditAnywhere, BlueprintReadOnly)
	TArray<FKilnHitboxFrame> HitboxFrames;
};
`

// Godot returns the report as a Godot 4 Resource whose fps and moves metadata (get_meta) hold it, in glTF's axes, which Godot shares.
func Godot(rep *Report) []byte {
	var b strings.Builder
	b.WriteString("[gd_resource type=\"Resource\" format=3]\n\n[resource]\nresource_name = \"framedata\"\n")
	fmt.Fprintf(&b, "metadata/fps = %d\nmetadata/moves = [", rep.FPS)
	v3 := func(p [3]float64) string {
		return fmt.Sprintf("Vector3(%s, %s, %s)", gdFloat(p[0]), gdFloat(p[1]), gdFloat(p[2]))
	}
	windows := func(ws []Window) string {
		parts := make([]string, len(ws))
		for i, w := range ws {
			parts[i] = fmt.Sprintf("{\"first\": %d, \"last\": %d}", w.First, w.Last)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	for i, m := range rep.Moves {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "{\n\"clip\": %s,\n\"total_frames\": %d,\n\"startup\": %d,\n\"active\": %d,\n\"recovery\": %d,\n", strconv.Quote(m.Clip), m.Frames, m.Startup, m.Active, m.Recovery)
		fmt.Fprintf(&b, "\"active_windows\": %s,\n\"invulnerable_windows\": %s,\n", windows(m.ActiveWindows), windows(m.Invulnerable))
		if r := m.Reach; r != nil {
			size := r6v(sub(r.Max, r.Min))
			fmt.Fprintf(&b, "\"reach\": %s,\n\"forward_reach\": %s,\n\"min_height\": %s,\n\"max_height\": %s,\n", gdFloat(r.Distance), gdFloat(r.Forward), gdFloat(r.MinHeight), gdFloat(r.MaxHeight))
			fmt.Fprintf(&b, "\"bounds\": AABB(%s, %s, %s, %s, %s, %s),\n", gdFloat(r.Min[0]), gdFloat(r.Min[1]), gdFloat(r.Min[2]), gdFloat(size[0]), gdFloat(size[1]), gdFloat(size[2]))
		}
		b.WriteString("\"hitbox_frames\": [")
		for j, x := range m.Boxes {
			if j > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "{\"frame\": %d, \"volume\": %s, \"shape\": %s, \"center\": %s, \"half_extents\": %s, \"rotation\": Quaternion(%s, %s, %s, %s)}",
				x.Frame, strconv.Quote(x.Volume), strconv.Quote(x.Shape), v3(x.Center), v3(x.HalfExtents), gdFloat(x.Rotation[0]), gdFloat(x.Rotation[1]), gdFloat(x.Rotation[2]), gdFloat(x.Rotation[3]))
		}
		b.WriteString("]\n}")
	}
	b.WriteString("]\n")
	return []byte(b.String())
}

// num formats v as briefly as it round-trips.
func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// gdFloat formats v as a Godot float literal, which needs a decimal point to stay a float in a Dictionary.
func gdFloat(v float64) string {
	s := num(v)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}
