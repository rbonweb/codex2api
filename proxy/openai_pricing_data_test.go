package proxy

import (
	"testing"

	"github.com/codex2api/database"
)

// In 2026-11 the official pricing page wraps the names of retired models in
// {"label":[0,"gpt-..."]} while keeping both 4-column (old format) and
// 5-column (with cache writes) rows; this pins the regression to the real page
// structure.
func TestParseOpenAIPricingIslandsReadsWrappedModelLabels(t *testing.T) {
	body := []byte(`
<astro-island component-export="TextTokenPricingTables" props='{"tier":[0,"standard"],"collapsedLatestRowCount":[0,2],"latestSectionLabel":[0,"Latest models"],"rows":[1,[[1,[[0,"gpt-6.2-astra"],[0,8],[0,0.4],[0,10],[0,40]]],[1,[[0,"gpt-5.6-sol"],[0,5],[0,0.5],[0,"-"],[0,30]]],[1,[[0,{"label":[0,"gpt-5.4-nano"],"deprecated":[0,true]}],[0,0.2],[0,0.02],[0,1.25]]],[1,[[0,{"deprecated":[0,true]}],[0,9],[0,9],[0,9]]]]]}'></astro-island>
<astro-island component-export="TextTokenPricingTables" props='{"tier":[0,"fast"],"rows":[1,[[1,[[0,"gpt-6.2-astra"],[0,16],[0,0.8],[0,20],[0,80]]]]]}'></astro-island>
<astro-island component-export="TextTokenPricingTables" props='{"tier":[0,"Ultrafast promotion"],"rows":[1,[[1,[[0,"gpt-6.2-astra"],[0,24],[0,1.2],[0,30],[0,120]]]]]}'></astro-island>
`)

	got := map[string]database.ModelPricingOverride{}
	if err := openAIPricingIslands(body, got); err != nil {
		t.Fatalf("parse pricing islands: %v", err)
	}
	if astra := got["gpt-6.2-astra"]; astra.Input != 8 || astra.CachedInput != 0.4 || astra.Output != 40 {
		t.Fatalf("gpt-6.2-astra standard = %+v", astra)
	}
	// The fast tier only overrides the priority fields; standard prices stay unchanged.
	if astra := got["gpt-6.2-astra"]; astra.InputPriority != 16 || astra.OutputPriority != 80 {
		t.Fatalf("gpt-6.2-astra fast = %+v", astra)
	}
	// Old 4-column row: the model column is wrapped in an object, yet the model name and the three prices must still be read.
	if nano := got["gpt-5.4-nano"]; nano.Input != 0.2 || nano.CachedInput != 0.02 || nano.Output != 1.25 {
		t.Fatalf("gpt-5.4-nano = %+v", nano)
	}
	// "-" means the tier does not apply; it must not be treated as a zero price or an error.
	if sol := got["gpt-5.6-sol"]; sol.Input != 5 || sol.Output != 30 {
		t.Fatalf("gpt-5.6-sol = %+v", sol)
	}
	// A row with only deprecated and no label must be skipped instead of failing the whole sync.
	if len(got) != 3 {
		t.Fatalf("parsed models = %d, want 3: %+v", len(got), got)
	}
}
