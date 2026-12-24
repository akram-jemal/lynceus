package diagnose

import (
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// inspectors maps text found in certificates and block pages to products.
var inspectors = []struct{ needle, name string }{
	{"fortinet", "Fortinet FortiGate"},
	{"fortigate", "Fortinet FortiGate"},
	{"fortiguard", "Fortinet FortiGuard"},
	{"zscaler", "Zscaler"},
	{"palo alto networks", "Palo Alto Networks"},
	{"cisco umbrella", "Cisco Umbrella"},
	{"opendns", "Cisco Umbrella"},
	{"netskope", "Netskope"},
	{"sophos", "Sophos"},
	{"sonicwall", "SonicWall"},
	{"watchguard", "WatchGuard"},
	{"blue coat", "Symantec Blue Coat"},
	{"bluecoat", "Symantec Blue Coat"},
	{"forcepoint", "Forcepoint"},
	{"websense", "Forcepoint"},
	{"barracuda", "Barracuda"},
	{"lightspeed systems", "Lightspeed Systems"},
	{"securly", "Securly"},
	{"goguardian", "GoGuardian"},
	{"smoothwall", "Smoothwall"},
	{"contentkeeper", "ContentKeeper"},
	{"iboss", "iboss"},
	{"untangle", "Untangle"},
	{"squid", "Squid proxy"},
	{"mitmproxy", "mitmproxy"},
	{"kaspersky", "Kaspersky"},
	{"eset ssl filter", "ESET"},
	{"avast", "Avast"},
	{"bitdefender", "Bitdefender"},
	{"adguard", "AdGuard"},
	{"pi-hole", "Pi-hole"},
}

func inspectorIn(text string) string {
	text = strings.ToLower(text)
	for _, i := range inspectors {
		if strings.Contains(text, i.needle) {
			return i.name
		}
	}
	return ""
}

var (
	blockTitles = []string{
		"web page blocked", "website blocked", "site blocked", "page blocked", "access blocked",
		"web filter violation", "web filter block", "blocked by policy", "content blocked",
		"site is blocked", "access to this site is blocked", "blocked site", "url blocked",
	}
	blockPhrases = []string{
		"blocked by your organization", "blocked by your network administrator",
		"blocked by your administrator", "blocked by your network", "blocked by your company",
		"blocked by your school", "blocked in accordance with", "blocked due to content filtering",
		"has been blocked by the network", "category is blocked", "violates the internet usage policy",
		"violation of your internet usage policy", "this site is blocked", "this website is blocked",
		"this website has been blocked", "access to this website has been blocked",
		"access to this web page is denied", "prohibited by the internet access management",
	}
	challenges = []string{
		"just a moment", "checking your browser", "verify you are human", "verify that you are human",
		"are you a robot", "attention required", "security check", "captcha", "please wait...",
	}
	logins = []string{"log in", "login", "sign in", "sign-in", "signin", "link a device"}

	titleTag  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	headTag   = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
	invisible = regexp.MustCompile(`(?is)<(script|style|noscript|template)\b.*?</(script|style|noscript|template)>`)
	anyTag    = regexp.MustCompile(`(?s)<[^>]*>`)
	password  = regexp.MustCompile(`(?i)<input[^>]+type\s*=\s*["']?password`)
	spaces    = regexp.MustCompile(`\s+`)
)

type page struct {
	status   int
	header   http.Header
	url      *url.URL
	title    string
	heading  string
	text     string
	password bool
}

func readPage(status int, header http.Header, u *url.URL, body []byte) page {
	p := page{status: status, header: header, url: u}
	html := string(body)
	p.password = password.MatchString(html)
	if m := titleTag.FindStringSubmatch(html); m != nil {
		p.title = clean(anyTag.ReplaceAllString(m[1], " "), 90)
	}
	html = invisible.ReplaceAllString(html, " ")
	if m := headTag.FindStringSubmatch(html); m != nil {
		p.heading = clean(anyTag.ReplaceAllString(m[1], " "), 90)
	}
	p.text = strings.ToLower(spaces.ReplaceAllString(anyTag.ReplaceAllString(html, " "), " "))
	return p
}

// blockPage reports whether a page is a network filter's notice, and names the
// product if it identifies itself. An article that merely mentions blocking
// must not match, so a title or a vendor has to support the wording.
func (p page) blockPage() (vendor string, blocked bool) {
	if strings.HasPrefix(strings.ToUpper(p.header.Get("X-Squid-Error")), "ERR_ACCESS_DENIED") {
		return "Squid proxy", true
	}
	title := strings.ToLower(p.title + " " + p.heading)
	vendor = inspectorIn(p.text + " " + title)
	titled, worded := containsAny(title, blockTitles), containsAny(p.text, blockPhrases)
	if (titled && (worded || vendor != "")) || (worded && vendor != "" && len(p.text) < 6000) {
		return vendor, true
	}
	return "", false
}

func (p page) challenge() bool {
	return strings.EqualFold(p.header.Get("Cf-Mitigated"), "challenge") ||
		containsAny(strings.ToLower(p.title), challenges) ||
		(len(p.text) < 400 && containsAny(p.text, challenges))
}

func (p page) login() bool {
	path := ""
	if p.url != nil {
		path = strings.ToLower(p.url.Path)
	}
	return p.password || containsAny(strings.ToLower(p.title), logins) ||
		strings.Contains(path, "login") || strings.Contains(path, "signin")
}

func containsAny(text string, options []string) bool {
	for _, o := range options {
		if strings.Contains(text, o) {
			return true
		}
	}
	return false
}

// clean makes text from the network safe to print in a terminal.
func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(spaces.ReplaceAllString(s, " "))
	if r := []rune(s); len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return s
}

var (
	carrierNAT = netip.MustParsePrefix("100.64.0.0/10")
	benchmark  = netip.MustParsePrefix("198.18.0.0/15")
)

// nowhere reports an address that can never be a public website.
func nowhere(a netip.Addr) bool { return a.IsUnspecified() || a.IsLoopback() }

func internal(a netip.Addr) bool {
	return nowhere(a) || a.IsPrivate() || a.IsLinkLocalUnicast() || carrierNAT.Contains(a)
}

// tunnelled reports placeholder addresses that VPN and proxy apps hand out.
func tunnelled(a netip.Addr) bool { return benchmark.Contains(a) }

func all(addrs []netip.Addr, f func(netip.Addr) bool) bool {
	for _, a := range addrs {
		if !f(a) {
			return false
		}
	}
	return len(addrs) > 0
}
