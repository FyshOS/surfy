package main

import (
	"net/url"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"apptrix.org/components/widget/webview"
)

const homeURL = "https://start.duckduckgo.com/"

func main() {
	a := app.NewWithID("com.fyshos.surfy")
	w := a.NewWindow("Surfy")
	w.SetPadded(false)
	w.Resize(fyne.NewSize(850, 680))

	urlEntry := widget.NewEntry()
	urlEntry.SetText(homeURL)

	engine, err := webview.New(w)
	if err != nil {
		dialog.ShowError(err, w)
	} else {
		u, _ := url.Parse(homeURL)
		engine.Load(u)
	}

	navigate := func(u string) {
		parsed, err := getURL(u)
		if err != nil {
			dialog.ShowError(err, w)
			return
		}

		engine.Load(parsed)
	}

	urlEntry.OnSubmitted = func(url string) {
		navigate(url)
	}

	backBtn := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), engine.Back)
	fwdBtn := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), engine.Forward)
	var loading bool
	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		if loading {
			engine.Stop()
		} else {
			engine.Reload()
		}
	})
	icon := canvas.NewImageFromResource(a.Icon())
	icon.SetMinSize(refreshBtn.MinSize())
	wait := widget.NewActivity()
	wait.Hide()

	goBtn := widget.NewButtonWithIcon("", theme.MailSendIcon(), func() {
		navigate(urlEntry.Text)
	})

	toolbar := container.NewBorder(nil, nil,
		container.NewHBox(backBtn, fwdBtn, refreshBtn),
		container.NewHBox(goBtn, container.NewStack(icon, wait)),
		urlEntry,
	)

	content := container.NewBorder(toolbar, nil, nil, nil, engine)
	w.SetContent(content)

	go func() {
		// Poll loading state and URL changes
		var lastURL *url.URL
		for {
			time.Sleep(100 * time.Millisecond)
			if engine == nil {
				continue
			}
			nowLoading := engine.Loading()
			currentURL := engine.CurrentURL()
			needsUpdate := nowLoading != loading || currentURL != lastURL

			if needsUpdate {
				loading = nowLoading
				fyne.Do(func() {
					if loading {
						refreshBtn.SetIcon(theme.MediaStopIcon())
						wait.Start()
						wait.Show()
					} else {
						refreshBtn.SetIcon(theme.ViewRefreshIcon())
						wait.Hide()
						wait.Stop()
					}
					if lastURL != nil && currentURL.String() != lastURL.String() {
						urlEntry.SetText(currentURL.String())
					}
					lastURL = currentURL
				})
			}
		}
	}()

	w.ShowAndRun()
}
