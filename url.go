package main

import (
	"net"
	"net/url"
	"strings"
)

// searchURL is the search engine queried when the address bar input does not
// look like a URL; the escaped query is appended.
const searchURL = "https://duck.com/?q="

// getURL turns address bar input into the URL to load: the address itself if
// it looks like one, otherwise a web search for the text.
func getURL(in string) (*url.URL, error) {
	in = strings.TrimSpace(in)
	if in == "" {
		return url.Parse("https://")
	}
	if strings.ContainsAny(in, " \t\n") {
		return url.Parse(searchURL + url.QueryEscape(in))
	}
	if strings.Contains(in, "://") {
		return url.Parse(in)
	}
	for _, scheme := range []string{"about:", "data:", "file:"} {
		if strings.HasPrefix(strings.ToLower(in), scheme) {
			return url.Parse(in)
		}
	}
	if looksLikeHost(in) {
		return url.Parse("https://" + in)
	}

	return url.Parse(searchURL + url.QueryEscape(in))
}

// looksLikeHost reports whether a scheme-less input starts with something
// that reads as a host: a dotted name, an IP address, localhost, or any name
// with a numeric port.
func looksLikeHost(in string) bool {
	host := in
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if h, port, err := net.SplitHostPort(host); err == nil {
		if port != "" && strings.Trim(port, "0123456789") == "" && h != "" {
			return true
		}
		host = h
	}
	if net.ParseIP(strings.Trim(host, "[]")) != nil {
		return true
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}

	dot := strings.Index(host, ".")
	return dot > 0 && !strings.HasSuffix(host, ".")
}
