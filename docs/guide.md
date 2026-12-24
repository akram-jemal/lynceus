# Guide

## The app

Run `lynceus` with no arguments.

| Key | Action |
| --- | --- |
| `enter` | Check the site you typed, or open the selected result |
| `tab` | Move between the text field and the groups |
| `e` | Show the evidence behind each step |
| `l` | Show what each step means and the commands to repeat it |
| `s` | Save a report to `lynceus-reports` in your home folder and open it |
| `c` | Save a picture of the result to post, and open it |
| `r` | Run the check again |
| `esc` | Go back |
| `q` | Quit from a result, or `ctrl+c` anywhere |

Type or paste several sites, separated by spaces or commas, to check them together.

## Commands

| Command | Action |
| --- | --- |
| `lynceus discord.com` | Check one website |
| `lynceus x.com reddit.com` | Check several |
| `lynceus scan popular` | Check a [group](#groups) |
| `lynceus scan -f sites.txt` | Check your own list, with `#` for comments |
| `lynceus watch discord.com` | Keep checking and [tell you what changes](#watch-a-site) |
| `lynceus compare a.json b.json` | Compare two saved reports |
| `lynceus doctor` | Check this computer only |

| Option | Action |
| --- | --- |
| `-e`, `--evidence` | Show the evidence behind each step |
| `-l`, `--learn` | Show the commands an engineer would use |
| `-o`, `--open` | Save a report and open it in the browser |
| `-c`, `--card` | Save a picture of the result to post, and open it |
| `--save DIR` | Save a report as HTML and JSON |
| `--json` | Print the result as JSON |
| `--label NAME` | Name this network in reports |
| `--no-outside` | Do not compare with public DNS |
| `--every TIME` | Time between checks when watching, such as `5m` |
| `--quiet` | Watch without desktop notifications |

## Groups

| Group | Sites |
| --- | --- |
| `popular` | 58, from `social`, `chat`, `video`, `music` and `gaming` together |
| `social`, `chat`, `video`, `music`, `gaming` | 12, 8, 14, 8 and 16 |
| `news`, `shopping`, `ai` | 12, 10 and 11 |
| `school`, `work` | 14 and 18 |
| `privacy` | 13, such as VPNs, Tor and private search |
| `all` | All 136 |

Groups work anywhere a website does, for example `lynceus watch music`.

## Watch a site

```sh
lynceus watch discord.com reddit.com
```

Lynceus checks every minute and stays quiet until something changes. It then prints a line and shows a desktop notification when a site is blocked, stops working, opens again, turns slow or gets fast again.

- A change is checked a second time, ten seconds later, before you hear about it.
- If your own connection drops, you hear that once, and no website is blamed.
- A site is slow when it takes three times longer than usual, and at least 1.5 seconds longer.
- With `--json`, every change is one line of JSON. The shortest time between checks is 15 seconds.

On Linux, notifications need `notify-send`.

## Share a picture

`--card` saves a picture to `lynceus-reports`. It shows the website, the verdict, where the path breaks and the filter's name. It never holds your address or the evidence. The filter's name can be your internet provider, so think about whether you want to share that.

## Compare two networks

```sh
lynceus scan popular --label Home --save reports
```

Run the same command on the second network with a different label, then pass both `.json` files to `lynceus compare`.

This is the best way to settle **Blocked or down**. A site that opens on one network and fails on the other is up, so the second network is blocking it.

## The grade

| Grade | Share of sites blocked |
| --- | --- |
| A | None |
| B | Up to 10% |
| C | Up to 25% |
| D | Up to 50% |
| F | More than 50% |

Only sites with a clear result count, and a grade needs at least five of them. Site faults and unclear results never lower it.

## Scripts

| Exit code | Meaning |
| --- | --- |
| `0` | Every site is reachable |
| `1` | At least one site is blocked, faulty or unclear |
| `2` | The command was not understood |
| `3` | This computer or its connection has a problem |

Color is turned off for files, pipes and when `NO_COLOR` is set.
