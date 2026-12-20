package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/mjrossi/urbanist-atlas/api/pkg/atlas"
)

func TestToOAPIRegionSummaries_BrowseParentSlugIsNullWhenEmpty(t *testing.T) {
	out := toOAPIRegionSummaries([]atlas.RegionSummary{
		{Region: atlas.Region{Slug: "chicago-metro"}},
		{Region: atlas.Region{Slug: "chicago"}, BrowseParentSlug: "chicago-metro"},
	})
	for i, want := range []string{`null`, `"chicago-metro"`} {
		b, err := json.Marshal(out[i])
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(b, &fields); err != nil {
			t.Fatal(err)
		}
		if got := string(fields["browse_parent_slug"]); got != want {
			t.Errorf("row %d: browse_parent_slug = %q, want %q", i, got, want)
		}
	}
}
