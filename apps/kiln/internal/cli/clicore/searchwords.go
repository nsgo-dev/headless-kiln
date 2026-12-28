package clicore

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
)

// SearchQuery is the query of a kiln help -search or kiln gen -search as both rank it.
type SearchQuery struct {
	// Words are the query's words in lowercase: the terms of searchChinese in English, and each of searchPhrases as its one word.
	Words []string
	// ReadAs is the English a Chinese query was read as, "" for a query without Chinese or with none of the terms of searchChinese.
	ReadAs string
	// Note says that search works best in English, for a query in another script of which nothing was read; "" for any other.
	Note string
}

// searchEnglishNote is the Note of a query nothing of which was read.
const searchEnglishNote = `Search works best in English, such as "reduce the triangle count" or "wooden crate".`

// searchPhrases are the words of several that mean one word of the summaries, which their single words would miss: level of detail is no level and no detail.
var searchPhrases = [][2]string{
	{"level of detail", "lod"}, {"ambient occlusion", "ao"}, {"height map", "heightmap"}, {"sprite sheet", "spritesheet"}, {"user interface", "ui"}, {"green screen", "chroma"},
	{"triangle count", "polycount"}, {"poly count", "polycount"}, {"polygon count", "polycount"}, {"face count", "polycount"},
}

// searchChinese are the Chinese terms search reads, each with its English; the longest term that fits is read first and any other character is skipped. Add a term here when a query needs it, and keep to words that name a job, a kind of data or a common prop.
const searchChinese = `
生成 generate, 制作 make a, 做一 make a, 画 draw, 转 to, 转换 convert, 转成 to, 导入 import, 导出 export, 检查 check, 比较 compare, 修复 repair, 合并 merge, 拆分 split, 压缩 compress, 优化 optimize, 打包 pack, 拆开 split, 缩小 resize, 缩小文件 shrink file, 太重 heavy
模型 model, 网格 mesh, 减面 reduce triangle count, 简化 simplify, 减到 reduce, 降到 reduce, 降到地面 drop to ground, 面数 triangle count, 三角面 triangle count, 细分 subdivide, 平滑 smooth, 光滑 smooth, 倒角 bevel, 圆角 bevel, 倒圆角 bevel, 破洞 hole, 补洞 fill hole, 碎片 fragments, 炸碎 shatter, 镜像 mirror, 布尔 boolean, 立方体 cube
贴图 texture, 纹理 texture, 材质 material, 法线 normal, 法线贴图 normal map, 高度图 heightmap, 无缝 seamless, 图集 atlas, 展开 unwrap, 颜色 color, 换色 recolor, 换颜色 recolor, 改颜色 recolor, 换个颜色 recolor, 改个颜色 recolor, 烘焙 bake, 光照贴图 lightmap, 环境光遮蔽 ambient occlusion
骨骼 skeleton, 绑定 rig, 蒙皮 skin, 权重 weights, 动画 animation, 动作 animation, 片段 clip, 走路 walk, 行走 walk, 跑步 run, 攻击 attack, 挥手 wave hand, 待机 idle, 表情 expression, 口型 lip sync, 布料 cloth, 头发 hair
渲染 render, 图片 image, 图像 image, 截图 screenshot, 缩略图 thumbnail, 图片大小 image resize, 去掉背景 remove background, 去背景 remove background, 视频 video, 转台 turntable, 场景 scene, 关卡 level, 模块化 modular, 灯光 lighting, 打光 lighting, 物理 physics, 碰撞 collision, 碰撞体 collision, 导航网格 navmesh, 地形 terrain, 撒 scatter, 手机 mobile, 天空 sky
图标 icon, 精灵图 sprite sheet, 像素 pixel, 界面 ui, 按钮 buttons, 光标 cursor, 鼠标 mouse, 声音 sound, 音效 sound effect, 音乐 music
角色 character, 人物 character, 怪物 monster, 武器 weapon, 剑 sword, 盾 shield, 枪 gun, 弓 bow, 箱 crate, 宝箱 chest, 桶 barrel, 桌 table, 椅 chair, 床 bed, 灯 lamp, 门 door, 窗 window, 墙 wall, 车 car, 卡车 truck, 船 boat, 飞机 plane
房子 house, 房屋 house, 村庄 village, 村子 village, 城堡 castle, 塔 tower, 桥 bridge, 树 tree, 草 grass, 花 flower, 石 stone, 木 wood, 砖 brick, 金属 metal, 水 water, 火 fire, 烟雾 smoke
`

// searchChineseEnglish is searchChinese by term, and searchChineseLongest the characters of its longest one.
var (
	searchChineseEnglish = map[string]string{}
	searchChineseLongest = 0
)

func init() {
	for _, term := range strings.FieldsFunc(searchChinese, func(r rune) bool { return r == ',' || r == '\n' }) {
		chinese, english, _ := strings.Cut(strings.TrimSpace(term), " ")
		if _, ok := searchChineseEnglish[chinese]; ok {
			panic("clicore: searchChinese has " + chinese + " twice")
		}
		searchChineseEnglish[chinese] = english
		searchChineseLongest = max(searchChineseLongest, len([]rune(chinese)))
	}
}

// ReadSearchQuery reads query as search ranks it.
func ReadSearchQuery(query string) SearchQuery {
	var q SearchQuery
	var b strings.Builder
	read := false
	for _, p := range readPieces(query) {
		if !p.han {
			b.WriteString(p.english)
			continue
		}
		b.WriteString(" " + p.english + " ")
		read = read || p.english != ""
	}
	english := b.String()
	q.Words = replacePhrases(helpWords(english), true)
	if read {
		q.ReadAs = strings.Join(strings.Fields(english), " ")
	} else if !saysChinese(query) && strings.ContainsFunc(query, func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) }) {
		q.Note = searchEnglishNote
	}
	return q
}

// SearchReading is what the documents of kiln help -search and kiln gen -search say besides their matches.
type SearchReading struct {
	// ReadAs is the English a Chinese query was ranked as.
	ReadAs string `json:"readAs,omitempty"`
	// Unmatched are the words of the query that matched nothing, and for Chinese the longest runs of characters.
	Unmatched []string `json:"unmatched,omitempty"`
	// Note says that search works best in English, when no word of a query in another script was read, and that the matches fit only the rest of the query, when there are Unmatched words.
	Note string `json:"note,omitempty"`
	// Next is the other search to run when none of the matches fits.
	Next string `json:"next,omitempty"`
}

// ReadingOf returns the reading of query, with next, such as "kiln gen -search", as the other search, and unmatched as what of it matched nothing. found is whether the search has any match; one without says so itself.
func ReadingOf(query, next string, unmatched []string, found bool) SearchReading {
	q := ReadSearchQuery(query)
	r := SearchReading{ReadAs: q.ReadAs, Unmatched: unmatched, Note: q.Note, Next: fmt.Sprintf("%s %q", next, query)}
	if found {
		r.Note = strings.TrimSpace(unmatchedNote(unmatched) + " " + q.Note)
	}
	return r
}

// Title is query as the text output names it, with the English it was read as.
func (r SearchReading) Title(query string) string {
	if r.ReadAs != "" {
		return fmt.Sprintf("%q, read as %q", query, r.ReadAs)
	}
	return fmt.Sprintf("%q", query)
}

// WriteNote writes the note as a line of its own, if there is one.
func (r SearchReading) WriteNote(w io.Writer) {
	if r.Note != "" {
		fmt.Fprintln(w, r.Note)
	}
}

// searchPiece is a part of a query as search reads it: the text between Chinese characters, a term of searchChinese, or a Chinese character of none.
type searchPiece struct {
	text    string
	han     bool
	english string // text itself without Chinese, a term's English, or "" for a character of no term
}

// readPieces splits query into its pieces, in order and without a gap.
func readPieces(query string) []searchPiece {
	var pieces []searchPiece
	runes := []rune(query)
	for i := 0; i < len(runes); {
		if n := slices.IndexFunc(runes[i:], func(r rune) bool { return unicode.Is(unicode.Han, r) }); n != 0 {
			if n < 0 {
				n = len(runes) - i
			}
			text := string(runes[i : i+n])
			pieces = append(pieces, searchPiece{text: text, english: text})
			i += n
			continue
		}
		p := searchPiece{text: string(runes[i]), han: true}
		n := min(searchChineseLongest, len(runes)-i)
		for ; n > 0; n-- {
			if term, ok := searchChineseEnglish[string(runes[i:i+n])]; ok {
				p.text, p.english = string(runes[i:i+n]), term
				break
			}
		}
		pieces = append(pieces, p)
		i += max(n, 1)
	}
	return pieces
}

// replacePhrases returns words with the one word of each of searchPhrases in place of the phrase, or after it when replace is false, as the summaries keep their own words too.
func replacePhrases(words []string, replace bool) []string {
	var out []string
next:
	for i := 0; i < len(words); {
		for _, p := range searchPhrases {
			phrase := strings.Fields(p[0])
			if i+len(phrase) > len(words) || !slices.EqualFunc(phrase, words[i:i+len(phrase)], func(a, b string) bool { return helpStem(a) == helpStem(b) }) {
				continue
			}
			if !replace {
				out = append(out, words[i:i+len(phrase)]...)
			}
			out = append(out, p[1])
			i += len(phrase)
			continue next
		}
		out = append(out, words[i])
		i++
	}
	return out
}
