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
}
