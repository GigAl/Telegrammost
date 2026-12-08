package domain

import (
	"fmt"
	"net/url"
	"strings"
)

func ExternalHTTPURL(link string) (string, error) {
	if len(link) > 16384 || strings.ContainsAny(link, "\x00\r\n\t") {
		return "", fmt.Errorf("invalid link")
	}
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("only HTTP(S) links are supported")
	}
	return u.String(), nil
}
