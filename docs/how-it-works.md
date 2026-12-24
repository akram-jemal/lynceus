# How it works

Lynceus starts with your computer, then follows the path a browser takes. Each step has to work before the next one can.

| Step | Question | What is tested |
| --- | --- | --- |
| This computer | Can anything work? | Known-good sites, DNS, certificates, clock, Wi-Fi sign-in page |
| DNS | Where is the site? | Your resolver, compared with public resolvers over HTTPS |
| TCP | Does it pick up? | A connection to the site's port, on up to four addresses |
| TLS | Is it really the site? | The handshake and certificate |
| Page | Does it answer? | The front page, following up to five redirects |

## The outside route

A failed step proves little by itself, so Lynceus looks for a second opinion. When your DNS gives no address, or one that leads nowhere, it continues with the address from public DNS. If the real site then answers with a valid certificate, the site is up and your DNS is the cause. Those steps are drawn with `◇`.

## How blocks are recognized

| Sign | Verdict |
| --- | --- |
| Your DNS denies a name that public DNS finds, or points it to a dead end | Blocked by your network's DNS |
| The server answers, but the connection is cut whenever the site is named in the handshake | Blocked by name (SNI filtering) |
| Port 80 answers and port 443 does not | Port 443 looks blocked |
| A filter's own notice arrives in place of the site | Blocked by your network |
| A certificate from a known filtering product, not trusted by this computer | Intercepted by your network |
| Silence or refusal, with nothing to compare against | Blocked or down |

## How filters are named

A filter is named only when it gives itself away:

- its block page is at an address that belongs to that product or internet provider, even when the page itself is blank
- its own name is on the block page
- its name is in the certificate it uses to open encrypted traffic
- your DNS answers with an address that the filter's maker lists as its block page

Many of these signs come from public research by [OONI](https://github.com/ooni/blocking-fingerprints), Citizen Lab and Censored Planet. A filter that says nothing stays unnamed. Do you know one that is missing? [Open an issue](https://github.com/akram-jemal/lynceus/issues).

## Avoiding false alarms

- A site that shows a sign-in page, a human check or a refusal is reachable. The network let you through.
- A page that arrives with a certificate from a public authority came from the real site, so its text is never treated as a block notice.
- A dropped handshake is tried twice before it counts.
- Failures on known-good sites point to your computer or connection, not to the website.

## Limits

- One network cannot always tell a blocked site from one that is down. Lynceus says so and suggests a comparison.
- It tests the website, not a mobile app that may use other servers.
- It tests the direct path and does not use a configured proxy.
- Filters that act on something other than the name, address or port, such as slowing a connection down, are not detected. Watching a site shows that it turned slow, but not why.
