// =============================================================================
// File: internal/editor/markdown_test.go
// Author: Massimo Crippa <massimo.crippa@gmail.com>
// Created: 2026-11-30
// Copyright: 2026 Cloudmanic, LLC. All rights reserved.
// =============================================================================

package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cloudmanic/spice-edit/internal/theme"
)

// renderText renders src and returns each row as plain text.
func renderText(src string, width int) []string {
	var out []string
	for _, l := range RenderMarkdown(src, theme.Default(), width) {
		out = append(out, l.text())
	}
	return out
}

// TestRenderMarkdown_HeadingsAndRules checks that heading markers are
// hidden and levels 1/2 get an underline rule.
func TestRenderMarkdown_HeadingsAndRules(t *testing.T) {
	got := renderText("# Title\n\n## Sub\n\ntext", 20)
	want := []string{"Title", strings.Repeat("═", 20), "", "Sub", strings.Repeat("─", 20), "", "text"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// TestRenderMarkdown_ListsAndTasks covers bullets, ordered numbering,
// nesting indentation and GFM task checkboxes.
func TestRenderMarkdown_ListsAndTasks(t *testing.T) {
	got := renderText("- a\n  - b\n- [x] done\n- [ ] todo\n\n3. x\n4. y", 30)
	want := []string{"• a", "  ◦ b", "• ☑ done", "• ☐ todo", "", "3. x", "4. y"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// TestRenderMarkdown_InlineStyling verifies emphasis markers are removed
// and the styles (bold / italic / strikethrough) are applied.
func TestRenderMarkdown_InlineStyling(t *testing.T) {
	lines := RenderMarkdown("**b** *i* ~~s~~ `c`", theme.Default(), 40)
	if len(lines) != 1 || lines[0].text() != "b i s  c" {
		t.Fatalf("unexpected render: %q", lines[0].text())
	}
	cs := lines[0].cells
	if attrOf(cs[0])&tcell.AttrBold == 0 {
		t.Error("bold missing")
	}
	if attrOf(cs[2])&tcell.AttrItalic == 0 {
		t.Error("italic missing")
	}
	if attrOf(cs[4])&tcell.AttrStrikeThrough == 0 {
		t.Error("strikethrough missing")
	}
}

// TestRenderMarkdown_Wrap ensures paragraphs wrap at word boundaries
// within the width and a too-long word is hard-split.
func TestRenderMarkdown_Wrap(t *testing.T) {
	got := renderText("aaa bbb ccc ddd", 10)
	if len(got) != 2 || got[0] != "aaa bbb" || got[1] != "ccc ddd" {
		t.Fatalf("got %q", got)
	}
	got = renderText(strings.Repeat("x", 25), 10)
	if len(got) != 3 || len(got[2]) != 5 {
		t.Fatalf("long word: got %q", got)
	}
}

// TestRenderMarkdown_CodeBlock checks fenced code is shaded, labelled
// with its language, and never wider than the pane.
func TestRenderMarkdown_CodeBlock(t *testing.T) {
	lines := RenderMarkdown("```go\nfunc main() {}\n```", theme.Default(), 30)
	if len(lines) != 2 || !lines[0].fill || !strings.Contains(lines[0].text(), "go") || lines[1].text() != " func main() {}" {
		t.Fatalf("unexpected: %v", renderText("```go\nfunc main() {}\n```", 30))
	}
	long := RenderMarkdown("```\n"+strings.Repeat("y", 50)+"\n```", theme.Default(), 20)
	for _, l := range long {
		if len(l.cells) > 20 {
			t.Fatalf("code row too wide: %d", len(l.cells))
		}
	}
}

// TestRenderMarkdown_Table checks box borders, header separator and
// column truncation in a narrow pane.
func TestRenderMarkdown_Table(t *testing.T) {
	got := renderText("|a|b|\n|-|-|\n|1|2|", 40)
	want := []string{"┌───┬───┐", "│ a │ b │", "├───┼───┤", "│ 1 │ 2 │", "└───┴───┘"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	for _, l := range renderText("|"+strings.Repeat("w", 60)+"|x|\n|-|-|\n|1|2|", 30) {
		if len([]rune(l)) > 30 {
			t.Fatalf("table row too wide: %q", l)
		}
	}
}

// TestRenderMarkdown_BlockquoteLinkRule covers quote bars, link
// destinations and thematic breaks.
func TestRenderMarkdown_BlockquoteLinkRule(t *testing.T) {
	got := renderText("> quoted\n\n[x](http://a.b)\n\n---", 20)
	want := []string{"▎ quoted", "", "x (http://a.b)", "", strings.Repeat("─", 20)}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}

// TestTabPreview_Toggle verifies only Markdown text tabs can preview,
// that scrolling targets the preview, and Render paints rendered text.
func TestTabPreview_Toggle(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "a.md")
	if err := os.WriteFile(md, []byte("# Hello\n\nworld"), 0o644); err != nil {
		t.Fatal(err)
	}
	tab, err := NewTab(md)
	if err != nil {
		t.Fatal(err)
	}
	if !tab.TogglePreview() || !tab.Preview || !tab.ReadOnly() {
		t.Fatal("preview should turn on")
	}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(40, 10)
	tab.Render(scr, theme.Default(), 0, 0, 40, 10)
	scr.Show()
	cells, w, _ := scr.GetContents()
	var row0 strings.Builder
	for x := 0; x < w; x++ {
		row0.Write(cells[x].Bytes)
	}
	if !strings.Contains(row0.String(), "Hello") || strings.Contains(row0.String(), "#") {
		t.Fatalf("row 0 = %q", row0.String())
	}
	tab.Scroll(-5)
	if tab.PreviewScroll != 0 {
		t.Fatal("preview scroll should clamp at 0")
	}
	if !tab.TogglePreview() || tab.Preview {
		t.Fatal("preview should turn off")
	}

	txt := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(txt, []byte("x"), 0o644)
	tt, _ := NewTab(txt)
	if tt.TogglePreview() {
		t.Fatal("non-markdown tab must not preview")
	}
}

// TestIsMarkdownPath pins the recognised extensions, case-insensitively.
func TestIsMarkdownPath(t *testing.T) {
	for p, want := range map[string]bool{"a.md": true, "B.MARKDOWN": true, "a.txt": false, "md": false} {
		if IsMarkdownPath(p) != want {
			t.Errorf("IsMarkdownPath(%q) != %v", p, want)
		}
	}
}

// attrOf returns the attribute mask of a rendered cell.
func attrOf(c mdCell) tcell.AttrMask {
	_, _, a := c.st.Decompose()
	return a
}
