package catalog

import (
	"testing"

	"github.com/akram-jemal/lynceus/internal/diagnose"
)

func TestGroups(t *testing.T) {
	slugs, home := map[string]bool{}, map[string]string{}
	for _, g := range Groups() {
		if slugs[g.Slug] || g.Name == "" || len(g.Sites) < 5 {
			t.Errorf("group %q is repeated, unnamed or too small to grade", g.Slug)
		}
		slugs[g.Slug] = true
	}
	for _, g := range groups {
		for _, site := range g.Sites {
			if other := home[site]; other != "" {
				t.Errorf("%s is in both %s and %s", site, other, g.Slug)
			}
			home[site] = g.Slug
			if target, err := diagnose.ParseTarget(site); err != nil || target.Host != site {
				t.Errorf("%s in %s is not a plain website name: %v", site, g.Slug, err)
			}
		}
	}
	all, _ := Find("all")
	popular, _ := Find("popular")
	if len(all.Sites) != len(home) || len(popular.Sites) >= len(all.Sites) {
		t.Errorf("got %d sites in all, %d in popular, want %d in all", len(all.Sites), len(popular.Sites), len(home))
	}
	t.Logf("popular %d, all %d", len(popular.Sites), len(all.Sites))
}
