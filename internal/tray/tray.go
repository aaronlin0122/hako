// Package tray shows hako's icon in the Windows notification area: whether
// the service is running, and a shortcut to open the site. The tray runs in
// the user's session as its own process, because a service cannot show UI.
package tray

import (
	"net"
	"strings"
)

// LocalURL turns a listen address such as ":8080" into the URL the tray
// opens and polls on this computer.
func LocalURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://127.0.0.1:8080"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return "http://" + host + ":" + port
}
