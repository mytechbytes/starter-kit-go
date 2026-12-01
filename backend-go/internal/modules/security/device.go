package security

import "strings"

// Device is a readable description of where a session runs, from what the browser says of itself. It is for people to
// recognise their own devices, not for any decision.
type Device struct {
	Agent   string
	Browser string
	OS      string
	Kind    string // "Desktop", "Mobile", "Tablet" or ""
}

// Describe reads a User-Agent. The order matters: most browsers also name the ones they descend from.
func Describe(agent string) Device {
	d := Device{Agent: agent}
	has := func(s string) bool { return strings.Contains(agent, s) }
	switch {
	case has("Edg/") || has("EdgA/") || has("EdgiOS/"):
		d.Browser = "Edge"
	case has("OPR/"):
		d.Browser = "Opera"
	case has("SamsungBrowser/"):
		d.Browser = "Samsung Internet"
	case has("Firefox/") || has("FxiOS/"):
		d.Browser = "Firefox"
	case has("Chrome/") || has("CriOS/"):
		d.Browser = "Chrome"
	case has("Safari/") && has("Version/"):
		d.Browser = "Safari"
	}
	switch {
	case has("iPad"):
		d.OS, d.Kind = "iPadOS", "Tablet"
	case has("iPhone"):
		d.OS, d.Kind = "iOS", "Mobile"
	case has("Android"):
		d.OS, d.Kind = "Android", "Tablet"
		if has("Mobile") {
			d.Kind = "Mobile"
		}
	case has("Windows"):
		d.OS, d.Kind = "Windows", "Desktop"
	case has("Mac OS X"):
		d.OS, d.Kind = "macOS", "Desktop"
	case has("CrOS"):
		d.OS, d.Kind = "ChromeOS", "Desktop"
	case has("Linux"):
		d.OS, d.Kind = "Linux", "Desktop"
	}
	return d
}

// Label says what a device is, for a sentence: "Chrome on macOS".
func (d Device) Label() string {
	switch {
	case d.Browser != "" && d.OS != "":
		return d.Browser + " on " + d.OS
	case d.Browser != "":
		return d.Browser
	case d.OS != "":
		return "a " + d.OS + " device"
	}
	return "an unrecognised device"
}
