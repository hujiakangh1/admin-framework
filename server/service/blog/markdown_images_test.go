package blog

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMarkdownImageDestinations(t *testing.T) {
	cases := []struct {
		name     string
		markdown string
		want     []string
		rawHTML  bool
	}{
		{"none", "# 标题\n\n普通 [链接](https://example.test) 文字", nil, false},
		{"inline", "前 ![图](uploads/file/a.png) 后", []string{"uploads/file/a.png"}, false},
		{"title and angle brackets", `![a](uploads/file/a.png "标题") ![b](<uploads/file/b c.png>)`, []string{"uploads/file/a.png", "uploads/file/b c.png"}, false},
		{"nested alt and parens", `![a [b] c](uploads/file/x(1).png)`, []string{"uploads/file/x(1).png"}, false},
		{"escaped bang is text", `\![a](https://evil.test/a.png)`, nil, false},
		{"backslash escapes in destination", `![a](uploads/file/a\_b.png)`, []string{"uploads/file/a_b.png"}, false},
		{"reference full", "![图][logo]\n\n[logo]: https://evil.test/a.png", []string{"https://evil.test/a.png"}, false},
		{"reference collapsed and shortcut", "![Logo][] ![logo]\n\n[LOGO]: <uploads/file/l.png> \"t\"", []string{"uploads/file/l.png", "uploads/file/l.png"}, false},
		{"undefined reference is text", "![logo]", nil, false},
		{"fenced code skipped", "```md\n![x](https://evil.test/a.png)\n<img src=x>\n```\n~~~\n![y](https://evil.test/b.png)\n~~~", nil, false},
		{"inline code skipped", "用 `![x](https://evil.test/a.png)` 和 ``<img>`` 写图片", nil, false},
		{"raw html image", `<p><IMG src="uploads/file/a.png"></p>`, nil, true},
		{"multiline", "![a](\nuploads/file/a.png\n)", []string{"uploads/file/a.png"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, rawHTML := markdownImageDestinations(tc.markdown)
			require.Equal(t, tc.want, got)
			require.Equal(t, tc.rawHTML, rawHTML)
		})
	}
}

func FuzzMarkdownImageDestinations(f *testing.F) {
	for _, seed := range []string{"![a](b.png)", "![a][", "![", "\\", "`", "![a](<b", "[x]: <y>\n![x]", "```\n![a](b)"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, markdown string) {
		markdownImageDestinations(markdown)
	})
}
