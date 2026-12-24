package diagnose

import (
	"net"
	"runtime"
)

// Lesson explains a layer the way an engineer would teach it.
type Lesson struct {
	Layer    string
	Text     string
	Commands []string
}

// Learn returns the lesson for a layer, with commands that reproduce the check.
func Learn(id StepID, r Result) Lesson { return learn(id, r, runtime.GOOS) }

func learn(id StepID, r Result, goos string) Lesson {
	addr := r.Address
	if addr == "" {
		addr = r.Host
	}
	windows := goos == "windows"
	pick := func(unix, win []string) []string {
		if windows {
			return win
		}
		return unix
	}
	switch id {
	case StepDNS:
		return Lesson{"Layer 7 · DNS over UDP/TCP 53",
			"DNS turns a name into an IP address. Ask your own resolver, then a public one. If only yours fails, the problem is DNS and not the site.",
			pick([]string{"dig +short " + r.Host, "dig +short @1.1.1.1 " + r.Host},
				[]string{"nslookup " + r.Host, "nslookup " + r.Host + " 1.1.1.1"})}
	case StepTCP:
		trace := "traceroute -n " + addr
		if windows {
			trace = "tracert -d " + addr
		}
		return Lesson{"Layer 4 · TCP three-way handshake",
			"SYN, SYN-ACK, ACK. A RST back means refused. Silence means something dropped the packet, which is how many firewall deny rules behave.",
			pick([]string{"nc -vz -w 4 " + addr + " " + r.Port, trace},
				[]string{"Test-NetConnection " + addr + " -Port " + r.Port, trace})}
	case StepTLS:
		return Lesson{"Layers 5-6 · TLS handshake",
			"The client names the site in clear text (SNI) and the server proves who it is with a certificate. Firewalls can filter on that name, or swap the certificate to inspect traffic.",
			[]string{"openssl s_client -connect " + net.JoinHostPort(addr, r.Port) + " -servername " + r.Host}}
	case StepHTTP:
		curl := "curl"
		if windows {
			curl = "curl.exe"
		}
		address := "https://" + hostInURL(r.Host) + "/"
		if r.Port != "443" {
			address = "https://" + net.JoinHostPort(r.Host, r.Port) + "/"
		}
		return Lesson{"Layer 7 · HTTP",
			"The status code says who is talking. 2xx and 3xx are success, 4xx means the site refused this request, and 5xx means the site itself broke.",
			[]string{curl + " -sIL " + address}}
	}
	return Lesson{}
}
