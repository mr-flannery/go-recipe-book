package utils

import "testing"

func TestGetCommitHash_ReturnsRailwayCommitWhenDeployedFromGitHub(t *testing.T) {
	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "d0beb8f")

	if got := GetCommitHash(); got != "d0beb8f" {
		t.Errorf("expected d0beb8f, got %s", got)
	}
}

func TestGetCommitHash_ReturnsDevWhenRailwayCommitIsMissing(t *testing.T) {
	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "")

	if got := GetCommitHash(); got != "dev" {
		t.Errorf("expected dev, got %s", got)
	}
}
