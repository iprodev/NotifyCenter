package server

import (
	"html"
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"github.com/iprodev/notifycenter/docs"
)

const docsCSP = "default-src 'none'; style-src 'unsafe-inline'; img-src https: data:; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// baseURL is the server's own URL as the client reached it.
func (s *Server) baseURL(r *http.Request) string {
	scheme := "http"
	if s.px.isHTTPS(r) {
		scheme = "https"
	}
	host := r.Host
	if host == "" || strings.ContainsAny(host, " /\\<>\"'") {
		host = "localhost"
	}
	return scheme + "://" + host
}

// llmsText fills in the server's address: the configured public URL, or
// else the Host the request used. The second is never cached by shared
// caches, so a forged Host cannot end up in someone else's copy.
func (s *Server) llmsText(r *http.Request) (text string, shared bool) {
	base := s.publicURL(r.Context())
	shared = base != ""
	if !shared {
		base = s.baseURL(r)
	}
	return strings.ReplaceAll(docs.LLMs, "{base}", base), shared
}

func (s *Server) handleLLMs(w http.ResponseWriter, r *http.Request) {
	text, shared := s.llmsText(r)
	writeText(w, text, shared)
}

func (s *Server) handleLLMsFull(w http.ResponseWriter, r *http.Request) {
	text, shared := s.llmsText(r)
	writeText(w, text+"\n\n---\n\n"+docs.API, shared)
}

func writeText(w http.ResponseWriter, text string, shared bool) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	if shared {
		h.Set("Cache-Control", "public, max-age=300")
	} else {
		h.Set("Cache-Control", "private, max-age=300")
		h.Set("Vary", "Host")
	}
	h.Set("Access-Control-Allow-Origin", "*")
	w.Write([]byte(text))
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=300")
	h.Set("Access-Control-Allow-Origin", "*")
	w.Write(docs.OpenAPI)
}

func (s *Server) handleDocs(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=300")
	h.Set("Content-Security-Policy", docsCSP)
	h.Set("X-Frame-Options", "DENY")
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width,initial-scale=1"><title>NotifyCenter API</title>` +
		`<link rel="icon" href="/admin/icon.svg"><style>` + docsStyle + `</style></head><body><header><a href="/admin/">NotifyCenter</a>` +
		`<nav><a href="/openapi.json">OpenAPI</a><a href="/llms.txt">llms.txt</a><a href="https://github.com/iprodev/NotifyCenter">GitHub</a></nav></header><main>`)
	b.WriteString(renderMarkdown(docs.API))
	b.WriteString(`</main></body></html>`)
	w.Write([]byte(b.String()))
}

const docsStyle = `:root{color-scheme:light dark;--fg:#1c2024;--mu:#60646c;--bg:#fff;--bd:#e4e4e9;--cd:#f4f4f7;--a:#5b5bd6}
@media(prefers-color-scheme:dark){:root{--fg:#edeef0;--mu:#a0a7b4;--bg:#111113;--bd:#2e3135;--cd:#1c1d20;--a:#9b9ef0}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:15px/1.6 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
header{position:sticky;top:0;display:flex;align-items:center;gap:16px;padding:12px 20px;background:var(--bg);border-bottom:1px solid var(--bd);z-index:1}
header>a{font-weight:700;color:var(--fg);text-decoration:none}header nav{margin-inline-start:auto;display:flex;gap:14px;font-size:14px}
main{max-width:900px;margin:0 auto;padding:8px 20px 80px}a{color:var(--a)}
h1{font-size:30px;margin:28px 0 8px}h2{font-size:22px;margin:44px 0 10px;padding-top:12px;border-top:1px solid var(--bd)}
h3{font-size:17px;margin:28px 0 8px}h4{font-size:15px;margin:20px 0 6px}h2 a.h,h3 a.h{color:inherit;text-decoration:none}
code{font:13px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;background:var(--cd);padding:1px 5px;border-radius:5px;overflow-wrap:anywhere}
pre{background:var(--cd);border:1px solid var(--bd);border-radius:10px;padding:12px 14px;overflow-x:auto}pre code{background:none;padding:0;overflow-wrap:normal}
.t{overflow-x:auto;margin:12px 0}table{border-collapse:collapse;width:100%;font-size:14px}
th,td{border:1px solid var(--bd);padding:6px 10px;text-align:start;vertical-align:top}th{background:var(--cd)}
hr{border:0;border-top:1px solid var(--bd);margin:32px 0}li{margin:3px 0}
h1,h2,h3,h4{scroll-margin-top:64px}h3 code,h4 code{font-size:15px;font-weight:600}`

var (
	reLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	reStrong = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reOList  = regexp.MustCompile(`^\d+\.\s+`)
)

// renderMarkdown turns the Markdown of the API reference into HTML. It
// knows the parts that file uses: headings, paragraphs, lists, tables,
// fenced code, rules, inline code, bold and links.
func renderMarkdown(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var b strings.Builder
	var para []string
	flush := func() {
		if len(para) > 0 {
			b.WriteString("<p>" + inline(strings.Join(para, " ")) + "</p>\n")
			para = nil
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			flush()
			lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			cls := ""
			if lang != "" {
				cls = ` class="language-` + html.EscapeString(lang) + `"`
			}
			b.WriteString("<pre><code" + cls + ">" + html.EscapeString(strings.Join(code, "\n")) + "</code></pre>\n")
		case trimmed == "":
			flush()
		case trimmed == "---":
			flush()
			b.WriteString("<hr>\n")
		case strings.HasPrefix(trimmed, "#"):
			flush()
			level := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
			if level > 6 {
				level = 6
			}
			text := strings.TrimSpace(trimmed[level:])
			tag := string(rune('0' + level))
			id := slug(text)
			if level >= 2 && level <= 3 {
				b.WriteString(`<h` + tag + ` id="` + id + `"><a class="h" href="#` + id + `">` + inline(text) + `</a></h` + tag + ">\n")
			} else {
				b.WriteString(`<h` + tag + ` id="` + id + `">` + inline(text) + `</h` + tag + ">\n")
			}
		case strings.HasPrefix(trimmed, "|"):
			flush()
			var rows [][]string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				rows = append(rows, tableCells(strings.TrimSpace(lines[i])))
			}
			i--
			b.WriteString(`<div class="t"><table>`)
			for r, cells := range rows {
				if r == 1 && isSeparator(cells) {
					continue
				}
				cell := "td"
				if r == 0 {
					cell = "th"
				}
				b.WriteString("<tr>")
				for _, c := range cells {
					b.WriteString("<" + cell + ">" + inline(c) + "</" + cell + ">")
				}
				b.WriteString("</tr>")
			}
			b.WriteString("</table></div>\n")
		case strings.HasPrefix(trimmed, "- ") || reOList.MatchString(trimmed):
			flush()
			ordered := !strings.HasPrefix(trimmed, "- ")
			tag := "ul"
			if ordered {
				tag = "ol"
			}
			b.WriteString("<" + tag + ">")
			for ; i < len(lines); i++ {
				t := strings.TrimSpace(lines[i])
				var item string
				switch {
				case !ordered && strings.HasPrefix(t, "- "):
					item = t[2:]
				case ordered && reOList.MatchString(t):
					item = reOList.ReplaceAllString(t, "")
				default:
					i--
					goto done
				}
				b.WriteString("<li>" + inline(item) + "</li>")
			}
		done:
			b.WriteString("</" + tag + ">\n")
		default:
			para = append(para, trimmed)
		}
	}
	flush()
	return b.String()
}

func isSeparator(cells []string) bool {
	for _, c := range cells {
		if strings.Trim(c, "-: ") != "" {
			return false
		}
	}
	return true
}

// tableCells splits a table row on pipes outside code spans.
func tableCells(row string) []string {
	row = strings.TrimSuffix(strings.TrimPrefix(row, "|"), "|")
	var cells []string
	var cur strings.Builder
	ticks := 0
	for i := 0; i < len(row); i++ {
		c := row[i]
		if c == '`' {
			n := 1
			for i+n < len(row) && row[i+n] == '`' {
				n++
			}
			switch {
			case ticks == 0:
				ticks = n
			case ticks == n:
				ticks = 0
			}
			cur.WriteString(row[i : i+n])
			i += n - 1
			continue
		}
		if c == '|' && ticks == 0 {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

// inline renders code spans, bold and links in one line of Markdown.
func inline(s string) string {
	var b strings.Builder
	for len(s) > 0 {
		i := strings.IndexByte(s, '`')
		if i < 0 {
			b.WriteString(inlineText(s))
			break
		}
		b.WriteString(inlineText(s[:i]))
		n := 1
		for i+n < len(s) && s[i+n] == '`' {
			n++
		}
		fence := strings.Repeat("`", n)
		end := strings.Index(s[i+n:], fence)
		if end < 0 {
			b.WriteString(html.EscapeString(s[i:]))
			break
		}
		code := strings.TrimSpace(s[i+n : i+n+end])
		b.WriteString("<code>" + html.EscapeString(code) + "</code>")
		s = s[i+n+end+n:]
	}
	return b.String()
}

func inlineText(s string) string {
	s = html.EscapeString(s)
	s = reStrong.ReplaceAllString(s, "<strong>$1</strong>")
	return reLink.ReplaceAllStringFunc(s, func(m string) string {
		sub := reLink.FindStringSubmatch(m)
		href := html.UnescapeString(sub[2])
		if !strings.HasPrefix(href, "https://") && !strings.HasPrefix(href, "http://") && !strings.HasPrefix(href, "#") && !strings.HasPrefix(href, "/") {
			return m
		}
		return `<a href="` + html.EscapeString(href) + `">` + sub[1] + `</a>`
	})
}

// slug makes a heading ID the way GitHub does, so links work in both places.
func slug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}
