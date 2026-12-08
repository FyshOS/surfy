package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetURL(t *testing.T) {
	testURL := func(in, check string, expectErr bool) {
		u, err := getURL(in)
		if expectErr {
			assert.Error(t, err)
		} else {
			assert.NoError(t, err)
		}
		assert.Equal(t, check, u.String())
	}

	testURL("google.com", "https://google.com", false)
	testURL("https://fyne.io", "https://fyne.io", false)
	testURL(" fyne.io/blog?x=1 ", "https://fyne.io/blog?x=1", false)
	testURL("localhost", "https://localhost", false)
	testURL("myhost:8080/path", "https://myhost:8080/path", false)
	testURL("192.168.1.1", "https://192.168.1.1", false)
	testURL("[::1]:8080", "https://[::1]:8080", false)
	testURL("about:blank", "about:blank", false)

	// anything that does not look like a URL is searched for
	testURL("fyne", "https://duck.com/?q=fyne", false)
	testURL("fyne toolkit", "https://duck.com/?q=fyne+toolkit", false)
	testURL("what is fyne.io?", "https://duck.com/?q=what+is+fyne.io%3F", false)
	testURL("go: defer", "https://duck.com/?q=go%3A+defer", false)
	testURL("c++", "https://duck.com/?q=c%2B%2B", false)
}
