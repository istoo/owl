// Package textcut keeps text that goes to a person short without cutting
// a character in two. A vendor's answer is often Chinese (Volcengine's,
// Zhipu's), and a cut inside a multi-byte character showed as "…".
package textcut

import "unicode/utf8"

// Clip is s cut to at most n bytes, backing off to where a character
// begins, with tail after it when anything went. Text within n bytes is s
// itself, and ASCII text cut here is the same bytes a hand-written
// s[:n] + tail gives: the byte budget and the suffix are unchanged.
func Clip(s string, n int, tail string) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + tail
}

// ClipTail is s's last n bytes, starting where a character begins, with
// head before them when some went.
func ClipTail(s string, n int, head string) string {
	if len(s) <= n {
		return s
	}
	i := len(s) - n
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return head + s[i:]
}
