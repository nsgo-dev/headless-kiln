package clicore

import (
	"slices"
	"testing"
)

// TestUnmatchedWords checks which parts of a query are named as matching nothing when only a few words and pairs are known.
func TestUnmatchedWords(t *testing.T) {
	matched := func(words []string, i int) bool {
		return slices.Contains([]string{"wall", "model", "animation", "chair", "water", "crate"}, words[i])
	}
	known := func(pair string) bool { return slices.Contains([]string{"会议", "椅子", "烟雾"}, pair) }
	for _, c := range []struct {
		query string
		want  []string
	}{
		{"wooden crate", []string{"wooden"}},
		{"please make her a crate, 2 metres tall and 1k", []string{"metres", "tall"}},
		{"crate Crate", nil},
		{"挡浪墙", []string{"挡浪"}},
		{"裁掉动画前半秒", []string{"裁掉", "前半秒"}},
		{"有烟雾的动画", nil},
		{"水手", []string{"水手"}},
		{"会议室的椅子", nil},
		{"把手", []string{"把手"}},
		{"把螺旋桨动画", []string{"螺旋桨"}},
		{"模型减面", []string{"减面"}},
		{"闪烁的霓虹 crate, 闪烁", []string{"闪烁", "霓虹"}},
		{"меч", []string{"меч"}},
		{"", nil},
	} {
		if got := UnmatchedWords(c.query, matched, known); !slices.Equal(got, c.want) {
			t.Errorf("UnmatchedWords(%q) = %q, want %q", c.query, got, c.want)
		}
	}
}
