package openapi

import (
	"fmt"
	"hash/fnv"
	"strings"
	"unicode/utf8"
)

// componentName derives a valid component name from a Go type name. A name that
// is already a valid component name is returned unchanged, so existing
// components and DTO names keep their spelling. Slice, pointer and generic
// syntax is rewritten with hyphenated words, which no ordinary package-qualified
// Go type name contains.
func componentName(goName string) string {
	if validComponentName(goName) {
		return goName
	}
	var builder strings.Builder
	builder.Grow(len(goName) + 8)
	for i := 0; i < len(goName); {
		if strings.HasPrefix(goName[i:], "[]") {
			builder.WriteString("List-")
			i += 2
			continue
		}
		r, size := utf8.DecodeRuneInString(goName[i:])
		switch {
		case r == '*':
			builder.WriteString("Ptr-")
		case r == '[':
			builder.WriteString("-Of-")
		case r == ']':
			builder.WriteByte('-')
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '_':
			builder.WriteRune(r)
		default:
			builder.WriteByte('-')
		}
		i += size
	}
	name := strings.Trim(builder.String(), "-")
	if name == "" {
		name = "Go"
	}
	if first := name[0]; (first < 'a' || first > 'z') && (first < 'A' || first > 'Z') {
		name = "Go-" + name
	}
	if len(name) > 128 {
		hash := fnv.New64a()
		_, _ = hash.Write([]byte(goName))
		suffix := fmt.Sprintf("-%016x", hash.Sum64())
		name = name[:128-len(suffix)] + suffix
	}
	return name
}
