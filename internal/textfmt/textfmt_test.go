package textfmt

import (
	"strings"
	"testing"
)

func TestHTMLEscapesEverything(t *testing.T) {
	cases := []string{
		`<script>alert(1)</script>`,
		`<img src=x onerror=alert(1)>`,
		`[click](javascript:alert(1))`,
		`[x](data:text/html,<script>alert(1)</script>)`,
		`**<b>bold</b>**`,
		"`<code>`",
		`[a](https://e.com" onmouseover="alert(1))`,
		`https://e.com/"><script>`,
	}
	for _, in := range cases {
		for _, format := range []string{"text", "markdown"} {
			out := HTML(in, format)
			for _, bad := range []string{"<script", "<img", `href="javascript:`, `href="data:`, `" onmouseover`, "<b>"} {
				if strings.Contains(out, bad) {
					t.Errorf("HTML(%q, %s) = %q contains %q", in, format, out, bad)
				}
			}
		}
	}
}

func TestMarkdownSubset(t *testing.T) {
	cases := map[string]string{
		"**bold** and *em*":           "<p><strong>bold</strong> and <em>em</em></p>",
		"a\nb\n\nc":                   "<p>a<br>b</p><p>c</p>",
		"- one\n- two":                "<ul><li>one</li><li>two</li></ul>",
		"1. one\n2. two":              "<ol><li>one</li><li>two</li></ol>",
		"see [docs](https://e.com/x)": `<p>see <a href="https://e.com/x" target="_blank" rel="noopener noreferrer nofollow">docs</a></p>`,
		"go to https://e.com/a.":      `<p>go to <a href="https://e.com/a" target="_blank" rel="noopener noreferrer nofollow">https://e.com/a</a>.</p>`,
		"snake_case_name stays":       "<p>snake_case_name stays</p>",
		"`a*b*c`":                     "<p><code>a*b*c</code></p>",
		"~~old~~ new":                 "<p><del>old</del> new</p>",
		"[app](myapp://settings)":     `<p><a href="myapp://settings" target="_blank" rel="noopener noreferrer nofollow">app</a></p>`,
	}
	for in, want := range cases {
		if got := HTML(in, "markdown"); got != want {
			t.Errorf("HTML(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestTextFormatKeepsMarkdownLiteral(t *testing.T) {
	got := HTML("**not bold** <b>", "text")
	want := "<p>**not bold** &lt;b&gt;</p>"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPlain(t *testing.T) {
	got := Plain("**Hi** [there](https://e.com)\n\n- a\n- b", "markdown")
	want := "Hi there\n\n• a\n• b"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDir(t *testing.T) {
	cases := []struct{ in, want string }{
		{"سلام دنیا", "rtl"},
		{"Hello", "ltr"},
		{"123 سلام", "rtl"},
		{"שלום", "rtl"},
		{"سڵاو", "rtl"},
		{"", "ltr"},
		{"!!!", "ltr"},
	}
	for _, c := range cases {
		if got := Dir(c.in, "ltr"); got != c.want {
			t.Errorf("Dir(%q) = %s, want %s", c.in, got, c.want)
		}
	}
	if !RTLLocale("ckb") || !RTLLocale("fa-IR") || RTLLocale("sv") || RTLLocale("kmr") {
		t.Error("RTLLocale is wrong")
	}
}
