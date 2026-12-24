package diagnose

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// controls are dependable sites run by unrelated organizations.
var controls = []string{"example.com", "www.wikipedia.org", "www.iana.org"}

const (
	portalURL = "http://connectivitycheck.gstatic.com/generate_204"
	maxSkew   = 12 * time.Hour
)

// CheckBaseline tests this computer before any website is judged.
func CheckBaseline(ctx context.Context, n *Network) Baseline {
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	var (
		mu                             sync.Mutex
		wg                             sync.WaitGroup
		names, connected, trusted, bad int
		inspector                      string
		outside                        bool
	)
	for _, host := range controls {
		wg.Go(func() {
			lookup, stop := context.WithTimeout(ctx, dnsTimeout)
			defer stop()
			addrs, err := n.LookupSystem(lookup, host)
			found := err == nil && len(addrs) > 0 && !all(addrs, nowhere)
			if !found && n.LookupPublic != nil {
				answer, err := n.LookupPublic(ctx, host)
				if err == nil {
					addrs = answer.Addrs
				}
			}
			fail, cert := unreachable, (*certificate)(nil)
			for i, a := range addrs {
				if i == 2 || nowhere(a) {
					break
				}
				if _, cert, fail = n.handshake(ctx, net.JoinHostPort(a.String(), "443"), host, true); fail == ok || cert != nil {
					break
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if found {
				names++
			}
			if cert != nil {
				connected++
				if fail == ok {
					trusted++
				} else {
					bad++
				}
				if v := inspectorIn(cert.issuer); v != "" {
					inspector = v
				}
			}
		})
	}
	if n.LookupPublic != nil {
		wg.Go(func() {
			_, err := n.LookupPublic(ctx, controls[0])
			mu.Lock()
			outside = err == nil
			mu.Unlock()
		})
	}
	var captive bool
	var skew time.Duration
	wg.Go(func() {
		c, s := portal(ctx, n)
		mu.Lock()
		captive, skew = c, s
		mu.Unlock()
	})
	wg.Wait()

	b := Baseline{
		Online:     connected > 0 || outside,
		DNSWorks:   names > 0,
		TrustWorks: trusted > 0 || bad == 0,
		ClockOK:    skew.Abs() < maxSkew,
		Captive:    captive && trusted == 0,
		Inspector:  inspector,
	}
	add := func(name string, good bool, yes, no string) {
		c := BaselineCheck{name, Pass, yes}
		if !good {
			c.Status, c.Detail = Fail, no
		}
		b.Checks = append(b.Checks, c)
	}
	switch {
	case b.Captive:
		add("Internet", false, "", "This Wi-Fi wants you to sign in first")
	default:
		add("Internet", b.Online, "Known-good sites answer", "Known-good sites do not answer")
	}
	add("DNS", b.DNSWorks, "Your resolver finds known-good sites", "Your resolver cannot find known-good sites")
	switch {
	case b.TrustWorks && connected == 0:
		b.Checks = append(b.Checks, BaselineCheck{"Certificates", Skip, "Could not be tested"})
	case b.TrustWorks && inspector != "":
		b.Checks = append(b.Checks, BaselineCheck{"Certificates", Warn, inspector + " is inspecting your encrypted traffic"})
	default:
		add("Certificates", b.TrustWorks, "Secure sites verify", "Known-good certificates do not verify")
	}
	add("Clock", b.ClockOK, "Date and time are right", "Date or time is wrong")
	switch {
	case n.LookupPublic == nil:
		b.Checks = append(b.Checks, BaselineCheck{"Outside route", Skip, "Turned off"})
	case outside:
		b.Checks = append(b.Checks, BaselineCheck{"Outside route", Pass, "Public DNS is available for comparison"})
	default:
		b.Checks = append(b.Checks, BaselineCheck{"Outside route", Warn, "Public DNS is blocked, so some verdicts are less certain"})
	}
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		if os.Getenv(name) != "" {
			b.Checks = append(b.Checks, BaselineCheck{"Proxy", Warn, "A proxy is set. SilentDrop tests the direct path instead"})
			break
		}
	}
	return b
}

// portal looks for a Wi-Fi sign-in page and reads the time from the reply.
func portal(ctx context.Context, n *Network) (captive bool, skew time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, tcpTimeout)
	defer cancel()
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil, DialContext: n.Dial, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, portalURL, nil)
	if err != nil {
		return false, 0
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, 0
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if date, err := http.ParseTime(resp.Header.Get("Date")); err == nil {
		skew = time.Since(date)
	}
	if resp.StatusCode == http.StatusNoContent {
		return false, skew
	}
	redirect := resp.StatusCode >= 300 && resp.StatusCode < 400
	return redirect || (resp.StatusCode == http.StatusOK && len(strings.TrimSpace(string(body))) > 0) ||
		resp.StatusCode == http.StatusNetworkAuthenticationRequired, skew
}
