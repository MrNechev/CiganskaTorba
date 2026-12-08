package tools

import (
	"errors"
	"strings"
)

// SplitArgs splits s into words like a POSIX shell would for quoting purposes
// only: single quotes, double quotes and backslash escapes are honoured, but
// nothing is ever expanded or evaluated ($VAR, $(cmd), `cmd`, globs, ~ and #
// are all literal). The result goes straight into argv; no shell is involved.
func SplitArgs(s string) ([]string, error) {
	var (
		words              []string
		cur                strings.Builder
		inWord             bool
		inSingle, inDouble bool
	)
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case inSingle:
			if r == '\'' {
				inSingle = false
			} else {
				cur.WriteRune(r)
			}
		case inDouble:
			switch r {
			case '"':
				inDouble = false
			case '\\':
				// Inside double quotes a backslash only escapes " \ $ ` and newline.
				if i+1 < len(rs) && strings.ContainsRune("\"\\$`\n", rs[i+1]) {
					i++
					if rs[i] != '\n' {
						cur.WriteRune(rs[i])
					}
				} else {
					cur.WriteRune(r)
				}
			default:
				cur.WriteRune(r)
			}
		case r == '\'':
			inSingle, inWord = true, true
		case r == '"':
			inDouble, inWord = true, true
		case r == '\\':
			if i+1 >= len(rs) {
				return nil, errors.New("trailing backslash")
			}
			i++
			if rs[i] != '\n' { // backslash-newline is a line continuation
				cur.WriteRune(rs[i])
				inWord = true
			}
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inSingle || inDouble {
		return nil, errors.New("unterminated quote")
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, nil
}
