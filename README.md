<div align="center">

<img src="assets/silentdrop-logo.webp" alt="SilentDrop" width="560">

### Find out why a website won't open, and who is blocking it.

[![CI](https://github.com/akram-jemal/silentdrop/actions/workflows/ci.yml/badge.svg)](https://github.com/akram-jemal/silentdrop/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/akram-jemal/silentdrop?color=33c792)](https://github.com/akram-jemal/silentdrop/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-33c792)](LICENSE)

[Install](#install) · [What you can do](#what-you-can-do) · [Verdicts](#clear-answers) · [Privacy](#private-by-design) · [Guide](docs/guide.md)

<img src="assets/demo.svg" alt="SilentDrop checks reddit.com, finds that the network's DNS is blocking it, and proves that the site itself is fine" width="820">

<sub>Recorded from the real app. The DNS block on reddit.com was simulated for this demo.</sub>

</div>

"This site can't be reached." Is it the site? The Wi-Fi? The school firewall? Your own computer?

**SilentDrop tells you.** Type any website and watch it follow the connection step by step. You see exactly where it breaks, who is responsible, and what to do next.

## Install

**macOS and Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/akram-jemal/silentdrop/main/scripts/install.sh | sh
```

**Windows**

Download the zip file from the [latest release](https://github.com/akram-jemal/silentdrop/releases/latest), unpack it and run `silentdrop.exe`.

**With Go**

```sh
go install github.com/akram-jemal/silentdrop/v3@latest
```

It is one small program. There is nothing to configure, no account, and no admin password.

## What you can do

**Check any website**

```sh
silentdrop discord.com
```

**Open the full app** and explore from there

```sh
silentdrop
```

**Grade a whole network.** Check 29 popular sites, or your own list, and get a grade from A to F.

```sh
silentdrop scan popular
```

<img src="assets/scan.svg" alt="A scan of eight social sites with one blocked and a network grade of C" width="720">

**Share a report.** Save a clean page that anyone can read, and send it to a friend or your IT team.

```sh
silentdrop scan popular --label School --open
```

<img src="assets/report.png" alt="A SilentDrop report page showing a blocked website and the evidence" width="620">

**Compare two networks.** Run it at home and at school, then see exactly what one of them blocks.

```sh
silentdrop compare home.json school.json
```

**Learn as you go.** Add `--learn` to see what each step means and the commands a network engineer would type. It is handy if you are studying for the CCNA.

```sh
silentdrop discord.com --learn
```

## Clear answers

| SilentDrop says | What it means |
| --- | --- |
| **Reachable** | Everything works, even if the site wants you to sign in or prove you are human. |
| **Blocked by your network** | The network stopped you, and here is how. |
| **Intercepted by your network** | Something else answered in the site's place. |
| **Blocked or down** | One network alone cannot tell. Compare with a second one to find out. |
| **The site is having problems** | It's not you, it's them. |
| **Blocked by this computer** | The cause is on your own machine. |

Every answer is marked *Proven*, *Likely* or *Not certain*. SilentDrop checks your own computer first, and it never claims more than the evidence shows.

## Private by design

- No account, tracking or telemetry. Reports stay on your computer until you share them.
- Only the website's name is used. Anything after it in a link is thrown away.
- To prove a block, SilentDrop also looks up the name with public DNS services from Cloudflare, Google and Quad9. Turn that off with `--no-outside`.

SilentDrop explains blocks. It does not bypass them. Use it on networks where you are allowed to run basic connection tests.

## Learn more

- [Guide](docs/guide.md): every command, option and verdict
- [How it works](docs/how-it-works.md): the checks and the reasoning behind each verdict
- [Contributing](CONTRIBUTING.md): ideas, bug reports and code are welcome

If SilentDrop solved a mystery for you, a ⭐ helps other people find it.

## License

[MIT](LICENSE)
