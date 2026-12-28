package bridge

import "testing"

func TestMatchModels(t *testing.T) {
	models := []string{
		"opencode-go/deepseek-v4-pro",
		"opencode-go/deepseek-v4.1-flash",
		"opencode-go/kimi-k3.1-pro",
		"opencode/deepseek-v4-pro",
		"opencode/claude-sonnet-5",
	}
	cases := []struct {
		query string
		want  []string
	}{
		{"deepseek pro", []string{"opencode-go/deepseek-v4-pro", "opencode/deepseek-v4-pro"}},
		{"deepseek flash", []string{"opencode-go/deepseek-v4.1-flash"}},
		{"claude", []string{"opencode/claude-sonnet-5"}},
		{"inexistente", nil},
		{"", nil},
	}
	for _, c := range cases {
		got := matchModels(models, c.query)
		if len(got) != len(c.want) {
			t.Errorf("matchModels(%q) = %v, want %v", c.query, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("matchModels(%q)[%d] = %q, want %q", c.query, i, got[i], c.want[i])
			}
		}
	}
}
