package diagnose

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Engine diagnoses websites on one network.
type Engine struct {
	Net  *Network
	Base Baseline
}

// failure is the kind of problem seen at a layer.
type failure string

const (
	ok          failure = ""
	missing     failure = "missing"
	timedOut    failure = "timeout"
	refused     failure = "refused"
	reset       failure = "reset"
	unreachable failure = "unreachable"
	sinkhole    failure = "sinkhole"
	wrongAnswer failure = "wrong answer"
	untrusted   failure = "untrusted"
	expired     failure = "expired"
	mismatch    failure = "mismatch"
	other       failure = "other"
)

// findings are the facts that the verdict is drawn from.
type findings struct {
	target    Target
	dns       failure
	system    []netip.Addr
	public    PublicAnswer
	publicErr error // nil when a public resolver found the name
	hosts     []string

	tcp      failure
	outside  bool // the path continued through a public DNS address
	port80   bool // port 80 answered after the main port did not
	tls      failure
	neutral  bool // the same server answered when asked for a different name
	issuer   string
	by       filter // seen in a certificate, block page or DNS answer
	filtered bool   // a block page was served
	local    bool   // the certificate is trusted here but not by a public authority
	http     failure
	page     page
}

func (f *findings) hasPublic() bool { return f.publicErr == nil && len(f.public.Addrs) > 0 }

// Diagnose checks every layer in order and reports each change to emit, which
// may be nil. It never returns an error: a failure is the diagnosis.
func (e *Engine) Diagnose(ctx context.Context, t Target, emit func(Step)) Result {
	w := &walk{Engine: e, ctx: ctx, emit: emit, steps: map[StepID]Step{}}
	w.f.target = t
	started := time.Now()
	for _, id := range StepOrder {
		w.steps[id] = Step{ID: id, Status: Pending}
	}
	w.run()

	result := Result{
		Name: t.Name, Host: t.Host, Port: t.Port, Address: w.addr,
		Started: started, MS: time.Since(started).Milliseconds(),
		Verdict: decide(&w.f, e.Base),
	}
	if result.Verdict.Code.Group() == GroupBlocked {
		result.By = w.f.by.name
	}
	for _, id := range StepOrder {
		s := w.steps[id]
		if s.Status == Pending || s.Status == Running {
			s.Status, s.Summary = Skip, "Not reached"
			w.set(s)
		}
		result.Steps = append(result.Steps, s)
	}
	return result
}

type walk struct {
	*Engine
	ctx   context.Context
	emit  func(Step)
	steps map[StepID]Step
	f     findings
	addr  string
}

func (w *walk) set(s Step) {
	w.steps[s.ID] = s
	if w.emit != nil {
		w.emit(s)
	}
}

// step runs one layer and records how long it took.
func (w *walk) step(id StepID, run func(s *Step)) bool {
	if w.ctx.Err() != nil {
		return false
	}
	s := Step{ID: id, Status: Running}
	w.set(s)
	start := time.Now()
	run(&s)
	s.MS = time.Since(start).Milliseconds()
	w.set(s)
	return s.Status != Fail
}

func (w *walk) run() {
	w.step(StepDNS, w.checkDNS)
	if len(w.candidates()) == 0 {
		return
	}
	if w.step(StepTCP, w.checkTCP) && w.step(StepTLS, w.checkTLS) {
		w.step(StepHTTP, w.checkHTTP)
	}
}

// candidates are the addresses to try first.
func (w *walk) candidates() []netip.Addr {
	if len(w.f.system) > 0 {
		return w.f.system
	}
	if w.f.hasPublic() {
		return w.f.public.Addrs
	}
	return nil
}

// alternatives are public addresses that the network's own DNS did not offer.
func (w *walk) alternatives() []netip.Addr {
	if !w.f.hasPublic() || w.f.outside {
		return nil
	}
	var addrs []netip.Addr
	for _, a := range w.f.public.Addrs {
		if !slices.Contains(w.f.system, a) {
			addrs = append(addrs, a)
		}
	}
	return addrs
}

func (w *walk) checkDNS(s *Step) {
	f := &w.f
	if ip, err := netip.ParseAddr(f.target.Host); err == nil {
		f.system, f.publicErr = []netip.Addr{ip}, errNoAnswer
		s.Status, s.Summary = Skip, "Not needed for an IP address"
		return
	}
	type reply struct {
		answer PublicAnswer
		err    error
	}
	public := make(chan reply, 1)
	if w.Net.LookupPublic != nil {
		go func() {
			a, err := w.Net.LookupPublic(w.ctx, f.target.Host)
			public <- reply{a, err}
		}()
	} else {
		public <- reply{err: errNoAnswer}
	}

	ctx, cancel := context.WithTimeout(w.ctx, dnsTimeout)
	defer cancel()
	addrs, err := w.Net.LookupSystem(ctx, f.target.Host)
	ipv4First(addrs)
	f.system = addrs
	f.dns = dnsFailure(err, addrs)
	if w.Net.HostsFile != nil {
		f.hosts = w.Net.HostsFile(f.target.Host)
	}

	// A healthy answer needs only a short wait for the comparison.
	patience := dnsTimeout
	if f.dns == ok && !all(addrs, internal) {
		patience = 1500 * time.Millisecond
	}
	select {
	case r := <-public:
		f.public, f.publicErr = r.answer, r.err
	case <-time.After(patience):
		f.publicErr = errNoAnswer
	case <-w.ctx.Done():
		f.publicErr = errNoAnswer
	}
	// A private address for a public site means that DNS was changed on purpose.
	if f.dns == ok && f.hasPublic() && !all(f.public.Addrs, internal) && all(addrs, internal) {
		f.dns = sinkhole
	} else if f.dns == ok && all(addrs, nowhere) {
		f.dns = sinkhole
	}
	if by := filterAt(first(addrs)); by.name != "" {
		f.dns, f.by, f.filtered = sinkhole, by, true
	}

	if len(addrs) > 0 {
		s.Evidence = append(s.Evidence, "Your DNS: "+list(addrs))
	} else {
		s.Evidence = append(s.Evidence, "Your DNS "+dnsWords(f.dns))
	}
	switch {
	case f.hasPublic():
		s.Evidence = append(s.Evidence, "Public DNS ("+f.public.Resolver+"): "+list(f.public.Addrs))
	case errors.Is(f.publicErr, errNoSuchName):
		s.Evidence = append(s.Evidence, "Public DNS: no such name")
	case w.Net.LookupPublic == nil:
		s.Evidence = append(s.Evidence, "Public DNS: not asked")
	default:
		s.Evidence = append(s.Evidence, "Public DNS: could not be compared")
	}
	if f.filtered {
		s.Evidence = append(s.Evidence, addrs[0].String()+" is the block page of "+f.by.name)
	}
	if len(f.hosts) > 0 {
		s.Evidence = append(s.Evidence, "Hosts file on this computer: "+strings.Join(f.hosts, ", "))
	}

	switch {
	case f.dns == sinkhole:
		s.Status, s.Summary = Fail, "Your DNS gave a dead-end address"
	case f.dns != ok:
		s.Status, s.Summary = Fail, "Your DNS "+dnsWords(f.dns)
	case all(addrs, tunnelled):
		s.Status, s.Summary = Pass, "Handled by a VPN or proxy app"
	default:
		s.Status, s.Summary = Pass, "Found at "+addrs[0].String()
	}
}

func first(addrs []netip.Addr) netip.Addr {
	if len(addrs) == 0 {
		return netip.Addr{}
	}
	return addrs[0]
}

func dnsFailure(err error, addrs []netip.Addr) failure {
	if err == nil && len(addrs) > 0 {
		return ok
	}
	var dnsErr *net.DNSError
	switch {
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound, err == nil:
		return missing
	case errors.As(err, &dnsErr) && dnsErr.IsTimeout, errors.Is(err, context.DeadlineExceeded):
		return timedOut
	}
	return other
}

func dnsWords(f failure) string {
	switch f {
	case missing:
		return "says this site does not exist"
	case timedOut:
		return "did not reply"
	}
	return "returned an error"
}

func list(addrs []netip.Addr) string {
	var parts []string
	for i, a := range addrs {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("+%d more", len(addrs)-3))
			break
		}
		parts = append(parts, a.String())
	}
	return strings.Join(parts, ", ")
}

func (w *walk) checkTCP(s *Step) {
	f := &w.f
	f.outside = len(f.system) == 0
	addrs := w.candidates()
	addr, fail := w.connect(addrs)
	f.tcp = fail
	s.Evidence = append(s.Evidence, fmt.Sprintf("Port %s at %s: %s", f.target.Port, list(addrs), tcpWords(fail)))
	if fail != ok {
		if other := w.alternatives(); len(other) > 0 {
			next, nextFail := w.connect(other)
			s.Evidence = append(s.Evidence,
				fmt.Sprintf("Outside route, port %s at %s: %s", f.target.Port, list(other), tcpWords(nextFail)))
			if nextFail == ok {
				w.sideDoor(addrs[0], s)
				f.outside, f.tcp, addr = true, ok, next
				w.blameDNS()
			}
		}
	}
	if f.tcp != ok {
		w.sideDoor(addrs[0], s)
		s.Status, s.Summary = Fail, map[failure]string{
			timedOut:    "No answer, the connection was silently dropped",
			refused:     "The connection was refused",
			unreachable: "There is no route to the site",
		}[f.tcp]
		if s.Summary == "" {
			s.Summary = "The connection failed"
		}
		return
	}
	w.addr = addr.String()
	s.Status, s.Outside = Pass, f.outside
	s.Summary = "Connected to port " + f.target.Port
}

// blameDNS marks the DNS layer as broken after its address turned out to be
// bad while the public one worked.
func (w *walk) blameDNS() {
	if w.f.dns == ok {
		w.f.dns = wrongAnswer
	}
	d := w.steps[StepDNS]
	d.Status = Fail
	if w.f.dns == wrongAnswer {
		d.Summary = "Your DNS gave an address that does not work"
	}
	w.set(d)
}

// connect tries up to four addresses at once and returns the first to answer.
func (w *walk) connect(addrs []netip.Addr) (netip.Addr, failure) {
	addrs = slices.Clone(addrs)
	ipv4First(addrs)
	if len(addrs) > 4 {
		addrs = addrs[:4]
	}
	ctx, cancel := context.WithTimeout(w.ctx, tcpTimeout)
	defer cancel()
	type attempt struct {
		addr netip.Addr
		fail failure
	}
	attempts := make(chan attempt, len(addrs))
	for _, a := range addrs {
		go func() {
			conn, err := w.Net.Dial(ctx, "tcp", net.JoinHostPort(a.String(), w.f.target.Port))
			if err == nil {
				conn.Close()
			}
			attempts <- attempt{a, connFailure(err)}
		}()
	}
	worst := unreachable
	for range addrs {
		a := <-attempts
		if a.fail == ok {
			return a.addr, ok
		}
		if a.fail != unreachable && worst != refused {
			worst = a.fail
		}
	}
	return netip.Addr{}, worst
}

// ipv4First sorts IPv4 ahead, since many healthy networks have no IPv6 route.
func ipv4First(addrs []netip.Addr) {
	slices.SortStableFunc(addrs, func(a, b netip.Addr) int {
		switch {
		case a.Is4() == b.Is4():
			return 0
		case a.Is4():
			return -1
		}
		return 1
	})
}

func connFailure(err error) failure {
	var netErr net.Error
	text := ""
	if err != nil {
		text = err.Error()
	}
	switch {
	case err == nil:
		return ok
	case errors.Is(err, syscall.ECONNREFUSED), strings.Contains(text, "refused"):
		return refused
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF),
		strings.Contains(text, "reset by peer"), strings.Contains(text, "forcibly closed"),
		errors.Is(err, syscall.EPIPE):
		return reset
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return timedOut
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH),
		errors.Is(err, syscall.EADDRNOTAVAIL), strings.Contains(text, "unreachable"):
		return unreachable
	}
	return other
}

func tcpWords(f failure) string {
	switch f {
	case ok:
		return "connected"
	case timedOut:
		return "no answer"
	case refused:
		return "refused"
	case unreachable:
		return "no route"
	}
	return "failed"
}

// sideDoor asks the plain HTTP port for its front page after the secure one
// fails. Filters often explain themselves there, and an open port 80 beside a
// dead port 443 is strong evidence of a firewall.
func (w *walk) sideDoor(addr netip.Addr, s *Step) {
	if w.f.target.Port != "443" || w.f.filtered || nowhere(addr) {
		return
	}
	p, err := w.fetch("http://"+hostInURL(w.f.target.Host)+"/", addr, "80", false, false)
	if err != nil {
		s.Evidence = append(s.Evidence, "Port 80 at the same address: "+tcpWords(connFailure(err)))
		return
	}
	w.f.port80 = true
	s.Evidence = append(s.Evidence, fmt.Sprintf("Port 80 at the same address: answered with HTTP %d", p.status))
	w.noteBlockPage(p, s)
}

func (w *walk) noteBlockPage(p page, s *Step) {
	by, blocked := p.blockPage()
	// Sending a public site's visitors to a private address is a block notice.
	if loc, err := url.Parse(p.header.Get("Location")); err == nil && !blocked {
		if ip, err := netip.ParseAddr(loc.Hostname()); err == nil && internal(ip) && !all(w.f.public.Addrs, internal) {
			blocked = true
		}
	}
	if !blocked {
		if to := p.framed(); to != "" {
			s.Evidence = append(s.Evidence, "That page is empty except for a frame from "+to)
		}
		return
	}
	w.f.filtered = true
	line := "The network served a block page"
	if by.name != "" {
		w.f.by = by
		line += " from " + by.name
	}
	if p.title != "" {
		line += ": “" + p.title + "”"
	}
	s.Evidence = append(s.Evidence, line)
}

func hostInURL(host string) string {
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

func (w *walk) checkTLS(s *Step) {
	f := &w.f
	addr := netip.MustParseAddr(w.addr)
	version, leaf, fail := w.handshake(addr, f.target.Host, true)
	if fail == reset || fail == timedOut {
		// One dropped connection proves nothing. A filter does it every time.
		version, leaf, fail = w.handshake(addr, f.target.Host, true)
	}
	f.tls = fail
	if leaf != nil {
		f.issuer = leaf.issuer
		s.Evidence = append(s.Evidence, "Certificate for "+leaf.subject+", issued by "+leaf.issuer)
		if by := maker(leaf.issuer); by.name != "" {
			f.by = by
		}
	}
	if fail != ok {
		s.Evidence = append(s.Evidence, "Handshake with "+addr.String()+": "+tlsWords(fail))
		if leaf != nil {
			// The certificate is already distrusted, so only the bare front page
			// is requested, to see whether a filter explains itself.
			if p, err := w.fetch("https://"+hostInURL(f.target.Host)+"/", addr, f.target.Port, true, false); err == nil {
				w.noteBlockPage(p, s)
			}
		} else {
			_, _, neutral := w.handshake(addr, "example.com", false)
			f.neutral = neutral != reset && neutral != timedOut
			answer := "also fails"
			if f.neutral {
				answer = "answers"
			}
			s.Evidence = append(s.Evidence, "Same server, asked for example.com instead: "+answer)
			w.sideDoor(addr, s)
		}
		// Does the address from public DNS lead to the real site?
		if others := w.alternatives(); len(others) > 0 {
			if next, nextFail := w.connect(others); nextFail == ok {
				_, _, tlsFail := w.handshake(next, f.target.Host, true)
				s.Evidence = append(s.Evidence, "Outside route at "+next.String()+": "+tlsWords(tlsFail))
				if tlsFail == ok {
					f.outside, f.tls, w.addr = true, ok, next.String()
					w.blameDNS()
				}
			}
		}
	}
	if f.tls != ok {
		s.Status = Fail
		s.Summary = strings.ToUpper(tlsWords(f.tls)[:1]) + tlsWords(f.tls)[1:]
		return
	}
	s.Status, s.Summary, s.Outside = Pass, "Identity confirmed", f.outside
	if f.by.name != "" && !f.outside && !f.filtered {
		s.Status, s.Summary = Warn, "Trusted, but opened and re-signed by "+f.by.name
	} else if leaf != nil && !leaf.public && !f.outside {
		f.local = true
		s.Evidence = append(s.Evidence, "Trusted by a certificate installed on this computer, not by a public authority")
	}
	if version != "" {
		s.Evidence = append(s.Evidence, "Encrypted with "+version)
	}
}

// certificate is what a server presented. Public means that a public authority
// vouches for it, so no filter on the way can have opened the connection.
type certificate struct {
	subject, issuer string
	public          bool
}

func (w *walk) handshake(addr netip.Addr, name string, verify bool) (string, *certificate, failure) {
	return w.Net.handshake(w.ctx, net.JoinHostPort(addr.String(), w.f.target.Port), name, verify)
}

func (n *Network) handshake(ctx context.Context, addr, name string, verify bool) (string, *certificate, failure) {
	ctx, cancel := context.WithTimeout(ctx, tlsTimeout)
	defer cancel()
	raw, err := n.Dial(ctx, "tcp", addr)
	if err != nil {
		return "", nil, connFailure(err)
	}
	defer raw.Close()
	config := n.tlsConfig(name)
	config.InsecureSkipVerify = !verify
	conn := tls.Client(raw, config)
	err = conn.HandshakeContext(ctx)
	if err == nil {
		state := conn.ConnectionState()
		leaf := state.PeerCertificates[0]
		return tls.VersionName(state.Version),
			&certificate{clean(name, 80), issuerName(leaf.Issuer.CommonName, leaf.Issuer.Organization), n.public(state.PeerCertificates)}, ok
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) && len(certErr.UnverifiedCertificates) > 0 {
		leaf := certErr.UnverifiedCertificates[0]
		subject := leaf.Subject.CommonName
		if subject == "" && len(leaf.DNSNames) > 0 {
			subject = leaf.DNSNames[0]
		}
		cert := &certificate{clean(subject, 80), issuerName(leaf.Issuer.CommonName, leaf.Issuer.Organization), false}
		now := time.Now()
		switch {
		case now.After(leaf.NotAfter) || now.Before(leaf.NotBefore):
			return "", cert, expired
		case leaf.VerifyHostname(name) != nil:
			return "", cert, mismatch
		}
		return "", cert, untrusted
	}
	return "", nil, connFailure(err)
}

func issuerName(name string, org []string) string {
	switch {
	case len(org) > 0 && org[0] != "" && !strings.Contains(name, org[0]):
		return clean(org[0]+" "+name, 80)
	case name != "":
		return clean(name, 80)
	}
	return "an unnamed issuer"
}

func tlsWords(f failure) string {
	switch f {
	case ok:
		return "identity confirmed"
	case reset:
		return "cut off during the handshake"
	case timedOut:
		return "no reply to the handshake"
	case untrusted:
		return "certificate is from an untrusted issuer"
	case expired:
		return "certificate is outside its valid dates"
	case mismatch:
		return "certificate belongs to a different site"
	}
	return "handshake failed"
}

func (w *walk) checkHTTP(s *Step) {
	f := &w.f
	address := "https://" + hostInURL(f.target.Host)
	if f.target.Port != "443" {
		address = "https://" + net.JoinHostPort(f.target.Host, f.target.Port)
	}
	s.Outside = f.outside
	p, err := w.fetch(address+"/", netip.MustParseAddr(w.addr), f.target.Port, false, true)
	if err != nil {
		f.http = connFailure(err)
		s.Status, s.Summary = Fail, "The connection worked, but no page came back"
		s.Evidence = append(s.Evidence, "Request: "+tcpWords(f.http))
		return
	}
	f.page = p
	s.Evidence = append(s.Evidence, fmt.Sprintf("Response: HTTP %d %s", p.status, http.StatusText(p.status)))
	if p.title != "" {
		s.Evidence = append(s.Evidence, "Page title: “"+p.title+"”")
	}
	if host := p.url.Hostname(); host != f.target.Host {
		s.Evidence = append(s.Evidence, "Redirected to "+clean(host, 80))
	}
	if f.local || f.by.name != "" {
		w.noteBlockPage(p, s)
	}
	switch {
	case f.filtered && !f.outside:
		s.Status, s.Summary = Fail, "A block page came back"
	case p.status == http.StatusUnavailableForLegalReasons:
		s.Status, s.Summary = Warn, "Withheld for legal reasons (HTTP 451)"
	case p.status >= 500 && !p.challenge():
		s.Status, s.Summary = Fail, fmt.Sprintf("The site returned an error (HTTP %d)", p.status)
	case p.challenge():
		s.Status, s.Summary = Warn, "The site asked for a human check"
	case p.status == 403 || p.status == 406 || p.status == 429:
		s.Status, s.Summary = Warn, fmt.Sprintf("The site refused an automated check (HTTP %d)", p.status)
	case p.status == 401 || p.login():
		s.Status, s.Summary = Pass, "The sign-in page loaded"
	case p.status >= 400:
		s.Status, s.Summary = Pass, fmt.Sprintf("The site answered (HTTP %d)", p.status)
	default:
		s.Status, s.Summary = Pass, "The page loaded"
	}
}

const (
	maxPage      = 128 << 10
	maxRedirects = 5
)

// fetch requests a front page, pinned to the address under test.
func (w *walk) fetch(address string, pin netip.Addr, port string, insecure, follow bool) (page, error) {
	limit := httpTimeout
	if !follow {
		limit = tcpTimeout
	}
	ctx, cancel := context.WithTimeout(w.ctx, limit)
	defer cancel()
	config := w.Net.tlsConfig("")
	config.InsecureSkipVerify = insecure
	pinned := net.JoinHostPort(w.f.target.Host, port)
	transport := &http.Transport{
		Proxy:                  nil,
		TLSClientConfig:        config,
		ForceAttemptHTTP2:      true,
		MaxResponseHeaderBytes: 256 << 10,
		DisableKeepAlives:      true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr == pinned {
				addr = net.JoinHostPort(pin.String(), port)
			}
			return w.Net.Dial(ctx, network, addr)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if !follow || len(via) > maxRedirects {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return page{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	req.Header.Set("Accept-Language", "en")
	resp, err := client.Do(req)
	if err != nil {
		return page{}, err
	}
	defer resp.Body.Close()
	// A partial body still identifies the page.
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	return readPage(resp.StatusCode, resp.Header, resp.Request.URL, body), nil
}
