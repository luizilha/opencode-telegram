package telegram

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	mdLinkRe = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\s]+)\)`)
	pathRe   = regexp.MustCompile(`(?i)(?:[A-Za-z]:)?(?:~|/|\.\.?/)[^\n\r` + "`" + `"'<>|()]*?\.(?:png|jpe?g|gif|webp|bmp|pdf|csv|json|zip|log|txt|md)\b`)
	imgExtRe = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp|bmp)$`)
	docExtRe = regexp.MustCompile(`(?i)\.(pdf|csv|json|zip|log|txt|md)$`)
)

func pathCandidates(text string) []string {
	var out []string
	for _, match := range mdLinkRe.FindAllStringSubmatch(text, -1) {
		out = append(out, match[1])
	}
	out = append(out, pathRe.FindAllString(text, -1)...)
	return out
}

// ExtractAttachments finds existing image and document paths in an OpenCode
// response. Relative paths are resolved against the session directory.
func ExtractAttachments(text, cwd string) (images, documents []string) {
	imgSeen := map[string]bool{}
	docSeen := map[string]bool{}
	for _, candidate := range pathCandidates(text) {
		candidate = strings.TrimSpace(candidate)
		candidate = strings.TrimLeft(candidate, "\"'\u0060(")
		candidate = strings.TrimRight(candidate, "\"'\u0060).,;:")
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || strings.Contains(candidate, "\n") {
			continue
		}
		if strings.HasPrefix(candidate, "~") {
			candidate = os.Getenv("HOME") + candidate[1:]
		}
		abs := candidate
		if !strings.HasPrefix(candidate, "/") {
			abs = filepath.Join(cwd, candidate)
		}
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			if imgExtRe.MatchString(abs) {
				if !imgSeen[abs] {
					imgSeen[abs] = true
					images = append(images, abs)
				}
			} else if docExtRe.MatchString(abs) {
				if !docSeen[abs] {
					docSeen[abs] = true
					documents = append(documents, abs)
				}
			}
		}
	}
	return images, documents
}
