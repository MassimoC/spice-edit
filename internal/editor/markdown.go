// =============================================================================
// File: internal/editor/markdown.go
// Author: Massimo Crippa <massimo.crippa@gmail.com>
// Created: 2026-11-30
// Copyright: 2026 Cloudmanic, LLC. All rights reserved.
// =============================================================================

// markdown.go renders Markdown source into styled terminal rows for the
// read-only preview mode. The source is parsed with goldmark (pure Go, GFM
// tables / strikethrough / task lists enabled) and the AST is flattened
// into []mdLine — one slice of styled cells per screen row — which
// Tab.renderPreview then paints. Rendering is a pure function of
// (source, theme, width) so it is easy to test without a screen.

package editor

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/gdamore/tcell/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/cloudmanic/spice-edit/internal/theme"
)

// mdCell is one rendered character with its style.
type mdCell struct {
	r  rune
	st tcell.Style
}

// mdLine is one rendered screen row. When fill is true the row's
// background is painted with fillBG across the whole pane width (used for
// code blocks) instead of only behind the cells.
type mdLine struct {
	cells  []mdCell
	fill   bool
	fillBG tcell.Color
}

// text returns the row's characters as a plain string (used by tests).
func (l mdLine) text() string {
	var sb strings.Builder
	for _, c := range l.cells {
		sb.WriteRune(c.r)
	}
	return sb.String()
}

// mdRenderer carries the per-render state shared by the block walkers.
type mdRenderer struct {
	src  []byte
	th   theme.Theme
	base tcell.Style
}

// mdParser is the shared goldmark instance; it is safe for concurrent use.
var mdParser = goldmark.New(goldmark.WithExtensions(extension.GFM))

// RenderMarkdown converts Markdown source into rows at most width cells
// wide. Width values below 10 are raised to 10 so wrapping stays sane.
func RenderMarkdown(src string, th theme.Theme, width int) []mdLine {
	if width < 10 {
		width = 10
	}
	b := []byte(src)
	doc := mdParser.Parser().Parse(text.NewReader(b))
	r := &mdRenderer{src: b, th: th, base: tcell.StyleDefault.Background(th.BG).Foreground(th.Text)}
	lines := r.blocks(doc, width, false)
	return lines
}

// blocks renders every child block of parent, separating siblings with a
// blank row unless tight is set (tight list items).
func (r *mdRenderer) blocks(parent ast.Node, width int, tight bool) []mdLine {
	var out []mdLine
	for c := parent.FirstChild(); c != nil; c = c.NextSibling() {
		ls := r.block(c, width)
		if len(ls) == 0 {
			continue
		}
		if len(out) > 0 && !tight {
			out = append(out, mdLine{})
		}
		out = append(out, ls...)
	}
	return out
}

// block renders a single block node.
func (r *mdRenderer) block(n ast.Node, width int) []mdLine {
	switch n := n.(type) {
	case *ast.Heading:
		return r.heading(n, width)
	case *ast.Paragraph, *ast.TextBlock:
		return wrapCells(r.inline(n, r.base), width)
	case *ast.List:
		return r.list(n, width)
	case *ast.Blockquote:
		bar := r.base.Foreground(r.th.Accent)
		inner := r.blocks(n, width-2, false)
		for i := range inner {
			inner[i] = prefixLine(inner[i], []mdCell{{'▎', bar}, {' ', r.base}}, "  ")
			for j := 2; j < len(inner[i].cells); j++ {
				inner[i].cells[j].st = inner[i].cells[j].st.Italic(true)
			}
		}
		return inner
	case *ast.FencedCodeBlock:
		lang := string(n.Language(r.src))
		return r.code(n, lang, width)
	case *ast.CodeBlock:
		return r.code(n, "", width)
	case *ast.ThematicBreak:
		st := r.base.Foreground(r.th.Subtle)
		return []mdLine{{cells: repeatCell('─', st, width)}}
	case *east.Table:
		return r.table(n, width)
	case *ast.HTMLBlock:
		st := r.base.Foreground(r.th.Muted)
		var out []mdLine
		for i := 0; i < n.Lines().Len(); i++ {
			seg := n.Lines().At(i)
			out = append(out, wrapCells(toCells(strings.TrimRight(string(seg.Value(r.src)), "\r\n"), st), width)...)
		}
		return out
	}
	return nil
}

// heading renders a heading with a level-specific color and, for levels 1
// and 2, an underline rule so the document structure reads at a glance.
func (r *mdRenderer) heading(n *ast.Heading, width int) []mdLine {
	colors := []tcell.Color{r.th.Accent, r.th.SynFunction, r.th.SynType, r.th.SynString, r.th.SynKeyword, r.th.SynConstant}
	lvl := n.Level
	if lvl < 1 {
		lvl = 1
	}
	if lvl > 6 {
		lvl = 6
	}
	st := r.base.Foreground(colors[lvl-1]).Bold(true)
	out := wrapCells(r.inline(n, st), width)
	switch lvl {
	case 1:
		out = append(out, mdLine{cells: repeatCell('═', r.base.Foreground(colors[0]), width)})
	case 2:
		out = append(out, mdLine{cells: repeatCell('─', r.base.Foreground(r.th.Subtle), width)})
	}
	return out
}

// list renders ordered and unordered lists, nesting by recursion. The
// bullet glyph varies by depth so nested lists are easy to tell apart.
func (r *mdRenderer) list(n *ast.List, width int) []mdLine {
	depth := 0
	for p := n.Parent(); p != nil; p = p.Parent() {
		if _, ok := p.(*ast.List); ok {
			depth++
		}
	}
	bullets := []rune{'•', '◦', '▪'}
	num := n.Start
	if num == 0 {
		num = 1
	}
	var out []mdLine
	for it := n.FirstChild(); it != nil; it = it.NextSibling() {
		var marker string
		if n.IsOrdered() {
			marker = strconv.Itoa(num) + ". "
			num++
		} else {
			marker = string(bullets[depth%len(bullets)]) + " "
		}
		mw := len([]rune(marker))
		inner := r.blocks(it, width-mw, n.IsTight)
		if len(inner) == 0 {
			inner = []mdLine{{}}
		}
		mst := r.base.Foreground(r.th.Accent)
		inner[0] = prefixLine(inner[0], toCells(marker, mst), "")
		for i := 1; i < len(inner); i++ {
			inner[i] = prefixLine(inner[i], nil, strings.Repeat(" ", mw))
		}
		if len(out) > 0 && !n.IsTight {
			out = append(out, mdLine{})
		}
		out = append(out, inner...)
	}
	return out
}

// code renders a (fenced) code block on a shaded background, highlighted
// by Chroma when the language is known. Long lines are hard-wrapped.
func (r *mdRenderer) code(n ast.Node, lang string, width int) []mdLine {
	var sb strings.Builder
	for i := 0; i < n.Lines().Len(); i++ {
		seg := n.Lines().At(i)
		sb.Write(seg.Value(r.src))
	}
	body := strings.TrimRight(sb.String(), "\r\n")
	bg := r.th.SidebarBG
	var lexer chroma.Lexer
	if lang != "" {
		lexer = lexers.Get(lang)
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	grid := highlightWithLexer(lexer, body, r.th)
	rows := strings.Split(body, "\n")
	var out []mdLine
	if lang != "" {
		out = append(out, mdLine{
			cells: toCells(" "+lang, r.base.Background(bg).Foreground(r.th.Muted).Italic(true)),
			fill:  true, fillBG: bg,
		})
	}
	for i, row := range rows {
		rs := []rune(row)
		cells := []mdCell{{' ', r.base.Background(bg)}}
		for j, ch := range rs {
			st := r.base
			if i < len(grid) && j < len(grid[i]) {
				st = grid[i][j]
			}
			cells = append(cells, mdCell{ch, st.Background(bg)})
		}
		// Hard-wrap at width-1, keeping the one-cell left padding on each piece.
		for len(cells) > width {
			out = append(out, mdLine{cells: cells[:width], fill: true, fillBG: bg})
			cells = append([]mdCell{{' ', r.base.Background(bg)}}, cells[width:]...)
		}
		out = append(out, mdLine{cells: cells, fill: true, fillBG: bg})
	}
	return out
}

// table renders a GFM table with box-drawing borders. Cells never wrap;
// when the table is wider than the pane, columns are shrunk (longest
// first) and over-long cells are truncated with an ellipsis.
func (r *mdRenderer) table(n *east.Table, width int) []mdLine {
	type row struct {
		cells  [][]mdCell
		header bool
	}
	var rows []row
	for rn := n.FirstChild(); rn != nil; rn = rn.NextSibling() {
		_, isHeader := rn.(*east.TableHeader)
		rw := row{header: isHeader}
		for cn := rn.FirstChild(); cn != nil; cn = cn.NextSibling() {
			st := r.base
			if isHeader {
				st = st.Bold(true).Foreground(r.th.Accent)
			}
			rw.cells = append(rw.cells, r.inline(cn, st))
		}
		rows = append(rows, rw)
	}
	cols := len(n.Alignments)
	if cols == 0 {
		return nil
	}
	widths := make([]int, cols)
	for _, rw := range rows {
		for i, c := range rw.cells {
			if i < cols && len(c) > widths[i] {
				widths[i] = len(c)
			}
		}
	}
	for i := range widths {
		if widths[i] < 1 {
			widths[i] = 1
		}
	}
	// Total = borders (cols+1) + padding (2 per col) + content.
	total := func() int {
		t := cols + 1 + 2*cols
		for _, w := range widths {
			t += w
		}
		return t
	}
	for total() > width {
		mi := 0
		for i, w := range widths {
			if w > widths[mi] {
				mi = i
			}
		}
		if widths[mi] <= 3 {
			break
		}
		widths[mi]--
	}
	bst := r.base.Foreground(r.th.Subtle)
	border := func(l, m, rr rune) mdLine {
		var cs []mdCell
		cs = append(cs, mdCell{l, bst})
		for i, w := range widths {
			cs = append(cs, repeatCell('─', bst, w+2)...)
			if i < cols-1 {
				cs = append(cs, mdCell{m, bst})
			}
		}
		cs = append(cs, mdCell{rr, bst})
		return mdLine{cells: cs}
	}
	out := []mdLine{border('┌', '┬', '┐')}
	for ri, rw := range rows {
		cs := []mdCell{{'│', bst}}
		for i := 0; i < cols; i++ {
			var c []mdCell
			if i < len(rw.cells) {
				c = rw.cells[i]
			}
			if len(c) > widths[i] {
				c = append(append([]mdCell{}, c[:widths[i]-1]...), mdCell{'…', r.base})
			}
			pad := widths[i] - len(c)
			left, right := 0, pad
			switch n.Alignments[i] {
			case east.AlignRight:
				left, right = pad, 0
			case east.AlignCenter:
				left, right = pad/2, pad-pad/2
			}
			cs = append(cs, mdCell{' ', r.base})
			cs = append(cs, repeatCell(' ', r.base, left)...)
			cs = append(cs, c...)
			cs = append(cs, repeatCell(' ', r.base, right)...)
			cs = append(cs, mdCell{' ', r.base}, mdCell{'│', bst})
		}
		out = append(out, mdLine{cells: cs})
		if rw.header && ri == 0 {
			out = append(out, border('├', '┼', '┤'))
		}
	}
	out = append(out, border('└', '┴', '┘'))
	return out
}

// inline flattens the inline children of n into styled cells, applying
// emphasis, code, link and strikethrough styling on top of base. Hard
// line breaks become '\n' cells which wrapCells turns into new rows.
func (r *mdRenderer) inline(n ast.Node, base tcell.Style) []mdCell {
	var out []mdCell
	var walk func(n ast.Node, st tcell.Style)
	walk = func(n ast.Node, st tcell.Style) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch c := c.(type) {
			case *ast.Text:
				out = append(out, toCells(string(c.Segment.Value(r.src)), st)...)
				if c.HardLineBreak() {
					out = append(out, mdCell{'\n', st})
				} else if c.SoftLineBreak() {
					out = append(out, mdCell{' ', st})
				}
			case *ast.String:
				out = append(out, toCells(string(c.Value), st)...)
			case *ast.Emphasis:
				if c.Level >= 2 {
					walk(c, st.Bold(true))
				} else {
					walk(c, st.Italic(true))
				}
			case *east.Strikethrough:
				walk(c, st.StrikeThrough(true).Foreground(r.th.Muted))
			case *ast.CodeSpan:
				cst := st.Foreground(r.th.SynString).Background(r.th.SidebarBG)
				var sb strings.Builder
				for cc := c.FirstChild(); cc != nil; cc = cc.NextSibling() {
					if t, ok := cc.(*ast.Text); ok {
						sb.Write(t.Segment.Value(r.src))
					}
				}
				out = append(out, toCells(" "+sb.String()+" ", cst)...)
			case *ast.Link:
				lst := st.Foreground(r.th.SynFunction).Underline(true)
				walk(c, lst)
				out = append(out, toCells(" ("+string(c.Destination)+")", st.Foreground(r.th.Subtle))...)
			case *ast.AutoLink:
				out = append(out, toCells(string(c.URL(r.src)), st.Foreground(r.th.SynFunction).Underline(true))...)
			case *ast.Image:
				out = append(out, toCells("[image: ", st.Foreground(r.th.Muted))...)
				walk(c, st.Foreground(r.th.Muted))
				out = append(out, toCells("]", st.Foreground(r.th.Muted))...)
			case *east.TaskCheckBox:
				if c.IsChecked {
					out = append(out, toCells("☑ ", st.Foreground(r.th.GitAdded))...)
				} else {
					out = append(out, toCells("☐ ", st.Foreground(r.th.Muted))...)
				}
			case *ast.RawHTML:
				for i := 0; i < c.Segments.Len(); i++ {
					seg := c.Segments.At(i)
					out = append(out, toCells(string(seg.Value(r.src)), st.Foreground(r.th.Muted))...)
				}
			default:
				walk(c, st)
			}
		}
	}
	walk(n, base)
	return out
}

// wrapCells greedy-wraps cells to width, preferring to break at spaces and
// honouring '\n' hard breaks. Leading spaces on wrapped rows are dropped.
func wrapCells(cells []mdCell, width int) []mdLine {
	var out []mdLine
	var cur []mdCell
	flush := func() {
		out = append(out, mdLine{cells: trimRightSpace(cur)})
		cur = nil
	}
	i := 0
	for i < len(cells) {
		c := cells[i]
		if c.r == '\n' {
			flush()
			i++
			continue
		}
		// Gather the next word (run of non-space cells) plus its trailing spaces.
		j := i
		for j < len(cells) && cells[j].r != ' ' && cells[j].r != '\n' {
			j++
		}
		word := cells[i:j]
		k := j
		for k < len(cells) && cells[k].r == ' ' {
			k++
		}
		spaces := cells[j:k]
		if len(cur) > 0 && len(cur)+len(word) > width {
			flush()
		}
		if len(cur) == 0 && len(word) == 0 {
			i = k
			continue
		}
		for len(word) > width { // a single word longer than the pane
			cur = append(cur, word[:width]...)
			word = word[width:]
			flush()
		}
		cur = append(cur, word...)
		cur = append(cur, spaces...)
		i = k
	}
	if len(cur) > 0 || len(out) == 0 {
		flush()
	}
	return out
}

// trimRightSpace drops trailing space cells so rows don't carry invisible
// padding.
func trimRightSpace(cs []mdCell) []mdCell {
	for len(cs) > 0 && cs[len(cs)-1].r == ' ' {
		cs = cs[:len(cs)-1]
	}
	return cs
}

// prefixLine returns l with first prepended; blank rows (no cells) stay
// blank unless first is non-empty, so list gaps don't gain stray indent.
// pad is the fallback indent applied when first is nil.
func prefixLine(l mdLine, first []mdCell, pad string) mdLine {
	if first == nil {
		if len(l.cells) == 0 && !l.fill {
			return l
		}
		first = toCells(pad, tcell.StyleDefault)
	}
	// Indent cells take the row's own background so code blocks stay shaded.
	if l.fill {
		for i := range first {
			first[i].st = first[i].st.Background(l.fillBG)
		}
	}
	l.cells = append(append([]mdCell{}, first...), l.cells...)
	return l
}

// toCells converts s to cells with style st.
func toCells(s string, st tcell.Style) []mdCell {
	rs := []rune(s)
	out := make([]mdCell, len(rs))
	for i, ch := range rs {
		if ch == '\t' {
			ch = ' '
		}
		out[i] = mdCell{ch, st}
	}
	return out
}

// repeatCell returns n copies of rune ch in style st.
func repeatCell(ch rune, st tcell.Style, n int) []mdCell {
	if n < 0 {
		n = 0
	}
	out := make([]mdCell, n)
	for i := range out {
		out[i] = mdCell{ch, st}
	}
	return out
}

// IsMarkdownPath reports whether path has a Markdown extension.
func IsMarkdownPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// CanPreview reports whether the tab is a text tab whose file is Markdown,
// i.e. whether the read-only preview can be toggled on.
func (t *Tab) CanPreview() bool {
	return !t.IsImage() && IsMarkdownPath(t.Path)
}

// TogglePreview flips the tab between the source editor and the rendered
// Markdown preview. It returns false (and does nothing) for tabs that
// can't be previewed. Entering preview drops any selection and resets the
// preview scroll to the top; the editor's own scroll/cursor are untouched
// so toggling back lands exactly where the user left off.
func (t *Tab) TogglePreview() bool {
	if !t.CanPreview() {
		return false
	}
	t.Preview = !t.Preview
	t.previewLines = nil
	t.PreviewScroll = 0
	if t.Preview {
		t.Anchor = t.Cursor
	}
	return true
}

// ScrollPreviewTo jumps the preview to the top (0) or, with a large
// value, to the bottom — renderPreview clamps it to the real range.
func (t *Tab) ScrollPreviewTo(row int) {
	t.PreviewScroll = row
}

// renderPreview paints the rendered Markdown into (x, y, w, h). Rows are
// cached per width so scrolling and mouse-move redraws don't re-parse.
func (t *Tab) renderPreview(scr tcell.Screen, th theme.Theme, x, y, w, h int) {
	const pad = 2
	cw := w - 2*pad
	if cw < 10 {
		cw = w
	}
	if t.previewLines == nil || t.previewW != cw {
		t.previewLines = RenderMarkdown(strings.Join(t.Buffer.Lines, "\n"), th, cw)
		t.previewW = cw
	}
	rows := t.previewLines
	maxScroll := len(rows) - h
	if maxScroll < 0 {
		maxScroll = 0
	}
	if t.PreviewScroll > maxScroll {
		t.PreviewScroll = maxScroll
	}
	if t.PreviewScroll < 0 {
		t.PreviewScroll = 0
	}
	base := tcell.StyleDefault.Background(th.BG).Foreground(th.Text)
	for row := 0; row < h; row++ {
		for cx := 0; cx < w; cx++ {
			scr.SetContent(x+cx, y+row, ' ', nil, base)
		}
		idx := t.PreviewScroll + row
		if idx >= len(rows) {
			continue
		}
		line := rows[idx]
		if line.fill {
			fill := base.Background(line.fillBG)
			for cx := pad; cx < pad+cw && cx < w; cx++ {
				scr.SetContent(x+cx, y+row, ' ', nil, fill)
			}
		}
		for i, c := range line.cells {
			if pad+i >= w {
				break
			}
			scr.SetContent(x+pad+i, y+row, c.r, nil, c.st)
		}
	}
}

// ReadOnly reports whether the tab currently refuses edits and caret
// interaction: image previews and the rendered Markdown preview.
func (t *Tab) ReadOnly() bool {
	return t.IsImage() || t.Preview
}
