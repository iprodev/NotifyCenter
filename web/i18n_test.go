package web

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// dictionary reads the keys and texts of `const <name> = { key: 'text', … };`
// in the panel's i18n.js.
func dictionary(src, name string) (map[string]string, error) {
	start := strings.Index(src, "const "+name+" = {")
	if start < 0 {
		return nil, fmt.Errorf("no dictionary %q", name)
	}
	s := src[start+len("const "+name+" = {"):]
	out := map[string]string{}
	i := 0
	skip := func() {
		for i < len(s) {
			switch {
			case s[i] == ' ' || s[i] == '\n' || s[i] == '\t' || s[i] == '\r' || s[i] == ',':
				i++
			case strings.HasPrefix(s[i:], "//"):
				for i < len(s) && s[i] != '\n' {
					i++
				}
			default:
				return
			}
		}
	}
	quoted := func() (string, error) {
		q := s[i]
		i++
		var b strings.Builder
		for i < len(s) && s[i] != q {
			if s[i] == '\\' && i+1 < len(s) {
				i++
			}
			b.WriteByte(s[i])
			i++
		}
		if i >= len(s) {
			return "", fmt.Errorf("%s: a text does not end", name)
		}
		i++
		return b.String(), nil
	}
	for {
		skip()
		if i >= len(s) {
			return nil, fmt.Errorf("%s: the dictionary does not end", name)
		}
		if s[i] == '}' {
			return out, nil
		}
		var key string
		if s[i] == '\'' || s[i] == '"' {
			k, err := quoted()
			if err != nil {
				return nil, err
			}
			key = k
		} else {
			j := i
			for i < len(s) && (s[i] == '_' || s[i] >= '0' && s[i] <= '9' || s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z') {
				i++
			}
			key = s[j:i]
		}
		if key == "" || i >= len(s) || s[i] != ':' {
			return nil, fmt.Errorf("%s: expected a key near %q", name, s[i:min(len(s), i+30)])
		}
		i++
		skip()
		if i >= len(s) || (s[i] != '\'' && s[i] != '"') {
			return nil, fmt.Errorf("%s: %s has no text", name, key)
		}
		text, err := quoted()
		if err != nil {
			return nil, err
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("%s: %s is there twice", name, key)
		}
		out[key] = text
	}
}

var placeholder = regexp.MustCompile(`\{[a-zA-Z]+\}`)

func placeholders(s string) string {
	p := placeholder.FindAllString(s, -1)
	sort.Strings(p)
	return strings.Join(p, " ")
}

// Every language of the panel has every text, with the same {placeholders}.
func TestPanelLanguagesAreComplete(t *testing.T) {
	raw, err := os.ReadFile("admin/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	en, err := dictionary(src, "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(en) < 500 {
		t.Fatalf("only %d English texts were read", len(en))
	}
	for _, lang := range []string{"fa", "ckb"} {
		if !strings.Contains(src, lang+": '") {
			t.Errorf("%s is not in the list of languages", lang)
		}
		d, err := dictionary(src, lang)
		if err != nil {
			t.Fatal(err)
		}
		for k, text := range en {
			got, ok := d[k]
			switch {
			case !ok:
				t.Errorf("%s: %s is missing", lang, k)
			case strings.TrimSpace(got) == "":
				t.Errorf("%s: %s is empty", lang, k)
			case placeholders(got) != placeholders(text):
				t.Errorf("%s: %s has the placeholders %q, English has %q", lang, k, placeholders(got), placeholders(text))
			}
		}
		for k := range d {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: %s is not in English", lang, k)
			}
		}
	}
}
