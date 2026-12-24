# Guide

## The app

Run `silentdrop` with no arguments.

| Key | Action |
| --- | --- |
| `enter` | Check the site you typed, or open the selected result |
| `tab` | Move between the text field and the groups |
| `e` | Show the evidence behind each step |
| `l` | Show what each step means and the commands to repeat it |
| `s` | Save a report to `silentdrop-reports` in your home folder and open it |
| `r` | Run the check again |
| `esc` | Go back |
| `q` | Quit from a result, or `ctrl+c` anywhere |

Type or paste several sites, separated by spaces or commas, to check them together.

## Commands

| Command | Action |
| --- | --- |
| `silentdrop discord.com` | Check one website |
| `silentdrop x.com reddit.com` | Check several |
| `silentdrop scan popular` | Check a group: `popular`, `social`, `chat`, `video`, `music`, `gaming` or `work` |
| `silentdrop scan -f sites.txt` | Check your own list, with `#` for comments |
| `silentdrop compare a.json b.json` | Compare two saved reports |
| `silentdrop doctor` | Check this computer only |

| Option | Action |
| --- | --- |
| `-e`, `--evidence` | Show the evidence behind each step |
| `-l`, `--learn` | Show the commands an engineer would use |
| `-o`, `--open` | Save a report and open it in the browser |
| `--save DIR` | Save a report as HTML and JSON |
| `--json` | Print the result as JSON |
| `--label NAME` | Name this network in reports |
| `--no-outside` | Do not compare with public DNS |

## Compare two networks

```sh
silentdrop scan popular --label Home --save reports
```

Run the same command on the second network with a different label, then pass both `.json` files to `silentdrop compare`.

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
