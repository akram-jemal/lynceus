package diagnose

import (
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const fortiPage = `<title>Web Page Blocked</title><h1>Web Page Blocked!</h1>
<p>The page you have requested has been blocked due to content filtering. Powered by FortiGuard.</p>`

func TestVerdicts(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(*lab)
		want       Code
		confidence Confidence
		brokenAt   StepID
	}{
		{"open", func(*lab) {}, Reachable, Proven, ""},
		{"DNS says no such name", func(l *lab) { l.system = nxdomain }, BlockedDNS, Proven, StepDNS},
		{"DNS sinkhole", func(l *lab) { l.system = finds("0.0.0.0") }, BlockedDNS, Proven, StepDNS},
		{"DNS sinkhole on a private address", func(l *lab) { l.system = finds("10.0.0.1") }, BlockedDNS, Proven, StepDNS},
		{"DNS sinkhole and address blocked", func(l *lab) {
			l.system = nxdomain
			l.ports = nil
		}, BlockedDNS, Likely, StepDNS},
		{"DNS block without an outside route", func(l *lab) {
			l.system = nxdomain
			l.public = nil
		}, Unclear, Unsure, StepDNS},
		{"DNS points to a dead server", func(l *lab) { l.system = finds(filterIP) }, BlockedDNS, Likely, StepDNS},
		{"DNS points to a block page", func(l *lab) {
			l.system = finds(filterIP)
			l.ports[filterIP+":443"] = l.serveTLS(newCA(l.t, "FortiGate CA").issue(l.t, site, time.Hour), respond(403, fortiPage))
		}, BlockedDNS, Proven, StepDNS},
		{"DNS resolver is down", func(l *lab) {
			l.system = func(h string) ([]netip.Addr, error) { return nil, &net.DNSError{IsTimeout: true, Name: h} }
			l.base.DNSWorks = false
		}, DNSTrouble, Proven, StepDNS},
		{"name does not exist anywhere", func(l *lab) {
			l.system = nxdomain
			l.public = func(string) (PublicAnswer, error) { return PublicAnswer{}, errNoSuchName }
		}, NotFound, Proven, StepDNS},
		{"hosts file", func(l *lab) {
			l.system = finds("127.0.0.1")
			l.hosts = []string{"127.0.0.1"}
		}, YourComputer, Proven, StepDNS},

		{"all packets dropped", func(l *lab) { l.ports = nil }, NoAnswer, Unsure, StepTCP},
		{"connection refused", func(l *lab) {
			l.ports[realIP+":443"], l.ports[realIP+":80"] = refusing, refusing
		}, NoAnswer, Unsure, StepTCP},
		{"only port 443 dropped", func(l *lab) { l.ports[realIP+":443"] = dropped }, BlockedPort, Likely, StepTCP},
		{"offline", func(l *lab) {
			l.ports = nil
			l.base = Baseline{TrustWorks: true, ClockOK: true}
		}, Offline, Proven, StepTCP},
		{"captive portal", func(l *lab) {
			l.ports = nil
			l.base.Captive = true
		}, Offline, Proven, StepTCP},

		{"SNI filter", func(l *lab) {
			dial := l.ports[realIP+":443"]
			l.ports[realIP+":443"] = func() (net.Conn, error) {
				c, err := dial()
				return sniFilter{c}, err
			}
		}, BlockedTLS, Likely, StepTLS},
		{"DNS silent and SNI filter", func(l *lab) {
			l.system = func(h string) ([]netip.Addr, error) { return nil, &net.DNSError{IsTimeout: true, Name: h} }
			dial := l.ports[realIP+":443"]
			l.ports[realIP+":443"] = func() (net.Conn, error) {
				c, err := dial()
				return sniFilter{c}, err
			}
		}, BlockedTLS, Likely, StepDNS},
		{"flaky first handshake", func(l *lab) {
			dial, calls := l.ports[realIP+":443"], 0
			l.ports[realIP+":443"] = func() (net.Conn, error) {
				c, err := dial()
				if calls++; calls == 2 { // The first call is the TCP check.
					return broken{c}, err
				}
				return c, err
			}
		}, Reachable, Proven, ""},
		{"interception by a known product", func(l *lab) {
			l.ports[realIP+":443"] = l.serveTLS(newCA(l.t, "Zscaler Root CA").issue(l.t, site, time.Hour), respond(200, "hi"))
		}, Intercepted, Proven, StepTLS},
		{"interception with a block page", func(l *lab) {
			l.ports[realIP+":443"] = l.serveTLS(newCA(l.t, "FortiGate CA").issue(l.t, site, time.Hour), respond(403, fortiPage))
		}, BlockedPage, Proven, StepTLS},
		{"unknown issuer", func(l *lab) {
			l.ports[realIP+":443"] = l.serveTLS(newCA(l.t, "Someone").issue(l.t, site, time.Hour), respond(200, "hi"))
		}, SiteCert, Unsure, StepTLS},
		{"no trusted certificates here", func(l *lab) {
			l.ports[realIP+":443"] = l.serveTLS(newCA(l.t, "Someone").issue(l.t, site, time.Hour), respond(200, "hi"))
			l.base.TrustWorks = false
		}, YourComputer, Likely, StepTLS},
		{"expired certificate", func(l *lab) {
			l.ports[realIP+":443"] = l.serveTLS(newCA(l.t, "Someone").issue(l.t, site, -time.Hour), respond(200, "hi"))
		}, SiteCert, Likely, StepTLS},
		{"wrong clock", func(l *lab) {
			l.ports[realIP+":443"] = l.serveTLS(newCA(l.t, "Someone").issue(l.t, site, -time.Hour), respond(200, "hi"))
			l.base.ClockOK = false
		}, YourComputer, Proven, StepTLS},

		{"sign-in page", page443(200, `<title>Log in</title><input type="password">`), LoginRequired, Proven, ""},
		{"bot check", page443(403, `<title>Just a moment...</title>`, "Cf-Mitigated", "challenge"), SiteRefused, Likely, ""},
		{"automated request refused", page443(403, `<title>Access Denied</title>`), SiteRefused, Likely, ""},
		{"rate limited", page443(429, ``), SiteRefused, Likely, ""},
		{"legal restriction", page443(451, ``), SiteRefused, Likely, ""},
		{"site error", page443(502, `<title>Bad gateway</title>`), SiteError, Likely, StepHTTP},
		{"front page not found", page443(404, ``), Reachable, Proven, ""},
		{"block page from an inspecting firewall", inspected(200, fortiPage), BlockedPage, Proven, StepHTTP},
		{"article about blocking", page443(200, `<title>Why was this website blocked by your school?</title>`+
			`<p>Fortinet and Zscaler are popular filters.</p>`), Reachable, Proven, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			tt.setup(l)
			r := l.diagnose()
			if r.Verdict.Code != tt.want || r.Verdict.Confidence != tt.confidence || r.Verdict.BrokenAt != tt.brokenAt {
				t.Errorf("got %s (%s, at %q), want %s (%s, at %q)\n%+v", r.Verdict.Code, r.Verdict.Confidence,
					r.Verdict.BrokenAt, tt.want, tt.confidence, tt.brokenAt, r.Steps)
			}
			if len(r.Steps) != 4 {
				t.Errorf("got %d steps, want 4", len(r.Steps))
			}
		})
	}
}

// providerPage is what one internet provider really serves on port 80: a page
// without a word on it, that frames the notice from another address.
const providerPage = `<html><head><title></title></head><body scroll=no><iframe src="https://safe.etisalat.ae/` +
	`?accessurl=bmV3cy5leGFtcGxl&ipaddr=192.0.2.1" width=100% height=100%></iframe></body></html>`

func TestFiltersAreNamed(t *testing.T) {
	cutByName := func(l *lab) {
		dial := l.ports[realIP+":443"]
		l.ports[realIP+":443"] = func() (net.Conn, error) {
			c, err := dial()
			return sniFilter{c}, err
		}
	}
	port80 := func(status int, body string, headers ...string) func(*lab) {
		return func(l *lab) {
			cutByName(l)
			l.ports[realIP+":80"] = l.serve(respond(status, body, headers...))
		}
	}
	tests := []struct {
		name  string
		setup func(*lab)
		code  Code
		by    string
	}{
		{"provider in a frame", port80(200, providerPage), BlockedPage, "e& (Etisalat)"},
		{"provider in a redirect", port80(302, "", "Location", "http://lighthouse.du.ae/index2.php?ucat=1"), BlockedPage, "du"},
		{"product in a redirect", port80(302, "", "Location", "https://gateway.zscaler.net:443/auT?origurl=x"), BlockedPage, "Zscaler"},
		{"product by its path", port80(302, "", "Location", "http://10.0.0.1:15871/cgi-bin/blockpage.cgi?ws=1"), BlockedPage, "Forcepoint"},
		{"product in the text", port80(403, fortiPage), BlockedPage, "Fortinet FortiGuard"},
		{"private address without a name", port80(302, "", "Location", "http://10.0.0.1/denied"), BlockedPage, ""},
		{"filter's address inside a query", port80(302, "", "Location", "https://news.example/?from=safe.etisalat.ae"), BlockedTLS, ""},
		{"article that links to a filter", port80(200, `<p>Read <a href="https://safe.etisalat.ae/">this</a></p>`), BlockedTLS, ""},
		{"frame from an unknown site", port80(200, `<iframe src="https://other.example/?ip=192.0.2.1"></iframe>`), BlockedTLS, ""},
		{"Umbrella by its address", func(l *lab) { l.system = finds("146.112.61.106") }, BlockedDNS, "Cisco Umbrella"},
		{"open site", func(*lab) {}, Reachable, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			tt.setup(l)
			r := l.diagnose()
			if r.Verdict.Code != tt.code || r.By != tt.by {
				t.Errorf("got %s by %q, want %s by %q\n%+v", r.Verdict.Code, r.By, tt.code, tt.by, r.Steps)
			}
			if tt.by != "" && !strings.Contains(r.Verdict.Title, tt.by) {
				t.Errorf("the title does not name the filter: %q", r.Verdict.Title)
			}
			for _, s := range r.Steps {
				if e := strings.Join(s.Evidence, " "); strings.Contains(e, "192.0.2.1") {
					t.Errorf("the reader's address leaked into the evidence: %s", e)
				}
			}
		})
	}
}

func page443(status int, body string, headers ...string) func(*lab) {
	return func(l *lab) {
		ca := newCA(l.t, "Another Public CA")
		l.roots.AddCert(ca.cert)
		l.open.AddCert(ca.cert)
		l.ports[realIP+":443"] = l.serveTLS(ca.issue(l.t, site, time.Hour), respond(status, body, headers...))
	}
}

// inspected serves a page under an authority that only this computer trusts.
func inspected(status int, body string) func(*lab) {
	return func(l *lab) {
		ca := newCA(l.t, "School Network CA")
		l.roots.AddCert(ca.cert)
		l.ports[realIP+":443"] = l.serveTLS(ca.issue(l.t, site, time.Hour), respond(status, body))
	}
}

func TestInspectionIsMentioned(t *testing.T) {
	l := newLab(t)
	inspected(200, "<title>Daily News</title>")(l)
	r := l.diagnose()
	if r.Verdict.Code != Reachable || !strings.Contains(r.Verdict.Why, "may be inspected") {
		t.Errorf("got %+v", r.Verdict)
	}
}

func TestOutsideRouteIsMarked(t *testing.T) {
	l := newLab(t)
	l.system = nxdomain
	r := l.diagnose()
	if r.Step(StepDNS).Status != Fail {
		t.Errorf("DNS should fail: %+v", r.Step(StepDNS))
	}
	for _, id := range []StepID{StepTCP, StepTLS, StepHTTP} {
		if s := r.Step(id); s.Status != Pass || !s.Outside {
			t.Errorf("%s should pass by the outside route: %+v", id, s)
		}
	}
}

func TestParseTarget(t *testing.T) {
	good := map[string]Target{
		"discord.com":                       {"discord.com", "discord.com", "443"},
		"  Discord.COM. ":                   {"discord.com", "discord.com", "443"},
		"http://example.com/a?token=secret": {"example.com", "example.com", "443"},
		"https://example.com:8443/x":        {"example.com", "example.com", "8443"},
		"example.com:8080":                  {"example.com", "example.com", "8080"},
		"bücher.example":                    {"xn--bcher-kva.example", "xn--bcher-kva.example", "443"},
		"1.1.1.1":                           {"1.1.1.1", "1.1.1.1", "443"},
		"2606:4700::1111":                   {"2606:4700::1111", "2606:4700::1111", "443"},
	}
	for in, want := range good {
		if got, err := ParseTarget(in); err != nil || got != want {
			t.Errorf("ParseTarget(%q) = %+v, %v, want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "discord", "ftp://example.com", "a b.com", "-x.com", "x.com;ls", "$(id).com", "x.com:99999", "x..com"} {
		if got, err := ParseTarget(in); err == nil {
			t.Errorf("ParseTarget(%q) = %+v, want an error", in, got)
		}
	}
}

func TestHostsFile(t *testing.T) {
	data := "# 1.1.1.1 blocked.example\n127.0.0.1 localhost\n0.0.0.0 a.example Blocked.Example # note\n"
	if got := parseHosts(data, "blocked.example"); len(got) != 1 || got[0] != "0.0.0.0" {
		t.Errorf("got %v", got)
	}
}

func TestCleanStripsTerminalEscapes(t *testing.T) {
	if got := clean("\x1b[31mred\x1b[0m\n\u202etitle", 40); got != "[31mred[0m title" {
		t.Errorf("got %q", got)
	}
}
