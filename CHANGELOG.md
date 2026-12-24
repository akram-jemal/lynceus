# Changelog

## 1.3.0

Lynceus now names names.

- **Who blocked it.** When a filter or an internet provider gives itself away, the verdict says so, such as "Blocked by Fortinet FortiGate". Blank block pages that some providers use are now recognized too.
- **Watch a site.** `lynceus watch discord.com` tells you when a site is blocked, comes back or turns slow.
- **Share the verdict.** Press `c`, or add `--card`, for a picture that is ready to post.
- **More sites.** 136 instead of 38, with new groups for news, shopping, AI, school and privacy, and `all` for everything.
- **Homebrew.** `brew install akram-jemal/tap/lynceus`
- A site that your DNS ignores and that is also cut off by name is now reported as blocked instead of unclear.

## 1.2.0

A new look, in black and white.

- Lynceus has a face: a medieval woodcut of the watchman looking through a wall.
- The app and the report pages are now black and white. Color is kept for results: green for open, red for blocked and amber for everything in between.

## 1.1.0

SilentDrop is now called Lynceus, after the Greek hero who could see through walls.

- The command is now `lynceus`. If you installed version 1.0.0, install again and delete the old `silentdrop` program.
- Reports saved by version 1.0.0 still open and can still be compared.
- New reports are saved in `lynceus-reports` in your home folder.

## 1.0.0

The first release.

- Check any website, or a whole list of them.
- See the connection step by step, with the exact point where it breaks.
- Get a clear verdict that says who is responsible and how certain it is.
- Prove DNS blocks by reaching the real site through public DNS.
- Save a report page to share, and grade a whole network from A to F.
- Compare two networks to see what one of them blocks.
- Learn the commands behind every step.
- Install one small program, with nothing to configure.
