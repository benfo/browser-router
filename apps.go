package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// desktopApp opens some web links without a browser. The list is fixed, so a
// link or config can't start any other app or address scheme.
type desktopApp struct {
	Name   string // as written in a rule
	Label  string
	Scheme string
	// Pattern and Example start a new rule in the UI. Example is a made-up meeting.
	Pattern string
	Example string
	// convert returns the app's own address for a link, or "" if the app can't
	// open it. It must only return addresses that start with Scheme.
	convert func(*url.URL) string
}

var desktopApps = []desktopApp{
	{"zoom", "Zoom", "zoommtg", "*.zoom.us", "https://zoom.us/j/1234567890", zoomAddress},
	{"teams", "Teams", "msteams", "teams.microsoft.com", "https://teams.microsoft.com/meet/1234567890", teamsAddress},
}

// checkScheme is a variable so tests don't depend on what is installed.
var checkScheme = checkRegisteredScheme

func findApp(name string) (desktopApp, bool) {
	i := slices.IndexFunc(desktopApps, func(a desktopApp) bool { return a.Name == name })
	if i < 0 {
		return desktopApp{}, false
	}
	return desktopApps[i], true
}

func validateApp(name string) error {
	if _, ok := findApp(name); ok {
		return nil
	}
	var names []string
	for _, a := range desktopApps {
		names = append(names, a.Name)
	}
	return fmt.Errorf("unknown app %q (supported: %s)", name, strings.Join(names, ", "))
}

// problem says why the app can't be started on this computer, or returns nil.
func (a desktopApp) problem() error {
	if err := checkScheme(a.Scheme); err != nil {
		return fmt.Errorf("can't open the %s app: %w", a.Label, err)
	}
	return nil
}

// appAddress returns what the named app opens for a link, or "" if it can't. The
// address inside a redirect link is used, as apps don't know redirect links.
func appAddress(name, rawURL string) string {
	app, ok := findApp(name)
	if !ok {
		return ""
	}
	u, err := parseLink(rawURL)
	if err != nil {
		return ""
	}
	u = innerAddress(u)
	if u.Port() != "" {
		return ""
	}
	address := app.convert(u)
	if !safeAddress.MatchString(address) {
		return ""
	}
	return address
}

// safeAddress leaves out quotes, spaces and anything else that could end the
// address early on the app's command line.
var safeAddress = regexp.MustCompile(`^[a-z]+:[A-Za-z0-9\-._~:/?@!$&'()*+,;=%]+$`)

func launchApp(name, rawURL string) error {
	app, ok := findApp(name)
	if !ok {
		return validateApp(name)
	}
	address := appAddress(name, rawURL)
	if address == "" {
		return errors.New("the app can't open this link")
	}
	if err := app.problem(); err != nil {
		return err
	}
	return openScheme(address)
}

var zoomPath = regexp.MustCompile(`^/([jw])/([0-9]+)/?$`)

// zoomAddress converts links to join a meeting (/j/) or webinar (/w/), the way
// Zoom's own launch page does. A webinar link without a token is for signing up,
// and a link with a sign-in token is left to that page.
func zoomAddress(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	path := zoomPath.FindStringSubmatch(u.Path)
	query := u.Query()
	if host != "zoom.us" && !strings.HasSuffix(host, ".zoom.us") || path == nil ||
		path[1] == "w" && query.Get("tk") == "" || query.Has("zak") || query.Has("jmak") {
		return ""
	}
	address := "zoommtg://" + host + "/join?action=join&confno=" + path[2]
	for _, param := range []string{"pwd", "tk", "uname"} {
		if value := query.Get(param); value != "" {
			address += "&" + param + "=" + strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
		}
	}
	return address
}

var teamsPath = regexp.MustCompile(`^/(l/meetup-join/.+|meet/[0-9]+/?)$`)

// teamsAddress keeps the path and query of meeting links as they are, the way
// Teams' own launch page does.
func teamsAddress(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	if host != "teams.microsoft.com" && host != "teams.cloud.microsoft" ||
		!teamsPath.MatchString(u.Path) || strings.Contains(u.Path, "..") {
		return ""
	}
	address := "msteams:" + u.EscapedPath()
	if u.RawQuery != "" {
		address += "?" + u.RawQuery
	}
	return address
}
