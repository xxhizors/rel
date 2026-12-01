package service

import (
	"strconv"
	"strings"
)

// CurrentCatalogue is the newest widget catalogue version the gateway knows.
// It goes up whenever a new widget kind is added (see frontend.md,
// "Compatibility rules").
const CurrentCatalogue = 1

// Client is what the calling app told the gateway about itself in the
// x-rel-client header.
type Client struct {
	// Catalogue is the widget catalogue version the app understands.
	Catalogue int
	// App is "<platform>@<version>", e.g. "web@0.1.0"; informational.
	App string
}

// ClientHeader is the header apps send: "catalogue=1; app=web@0.1.0".
const ClientHeader = "x-rel-client"

// ParseClient reads the x-rel-client header. A missing or unreadable
// catalogue counts as version 1, the first catalogue, so old or careless
// clients get only the widgets every app knows.
func ParseClient(header string) Client {
	c := Client{Catalogue: 1}
	for _, part := range strings.Split(header, ";") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "catalogue":
			if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n >= 1 {
				c.Catalogue = n
			}
		case "app":
			c.App = strings.TrimSpace(value)
		}
	}
	return c
}
