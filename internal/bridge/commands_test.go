package bridge

import "testing"

func TestResolvePath(t *testing.T) {
	t.Setenv("HOME", "/home/test")
	cases := []struct{ base, in, want string }{
		{"/base", "sub", "/base/sub"},
		{"/base", "../other", "/other"},
		{"/base", "/abs/path", "/abs/path"},
		{"/base", "~/Documents", "/home/test/Documents"},
		{"/base", "~", "/home/test"},
	}
	for _, c := range cases {
		if got := resolvePath(c.base, c.in); got != c.want {
			t.Errorf("resolvePath(%q, %q) = %q, want %q", c.base, c.in, got, c.want)
		}
	}
}

func TestDisplayPath(t *testing.T) {
	t.Setenv("HOME", "/home/test")
	if got := displayPath("/home/test/Documents"); got != "~/Documents" {
		t.Errorf("displayPath = %q", got)
	}
	if got := displayPath("/etc"); got != "/etc" {
		t.Errorf("displayPath = %q", got)
	}
}
