package gui

import "strings"

// desktopExecArg formats one argument for a freedesktop Desktop Entry Exec
// line: plain paths stay unquoted, while paths carrying spaces, field-code '%'
// or reserved shell/Exec characters are escaped and double-quoted per the
// Desktop Entry Specification.
func desktopExecArg(arg string) string {
	if !strings.ContainsAny(arg, " \t\n\"'\\><~|&;$*?#()`%") {
		return arg
	}
	escaped := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"`", "\\`",
		`$`, `\$`,
		`%`, `%%`,
		"\n", " ",
	).Replace(arg)
	return `"` + escaped + `"`
}
