package telegram

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Markdown → Telegram HTML renderer.
//
// Telegram supports a subset of HTML (<b>, <i>, <s>, <code>, <pre>, <a>,
// <blockquote>, <u>, ...) but no tables. Tables are rendered either as an
// aligned monospace <pre> block (when narrow) or as highlighted key/value
// cards (when wide), both readable in the Telegram client.

type mdBlock struct {
	kind string // para, heading, code, table, quote, list, hr
	text string
	lang string
}

var (
	headingRe      = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	orderedRe      = regexp.MustCompile(`^(\d+[.)])\s+(.*)$`)
	hrRe           = regexp.MustCompile(`^\s*(?:-\s*){3,}$|^\s*(?:\*\s*){3,}$|^\s*(?:_\s*){3,}$`)
	mdInlineLinkRe = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	htmlTagRe      = regexp.MustCompile(`<[^>]+>`)
	tableSepCellRe = regexp.MustCompile(`^:?-+:?$`)
)

func escapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// EscapeHTML escapes text for Telegram HTML parse mode.
func EscapeHTML(s string) string {
	return escapeHTML(s)
}

// RenderCodeChunks renders preformatted code as Telegram HTML chunks, using
// lang for optional syntax highlighting and splitting without breaking tags.
func RenderCodeChunks(code, lang string, limit int) []string {
	if limit <= 0 {
		limit = 3900
	}
	blocks := splitBlock(mdBlock{kind: "code", text: code, lang: lang}, limit)
	out := make([]string, 0, len(blocks))
	for _, block := range blocks {
		out = append(out, renderBlock(block))
	}
	if len(out) == 0 {
		out = []string{"<pre></pre>"}
	}
	return out
}

func escapeAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func stripHTML(s string) string {
	s = htmlTagRe.ReplaceAllString(s, "")
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&", "&quot;", `"`).Replace(s)
}

func stripInline(s string) string {
	s = mdInlineLinkRe.ReplaceAllString(s, "$1")
	return strings.NewReplacer("**", "", "__", "", "~~", "", "`", "").Replace(s)
}

func isAlnumByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func boundaryBefore(s string, i int) bool {
	if i == 0 {
		return true
	}
	return !isAlnumByte(s[i-1])
}

func findSingleDelim(s string, from int, delim byte) int {
	for j := from; j < len(s); j++ {
		if s[j] != delim {
			continue
		}
		if j+1 < len(s) && s[j+1] == delim {
			j++
			continue
		}
		if s[j-1] == ' ' {
			continue
		}
		if delim == '_' && j+1 < len(s) && isAlnumByte(s[j+1]) {
			continue
		}
		return j
	}
	return -1
}

func renderInline(s string) string {
	var b strings.Builder
	i, n := 0, len(s)
	for i < n {
		c := s[i]
		if c == '`' {
			if j := strings.IndexByte(s[i+1:], '`'); j >= 0 {
				b.WriteString("<code>" + escapeHTML(s[i+1:i+1+j]) + "</code>")
				i += j + 2
				continue
			}
		}
		if c == '*' && i+1 < n && s[i+1] == '*' {
			if end := strings.Index(s[i+2:], "**"); end >= 0 {
				b.WriteString("<b>" + renderInline(s[i+2:i+2+end]) + "</b>")
				i += end + 4
				continue
			}
		}
		if c == '_' && i+1 < n && s[i+1] == '_' && boundaryBefore(s, i) {
			if end := strings.Index(s[i+2:], "__"); end >= 0 {
				b.WriteString("<b>" + renderInline(s[i+2:i+2+end]) + "</b>")
				i += end + 4
				continue
			}
		}
		if c == '~' && i+1 < n && s[i+1] == '~' {
			if end := strings.Index(s[i+2:], "~~"); end >= 0 {
				b.WriteString("<s>" + renderInline(s[i+2:i+2+end]) + "</s>")
				i += end + 4
				continue
			}
		}
		if c == '*' && boundaryBefore(s, i) && i+1 < n && s[i+1] != ' ' {
			if end := findSingleDelim(s, i+1, '*'); end > i+1 {
				b.WriteString("<i>" + renderInline(s[i+1:end]) + "</i>")
				i = end + 1
				continue
			}
		}
		if c == '_' && boundaryBefore(s, i) && i+1 < n && s[i+1] != ' ' && s[i+1] != '_' {
			if end := findSingleDelim(s, i+1, '_'); end > i+1 {
				b.WriteString("<i>" + renderInline(s[i+1:end]) + "</i>")
				i = end + 1
				continue
			}
		}
		if c == '!' && i+1 < n && s[i+1] == '[' {
			i++
			continue
		}
		if c == '[' {
			if closeLabel := strings.IndexByte(s[i+1:], ']'); closeLabel >= 0 {
				lb := i + 1 + closeLabel
				if lb+1 < n && s[lb+1] == '(' {
					if closeParen := strings.IndexByte(s[lb+2:], ')'); closeParen >= 0 {
						label := s[i+1 : lb]
						url := s[lb+2 : lb+2+closeParen]
						b.WriteString(`<a href="` + escapeAttr(url) + `">` + renderInline(label) + `</a>`)
						i = lb + 2 + closeParen + 1
						continue
					}
				}
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

func isListLine(line string) bool {
	t := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "+ ") {
		return true
	}
	return orderedRe.MatchString(t)
}

func splitTableRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func isTableSeparator(line string) bool {
	if !strings.Contains(line, "-") || !strings.Contains(line, "|") {
		return false
	}
	cells := splitTableRow(line)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if !tableSepCellRe.MatchString(strings.TrimSpace(c)) {
			return false
		}
	}
	return true
}

func parseBlocks(md string) []mdBlock {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	lines := strings.Split(md, "\n")
	var blocks []mdBlock
	i, n := 0, len(lines)
	for i < n {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// fenced code block
		if strings.HasPrefix(trimmed, "```") {
			lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			var content []string
			i++
			for i < n && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
				content = append(content, lines[i])
				i++
			}
			if i < n {
				i++
			}
			blocks = append(blocks, mdBlock{kind: "code", text: strings.Join(content, "\n"), lang: lang})
			continue
		}

		if trimmed == "" {
			i++
			continue
		}

		if m := headingRe.FindStringSubmatch(trimmed); m != nil {
			blocks = append(blocks, mdBlock{kind: "heading", text: strings.TrimSpace(m[2])})
			i++
			continue
		}

		if strings.Contains(line, "|") && i+1 < n && isTableSeparator(lines[i+1]) {
			start := i
			i += 2
			for i < n && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != "" {
				i++
			}
			blocks = append(blocks, mdBlock{kind: "table", text: strings.Join(lines[start:i], "\n")})
			continue
		}

		if strings.HasPrefix(trimmed, ">") {
			var content []string
			for i < n && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				l := strings.TrimSpace(lines[i])
				l = strings.TrimPrefix(l, ">")
				l = strings.TrimPrefix(l, " ")
				content = append(content, l)
				i++
			}
			blocks = append(blocks, mdBlock{kind: "quote", text: strings.Join(content, "\n")})
			continue
		}

		if hrRe.MatchString(line) {
			blocks = append(blocks, mdBlock{kind: "hr"})
			i++
			continue
		}

		if isListLine(line) {
			var content []string
			for i < n {
				l := lines[i]
				if strings.TrimSpace(l) == "" {
					break
				}
				if isListLine(l) || (strings.HasPrefix(l, "  ") && strings.TrimSpace(l) != "") {
					content = append(content, l)
					i++
					continue
				}
				break
			}
			blocks = append(blocks, mdBlock{kind: "list", text: strings.Join(content, "\n")})
			continue
		}

		// paragraph
		var content []string
		for i < n {
			l := lines[i]
			t := strings.TrimSpace(l)
			if t == "" {
				break
			}
			if len(content) > 0 && (strings.HasPrefix(t, "```") || headingRe.MatchString(t) ||
				strings.HasPrefix(t, ">") || isListLine(l) || hrRe.MatchString(l)) {
				break
			}
			if len(content) > 0 && strings.Contains(l, "|") && i+1 < n && isTableSeparator(lines[i+1]) {
				break
			}
			content = append(content, l)
			i++
		}
		blocks = append(blocks, mdBlock{kind: "para", text: strings.Join(content, "\n")})
	}
	return blocks
}

func renderList(raw string) string {
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		indent := line[:len(line)-len(trimmed)]
		switch {
		case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "), strings.HasPrefix(trimmed, "+ "):
			out = append(out, indent+"• "+renderInline(trimmed[2:]))
		case orderedRe.MatchString(trimmed):
			m := orderedRe.FindStringSubmatch(trimmed)
			out = append(out, indent+m[1]+" "+renderInline(m[2]))
		default:
			out = append(out, indent+renderInline(trimmed))
		}
	}
	return strings.Join(out, "\n")
}

func renderTable(raw string) string {
	lines := strings.Split(raw, "\n")
	if len(lines) < 2 {
		return renderInline(raw)
	}
	header := splitTableRow(lines[0])
	var rows [][]string
	for _, l := range lines[2:] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		rows = append(rows, splitTableRow(l))
	}
	cols := len(header)
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return renderInline(raw)
	}

	plainHeader := make([]string, cols)
	for i := range plainHeader {
		if i < len(header) {
			plainHeader[i] = stripInline(header[i])
		}
	}
	plainRows := make([][]string, len(rows))
	for ri, r := range rows {
		pr := make([]string, cols)
		for ci := 0; ci < cols; ci++ {
			if ci < len(r) {
				pr[ci] = stripInline(r[ci])
			}
		}
		plainRows[ri] = pr
	}

	widths := make([]int, cols)
	for i := range widths {
		widths[i] = utf8.RuneCountInString(plainHeader[i])
	}
	for _, r := range plainRows {
		for ci := 0; ci < cols; ci++ {
			if w := utf8.RuneCountInString(r[ci]); w > widths[ci] {
				widths[ci] = w
			}
		}
	}
	totalWidth, maxWidth := 0, 0
	for _, w := range widths {
		totalWidth += w
		if w > maxWidth {
			maxWidth = w
		}
	}
	totalWidth += 3 * (cols - 1)

	if cols <= 4 && maxWidth <= 40 && totalWidth <= 72 {
		pad := func(s string, w int) string {
			if n := w - utf8.RuneCountInString(s); n > 0 {
				return s + strings.Repeat(" ", n)
			}
			return s
		}
		var b strings.Builder
		for ci := 0; ci < cols; ci++ {
			if ci > 0 {
				b.WriteString(" | ")
			}
			b.WriteString(pad(plainHeader[ci], widths[ci]))
		}
		b.WriteString("\n")
		for ci := 0; ci < cols; ci++ {
			if ci > 0 {
				b.WriteString("-+-")
			}
			b.WriteString(strings.Repeat("-", widths[ci]))
		}
		for _, r := range plainRows {
			b.WriteString("\n")
			for ci := 0; ci < cols; ci++ {
				if ci > 0 {
					b.WriteString(" | ")
				}
				b.WriteString(pad(r[ci], widths[ci]))
			}
		}
		return "<pre>" + escapeHTML(b.String()) + "</pre>"
	}

	// Wide table → highlighted key/value cards.
	headerHTML := make([]string, cols)
	for i := range headerHTML {
		if i < len(header) {
			headerHTML[i] = renderInline(header[i])
		}
	}
	var out []string
	for _, r := range rows {
		var parts []string
		for ci := 0; ci < cols; ci++ {
			val := ""
			if ci < len(r) {
				val = strings.TrimSpace(r[ci])
			}
			if val == "" || headerHTML[ci] == "" {
				continue
			}
			parts = append(parts, "<b>"+headerHTML[ci]+"</b>: "+renderInline(val))
		}
		if len(parts) > 0 {
			out = append(out, "▸ "+strings.Join(parts, "\n  "))
		}
	}
	return strings.Join(out, "\n\n")
}

func renderBlock(b mdBlock) string {
	switch b.kind {
	case "code":
		if b.lang != "" {
			return `<pre><code class="language-` + escapeAttr(b.lang) + `">` + escapeHTML(b.text) + "</code></pre>"
		}
		return "<pre>" + escapeHTML(b.text) + "</pre>"
	case "heading":
		return "<b>" + renderInline(b.text) + "</b>"
	case "hr":
		return "───────────"
	case "quote":
		return "<blockquote>" + renderInline(b.text) + "</blockquote>"
	case "list":
		return renderList(b.text)
	case "table":
		return renderTable(b.text)
	default:
		return renderInline(b.text)
	}
}

func measureBlock(b mdBlock) int {
	return utf8.RuneCountInString(renderBlock(b))
}

func splitEscapedText(text string, maxInner int) []string {
	var out []string
	var cur strings.Builder
	curLen := 0
	for _, r := range text {
		rs := string(r)
		el := len(escapeHTML(rs))
		if curLen+el > maxInner && curLen > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curLen = 0
		}
		cur.WriteString(rs)
		curLen += el
	}
	if curLen > 0 || len(out) == 0 {
		out = append(out, cur.String())
	}
	return out
}

func splitCodeBlock(b mdBlock, limit int) []mdBlock {
	overhead := len("<pre>") + len("</pre>")
	if b.lang != "" {
		overhead = len(`<pre><code class="language-`) + len(escapeAttr(b.lang)) + len(`">`) + len("</code></pre>")
	}
	maxInner := limit - overhead
	if maxInner < 10 {
		maxInner = 10
	}
	var out []mdBlock
	var cur []string
	curLen := 0
	flush := func() {
		if len(cur) > 0 {
			out = append(out, mdBlock{kind: "code", lang: b.lang, text: strings.Join(cur, "\n")})
			cur = nil
			curLen = 0
		}
	}
	for _, line := range strings.Split(b.text, "\n") {
		el := len(escapeHTML(line))
		if el > maxInner {
			flush()
			for _, part := range splitEscapedText(line, maxInner) {
				out = append(out, mdBlock{kind: "code", lang: b.lang, text: part})
			}
			continue
		}
		sep := 0
		if curLen > 0 {
			sep = 1
		}
		if curLen > 0 && curLen+sep+el > maxInner {
			flush()
			sep = 0
		}
		cur = append(cur, line)
		curLen += sep + el
	}
	flush()
	if len(out) == 0 {
		out = []mdBlock{{kind: "code", lang: b.lang, text: b.text}}
	}
	return out
}

func splitLineByWidth(line, kind string, limit int) []string {
	measure := func(s string) int {
		return measureBlock(mdBlock{kind: kind, text: s})
	}
	if measure(line) <= limit {
		return []string{line}
	}
	words := strings.Fields(line)
	if len(words) == 0 {
		return []string{line}
	}
	var out []string
	cur := ""
	for _, w := range words {
		cand := w
		if cur != "" {
			cand = cur + " " + w
		}
		if cur != "" && measure(cand) > limit {
			out = append(out, cur)
			cur = w
		} else {
			cur = cand
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	if len(out) == 0 {
		out = []string{line}
	}
	return out
}

func splitTextBlock(b mdBlock, limit int) []mdBlock {
	var out []mdBlock
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			out = append(out, mdBlock{kind: b.kind, text: strings.Join(cur, "\n")})
			cur = nil
		}
	}
	for _, line := range strings.Split(b.text, "\n") {
		for _, part := range splitLineByWidth(line, b.kind, limit) {
			cand := append(append([]string{}, cur...), part)
			if measureBlock(mdBlock{kind: b.kind, text: strings.Join(cand, "\n")}) <= limit {
				cur = cand
			} else {
				flush()
				cur = []string{part}
			}
		}
	}
	flush()
	if len(out) == 0 {
		out = []mdBlock{b}
	}
	return out
}

func splitTableBlock(b mdBlock, limit int) []mdBlock {
	lines := strings.Split(b.text, "\n")
	if len(lines) < 2 {
		return []mdBlock{b}
	}
	headerAndSep := lines[:2]
	rows := lines[2:]
	var out []mdBlock
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			all := append(append([]string{}, headerAndSep...), cur...)
			out = append(out, mdBlock{kind: "table", text: strings.Join(all, "\n")})
			cur = nil
		}
	}
	for _, row := range rows {
		cand := append(append([]string{}, cur...), row)
		all := append(append([]string{}, headerAndSep...), cand...)
		if len(cur) > 0 && utf8.RuneCountInString(renderTable(strings.Join(all, "\n"))) > limit {
			flush()
			cur = []string{row}
		} else {
			cur = cand
		}
	}
	flush()
	if len(out) == 0 {
		out = []mdBlock{b}
	}
	return out
}

func splitBlock(b mdBlock, limit int) []mdBlock {
	switch b.kind {
	case "code":
		return splitCodeBlock(b, limit)
	case "table":
		return splitTableBlock(b, limit)
	default:
		return splitTextBlock(b, limit)
	}
}

// RenderTelegramChunks converts markdown into Telegram HTML and splits it into
// messages that fit within limit characters without breaking HTML tags.
func RenderTelegramChunks(markdown string, limit int) []string {
	if limit <= 0 {
		limit = 3900
	}
	var pieces []string
	for _, b := range parseBlocks(markdown) {
		if measureBlock(b) <= limit {
			pieces = append(pieces, renderBlock(b))
			continue
		}
		for _, sub := range splitBlock(b, limit) {
			pieces = append(pieces, renderBlock(sub))
		}
	}

	var chunks []string
	var cur strings.Builder
	curLen := 0
	for _, p := range pieces {
		pl := utf8.RuneCountInString(p)
		if pl > limit {
			if curLen > 0 {
				chunks = append(chunks, cur.String())
				cur.Reset()
				curLen = 0
			}
			for _, part := range chunk(stripHTML(p), limit) {
				chunks = append(chunks, escapeHTML(part))
			}
			continue
		}
		sep := 0
		if curLen > 0 {
			sep = 2 // "\n\n"
		}
		if curLen > 0 && curLen+sep+pl > limit {
			chunks = append(chunks, cur.String())
			cur.Reset()
			curLen = 0
			sep = 0
		}
		if sep > 0 {
			cur.WriteString("\n\n")
			curLen += sep
		}
		cur.WriteString(p)
		curLen += pl
	}
	if curLen > 0 {
		chunks = append(chunks, cur.String())
	}
	if len(chunks) == 0 {
		chunks = []string{""}
	}
	return chunks
}
