// Package natsort compares strings the way a person reads file names: the
// numbers inside them count as numbers, so "10.jpg" sorts after "9.jpg" and
// not before "2.jpg".
package natsort

import "strings"

// Less reports whether a sorts before b.
func Less(a, b string) bool {
	for {
		if a == "" || b == "" {
			return a == ""
		}
		pa, na := split(a)
		pb, nb := split(b)
		if pa != "" && pb != "" {
			if pa != pb {
				return pa < pb
			}
			a, b = a[len(pa):], b[len(pb):]
			continue
		}
		if na > 0 && nb > 0 {
			ca := strings.TrimLeft(a[:na], "0")
			cb := strings.TrimLeft(b[:nb], "0")
			if ca == "" {
				ca = "0"
			}
			if cb == "" {
				cb = "0"
			}
			if len(ca) != len(cb) {
				return len(ca) < len(cb)
			}
			if ca != cb {
				return ca < cb
			}
			// Same value, different padding: fewer leading zeros first, so the
			// order does not depend on the sort being stable.
			if na != nb {
				return na < nb
			}
			a, b = a[na:], b[nb:]
			continue
		}
		return a < b
	}
}

// split returns the byte length of the leading run of digits (digits > 0) or
// of the leading run of non-digits, and which one it is.
func split(s string) (string, int) {
	for i := 0; i < len(s); i++ {
		if isDigit(s[i]) {
			if i == 0 {
				j := 0
				for j < len(s) && isDigit(s[j]) {
					j++
				}
				return "", j
			}
			return s[:i], 0
		}
	}
	return s, 0
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
