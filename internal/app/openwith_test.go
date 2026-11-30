// =============================================================================
// File: internal/app/openwith_test.go
// Author: Massimo Crippa <massimo.crippa@gmail.com>
// Created: 2026-11-30
// Copyright: 2026 Cloudmanic, LLC. All rights reserved.
// =============================================================================

package app

import "testing"

// TestOpenInNotepadPlusPlusIsFirstMenuItem pins the entry to the top of
// the menu, as requested.
func TestOpenInNotepadPlusPlusIsFirstMenuItem(t *testing.T) {
	groups := builtinMenuGroups()
	if got := groups[0][0].label; got != "Open in Notepad++" {
		t.Fatalf("first menu item = %q, want Open in Notepad++", got)
	}
}

// TestNotepadPlusPlusDisabledWithoutTab ensures the row is greyed out when
// there is no file-backed tab, regardless of installation.
func TestNotepadPlusPlusDisabledWithoutTab(t *testing.T) {
	a := &App{}
	if a.hasNotepadPlusPlus() {
		t.Fatal("expected disabled with no active tab")
	}
}
