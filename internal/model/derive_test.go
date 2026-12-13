package model

import (
	"encoding/json"
	"maps"
	"testing"
)

func TestComputeHealth(t *testing.T) {
	tests := []struct {
		name string
		repo Repo
		want Health
	}{
		{"archived is gray", Repo{Archived: true, CI: CIFailure}, HealthGray},
		{"ci failure is red", Repo{CI: CIFailure}, HealthRed},
		{"critical is red", Repo{CI: CISuccess, Dependabot: AlertCounts{Critical: 1}}, HealthRed},
		{"high is red", Repo{CI: CISuccess, Dependabot: AlertCounts{High: 2}}, HealthRed},
		{"ci pending is yellow", Repo{CI: CIPending}, HealthYellow},
		{"undeployed is yellow", Repo{CI: CISuccess, LatestTag: "v1", Undeployed: -1}, HealthYellow},
		{"moderate is yellow", Repo{CI: CISuccess, Dependabot: AlertCounts{Moderate: 1}}, HealthYellow},
		{"secret scan is yellow", Repo{CI: CISuccess, SecretScanning: 1}, HealthYellow},
		{"clean deployed is green", Repo{CI: CISuccess, LatestTag: "v1", Undeployed: 0}, HealthGreen},
		{"open milestone issues do not affect health", Repo{CI: CISuccess, LatestTag: "v1", NextMilestone: &Milestone{OpenIssues: 5}}, HealthGreen},
		{"untagged clean is green", Repo{CI: CISuccess, Untagged: true}, HealthGreen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ComputeHealth(tt.repo); got != tt.want {
				t.Errorf("ComputeHealth = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUndeployedLabel(t *testing.T) {
	cases := map[string]Repo{
		"untagged": {Untagged: true},
		">=1":      {Undeployed: -1},
		"-":        {Undeployed: 0},
		"3":        {Undeployed: 3},
	}
	for want, r := range cases {
		if got := r.UndeployedLabel(); got != want {
			t.Errorf("UndeployedLabel(%+v) = %q, want %q", r, got, want)
		}
	}
}

func TestNextMilestoneJSON(t *testing.T) {
	ms := &Milestone{Title: "v1.2", Number: 4, ClosedIssues: 2, URL: "https://example.com/m/4"}
	data, err := json.Marshal([]Repo{{}, {NextMilestone: ms}})
	if err != nil {
		t.Fatal(err)
	}
	var repos []map[string]any
	if err := json.Unmarshal(data, &repos); err != nil {
		t.Fatal(err)
	}
	if _, present := repos[0]["next_milestone"]; present {
		t.Error("next_milestone should be omitted when absent")
	}
	got, _ := repos[1]["next_milestone"].(map[string]any)
	want := map[string]any{"title": ms.Title, "number": 4.0, "open_issues": 0.0, "closed_issues": 2.0, "url": ms.URL}
	if !maps.Equal(got, want) {
		t.Errorf("next_milestone = %v, want %v", got, want)
	}
}
