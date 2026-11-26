package config

import (
	"errors"
	"net/url"
)

// parseHTTPURL accepts an absolute http or https URL, e.g. http://prometheus:9090.
func parseHTTPURL(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil || !isHTTP(u) {
		return "", errors.New("must be an http(s) URL, e.g. http://prometheus:9090")
	}
	return s, nil
}

func isHTTP(u *url.URL) bool {
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
