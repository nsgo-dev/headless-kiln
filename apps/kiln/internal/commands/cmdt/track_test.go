package cmdt

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrackCLIGPWithWaypointsJSON(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "gp.glb")
	wpPath := filepath.Join(dir, "gp_waypoints.json")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"track",
		"-layout", "gp",
		"-theme", "asphalt",
		"-width", "12",
		"-bank", "14",
		"-samples", "128",
		"-waypoints", wpPath,
		"-o", glbPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln track exited %d; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trackResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "track" {
		t.Fatalf("unexpected envelope: ok=%v cmd=%q", doc.OK, doc.Command)
	}
	if doc.Bytes <= 0 || doc.WaypointsBytes <= 0 || doc.WaypointsCount != 128 {
		t.Fatalf("unexpected export report: bytes=%d wpBytes=%d wpCount=%d", doc.Bytes, doc.WaypointsBytes, doc.WaypointsCount)
	}
	if doc.Stats.Layout != "gp" || doc.Stats.Theme != "asphalt" || !doc.Stats.HasTangents {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}

	glbData, err := os.ReadFile(glbPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	if len(glbData) < 12 || string(glbData[:4]) != "glTF" {
		t.Fatalf("output %s is not a valid GLB", glbPath)
	}

	wpData, err := os.ReadFile(wpPath)
	if err != nil {
		t.Fatalf("read waypoints: %v", err)
	}
	var wf scenespline.TrackWaypointsFile
	if err := json.Unmarshal(wpData, &wf); err != nil {
		t.Fatalf("invalid waypoints JSON: %v", err)
	}
	if !wf.Closed || wf.Layout != "gp" || len(wf.Waypoints) != 128 || wf.CheckpointCount < 4 {
		t.Fatalf("unexpected waypoints content: closed=%v layout=%s len=%d cp=%d", wf.Closed, wf.Layout, len(wf.Waypoints), wf.CheckpointCount)
	}
}

func TestTrackCLIFigure8AndCustom(t *testing.T) {
	dir := t.TempDir()
	fig8Path := filepath.Join(dir, "fig8.glb")
	customPath := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"track",
		"-layout", "figure8",
		"-theme", "futuristic",
		"-scale", "1.1",
		"-bank", "10",
		"-samples", "120",
		"-o", fig8Path,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln track figure8 exited %d; stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "futuristic figure8 track") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"track",
		"-layout", "custom",
		"-theme", "dirt",
		"-points", "0,0,-40; 45,3,0; 0,0,40; -45,2,0",
		"-width", "10",
		"-samples", "96",
		"-o", customPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln track custom exited %d; stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(customPath); err != nil {
		t.Fatalf("custom glb missing: %v", err)
	}
}

func TestTrackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "track.glb")

	cases := [][]string{
		{"track"},
		{"track", "-o", filepath.Join(dir, "track.obj")},
		{"track", "-layout", "custom", "-o", out},
		{"track", "-layout", "oval", "-points", "0,0,0; 10,0,0; 0,0,10", "-o", out},
		{"track", "-layout", "oval", "-waypoints", filepath.Join(dir, "wp.txt"), "-o", out},
		{"track", "-o", out, "extra"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
