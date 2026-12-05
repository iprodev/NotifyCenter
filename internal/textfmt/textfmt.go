// Package textfmt turns notification bodies into safe HTML and plain text.
//
// Markdown support is a deliberately small subset that is safe by
// construction: every character of the input is escaped, and only the tags
// this package writes itself ever reach the output. Supported syntax:
// paragraphs, line breaks, "- " and "1. " lists, **bold**, *italic* or
// _italic_, ~~strike~~, `code`, [label](url) and bare http(s) links.
package textfmt

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/iprodev/notifycenter/internal/model"
)

// HTML renders body as HTML. Plain text keeps its line breaks and gets
// clickable links; markdown uses the subset described in the package doc.
func HTML(body, format string) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	r := renderer{html: true, markdown: format == "markdown"}
	return r.blocks(body)
}

// Plain renders body as plain text with markdown syntax removed.
func Plain(body, format string) string {
	if format != "markdown" {
		return body
	}
	r := renderer{html: false, markdown: true}
	return strings.TrimSpace(r.blocks(body))
}

type renderer struct {
	html     bool
	markdown bool
}

func (r renderer) blocks(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	var out strings.Builder
	paras := splitParagraphs(body)
	for i, para := range paras {
		lines := strings.Split(para, "\n")
		if r.markdown {
			if items, ordered, ok := listItems(lines); ok {
				r.list(&out, items, ordered)
				if !r.html && i < len(paras)-1 {
					out.WriteString("\n\n")
				}
				continue
			}
		}
		if r.html {
			out.WriteString("<p>")
		}
		for j, line := range lines {
			if j > 0 {
				if r.html {
					out.WriteString("<br>")
				} else {
					out.WriteString("\n")
				}
			}
			out.WriteString(r.inline(line, true))
		}
		if r.html {
			out.WriteString("</p>")
		} else if i < len(paras)-1 {
			out.WriteString("\n\n")
		}
	}
	return out.String()
}

func splitParagraphs(body string) []string {
	var paras []string
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			paras = append(paras, strings.Join(cur, "\n"))
			cur = nil
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		cur = append(cur, strings.TrimRight(line, " \t"))
	}
	flush()
	return paras
}

// listItems reports whether every line of a paragraph is a list item.
func listItems(lines []string) (items []string, ordered bool, ok bool) {
	for i, line := range lines {
		t := strings.TrimLeft(line, " ")
		switch {
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "• "):
			if i > 0 && ordered {
				return nil, false, false
			}
			_, size := utf8.DecodeRuneInString(t)
			items = append(items, strings.TrimSpace(t[size:]))
		default:
			n := 0
			for n < len(t) && n < 4 && t[n] >= '0' && t[n] <= '9' {
				n++
			}
			if n == 0 || n+1 >= len(t) || (t[n] != '.' && t[n] != ')') || t[n+1] != ' ' {
				return nil, false, false
			}
			if i == 0 {
				ordered = true
			} else if !ordered {
				return nil, false, false
			}
			items = append(items, strings.TrimSpace(t[n+2:]))
		}
	}
	return items, ordered, len(items) > 0
}

func (r renderer) list(out *strings.Builder, items []string, ordered bool) {
	if !r.html {
		for i, it := range items {
			if i > 0 {
				out.WriteString("\n")
			}
			if ordered {
				out.WriteString(itoa(i+1) + ". ")
			} else {
				out.WriteString("• ")
			}
			out.WriteString(r.inline(it, true))
		}
		return
	}
	tag := "ul"
	if ordered {
		tag = "ol"
	}
	out.WriteString("<" + tag + ">")
	for _, it := range items {
		out.WriteString("<li>" + r.inline(it, true) + "</li>")
	}
	out.WriteString("</" + tag + ">")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (r renderer) esc(s string) string {
	if r.html {
		return html.EscapeString(s)
	}
	return s
}

func (r renderer) wrap(tag, inner string) string {
	if !r.html {
		return inner
	}
	return "<" + tag + ">" + inner + "</" + tag + ">"
}

func (r renderer) link(url, label string) string {
	if !r.html {
		return label
	}
	return `<a href="` + html.EscapeString(url) + `" target="_blank" rel="noopener noreferrer nofollow">` + label + `</a>`
}

// inline renders one line. allowLinks is false inside link labels.
func (r renderer) inline(s string, allowLinks bool) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		rest := s[i:]

		if allowLinks && (strings.HasPrefix(rest, "https://") || strings.HasPrefix(rest, "http://")) && boundaryBefore(s, i) {
			end := autolinkEnd(rest)
			if u := rest[:end]; end > len("https://") && model.SafeLinkURL(u) {
				out.WriteString(r.link(u, r.esc(u)))
				i += end
				continue
			}
		}

		if r.markdown {
			switch {
			case rest[0] == '`':
				if j := strings.IndexByte(rest[1:], '`'); j > 0 {
					out.WriteString(r.wrap("code", r.esc(rest[1:1+j])))
					i += j + 2
					continue
				}
			case rest[0] == '[' && allowLinks:
				if label, url, n, ok := parseLink(rest); ok && model.SafeLinkURL(url) {
					out.WriteString(r.link(url, r.inline(label, false)))
					i += n
					continue
				}
			case strings.HasPrefix(rest, "**") || strings.HasPrefix(rest, "__"):
				if j := strings.Index(rest[2:], rest[:2]); j > 0 && !unicode.IsSpace(rune(rest[2])) {
					out.WriteString(r.wrap("strong", r.inline(rest[2:2+j], allowLinks)))
					i += j + 4
					continue
				}
			case strings.HasPrefix(rest, "~~"):
				if j := strings.Index(rest[2:], "~~"); j > 0 {
					out.WriteString(r.wrap("del", r.inline(rest[2:2+j], allowLinks)))
					i += j + 4
					continue
				}
			case rest[0] == '*' || (rest[0] == '_' && boundaryBefore(s, i)):
				mark := rest[:1]
				if len(rest) > 1 && !unicode.IsSpace(rune(rest[1])) {
					if j := strings.Index(rest[1:], mark); j > 0 && (mark == "*" || boundaryAfter(rest, j+2)) {
						out.WriteString(r.wrap("em", r.inline(rest[1:1+j], allowLinks)))
						i += j + 2
						continue
					}
				}
			}
		}

		_, size := utf8.DecodeRuneInString(rest)
		out.WriteString(r.esc(rest[:size]))
		i += size
	}
	return out.String()
}

// parseLink parses "[label](url)" at the start of s.
func parseLink(s string) (label, url string, n int, ok bool) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if i+1 >= len(s) || s[i+1] != '(' {
					return "", "", 0, false
				}
				end := strings.IndexByte(s[i+2:], ')')
				if end < 0 {
					return "", "", 0, false
				}
				label = s[1:i]
				url = strings.TrimSpace(s[i+2 : i+2+end])
				if label == "" || url == "" || strings.ContainsAny(url, " \t") {
					return "", "", 0, false
				}
				return label, url, i + 3 + end, true
			}
		}
	}
	return "", "", 0, false
}

func autolinkEnd(s string) int {
	end := len(s)
	for i, r := range s {
		if unicode.IsSpace(r) || r == '<' || r == '>' || r == '"' || r == '\'' {
			end = i
			break
		}
	}
	// Trailing punctuation usually ends the sentence, not the link.
	for end > 0 && strings.ContainsRune(".,;:!?)]}*_~", rune(s[end-1])) {
		if s[end-1] == ')' && strings.Count(s[:end], "(") >= strings.Count(s[:end], ")") {
			break
		}
		end--
	}
	return end
}

func boundaryBefore(s string, i int) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

func boundaryAfter(s string, i int) bool {
	if i >= len(s) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// Dir guesses the writing direction of s from its first strong character,
// the way dir="auto" does in HTML. It returns "rtl" or "ltr", falling back
// to fallback when s has no letters.
func Dir(s, fallback string) string {
	for _, r := range s {
		if isRTL(r) {
			return "rtl"
		}
		if unicode.IsLetter(r) {
			return "ltr"
		}
	}
	return fallback
}

func isRTL(r rune) bool {
	switch {
	case r >= 0x0590 && r <= 0x08FF: // Hebrew, Arabic, Syriac, Thaana, NKo, Samaritan, Mandaic, Arabic Extended
		return true
	case r >= 0xFB1D && r <= 0xFDFF: // Hebrew and Arabic presentation forms A
		return true
	case r >= 0xFE70 && r <= 0xFEFF: // Arabic presentation forms B
		return true
	case r >= 0x10800 && r <= 0x10FFF: // historic RTL scripts
		return true
	case r >= 0x1E800 && r <= 0x1EFFF: // Adlam, Arabic mathematical symbols
		return true
	}
	return false
}

// RTLLocale reports whether a locale tag is normally written right to left.
func RTLLocale(locale string) bool {
	base, _, _ := strings.Cut(model.NormalizeLocale(locale), "-")
	switch base {
	case "ar", "fa", "he", "iw", "ur", "ps", "ckb", "sd", "ug", "yi", "dv", "ks", "ku-arab", "prs", "lrc", "mzn", "glk", "bal":
		return true
	}
	return false
}
