// =============================================================================
// File: internal/app/mdpreview.go
// Author: Massimo Crippa <massimo.crippa@gmail.com>
// Created: 2026-11-30
// Copyright: 2026 Cloudmanic, LLC. All rights reserved.
// =============================================================================

package app

import (
	"github.com/gdamore/tcell/v2"

	"github.com/cloudmanic/spice-edit/internal/editor"
)

// hasMarkdownTab is the menu visibility predicate for the preview toggle:
// true when the active tab is a Markdown text file.
func (a *App) hasMarkdownTab() bool {
	t := a.activeTabPtr()
	return t != nil && t.CanPreview()
}

// previewToggleLabel returns the menu label for the preview toggle,
// reflecting whether the preview is currently showing.
func (a *App) previewToggleLabel() string {
	if t := a.activeTabPtr(); t != nil && t.Preview {
		return "Show Markdown source"
	}
	return "Preview Markdown"
}

// menuTogglePreview switches the active Markdown tab between source and
// rendered preview. A no-op (with a hint) on non-Markdown tabs so the
// Esc-m leader never fails silently.
func (a *App) menuTogglePreview() {
	a.closeMenu()
	t := a.activeTabPtr()
	if t == nil {
		return
	}
	if !t.TogglePreview() {
		a.flash("Preview is only available for Markdown files")
	}
}

// handlePreviewKey scrolls the read-only preview. Every other key is
// swallowed so typing can't reach the hidden buffer.
func (a *App) handlePreviewKey(tab *editor.Tab, ev *tcell.EventKey) {
	_, h := a.editorSize()
	switch ev.Key() {
	case tcell.KeyUp:
		tab.Scroll(-1)
	case tcell.KeyDown:
		tab.Scroll(1)
	case tcell.KeyPgUp:
		tab.Scroll(-h)
	case tcell.KeyPgDn:
		tab.Scroll(h)
	case tcell.KeyHome:
		tab.ScrollPreviewTo(0)
	case tcell.KeyEnd:
		tab.ScrollPreviewTo(1 << 30)
	}
}
