package bridge

import "testing"

func TestFilterPrimaryAgents(t *testing.T) {
	all := []agentInfo{
		{ID: "build", Name: "Build", Mode: "primary", Hidden: false},
		{ID: "general", Name: "General", Mode: "subagent", Hidden: false},
		{ID: "explore", Name: "Explore", Mode: "subagent", Hidden: false},
		{ID: "compaction", Name: "Compaction", Mode: "primary", Hidden: true},
		{ID: "title", Name: "Title", Mode: "primary", Hidden: true},
		{ID: "summary", Name: "Summary", Mode: "primary", Hidden: true},
		{ID: "plan", Name: "Plan", Mode: "primary", Hidden: false},
	}
	got := filterPrimaryAgents(all)
	if len(got) != 2 {
		t.Fatalf("got %d agents, want 2: %+v", len(got), got)
	}
	if got[0].ID != "build" || got[1].ID != "plan" {
		t.Errorf("got ids %q, %q; want build, plan", got[0].ID, got[1].ID)
	}
}
