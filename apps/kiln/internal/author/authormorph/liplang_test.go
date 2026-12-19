package authormorph

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// spoken is the visemes of cues without the silences.
func spoken(cues []VisemeCue) []Viseme {
	var out []Viseme
	for _, c := range cues {
		if c.Viseme != VisemeSIL {
			out = append(out, c.Viseme)
		}
	}
	return out
}

func parseVisemes(t *testing.T, list string) []Viseme {
	t.Helper()
	var out []Viseme
	for _, f := range strings.Fields(list) {
		v, err := ParseViseme(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func TestTextToVisemesLangWords(t *testing.T) {
	tests := []struct {
		lang, text, want string
	}{
		// Japanese kana, katakana and Hepburn romaji.
		{"ja", "こんにちは", "KK OH NN NN IH CH IH AA"},
		{"ja", "ありがとう", "AA DD IH KK AA DD OH OU"},
		{"ja", "arigatou", "AA DD IH KK AA DD OH OU"},
		{"ja", "アリガトウ", "AA DD IH KK AA DD OH OU"},
		{"ja", "コーヒー", "KK OH OH IH IH"},
		{"ja", "kōhī", "KK OH OH IH IH"},
		{"ja", "きって", "KK IH DD DD E"},
		{"ja", "kitte", "KK IH DD DD E"},
		{"ja", "しゃしん", "CH AA CH IH NN"},
		{"ja", "さんぽ", "SS AA PP PP OH"},
		{"ja", "ファン", "FF AA NN"},
		{"ja", "漢字{かんじ}", "KK AA NN CH IH"},
		{"ja", "東京{とうきょう}へ", "DD OH OU KK OH OU E"},
		// Korean Hangul through its jamo.
		{"ko", "안녕", "AA NN NN AA NN"},
		{"ko", "감사합니다", "KK AA PP SS AA AA PP NN IH DD AA"},
		{"ko", "와", "OU AA"},
		{"ko", "물", "PP OU NN"},
		// Mandarin pinyin with tone numbers, tone marks or none.
		{"zh", "ni3 hao3", "NN IH KK AA OU"},
		{"zh", "nǐhǎo", "NN IH KK AA OU"},
		{"zh", "Nihao", "NN IH KK AA OU"},
		{"zh", "Zhōngguó", "CH OU NN KK OU OH"},
		{"zh", "xie4xie5", "CH IH E CH IH E"},
		{"zh", "lü4", "NN OU"},
		{"zh", "lv4", "NN OU"},
		{"zh", "xi'an", "CH IH AA NN"},
		{"zh", "xian", "CH IH E NN"},
		{"zh", "fangan", "FF AA NN KK AA NN"},
		{"zh", "你好{ni3 hao3}", "NN IH KK AA OU"},
		{"zh", "wo3 ai4 ni3", "OU OH AA IH NN IH"},
	}
	for _, tc := range tests {
		cues, warnings, err := TextToVisemesLang(tc.text, tc.lang, 0)
		if err != nil {
			t.Errorf("%s %q: %v", tc.lang, tc.text, err)
			continue
		}
		if len(warnings) > 0 {
			t.Errorf("%s %q: unexpected warnings %q", tc.lang, tc.text, warnings)
		}
		if got, want := spoken(cues), parseVisemes(t, tc.want); !slices.Equal(got, want) {
			t.Errorf("%s %q = %v, want %v", tc.lang, tc.text, got, want)
		}
	}
}

func TestTextToVisemesLangEnglishUnchanged(t *testing.T) {
	const line = "Hello adventurer, welcome to the tavern!"
	want, err := TextToVisemes(line, 150)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"", "en"} {
		got, warnings, err := TextToVisemesLang(line, lang, 150)
		if err != nil || warnings != nil || !slices.Equal(got, want) {
			t.Errorf("lang %q: %v, %v, %v; want TextToVisemes' cues", lang, got, warnings, err)
		}
	}
}

func TestTextToVisemesLangPausesAndWarnings(t *testing.T) {
	// Full-width punctuation pauses as its ASCII mark does.
	cues, warnings, err := TextToVisemesLang("はい。いいえ、まだです", "ja", 0)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("ja: %v %v", warnings, err)
	}
	sils := 0
	for _, c := range cues[1 : len(cues)-1] {
		if c.Viseme == VisemeSIL {
			sils++
		}
	}
	if sils != 2 {
		t.Errorf("ja sentence: %d inner silences, want 2: %v", sils, cues)
	}

	// Kanji without a reading are skipped with a warning naming the fix.
	cues, warnings, err = TextToVisemesLang("今日はいい天気です", "ja", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 2 || !strings.Contains(warnings[0], "今日{reading}") || !strings.Contains(warnings[1], "天気") {
		t.Errorf("kanji warnings = %q", warnings)
	}
	if got, want := spoken(cues), parseVisemes(t, "AA IH IH DD E SS OU"); !slices.Equal(got, want) {
		t.Errorf("kana around kanji = %v, want %v", got, want)
	}
	if _, _, err := TextToVisemesLang("漢字", "ja", 0); err == nil || !strings.Contains(err.Error(), "no speakable words") {
		t.Errorf("kanji only: err = %v", err)
	}

	// Korean hanja warn; Latin words read by the English rules.
	cues, warnings, err = TextToVisemesLang("韓國 OK 네", "ko", 0)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "hanja") {
		t.Fatalf("ko: %v %v", warnings, err)
	}
	if !slices.Contains(spoken(cues), VisemeKK) {
		t.Errorf("ko: the English OK was not read: %v", cues)
	}

	// Hanzi without pinyin, and text that is not pinyin, are errors.
	for _, text := range []string{"你好", "ni3 hao3 世界", "qwrt"} {
		if _, _, err := TextToVisemesLang(text, "zh", 0); err == nil {
			t.Errorf("zh %q: no error", text)
		}
	}
	if _, _, err := TextToVisemesLang("hello", "fr", 0); err == nil {
		t.Error("unknown language: no error")
	}
}

func TestTextToVisemesLangDeterministicTiming(t *testing.T) {
	a, _, err := TextToVisemesLang("안녕하세요. 만나서 반갑습니다!", "ko", 150)
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := TextToVisemesLang("안녕하세요. 만나서 반갑습니다!", "ko", 150)
	if !slices.Equal(a, b) {
		t.Fatal("two reads differ")
	}
	for i := 1; i < len(a); i++ {
		if a[i].Time < a[i-1].Time {
			t.Fatalf("cue %d goes back in time: %v", i, a)
		}
	}
	if a[1].Word != "안녕하세요" {
		t.Errorf("first word label = %q", a[1].Word)
	}
}

// timing is cues without their word labels, which follow the line's spaces.
func timing(cues []VisemeCue) []VisemeCue {
	out := slices.Clone(cues)
	for i := range out {
		out[i].Word = ""
	}
	return out
}

func TestTextToVisemesLangSpacingKeepsTiming(t *testing.T) {
	for _, tc := range []struct{ lang, spaced, joined string }{
		{"zh", "ni3 hao3", "ni3hao3"},
		{"zh", "Nǐ hǎo, zhōng guó péng yǒu!", "Nǐhǎo, zhōngguó péngyǒu!"},
		{"ja", "こんにちは せかい。 きって を ください", "こんにちはせかい。きってをください"},
		{"ja", "kon nichi wa", "konnichiwa"},
		{"ko", "만나서 반갑습니다", "만나서반갑습니다"},
	} {
		for _, wpm := range []float64{0, 90, 220} {
			a, _, err := TextToVisemesLang(tc.spaced, tc.lang, wpm)
			if err != nil {
				t.Fatal(err)
			}
			b, _, err := TextToVisemesLang(tc.joined, tc.lang, wpm)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(timing(a), timing(b)) {
				t.Errorf("%s %q and %q at %v wpm time differently:\n%v\n%v", tc.lang, tc.spaced, tc.joined, wpm, a, b)
			}
		}
	}
}

func TestTextToVisemesLangSyllableRate(t *testing.T) {
	for _, tc := range []struct {
		lang, text string
		syllables  float64
	}{
		{"zh", "ni3hao3", 2},
		{"ja", "こんにちは", 5}, // ko n ni chi wa
		{"ja", "きって", 3},   // ki t te
		{"ko", "안녕하세요", 5},
		{"ko", "OK 네", 2}, // the English word is one syllable
	} {
		for _, wpm := range []float64{150, 300} {
			cues, _, err := TextToVisemesLang(tc.text, tc.lang, wpm)
			if err != nil {
				t.Fatal(err)
			}
			scale := DefaultLipSyncWPM / wpm
			dur := cues[len(cues)-1].Time - 0.04*scale - 0.08*scale
			want := tc.syllables * 60 / (wpm * lipSyllablesPerWord[tc.lang])
			if math.Abs(dur-want) > 1e-5 {
				t.Errorf("%s %q at %v wpm speaks for %v s, want %v", tc.lang, tc.text, wpm, dur, want)
			}
		}
	}
}

func TestPinyinSegment(t *testing.T) {
	for in, want := range map[string]string{
		"nihao":     "ni hao",
		"zhongguo":  "zhong guo",
		"xian":      "xian",
		"fangan":    "fan gan",
		"beijing":   "bei jing",
		"shanghai":  "shang hai",
		"yuanyin":   "yuan yin",
		"nver":      "nv er",
		"chuangzao": "chuang zao",
	} {
		got, ok := pinyinSegment(in)
		if !ok || strings.Join(got, " ") != want {
			t.Errorf("pinyinSegment(%q) = %q, %t; want %q", in, got, ok, want)
		}
	}
	if _, ok := pinyinSegment("xyz"); ok {
		t.Error("xyz segmented")
	}
}
