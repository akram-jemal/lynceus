package diagnose

import (
	"errors"
	"fmt"
	"net/http"
)

const secondNetwork = "Run the same check on another network, such as a phone hotspot, and use lynceus compare. If it opens there, this network is blocking it."

// blocked is the verdict for a filter that explained itself.
func (f *findings) blocked(code Code, how string, at StepID) Verdict {
	host := f.target.Host
	v := Verdict{Code: code, Title: "Blocked by your network", Why: how,
		Next: "Ask whoever runs this network to allow " + host + ".", Confidence: Proven, BrokenAt: at}
	if code == BlockedDNS {
		v.Title += "'s DNS"
	}
	if f.by.name == "" {
		return v
	}
	v.Title = "Blocked by " + f.by.name
	switch f.by.kind {
	case provider:
		v.Why += " The page belongs to " + f.by.name + ", an internet provider. The site itself is not the cause."
		v.Next = "Only the internet provider can lift this. Its support team can tell you why " + host + " is blocked."
	case device:
		v.Why += " It comes from " + f.by.name + ", a security app that usually runs on your own computer."
		v.Next = "Check the web protection settings of " + f.by.name + "."
	default:
		v.Why += " It comes from " + f.by.name + ", a web filter that the network's owner controls."
	}
	return v
}

// decide turns findings into one verdict. Checks run from the most local
// cause outward, so the network is never blamed for this computer's problems.
func decide(f *findings, base Baseline) Verdict {
	host := f.target.Host
	failed := (f.dns != ok && !f.outside) || f.tcp != ok || f.tls != ok || f.http != ok

	if failed && base.Captive {
		return Verdict{Offline, "Sign in to this Wi-Fi first",
			"The network is redirecting web traffic to its own sign-in page, so nothing else can load yet.",
			"Open any website in your browser, complete the sign-in page, then run this again.", Proven, f.brokenAt()}
	}
	if failed && !base.Online {
		return Verdict{Offline, "You are offline",
			"Known-good sites failed as well, so this is not about " + host + ".",
			"Check your Wi-Fi or cable, then run this again.", Proven, f.brokenAt()}
	}
	if len(f.hosts) > 0 && f.dns != ok {
		return Verdict{YourComputer, "Blocked by this computer",
			"The hosts file on this computer overrides the address of " + host + ". The network is not involved.",
			"Remove the line for " + host + " from the hosts file.", Proven, StepDNS}
	}
	if f.dns != ok {
		return decideDNS(f, base)
	}
	if f.filtered {
		return f.blocked(BlockedPage, "A block page came back instead of "+host+".", f.brokenAt())
	}
	if f.tcp != ok {
		return decideTCP(f)
	}
	if f.tls != ok {
		return decideTLS(f, base)
	}
	if f.http != ok {
		return Verdict{NoAnswer, "Connected, but no page came back",
			"The secure connection worked, then the page request went unanswered. The site may be struggling, or something is cutting the connection.",
			"Try again in a minute. " + secondNetwork, Unsure, StepHTTP}
	}
	return decidePage(f)
}

func (f *findings) brokenAt() StepID {
	switch {
	case f.dns != ok:
		return StepDNS
	case f.tcp != ok:
		return StepTCP
	case f.tls != ok:
		return StepTLS
	case f.http != ok || f.filtered:
		return StepHTTP
	}
	return ""
}

func decideDNS(f *findings, base Baseline) Verdict {
	host := f.target.Host
	if f.dns == missing && errors.Is(f.publicErr, errNoSuchName) {
		return Verdict{NotFound, "This site does not exist",
			"Your DNS and public DNS agree that there is no site called " + host + ".",
			"Check the spelling.", Proven, StepDNS}
	}
	if !base.DNSWorks && (f.dns == timedOut || f.dns == other || f.dns == missing) {
		return Verdict{DNSTrouble, "Your DNS is not working",
			"It could not find known-good sites either, so this is a general DNS fault and not a block on " + host + ".",
			"Restart your router, or set your DNS server to 1.1.1.1 or 8.8.8.8.", Proven, StepDNS}
	}
	reachedOutside := f.outside && f.tcp == ok && f.tls == ok
	if f.filtered {
		return f.blocked(BlockedDNS, "Your DNS sends "+host+" to a block page.", StepDNS)
	}
	switch f.dns {
	case missing, sinkhole:
		what := "says that " + host + " does not exist"
		if f.dns == sinkhole {
			what = "sends " + host + " to a dead-end address"
		}
		if reachedOutside {
			return Verdict{BlockedDNS, "Blocked by your network's DNS",
				"Your DNS " + what + ", but public DNS finds it and the real site answers. The site is fine.",
				"Ask whoever runs this network to allow " + host + ". On your own network, check the DNS filter on your router or computer.",
				Proven, StepDNS}
		}
		if f.hasPublic() {
			return Verdict{BlockedDNS, "Blocked by your network's DNS",
				"Your DNS " + what + ", while public DNS finds it. The real address could not be reached from here either.",
				"Ask whoever runs this network to allow " + host + ".", Likely, StepDNS}
		}
		if f.dns == sinkhole {
			return Verdict{BlockedDNS, "Probably blocked by DNS",
				"Your DNS " + what + ". Public DNS could not be reached to compare.",
				secondNetwork, Likely, StepDNS}
		}
		return Verdict{Unclear, "The name was not found",
			"Your DNS " + what + ". Public DNS could not be reached to compare, so this may be a typo or a block.",
			"Check the spelling. " + secondNetwork, Unsure, StepDNS}
	case wrongAnswer:
		return Verdict{BlockedDNS, "Your DNS points to the wrong place",
			"The address from your DNS does not lead to " + host + ", but the address from public DNS does. The site is fine.",
			"Ask whoever runs this network about " + host + ", or compare with a different DNS server.", Likely, StepDNS}
	}
	if f.outside && f.neutral && (f.tls == reset || f.tls == timedOut) {
		return Verdict{BlockedTLS, "Blocked by name",
			"Your DNS gives no answer for " + host + ". By the outside route the server answers, but the connection is cut as soon as the site is named. Two failures that both depend on the name point to a filter.",
			secondNetwork, Likely, StepDNS}
	}
	why := "Your DNS works for other sites but failed to look up " + host + "."
	if reachedOutside {
		why += " Public DNS finds it and the real site answers."
	}
	return Verdict{DNSTrouble, "Your DNS failed for this site", why,
		"Try again in a minute. If it keeps failing, your DNS server is faulty or is refusing this name.", Likely, StepDNS}
}

func decideTCP(f *findings) Verdict {
	host := f.target.Host
	if f.port80 {
		return Verdict{BlockedPort, "Port " + f.target.Port + " looks blocked",
			"The server for " + host + " answers on port 80 but not on port " + f.target.Port + ", which points to a firewall in between.",
			secondNetwork, Likely, StepTCP}
	}
	why := "The address was found, but every connection attempt was silently dropped. A firewall does this, and so does a server that is down."
	if f.tcp == refused {
		why = "The address was found, but the connection was actively refused. A firewall can do this, and so does a server that is not running."
	} else if f.tcp != timedOut {
		why = "The address was found, but there is no working route to it from here."
	}
	return Verdict{NoAnswer, "Blocked or down", why + " One network alone cannot tell them apart.",
		secondNetwork, Unsure, StepTCP}
}

func decideTLS(f *findings, base Baseline) Verdict {
	host := f.target.Host
	switch f.tls {
	case untrusted, mismatch, expired:
		if !base.ClockOK {
			return Verdict{YourComputer, "This computer's clock is wrong",
				"Secure sites fail when the date or time is wrong, because certificates look expired or not yet valid.",
				"Set the date and time automatically, then run this again.", Proven, StepTLS}
		}
		if f.by.name != "" {
			return Verdict{Intercepted, "Intercepted by " + f.by.name,
				"Something answered in place of " + host + " with its own certificate, which names " + f.by.name + ".",
				"Do not enter passwords. Ask whoever runs this network about it.", Proven, StepTLS}
		}
		if !base.TrustWorks {
			return Verdict{YourComputer, "This computer cannot verify secure sites",
				"Known-good sites fail the same certificate check, so " + host + " is not the cause. Certificates are missing here, or everything is being intercepted.",
				"Update your system. On a work or school network, ask IT which certificate to install.", Likely, StepTLS}
		}
		if f.tls == expired {
			return Verdict{SiteCert, "The site's certificate has expired",
				"The connection works, but " + host + " presents a certificate outside its valid dates.",
				"Only the site's owner can fix this. Do not enter passwords until they do.", Likely, StepTLS}
		}
		return Verdict{SiteCert, "The site cannot prove its identity",
			"The certificate was issued by " + f.issuer + " and does not check out for " + host + ". The site may be set up wrongly, or something is intercepting it.",
			"Do not enter passwords. " + secondNetwork, Unsure, StepTLS}
	case reset, timedOut:
		if f.neutral {
			return Verdict{BlockedTLS, "Blocked by name",
				"The server answers, but the connection is cut as soon as " + host + " is named in the handshake. Firewalls that filter by site name (SNI) do exactly this.",
				secondNetwork, Likely, StepTLS}
		}
		return Verdict{NoAnswer, "Cut off during the secure handshake",
			"The connection opened, then closed before any encryption was agreed. This can be a firewall or a fault at the site.",
			secondNetwork, Unsure, StepTLS}
	}
	return Verdict{SiteError, "The secure handshake failed",
		"The server answered but could not agree on a secure connection. Its security settings are probably outdated or broken.",
		"Only the site's owner can fix this.", Likely, StepTLS}
}

func decidePage(f *findings) Verdict {
	host, p := f.target.Host, f.page
	note := ""
	if f.by.name != "" {
		note = " " + f.by.name + " is opening and inspecting the encrypted traffic on the way."
	} else if f.local {
		note = " Its certificate comes from this computer's own trust list and not from a public authority, so the traffic may be inspected on the way."
	}
	switch {
	case p.status == http.StatusUnavailableForLegalReasons:
		return Verdict{SiteRefused, "Withheld for legal reasons",
			"The site answered with HTTP 451, which means it is not offered where you are." + note, "", Likely, ""}
	case p.challenge():
		return Verdict{SiteRefused, "Reachable, human check required",
			"The site is up and your network lets you through. It asks automated tools to prove they are human." + note,
			"Open it in your browser.", Likely, ""}
	case p.status >= 500:
		return Verdict{SiteError, "The site is having problems",
			fmt.Sprintf("Your connection is fine. %s returned its own error (HTTP %d).%s", host, p.status, note),
			"Wait and try again.", Likely, StepHTTP}
	case p.status == 403 || p.status == 406 || p.status == 429:
		return Verdict{SiteRefused, "Reachable, refuses automated checks",
			fmt.Sprintf("The site is up and your network lets you through. It turned this automated request away (HTTP %d).%s", p.status, note),
			"Open it in your browser.", Likely, ""}
	case p.status == 401 || p.login():
		return Verdict{LoginRequired, "Reachable, sign-in required",
			"Every layer works. The site shows its sign-in page." + note, "", Proven, ""}
	}
	return Verdict{Reachable, "Reachable", "Every layer works, from the address lookup to the page itself." + note, "", Proven, ""}
}
