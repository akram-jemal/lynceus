// Package diagnose walks the path to a website one layer at a time and works
// out which layer broke and who is most likely responsible.
package diagnose

import "time"

// Status is the outcome of one layer.
type Status string

const (
	Pending Status = "pending"
	Running Status = "running"
	Pass    Status = "pass"
	Warn    Status = "warn"
	Fail    Status = "fail"
	Skip    Status = "skip"
)

// StepID identifies a layer on the path.
type StepID string

const (
	StepDNS  StepID = "dns"
	StepTCP  StepID = "tcp"
	StepTLS  StepID = "tls"
	StepHTTP StepID = "http"
)

// StepOrder is the order in which layers are checked.
var StepOrder = []StepID{StepDNS, StepTCP, StepTLS, StepHTTP}

// Label is the short name shown on the path.
func (id StepID) Label() string {
	switch id {
	case StepDNS:
		return "DNS"
	case StepTCP:
		return "TCP"
	case StepTLS:
		return "TLS"
	case StepHTTP:
		return "PAGE"
	}
	return string(id)
}

// Question is what the layer answers, in plain words.
func (id StepID) Question() string {
	switch id {
	case StepDNS:
		return "Find the address"
	case StepTCP:
		return "Open a connection"
	case StepTLS:
		return "Prove its identity"
	case StepHTTP:
		return "Load the page"
	}
	return ""
}

// Step is the evidence gathered at one layer.
type Step struct {
	ID       StepID   `json:"id"`
	Status   Status   `json:"status"`
	Summary  string   `json:"summary"`
	Evidence []string `json:"evidence,omitempty"`
	MS       int64    `json:"ms"`
	// Outside reports that this layer only worked by using an address from
	// public DNS in place of the one this network supplied.
	Outside bool `json:"outside_route,omitempty"`
}

// Code is a stable, machine-readable verdict.
type Code string

const (
	Reachable     Code = "reachable"
	LoginRequired Code = "login_required"
	SiteRefused   Code = "site_refused_check"
	SiteError     Code = "site_error"
	SiteCert      Code = "site_certificate"
	NotFound      Code = "no_such_site"
	BlockedDNS    Code = "blocked_dns"
	BlockedTLS    Code = "blocked_tls"
	BlockedPort   Code = "blocked_port"
	BlockedPage   Code = "blocked_page"
	Intercepted   Code = "intercepted"
	NoAnswer      Code = "no_answer"
	DNSTrouble    Code = "dns_trouble"
	YourComputer  Code = "your_computer"
	Offline       Code = "offline"
	Unclear       Code = "unclear"
)

// Group is the coarse meaning of a verdict, used for color, grades and totals.
type Group string

const (
	GroupOpen    Group = "open"
	GroupBlocked Group = "blocked"
	GroupSite    Group = "site"
	GroupUnclear Group = "unclear"
	GroupLocal   Group = "local"
)

// Group places the verdict in one of the coarse groups.
func (c Code) Group() Group {
	switch c {
	case Reachable, LoginRequired, SiteRefused:
		return GroupOpen
	case BlockedDNS, BlockedTLS, BlockedPort, BlockedPage, Intercepted:
		return GroupBlocked
	case SiteError, SiteCert, NotFound:
		return GroupSite
	case YourComputer, Offline:
		return GroupLocal
	}
	return GroupUnclear
}

// Confidence says how far the evidence supports the verdict.
type Confidence string

const (
	Proven Confidence = "proven"
	Likely Confidence = "likely"
	Unsure Confidence = "unsure"
)

// Verdict is the conclusion drawn from the steps.
type Verdict struct {
	Code       Code       `json:"code"`
	Title      string     `json:"title"`
	Why        string     `json:"why"`
	Next       string     `json:"next,omitempty"`
	Confidence Confidence `json:"confidence"`
	BrokenAt   StepID     `json:"broken_at,omitempty"`
}

// Result is the full diagnosis of one website.
type Result struct {
	Name    string    `json:"name"`
	Host    string    `json:"host"`
	Port    string    `json:"port"`
	Address string    `json:"address,omitempty"`
	Started time.Time `json:"started"`
	MS      int64     `json:"ms"`
	Steps   []Step    `json:"steps"`
	Verdict Verdict   `json:"verdict"`
	// By names the filter responsible for a block, when it identified itself.
	By string `json:"blocked_by,omitempty"`
}

// Step returns the step with the given ID, or an empty pending step.
func (r Result) Step(id StepID) Step {
	for _, s := range r.Steps {
		if s.ID == id {
			return s
		}
	}
	return Step{ID: id, Status: Pending}
}

// Baseline is the health of this computer and its internet connection.
type Baseline struct {
	Checks []BaselineCheck `json:"checks"`
	// Online means at least one known-good site or public resolver answered.
	Online bool `json:"online"`
	// DNSWorks means the system resolver found a known-good name.
	DNSWorks bool `json:"dns_works"`
	// TrustWorks means a known-good certificate verified.
	TrustWorks bool `json:"trust_works"`
	// ClockOK means the clock is close enough for certificates to verify.
	ClockOK bool `json:"clock_ok"`
	// Captive means a sign-in page is intercepting web traffic.
	Captive bool `json:"captive_portal"`
	// Inspector names a product that is re-signing known-good traffic.
	Inspector string `json:"inspector,omitempty"`
}

// BaselineCheck is one line of the computer check.
type BaselineCheck struct {
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
}
