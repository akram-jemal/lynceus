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
	{"social", "Social", []string{"www.instagram.com", "www.facebook.com", "x.com", "www.reddit.com", "www.snapchat.com", "www.threads.com", "bsky.app", "www.pinterest.com"}},
	{"chat", "Chat", []string{"web.whatsapp.com", "web.telegram.org", "discord.com", "www.messenger.com", "signal.org"}},
	{"video", "Video", []string{"www.youtube.com", "www.tiktok.com", "www.twitch.tv", "www.netflix.com", "www.disneyplus.com", "www.primevideo.com", "www.hbomax.com"}},
	{"music", "Music", []string{"open.spotify.com", "soundcloud.com", "music.apple.com", "www.deezer.com"}},
	{"gaming", "Gaming", []string{"store.steampowered.com", "www.roblox.com", "store.epicgames.com", "www.xbox.com", "www.playstation.com"}},
	{"work", "Work", []string{"github.com", "www.google.com", "drive.google.com", "www.dropbox.com", "slack.com", "zoom.us", "www.notion.com", "claude.ai", "chatgpt.com"}},
}

// Groups returns every group. Popular, the first, combines the leisure groups.
func Groups() []Group {
	popular := Group{Slug: "popular", Name: "Popular"}
	for _, g := range groups {
		if g.Slug != "work" {
			popular.Sites = append(popular.Sites, g.Sites...)
		}
	}
	return append([]Group{popular}, groups...)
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
