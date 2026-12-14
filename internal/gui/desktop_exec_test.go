package gui

import "testing"

func TestDesktopExecArg(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"/usr/local/bin/owl", "/usr/local/bin/owl"},
		{"/home/u/My Apps/owl", `"/home/u/My Apps/owl"`},
		{`/home/u/a"b$c\d%u`, `"/home/u/a\"b\$c\\d%%u"`},
		{"/opt/owl (1)/owl", `"/opt/owl (1)/owl"`},
	}
	for _, tc := range cases {
		if got := desktopExecArg(tc.in); got != tc.want {
			t.Errorf("desktopExecArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
