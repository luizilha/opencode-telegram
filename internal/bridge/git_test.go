package bridge

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBuildGitArgs(t *testing.T) {
	cases := []struct {
		sub    string
		rest   string
		want   []string
		hasErr bool
	}{
		{"status", "", []string{"status"}, false},
		{"status", "extra", nil, true},
		{"diff", "", []string{"diff", "--no-color"}, false},
		{"diff", "--staged", []string{"diff", "--no-color", "--staged"}, false},
		{"diff", "--cached --stat file.go", []string{"diff", "--no-color", "--staged", "--stat", "--", "file.go"}, false},
		{"diff", "--output=x", nil, true},
		{"log", "", []string{"log", "--oneline", "--decorate", "-n", "10"}, false},
		{"log", "5", []string{"log", "--oneline", "--decorate", "-n", "5"}, false},
		{"log", "0", nil, true},
		{"log", "51", nil, true},
		{"log", "abc", nil, true},
		{"show", "", []string{"show", "--no-color", "--stat", "--patch", "HEAD"}, false},
		{"show", "abc123", []string{"show", "--no-color", "--stat", "--patch", "abc123"}, false},
		{"show", "-p", nil, true},
		{"branch", "", []string{"branch", "-vv"}, false},
		{"branch", "x", nil, true},
		{"switch", "main", []string{"switch", "main"}, false},
		{"switch", "", nil, true},
		{"switch", "-c", nil, true},
		{"switch", "a b", nil, true},
		{"add", ".", []string{"add", "--", "."}, false},
		{"add", "all", []string{"add", "-A"}, false},
		{"add", "a.go b.go", []string{"add", "--", "a.go", "b.go"}, false},
		{"add", "", nil, true},
		{"add", "--force", nil, true},
		{"commit", "corrige bug", []string{"commit", "-m", "corrige bug"}, false},
		{"commit", "", nil, true},
		{"push", "", nil, true},
	}
	for _, c := range cases {
		got, err := buildGitArgs(c.sub, c.rest)
		if c.hasErr {
			if err == nil {
				t.Errorf("buildGitArgs(%q, %q) expected error, got %v", c.sub, c.rest, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("buildGitArgs(%q, %q) unexpected error: %v", c.sub, c.rest, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("buildGitArgs(%q, %q) = %v, want %v", c.sub, c.rest, got, c.want)
		}
	}
}

func TestTruncateGitOutput(t *testing.T) {
	short := "abc"
	if got := truncateGitOutput(short, 10); got != short {
		t.Errorf("short output changed: %q", got)
	}
	long := strings.Repeat("á", 40)
	got := truncateGitOutput(long, 30)
	if !strings.HasSuffix(got, "… (saída truncada)") {
		t.Errorf("missing truncation suffix: %q", got)
	}
	if len([]rune(got)) != 30 {
		t.Errorf("truncated length = %d, want 30", len([]rune(got)))
	}
	if got := truncateGitOutput(long, 5); got != strings.Repeat("á", 5) {
		t.Errorf("tiny max = %q", got)
	}
}

func TestGitStatusFragments(t *testing.T) {
	raw := `On branch master
Your branch is up to date with 'origin/master'.

Changes not staged for commit:
  (use "git add <file>..." to update what will be committed)
  (use "git restore <file>..." to discard changes in working directory)
	modified:   scripts/release-notes/README.md
	modified:   src/app/core/auth/keycloak/callback-component.ts

Untracked files:
  (use "git add <file>..." to include in what will be committed)
	.figma-token
	AGENTS.md

no changes added to commit (use "git add" and/or "git commit -a")`

	fragments := gitStatusFragments(raw)
	joined := strings.Join(fragments, "\n")
	for _, want := range []string{
		"🌿 <b>On branch master</b>",
		"<i>Your branch is up to date with 'origin/master'.</i>",
		"🟠 <b>Changes not staged for commit:</b>",
		"<b>modified:</b>   <code>scripts/release-notes/README.md</code>",
		"➕ <b>Untracked files:</b>",
		"<code>.figma-token</code>",
		"<i>(use \"git add &lt;file&gt;...\" to update what will be committed)</i>",
		"<i>no changes added to commit (use \"git add\" and/or \"git commit -a\")</i>",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("status HTML missing %q:\n%s", want, joined)
		}
	}
}

func TestChunkHTMLFragments(t *testing.T) {
	chunks := chunkHTMLFragments([]string{"<b>a</b>", "<b>b</b>", "<b>c</b>"}, 20)
	if len(chunks) != 2 {
		t.Fatalf("chunks = %v, want 2", chunks)
	}
	if chunks[0] != "<b>a</b>\n<b>b</b>" {
		t.Errorf("first chunk = %q", chunks[0])
	}
}

func TestSplitGitDiffFiles(t *testing.T) {
	patch := `diff --git a/a.go b/a.go
index 111..222 100644
--- a/a.go
+++ b/a.go
@@ -1 +1 @@
-old
+new
diff --git a/b.go b/b.go
deleted file mode 100644
--- a/b.go
+++ /dev/null
@@ -1 +0,0 @@
-bye
diff --git a/old.go b/new.go
similarity index 100%
rename from old.go
rename to new.go`
	files := splitGitDiffFiles(patch)
	if len(files) != 3 {
		t.Fatalf("len(files) = %d, want 3", len(files))
	}
	if files[0].path != "a.go" || files[1].path != "b.go" || files[2].path != "new.go" {
		t.Errorf("paths = %q, %q, %q", files[0].path, files[1].path, files[2].path)
	}
	if !strings.Contains(files[0].patch, "+new") || strings.Contains(files[0].patch, "b.go") {
		t.Errorf("first patch wrong: %q", files[0].patch)
	}
}

func TestRunGitInTempRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não instalado")
	}
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("init", "-b", "main")

	if _, err := runGit(dir, []string{"status"}, 10*time.Second); err != nil {
		t.Fatalf("status failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(dir, []string{"add", "--", "."}, 10*time.Second); err != nil {
		t.Fatalf("add failed: %v", err)
	}
	if _, err := runGit(dir, []string{"commit", "-m", "primeiro"}, 10*time.Second); err != nil {
		t.Fatalf("commit failed: %v", err)
	}
	logOut, err := runGit(dir, []string{"log", "--oneline", "-n", "1"}, 10*time.Second)
	if err != nil || !strings.Contains(logOut, "primeiro") {
		t.Fatalf("log = %q, err = %v", logOut, err)
	}
	branchOut, err := runGit(dir, []string{"branch", "-vv"}, 10*time.Second)
	if err != nil || !strings.Contains(branchOut, "main") {
		t.Fatalf("branch = %q, err = %v", branchOut, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diffOut, err := runGit(dir, []string{"diff", "--no-color"}, 10*time.Second)
	if err != nil || !strings.Contains(diffOut, "+world") {
		t.Fatalf("diff = %q, err = %v", diffOut, err)
	}
}
