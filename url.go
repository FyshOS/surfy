package main

import (
	"net/url"
	"strings"
)

func getURL(in string) (*url.URL, error) {
	if !strings.Contains(in, "://") {
		in = "https://" + in
	}

	return url.Parse(in)
}
