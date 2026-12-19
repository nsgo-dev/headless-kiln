package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func TestLipCLILangTextWritesSubtitles(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "vrm-head.glb")
	clitest4.WriteVRMTestHeadGLB(t, src)

	run := func(n string) (cliassemble3.LipResult, []byte, []byte, []byte) {
		t.Helper()
		out := filepath.Join(dir, n+".glb")
		srt := filepath.Join(dir, n+".srt")
		vtt := filepath.Join(dir, n+".vtt")
		tl := filepath.Join(dir, n+".json")
		code, stdout, stderr := clitest1.RunCapture(t, "lip",
			"-lang", "ja", "-text", "こんにちは。今日はいい天気ですね！",
			"-no-blinks", "-srt", srt, "-vtt", vtt, "-timeline", tl, "-o", out, "-json", src)
		if code != clicore.ExitOK {
			t.Fatalf("lip -lang ja failed (%d): %s\n%s", code, stderr, stdout)
		}
		var res cliassemble3.LipResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatalf("%v\n%s", err, stdout)
		}
		read := func(p string) []byte {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		return res, read(out), read(srt), read(vtt)
	}

	res, glb1, srt1, vtt1 := run("a")
	if !res.OK || res.Lang != "ja" || res.SubtitleCount != 2 || res.SRTFile == "" || res.VTTFile == "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !slices.ContainsFunc(res.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeLipUnreadText && d.Severity == diag.Warning && strings.Contains(d.Message, "今日")
	}) {
		t.Errorf("no lip-unread-text warning for the kanji: %+v", res.Diagnostics)
	}
	subs, err := authormorph.ParseSubtitles(srt1, "srt")
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 2 || subs[0].Text != "こんにちは" || subs[1].Text != "今日はいい天気ですね" {
		t.Errorf("subtitles = %+v", subs)
	}
	fromVTT, err := authormorph.ParseSubtitles(vtt1, "vtt")
	if err != nil || !slices.Equal(fromVTT, subs) {
		t.Errorf("VTT disagrees with SRT: %+v, %v", fromVTT, err)
	}

	var tl authormorph.LipSyncTimeline
	if err := json.Unmarshal(must(t, filepath.Join(dir, "a.json")), &tl); err != nil {
		t.Fatal(err)
	}
	if tl.Lang != "ja" || !strings.Contains(tl.Text, "天気") {
		t.Errorf("timeline lang %q, text %q", tl.Lang, tl.Text)
	}

	_, glb2, srt2, vtt2 := run("b")
	if !bytes.Equal(glb1, glb2) || !bytes.Equal(srt1, srt2) || !bytes.Equal(vtt1, vtt2) {
		t.Error("two runs differ")
	}
}

func TestLipCLISubtitlesInput(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "vrm-head.glb")
	clitest4.WriteVRMTestHeadGLB(t, src)
	in := filepath.Join(dir, "line.vtt")
	if err := os.WriteFile(in, []byte("WEBVTT\n\n00:00.500 --> 00:01.500\n<v Mina>안녕하세요.\n\n00:02.000 --> 00:03.000\n감사합니다!\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.glb")
	srt := filepath.Join(dir, "out.srt")
	cues := filepath.Join(dir, "cues.json")
	code, stdout, stderr := clitest1.RunCapture(t, "lip", "-lang", "ko", "-subtitles", in, "-export-cues", cues, "-srt", srt, "-o", out, "-json", src)
	if code != clicore.ExitOK {
		t.Fatalf("lip -subtitles failed (%d): %s\n%s", code, stderr, stdout)
	}
	var res cliassemble3.LipResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	if res.Subtitles != in || res.Lang != "ko" || res.SubtitleCount != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	parsed, err := authormorph.ParseVisemeCuesJSON(must(t, cues))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range parsed {
		if c.Viseme != authormorph.VisemeSIL && !((c.Time >= 0.5 && c.Time <= 1.5) || (c.Time >= 2 && c.Time <= 3)) {
			t.Errorf("viseme %+v outside the subtitle cues", c)
		}
	}
	subs, err := authormorph.ParseSubtitles(must(t, srt), "srt")
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 2 || subs[0].Text != "안녕하세요" || subs[1].Text != "감사합니다" || subs[0].Start < 0.5 || subs[0].End > 1.5 || subs[1].Start < 2 || subs[1].End > 3 {
		t.Errorf("subtitles written back = %+v", subs)
	}
}

func TestLipCLISubtitlesRestAfterLine(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "vrm-head.glb")
	clitest4.WriteVRMTestHeadGLB(t, src)
	in := filepath.Join(dir, "line.srt")
	if err := os.WriteFile(in, []byte("1\n00:00:00,000 --> 00:00:10,000\nni3 hao3, peng2you3 men.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lastSpoken := func(extra ...string) float64 {
		t.Helper()
		cues := filepath.Join(dir, "cues.json")
		args := append([]string{"lip", "-lang", "zh", "-subtitles", in, "-export-cues", cues, "-o", filepath.Join(dir, "out.glb")}, extra...)
		if code, stdout, stderr := clitest1.RunCapture(t, append(args, src)...); code != clicore.ExitOK {
			t.Fatalf("lip %q failed (%d): %s\n%s", extra, code, stderr, stdout)
		}
		parsed, err := authormorph.ParseVisemeCuesJSON(must(t, cues))
		if err != nil {
			t.Fatal(err)
		}
		last := 0.0
		for _, c := range parsed {
			if c.Viseme != authormorph.VisemeSIL {
				last = c.Time
			}
		}
		return last
	}
	if got := lastSpoken(); got > 1.6 {
		t.Errorf("a 10 s cue speaks its 1 s line until %v s", got)
	}
	if got := lastSpoken("-subtitle-fill"); got < 8 {
		t.Errorf("-subtitle-fill speaks a 10 s cue only until %v s", got)
	}
}

func TestLipCLILangUsageErrors(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "vrm-head.glb")
	clitest4.WriteVRMTestHeadGLB(t, src)
	srtIn := filepath.Join(dir, "in.srt")
	if err := os.WriteFile(srtIn, []byte("1\n00:00:00,000 --> 00:00:01,000\nHi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{"-lang", "zh", "-text", "你好"},
		{"-lang", "zh", "-text", "qwrt"},
		{"-lang", "fr", "-text", "bonjour"},
		{"-lang", "ja", "-cues", "0:SIL,0.2:AA,0.4:SIL"},
		{"-subtitles", srtIn, "-text", "Hi"},
		{"-subtitles", filepath.Join(dir, "in.txt")},
		{"-cues", "0:SIL,0.2:AA,0.4:SIL", "-srt", filepath.Join(dir, "x.srt")},
		{"-text", "Hi", "-vtt", filepath.Join(dir, "x.srt")},
		{"-text", "Hi", "-subtitle-fill"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append(append([]string{"lip"}, args...), "-o", out, src)...)
		if code != clicore.ExitUsage {
			t.Errorf("%q: exit %d, want usage error (%s)", args, code, stderr)
		}
	}
	code, _, stderr := clitest1.RunCapture(t, "lip", "-lang", "zh", "-text", "你好{ni3 hao3}", "-o", out, src)
	if code != clicore.ExitOK {
		t.Errorf("pinyin reading: exit %d: %s", code, stderr)
	}
}

func must(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
