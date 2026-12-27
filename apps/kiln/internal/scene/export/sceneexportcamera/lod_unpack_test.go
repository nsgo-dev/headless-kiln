package sceneexportcamera

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// TestUnpackGLBLODs puts MSFT_lod alternates, and the face decals WriteGLBMSFTLOD moved under the body's levels, back beside their finest node under names NSGo Game does not pair where a level has something Part.LODs cannot hold, and RepackGLBLODs writes the same chains again. A chain they can hold keeps its alternates.
func TestUnpackGLBLODs(t *testing.T) {
	src := toonTestGLB(t, `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0,1,2,3,4,5]}],"nodes":[
		{"name":"body","mesh":0},
		{"name":"FaceDecals","mesh":0},
		{"name":"body_LOD1","mesh":0,"extras":{"tag":1}},
		{"name":"body_LOD2","mesh":0},
		{"name":"FaceDecals_LOD1","mesh":0,"extras":{"tag":1}},
		{"name":"FaceDecals_LOD2","mesh":0}],
		"meshes":[{"primitives":[{"attributes":{}}]}]}`)
	cov := []float32{0.25, 0.1, 0}
	msft, want, err := sceneface.WriteGLBMSFTLOD(src, []string{"body", "FaceDecals"}, 3, cov)
	if err != nil {
		t.Fatal(err)
	}
	unpacked, chains, err := scenelod.UnpackGLBLODs(msft)
	if err != nil {
		t.Fatal(err)
	}
	if !chains.MSFT || chains.Levels != 3 || !slices.Equal(chains.Coverage, cov) || !slices.Equal(chains.Bases, []string{"body", "FaceDecals"}) {
		t.Fatalf("chains %+v", chains)
	}
	doc := glbJSON(t, unpacked)
	var scenes []struct {
		Nodes []int `json:"nodes"`
	}
	var nodes []struct {
		Name       string          `json:"name"`
		Children   []int           `json:"children"`
		Extensions json.RawMessage `json:"extensions"`
	}
	if err := json.Unmarshal(doc["scenes"], &scenes); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	var roots []string
	for _, i := range scenes[0].Nodes {
		roots = append(roots, nodes[i].Name)
		if len(nodes[i].Children) > 0 || nodes[i].Extensions != nil {
			t.Errorf("node %s keeps children %v, extensions %s", nodes[i].Name, nodes[i].Children, nodes[i].Extensions)
		}
	}
	slices.Sort(roots)
	if !slices.Equal(roots, []string{"FaceDecals", "FaceDecals_LOD1" + scenelod.LodLevelMark, "FaceDecals_LOD2" + scenelod.LodLevelMark, "body", "body_LOD1" + scenelod.LodLevelMark, "body_LOD2" + scenelod.LodLevelMark}) {
		t.Errorf("scene roots %v, want every level beside its finest one", roots)
	}
	for _, name := range roots {
		if !chains.Member(name) {
			t.Errorf("%s is not a member of the chains", name)
		}
	}
	if chains.Member("lamp") {
		t.Error("lamp is a member of the chains")
	}
	repacked, got, err := sceneface.RepackGLBLODs(unpacked, chains)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(repacked), scenelod.LodLevelMark) {
		t.Error("repacked file keeps the level mark")
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("repacked chains %s, want %s", gotJSON, wantJSON)
	}

	// For NSGo Game to load, only the decals leave the levels, under the names it pairs, and the body keeps its alternates.
	apart, chains, err := scenelod.UnpackLODDecals(msft)
	if err != nil {
		t.Fatal(err)
	}
	if !chains.MSFT || chains.Levels != 3 || !slices.Equal(chains.Coverage, cov) || !slices.Equal(chains.Bases, []string{"body", "FaceDecals"}) {
		t.Errorf("chains with their alternates %+v", chains)
	}
	doc = glbJSON(t, apart)
	scenes, nodes, roots = nil, nil, nil
	if err := json.Unmarshal(doc["scenes"], &scenes); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	for _, i := range scenes[0].Nodes {
		roots = append(roots, nodes[i].Name)
		if len(nodes[i].Children) > 0 || (nodes[i].Extensions != nil) != (nodes[i].Name == "body") {
			t.Errorf("node %s keeps children %v, extensions %s", nodes[i].Name, nodes[i].Children, nodes[i].Extensions)
		}
	}
	slices.Sort(roots)
	if !slices.Equal(roots, []string{"FaceDecals", "FaceDecals_LOD1", "FaceDecals_LOD2", "body"}) {
		t.Errorf("scene roots %v, want the decals' levels beside the body", roots)
	}
	if out, _, err := scenelod.UnpackLODDecals(src); err != nil || string(out) != string(src) {
		t.Errorf("a file without alternates: changed %v, %v", string(out) != string(src), err)
	}

	// Without the extras NSGo Game holds both chains, so only the decals move.
	held, _, err := sceneface.WriteGLBMSFTLOD([]byte(strings.ReplaceAll(string(src), `,"extras":{"tag":1}`, strings.Repeat(" ", len(`,"extras":{"tag":1}`)))), []string{"body", "FaceDecals"}, 3, cov)
	if err != nil {
		t.Fatal(err)
	}
	decals, _, err := scenelod.UnpackLODDecals(held)
	if err != nil {
		t.Fatal(err)
	}
	if out, c, err := scenelod.UnpackGLBLODs(held); err != nil || string(out) != string(decals) || !c.MSFT || !slices.Equal(c.Bases, []string{"body", "FaceDecals"}) {
		t.Errorf("chains Part.LODs hold: laid apart %v, chains %+v, %v", string(out) != string(decals), c, err)
	}

	// A file without chains comes back as it was.
	if out, c, err := scenelod.UnpackGLBLODs(src[:0:0]); err == nil || out != nil || len(c.Bases) != 0 {
		t.Errorf("empty input: %v, %+v, %v", out, c, err)
	}
	plain := toonTestGLB(t, `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"name":"rock","mesh":0}],"meshes":[{"primitives":[{"attributes":{}}]}]}`)
	if out, c, err := scenelod.UnpackGLBLODs(plain); err != nil || string(out) != string(plain) || len(c.Bases) != 0 {
		t.Errorf("no chains: changed %v, chains %+v, %v", string(out) != string(plain), c, err)
	}
}
