// =============================================================================
// File: internal/app/mdpreview_test.go
// Author: Massimo Crippa <massimo.crippa@gmail.com>
// Created: 2026-11-30
// Copyright: 2026 Cloudmanic, LLC. All rights reserved.
// =============================================================================

package app

import "testing"

// TestPreviewMenuRowHiddenWithoutMarkdownTab ensures the toggle only
// shows when a Markdown tab is active.
func TestPreviewMenuRowHiddenWithoutMarkdownTab(t *testing.T) {
	a := newTestApp(t, t.TempDir())
	if a.hasMarkdownTab() {
		t.Fatal("no tab: preview row must be hidden")
	}
	a.menuTogglePreview() // must not panic with no tab
}

// TestPreviewLeaderBound pins Esc m to the preview toggle.
func TestPreviewLeaderBound(t *testing.T) {
	if leaderActionFor('m') == nil {
		t.Fatal("Esc m should be bound")
	}
}
