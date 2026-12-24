// Package catalog holds ready-made groups of popular websites.
package catalog

import "slices"

// Group is a named list of websites.
type Group struct {
	Slug  string
	Name  string
	Sites []string
}

var groups = []Group{
	{"social", "Social", []string{"www.instagram.com", "www.facebook.com", "x.com", "www.reddit.com", "www.snapchat.com", "www.threads.com", "bsky.app", "www.pinterest.com", "www.linkedin.com", "www.tumblr.com", "www.quora.com", "mastodon.social"}},
	{"chat", "Chat", []string{"web.whatsapp.com", "web.telegram.org", "discord.com", "www.messenger.com", "signal.org", "www.viber.com", "line.me", "www.wechat.com"}},
	{"video", "Video", []string{"www.youtube.com", "www.tiktok.com", "www.twitch.tv", "www.netflix.com", "www.disneyplus.com", "www.primevideo.com", "www.hbomax.com", "tv.apple.com", "www.hulu.com", "www.crunchyroll.com", "vimeo.com", "www.dailymotion.com", "kick.com", "rumble.com"}},
	{"music", "Music", []string{"open.spotify.com", "soundcloud.com", "music.apple.com", "music.youtube.com", "www.deezer.com", "tidal.com", "bandcamp.com", "genius.com"}},
	{"gaming", "Gaming", []string{"store.steampowered.com", "steamcommunity.com", "www.roblox.com", "www.minecraft.net", "store.epicgames.com", "www.fortnite.com", "www.xbox.com", "www.playstation.com", "www.nintendo.com", "www.ea.com", "www.riotgames.com", "battle.net", "www.chess.com", "itch.io", "poki.com", "www.coolmathgames.com"}},
	{"news", "News", []string{"www.bbc.com", "www.cnn.com", "www.nytimes.com", "www.theguardian.com", "www.reuters.com", "apnews.com", "www.aljazeera.com", "www.washingtonpost.com", "www.bloomberg.com", "www.dw.com", "www.france24.com", "news.google.com"}},
	{"shopping", "Shopping", []string{"www.amazon.com", "www.ebay.com", "www.aliexpress.com", "www.temu.com", "www.shein.com", "www.etsy.com", "www.walmart.com", "www.ikea.com", "www.nike.com", "www.shopify.com"}},
	{"ai", "AI", []string{"chatgpt.com", "claude.ai", "gemini.google.com", "copilot.microsoft.com", "www.perplexity.ai", "grok.com", "chat.deepseek.com", "chat.mistral.ai", "character.ai", "www.midjourney.com", "huggingface.co"}},
	{"school", "School", []string{"www.wikipedia.org", "www.khanacademy.org", "classroom.google.com", "scholar.google.com", "www.duolingo.com", "quizlet.com", "kahoot.com", "www.coursera.org", "www.edx.org", "www.udemy.com", "www.instructure.com", "www.wolframalpha.com", "www.desmos.com", "archive.org"}},
	{"work", "Work", []string{"www.google.com", "mail.google.com", "drive.google.com", "meet.google.com", "outlook.live.com", "teams.microsoft.com", "www.office.com", "www.icloud.com", "www.dropbox.com", "slack.com", "zoom.us", "www.notion.com", "www.figma.com", "www.canva.com", "trello.com", "github.com", "gitlab.com", "stackoverflow.com"}},
	{"privacy", "Privacy", []string{"www.torproject.org", "protonvpn.com", "nordvpn.com", "www.expressvpn.com", "mullvad.net", "surfshark.com", "windscribe.com", "www.privateinternetaccess.com", "psiphon.ca", "tailscale.com", "proton.me", "duckduckgo.com", "www.eff.org"}},
}

// leisure groups make up Popular, since they are what networks block most.
var leisure = []string{"social", "chat", "video", "music", "gaming"}

// Groups returns every group. Popular combines the leisure groups, and
// Everything, the last, combines them all.
func Groups() []Group {
	popular := Group{Slug: "popular", Name: "Popular"}
	everything := Group{Slug: "all", Name: "Everything"}
	for _, g := range groups {
		if slices.Contains(leisure, g.Slug) {
			popular.Sites = append(popular.Sites, g.Sites...)
		}
		everything.Sites = append(everything.Sites, g.Sites...)
	}
	return append(append([]Group{popular}, groups...), everything)
}

// Find returns the group with the given slug.
func Find(slug string) (Group, bool) {
	all := Groups()
	i := slices.IndexFunc(all, func(g Group) bool { return g.Slug == slug })
	if i < 0 {
		return Group{}, false
	}
	return all[i], true
}
