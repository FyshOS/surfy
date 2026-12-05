package main

import (
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/widget"
)

// shortcutEntry is an Entry that also dispatches desktop CustomShortcuts, so
// app shortcuts such as Ctrl+T keep working while the address bar has focus —
// a focused Entry otherwise swallows shortcuts it doesn't recognise before the
// canvas ever sees them.
type shortcutEntry struct {
	widget.Entry
	customShortcuts map[fyne.Shortcut]func(fyne.Shortcut)
}

func (e *shortcutEntry) TypedShortcut(s fyne.Shortcut) {
	if _, ok := s.(*desktop.CustomShortcut); ok {
		for k, v := range e.customShortcuts {
			if s.ShortcutName() == k.ShortcutName() {
				v(s)
				return
			}
		}
	}

	e.Entry.TypedShortcut(s)
}

// Keyboard requests the default keyboard on iOS. Fyne's single-line keyboard
// there has a "Done" return key that only dismisses the keyboard without
// delivering a Return key event, so OnSubmitted would never fire.
func (e *shortcutEntry) Keyboard() mobile.KeyboardType {
	if runtime.GOOS == "ios" {
		return mobile.DefaultKeyboard
	}
	return e.Entry.Keyboard()
}
