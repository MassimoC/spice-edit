// =============================================================================
// File: internal/app/openwith.go
// Author: Massimo Crippa <massimo.crippa@gmail.com>
// Created: 2026-11-30
// Copyright: 2026 Cloudmanic, LLC. All rights reserved.
// =============================================================================

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// notepadPlusPlusPath locates the Notepad++ executable. It checks PATH
// first, then the usual Program Files install locations. Returns "" when
// Notepad++ isn't installed (always the case off Windows).
func notepadPlusPlusPath() string {
	if p, err := exec.LookPath("notepad++"); err == nil {
		return p
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		root := os.Getenv(env)
		if root == "" {
			continue
		}
		p := filepath.Join(root, "Notepad++", "notepad++.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// hasNotepadPlusPlus is the menu predicate for "Open in Notepad++": a
// file-backed tab is active and Notepad++ is installed.
func (a *App) hasNotepadPlusPlus() bool {
	return a.hasFileTab() && notepadPlusPlusPath() != ""
}

// menuOpenInNotepadPlusPlus launches Notepad++ on the active tab's file
// and dismisses the menu. The process is detached; we don't wait on it.
func (a *App) menuOpenInNotepadPlusPlus() {
	a.closeMenu()
	tab := a.activeTabPtr()
	if tab == nil || tab.Path == "" {
		return
	}
	exe := notepadPlusPlusPath()
	if exe == "" {
		a.flash("Notepad++ not found")
		return
	}
	if err := exec.Command(exe, tab.Path).Start(); err != nil {
		a.flash("Open in Notepad++ failed: " + err.Error())
		return
	}
	a.flash("Opened in Notepad++")
}

// hasContainingFolder enables Explorer only for file-backed tabs on Windows.
func (a *App) hasContainingFolder() bool {
	return runtime.GOOS == "windows" && a.hasFileTab()
}

// menuOpenContainingFolder opens the active file's directory in Explorer.
func (a *App) menuOpenContainingFolder() {
	a.closeMenu()
	if !a.hasContainingFolder() {
		return
	}
	dir, err := filepath.Abs(filepath.Dir(a.activeTabPtr().Path))
	if err == nil {
		err = exec.Command("explorer.exe", dir).Start()
	}
	if err != nil {
		a.flash("Open containing folder failed: " + err.Error())
	}
}
