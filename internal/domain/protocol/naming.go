package protocol

import (
	"strings"
	"unicode"
)

// Normalize maps every spelling of a name to one key: lower case without - or _.
// It runs for every request on every start, so it avoids allocating more than once.
func Normalize(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '-' || c == '_':
		case c >= 'A' && c <= 'Z':
			b = append(b, c+'a'-'A')
		case c < 0x80:
			b = append(b, c)
		default: // non-ASCII (rare): drop separators bytewise, then use strings.ToLower
			return strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(s, "-", ""), "_", ""))
		}
	}
	return string(b)
}

// Kebab turns GetSceneList into get-scene-list (acronyms stay together: GetHTTPPort -> get-http-port).
func Kebab(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i, c := range r {
		if unicode.IsUpper(c) && i > 0 && (unicode.IsLower(r[i-1]) || unicode.IsDigit(r[i-1]) || (i+1 < len(r) && unicode.IsLower(r[i+1]))) {
			b.WriteByte('-')
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String()
}

// Pascal turns get-scene-list or get_scene_list into GetSceneList. It is the
// best guess for requests obs-cli has no description for; PascalCase input is kept.
func Pascal(s string) string {
	if !strings.ContainsAny(s, "-_") {
		if s == "" {
			return s
		}
		r := []rune(s)
		r[0] = unicode.ToUpper(r[0])
		return string(r)
	}
	var b strings.Builder
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' }) {
		r := []rune(part)
		r[0] = unicode.ToUpper(r[0])
		b.WriteString(string(r))
	}
	return b.String()
}
