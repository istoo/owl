package wslrun

import (
	"reflect"
	"testing"
	"unicode/utf16"
)

func utf16LE(s string, bom bool) []byte {
	var b []byte
	if bom {
		b = append(b, 0xff, 0xfe)
	}
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

// wsl.exe -l -q speaks UTF-16LE, a BOM or not, or UTF-8 under WSL_UTF8. A
// list whose first name starts with a letter outside ASCII has no NUL in
// its second byte, and is UTF-16LE all the same.
func TestDistros(t *testing.T) {
	for _, list := range []struct {
		in   string
		want []string
	}{
		{"Ubuntu-24.04\r\ndocker-desktop\r\nDebian\r\n\r\n", []string{"Ubuntu-24.04", "Debian"}},
		{"测试\r\nUbuntu\r\n", []string{"测试", "Ubuntu"}},
	} {
		for name, b := range map[string][]byte{
			"utf16":     utf16LE(list.in, false),
			"utf16 bom": utf16LE(list.in, true),
			"utf8":      []byte(list.in),
		} {
			if got := Distros(b); !reflect.DeepEqual(got, list.want) {
				t.Errorf("%s of %q: %q", name, list.in, got)
			}
		}
	}
	if got := Distros(nil); len(got) != 0 {
		t.Errorf("none: %q", got)
	}
}
