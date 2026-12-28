package telegram

import (
	"strings"
	"testing"
)

func TestRenderInline(t *testing.T) {
	cases := []struct{ in, want string }{
		{"**bold** e *itálico* e `código`", "<b>bold</b> e <i>itálico</i> e <code>código</code>"},
		{"a < b & c > d", "a &lt; b &amp; c &gt; d"},
		{"[link](https://example.com/a?b=1&c=2)", `<a href="https://example.com/a?b=1&amp;c=2">link</a>`},
		{"~~riscado~~", "<s>riscado</s>"},
		{"nome_com_underscore", "nome_com_underscore"},
		{"__forte__", "<b>forte</b>"},
		{"`<pre>`", "<code>&lt;pre&gt;</code>"},
	}
	for _, c := range cases {
		if got := renderInline(c.in); got != c.want {
			t.Errorf("renderInline(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRenderBlocks(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"heading", "# Título", "<b>Título</b>"},
		{"heading3", "### Seção **forte**", "<b>Seção <b>forte</b></b>"},
		{"code_lang", "```go\nfmt.Println(\"<x>\")\n```", `<pre><code class="language-go">fmt.Println("&lt;x&gt;")</code></pre>`},
		{"code_plain", "```\na < b\n```", "<pre>a &lt; b</pre>"},
		{"quote", "> citação **aqui**", "<blockquote>citação <b>aqui</b></blockquote>"},
		{"list", "- um\n- dois\n  - três", "• um\n• dois\n  • três"},
		{"ordered", "1. primeiro\n2. segundo", "1. primeiro\n2. segundo"},
		{"hr", "---", "───────────"},
	}
	for _, c := range cases {
		chunks := RenderTelegramChunks(c.in, 3900)
		if len(chunks) != 1 || chunks[0] != c.want {
			t.Errorf("%s: got %q, want %q", c.name, chunks, c.want)
		}
	}
}

func TestRenderTableAligned(t *testing.T) {
	md := "| ID | Nome |\n| --- | --- |\n| 1 | Ana |\n| 2 | Bia |"
	out := RenderTelegramChunks(md, 3900)[0]
	if !strings.HasPrefix(out, "<pre>") || !strings.HasSuffix(out, "</pre>") {
		t.Fatalf("table should be <pre>, got %q", out)
	}
	if !strings.Contains(out, "ID") || !strings.Contains(out, "Ana") || !strings.Contains(out, "Bia") {
		t.Errorf("table content missing: %q", out)
	}
}

func TestRenderTableWideCards(t *testing.T) {
	md := "| Arquivo | Responsabilidade |\n| --- | --- |\n| main.go | Configuração, estado persistido, logs, processos ativos, polling, watchdog e encerramento |\n| bot.go | Orquestração das mensagens e fila de envio |"
	out := RenderTelegramChunks(md, 3900)[0]
	if strings.Contains(out, "<pre>") {
		t.Fatalf("wide table should render as cards, got pre: %q", out)
	}
	if !strings.Contains(out, "<b>Arquivo</b>: main.go") {
		t.Errorf("missing highlighted header: %q", out)
	}
	if !strings.Contains(out, "<b>Responsabilidade</b>:") {
		t.Errorf("missing highlighted column: %q", out)
	}
}

func TestRenderChunksRespectLimit(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		sb.WriteString("Parágrafo de teste com **negrito** e `código` para forçar quebra de mensagem.\n\n")
	}
	chunks := RenderTelegramChunks(sb.String(), 600)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if n := len([]rune(c)); n > 600 {
			t.Errorf("chunk %d has %d runes (> 600)", i, n)
		}
		if strings.Count(c, "<b>") != strings.Count(c, "</b>") {
			t.Errorf("chunk %d has unbalanced <b>: %q", i, c)
		}
		if strings.Count(c, "<code>") != strings.Count(c, "</code>") {
			t.Errorf("chunk %d has unbalanced <code>: %q", i, c)
		}
	}
}

func TestRenderLongCodeBlockSplits(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("```go\n")
	for i := 0; i < 100; i++ {
		sb.WriteString("fmt.Println(\"linha de código bem comprida para testar o split\")\n")
	}
	sb.WriteString("```")
	chunks := RenderTelegramChunks(sb.String(), 400)
	if len(chunks) < 2 {
		t.Fatalf("expected split code block, got %d chunks", len(chunks))
	}
	for i, c := range chunks {
		if n := len([]rune(c)); n > 400 {
			t.Errorf("code chunk %d has %d runes (> 400)", i, n)
		}
		if strings.Count(c, "<pre>") != strings.Count(c, "</pre>") {
			t.Errorf("code chunk %d unbalanced pre: %q", i, c)
		}
	}
}
