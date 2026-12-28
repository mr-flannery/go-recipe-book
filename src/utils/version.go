package utils

import "os"

// GetCommitHash returns the deployed commit, which Railway only provides for deploys
// from GitHub.
func GetCommitHash() string {
	if sha := os.Getenv("RAILWAY_GIT_COMMIT_SHA"); sha != "" {
		return sha
	}
	return "dev"
}
