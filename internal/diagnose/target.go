package diagnose

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

// Target is a website to diagnose. Paths and queries are dropped on purpose,
// so private links never reach a report.
type Target struct {
	Name string
	Host string
	Port string
}

// Addr is the host and port for display, without the default port.
func (t Target) Addr() string {
	if t.Port == "443" {
		return t.Host
	}
	return net.JoinHostPort(t.Host, t.Port)
}

// ParseTarget accepts a hostname, host:port, IP address or full URL.
func ParseTarget(input string) (Target, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return Target{}, errors.New("type a website, for example discord.com")
	}
	if ip, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil && ip.Zone() == "" {
		return Target{Name: ip.String(), Host: ip.String(), Port: "443"}, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return Target{}, fmt.Errorf("%q is not a website address", input)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return Target{}, fmt.Errorf("%q is not a web address, use a name like discord.com", input)
	}
	// SilentDrop always checks the secure site, which is what browsers prefer.
	port := u.Port()
	if port == "" || (u.Scheme == "http" && port == "80") {
		port = "443"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return Target{}, fmt.Errorf("%q has an invalid port", input)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil && ip.Zone() == "" {
		return Target{Name: host, Host: ip.String(), Port: port}, nil
	}
	ascii, err := idna.Lookup.ToASCII(host)
	if err != nil || !validHost(ascii) {
		return Target{}, fmt.Errorf("%q is not a full website name, try something like discord.com", input)
	}
	return Target{Name: ascii, Host: ascii, Port: port}, nil
}

func validHost(host string) bool {
	if len(host) > 253 || !strings.Contains(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}
