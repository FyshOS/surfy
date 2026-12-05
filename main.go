package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"html"
	"image"
	"image/png"
	"net/url"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"apptrix.org/components/widget/webview"
	"github.com/nfnt/resize"
)

// newTabHTML is the offline "About Surfy" placeholder for new tabs. The
// "./Icon.png" token is replaced with the app icon as a data URI at startup.
//
//go:embed newtab.html
var newTabHTML string

// crashHTML is the page shown in place of one whose web process died. Its
// "./img/surfy-sad.png" token is replaced with sadPNG as a data URI, and it also
// carries {{reason}}, {{url}} and {{retry}}.
//
//go:embed crash.html
var crashHTML string

// sadPNG is the app icon looking the worse for wear, for the crash page.
//
//go:embed img/surfy-sad.png
var sadPNG []byte

// iconPNG is the app icon, embedded directly so the new-tab logo works in a
// plain "go build" binary, where Fyne's app metadata carries no icon.
//
//go:embed Icon.png
var iconPNG []byte

// tab couples a web engine with its tab item and the last state we observed,
// so the polling loop can detect title/URL/loading changes per tab.
type tab struct {
	engine    webview.WebView
	item      *container.TabItem
	lastURL   *url.URL
	loading   bool
	lastTitle string

	// crashedURL is the page whose web process died and crashPage the error
	// page loaded in its place; both are unset once the tab moves on. Only
	// touched on the Fyne thread.
	crashedURL *url.URL
	crashPage  string
}

// displayURL is the address to show for the tab: the page that crashed while
// its error page is up, rather than that page's own data URL.
func (t *tab) displayURL() *url.URL {
	if t.crashedURL != nil && t.lastURL != nil && t.lastURL.String() == t.crashPage {
		return t.crashedURL
	}
	return t.lastURL
}

// reload reloads the tab, retrying the crashed page if its error page is up.
func (t *tab) reload() {
	if u := t.displayURL(); u != t.lastURL {
		t.engine.Load(u)
		return
	}
	t.engine.Reload()
}

func main() {
	a := app.NewWithID("com.fyshos.surfy")
	w := a.NewWindow("Surfy")
	w.SetPadded(false)
	w.Resize(fyne.NewSize(850, 680))

	urlEntry := &shortcutEntry{}
	urlEntry.ExtendBaseWidget(urlEntry)
	urlEntry.customShortcuts = map[fyne.Shortcut]func(shortcut fyne.Shortcut){}

	// newTabURL is the parsed data URL for the offline new-tab page; opening it
	// avoids a network round-trip and never appears in the address bar.
	logo := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pageLogo(iconPNG))
	page := strings.Replace(newTabHTML, "./Icon.png", logo, 1)
	newTabURL, _ := url.Parse("data:text/html;base64," +
		base64.StdEncoding.EncodeToString([]byte(page)))

	tabs := container.NewDocTabs()
	var (
		tabsMu sync.Mutex // guards byItem (mutated on UI thread, read by poller)
		byItem = map[*container.TabItem]*tab{}
	)

	current := func() *tab {
		sel := tabs.Selected()
		if sel == nil {
			return nil
		}
		tabsMu.Lock()
		defer tabsMu.Unlock()
		return byItem[sel]
	}

	// title derives a short, human-friendly tab label from a URL.
	title := func(u *url.URL) string {
		if u == nil || u.Host == "" {
			return "New Tab"
		}
		return u.Host
	}

	navigate := func(s string) {
		t := current()
		if t == nil || t.engine == nil {
			return
		}
		parsed, err := getURL(s)
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		t.engine.Load(parsed)
	}

	urlEntry.OnSubmitted = func(s string) {
		if fyne.CurrentDevice().IsMobile() {
			w.Canvas().Unfocus() // dismiss the on-screen keyboard
		}
		navigate(s)
	}

	var loading bool // loading state of the active tab, mirrored on the toolbar
	backBtn := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() {
		if t := current(); t != nil && t.engine != nil {
			t.engine.Back()
		}
	})
	fwdBtn := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() {
		if t := current(); t != nil && t.engine != nil {
			t.engine.Forward()
		}
	})
	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		t := current()
		if t == nil || t.engine == nil {
			return
		}
		if loading {
			t.engine.Stop()
		} else {
			t.reload()
		}
	})
	icon := canvas.NewImageFromResource(a.Icon())
	icon.SetMinSize(refreshBtn.MinSize())
	wait := widget.NewActivity()
	wait.Hide()

	goBtn := widget.NewButtonWithIcon("", theme.MailSendIcon(), func() {
		navigate(urlEntry.Text)
	})

	toolbar := container.NewBorder(
		nil, nil,
		container.NewHBox(backBtn, fwdBtn, refreshBtn),
		container.NewHBox(goBtn, container.NewStack(icon, wait)),
		urlEntry,
	)

	// syncToolbar updates the shared toolbar to reflect the given tab's state.
	// Must run on the Fyne thread.
	syncToolbar := func(t *tab) {
		if t == nil {
			return
		}
		loading = t.loading
		if loading {
			refreshBtn.SetIcon(theme.MediaStopIcon())
			wait.Start()
			wait.Show()
			icon.Translucency = 0.35
			icon.Refresh()
		} else {
			refreshBtn.SetIcon(theme.ViewRefreshIcon())
			icon.Translucency = 0.0
			icon.Refresh()
			wait.Hide()
			wait.Stop()
		}
		if u := t.displayURL(); u != nil && u.String() != newTabURL.String() {
			urlEntry.SetText(u.String())
		} else if w.Canvas().Focused() != urlEntry {
			// New-tab page: keep the bar empty, but never wipe an address the
			// user is mid-way through typing into the focused bar.
			urlEntry.SetText("")
		}
		if t.lastTitle != "" {
			w.SetTitle(t.lastTitle + " — Surfy")
		} else {
			w.SetTitle("Surfy")
		}
	}

	// setTabTitle updates a tab's label and, when it is active, the window
	// title. An empty engine title (platforms without title support) falls back
	// to the URL host. Must run on the Fyne thread.
	setTabTitle := func(t *tab, s string) {
		if s == "" {
			s = title(t.lastURL)
		}
		if s == t.lastTitle {
			return
		}
		t.lastTitle = s
		t.item.Text = s
		tabs.Refresh()
		if t == current() {
			w.SetTitle(s + " — Surfy")
		}
	}

	// setTabIcon updates a tab's favicon. A nil icon is ignored so the previous
	// favicon survives navigation until a new one arrives. Must run on the Fyne thread.
	setTabIcon := func(t *tab, icon image.Image) {
		res := iconResource(icon)
		if res == nil {
			return
		}
		t.item.Icon = res
		tabs.Refresh()
	}

	// A page that goes fullscreen takes over the whole window, remove chrome and expand.
	var (
		content       fyne.CanvasObject // the normal window content, set below
		fullscreenTab *tab
		windowedSize  fyne.Size // window size to return to after fullscreen
	)
	leaveFullscreen := func() {
		if fullscreenTab == nil {
			return
		}
		fullscreenTab = nil
		w.SetFullScreen(false)
		w.SetContent(content)
		tabs.Refresh() // re-lay the web view back into its tab
		// Leaving fullscreen does not reliably restore the old window size
		// (it can stay screen-sized), so put it back explicitly.
		w.Resize(windowedSize)
	}
	setTabFullscreen := func(t *tab, on bool) {
		if !on {
			if t == fullscreenTab {
				leaveFullscreen()
			}
			return
		}
		if t != current() {
			t.engine.ExitFullscreen() // a background tab may not take over the window
			return
		}
		if fullscreenTab == nil {
			windowedSize = w.Canvas().Size()
		}
		fullscreenTab = t
		w.SetContent(t.engine)
		w.SetFullScreen(true)
		// Keep the keyboard with the page so Escape leaves fullscreen.
		if f, ok := t.engine.(fyne.Focusable); ok {
			w.Canvas().Focus(f)
		}
	}

	sadLogo := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pageLogo(sadPNG))

	// showCrash replaces a page whose web process died with an error page.
	// The webview leaves the dead page alone once we handle its crashes, so a
	// page that always crashes cannot spin in a reload loop. Must run on the
	// Fyne thread.
	showCrash := func(t *tab, reason string) {
		failed := t.engine.CurrentURL()
		if failed == nil || failed.String() == "" {
			failed = t.lastURL // the engine can forget its URL in the crash
		}
		if failed != nil && t.crashPage != "" && failed.String() == t.crashPage {
			return // the error page itself died: loading it again would loop
		}

		shown, retry := "", "Reload to try again."
		if failed != nil && failed.String() != newTabURL.String() {
			shown = html.EscapeString(failed.String())
			if failed.Scheme == "http" || failed.Scheme == "https" {
				retry = `<a href="` + shown + `">Try again</a>`
			}
		}
		page := strings.NewReplacer(
			"./img/surfy-sad.png", sadLogo,
			"{{reason}}", html.EscapeString(reason),
			"{{url}}", shown,
			"{{retry}}", retry,
		).Replace(crashHTML)
		crashURL, _ := url.Parse("data:text/html;base64," +
			base64.StdEncoding.EncodeToString([]byte(page)))

		t.crashedURL, t.crashPage = failed, crashURL.String()
		t.engine.Load(crashURL)
	}

	// newTab builds a fresh tab loading the given URL but does not insert it.
	newTab := func(u *url.URL) *tab {
		engine, err := webview.New(w)
		if err != nil {
			dialog.ShowError(err, w)
		}

		t := &tab{engine: engine}
		var content fyne.CanvasObject = widget.NewLabel("Web view unavailable")
		if engine != nil {
			content = engine
		}
		t.item = container.NewTabItem(title(nil), content)

		tabsMu.Lock()
		byItem[t.item] = t
		tabsMu.Unlock()

		if engine != nil {
			// The webview fires these hooks on the Fyne goroutine.
			engine.SetOnTitleChanged(func(s string) { setTabTitle(t, s) })
			engine.SetOnFaviconChanged(func(icon image.Image) { setTabIcon(t, icon) })
			engine.SetOnFullscreenChanged(func(on bool) { setTabFullscreen(t, on) })
			engine.SetOnCrashed(func(reason string) { showCrash(t, reason) })
			if u != nil {
				engine.Load(u)
			}
		}
		return t
	}

	addTab := func(u *url.URL) {
		t := newTab(u)
		tabs.Append(t.item)
		tabs.Select(t.item)
		w.Canvas().Focus(urlEntry) // ready to type in the new tab
	}

	tabs.CreateTab = func() *container.TabItem {
		t := newTab(newTabURL) // DocTabs appends and selects it for us
		w.Canvas().Focus(urlEntry)
		return t.item
	}
	tabs.OnSelected = func(*container.TabItem) {
		// Switching away from a fullscreen page (e.g. Ctrl+T) brings the
		// browser chrome back and takes the page out of fullscreen.
		if t := fullscreenTab; t != nil && t != current() {
			leaveFullscreen()
			t.engine.ExitFullscreen()
		}
		syncToolbar(current())
	}
	tabs.OnClosed = func(item *container.TabItem) {
		tabsMu.Lock()
		closed := byItem[item]
		delete(byItem, item)
		empty := len(byItem) == 0
		tabsMu.Unlock()
		// Release the engine's resources if the platform supports it.
		if closed != nil {
			if closed == fullscreenTab {
				leaveFullscreen()
			}
			closed.engine.Close()
		}
		// Never leave the window without a tab.
		if empty {
			addTab(newTabURL)
		}
	}

	// Keyboard shortcuts: Ctrl+T new tab, Ctrl+W close current tab.
	addShortcut := func(sh fyne.Shortcut, fn func(shortcut fyne.Shortcut)) {
		w.Canvas().AddShortcut(sh, fn)
		urlEntry.customShortcuts[sh] = fn
	}
	addShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyR, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) {
		if t := current(); t != nil && t.engine != nil {
			t.reload()
		}
	})
	addShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyT, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) {
		addTab(newTabURL)
	})
	addShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyW, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) {
		if sel := tabs.Selected(); sel != nil {
			tabs.Remove(sel)
			tabs.OnClosed(sel)
		}
	})

	content = container.NewBorder(toolbar, nil, nil, nil, tabs)
	w.SetContent(content)

	addTab(newTabURL)

	go func() {
		// Poll each tab for URL/title/loading changes. Per-tab polling keeps
		// background tabs' titles fresh while the toolbar tracks the active tab.
		for {
			time.Sleep(100 * time.Millisecond)

			tabsMu.Lock()
			snapshot := make([]*tab, 0, len(byItem))
			for _, t := range byItem {
				snapshot = append(snapshot, t)
			}
			tabsMu.Unlock()

			active := current()
			for _, t := range snapshot {
				if t.engine == nil {
					continue
				}
				nowLoading := t.engine.Loading()
				currentURL := t.engine.CurrentURL()

				if currentURL != nil && currentURL.String() == "" {
					currentURL = nil // the engine reports no URL while it has no page
				}
				urlChanged := currentURL != nil && (t.lastURL == nil || currentURL.String() != t.lastURL.String())
				loadChanged := nowLoading != t.loading
				if !urlChanged && !loadChanged {
					continue
				}

				t.loading = nowLoading
				if currentURL != nil {
					t.lastURL = currentURL
				}

				t, isActive := t, t == active
				fyne.Do(func() {
					// Navigating away from a crash's error page ends the crash.
					// (The crashed page's own URL can still be reported late.)
					if urlChanged && currentURL.String() != t.crashPage &&
						(t.crashedURL == nil || currentURL.String() != t.crashedURL.String()) {
						t.crashedURL, t.crashPage = nil, ""
					}
					// Titles normally arrive via SetOnTitleChanged; refresh on
					// navigation too so the host fallback tracks the new URL on
					// platforms that don't report page titles.
					if urlChanged {
						setTabTitle(t, t.engine.Title())
					}
					if isActive {
						syncToolbar(t)
					}
				})
			}
		}
	}()

	w.ShowAndRun()
}

// pageLogo returns a PNG logo downscaled to a sensible size for embedding in
// one of the built-in pages, so the data URL stays small. It falls back to the
// raw bytes if the image cannot be decoded or re-encoded.
func pageLogo(src []byte) []byte {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return src
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, resize.Resize(128, 128, img, resize.Lanczos3)); err != nil {
		return src
	}
	return buf.Bytes()
}

// iconResource encodes a favicon image as a Fyne resource for use as a tab
// icon, returning nil if the image is missing or cannot be encoded.
func iconResource(img image.Image) fyne.Resource {
	if img == nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return fyne.NewStaticResource("favicon.png", buf.Bytes())
}
