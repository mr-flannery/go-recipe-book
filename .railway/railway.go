package main

import "github.com/railwayapp/railway-go-sdk"

// Limits this file to the resources declared below. Without it, applying would
// delete everything else in the project, including the database.
const Partial = "app"

func Railway(ctx railway.Context) map[string]any {
	app := railway.ServiceNamed("recipe-book", railway.ServiceConfig{
		"build": map[string]any{
			"builder":        "DOCKERFILE",
			"dockerfilePath": "Dockerfile",
		},
		"healthcheck":        "/api/health",
		"healthcheckTimeout": 300,
		"deploy": map[string]any{
			"restartPolicyType":       "ON_FAILURE",
			"restartPolicyMaxRetries": 3,
		},
		"cdn": railway.ServiceCdn{Enabled: true},
	})

	graph := railway.ProjectNamed(ctx.ProjectName, []any{app}).Graph()
	// By default, variables that are missing here would be deleted. The Go SDK has no
	// option for this yet (v0.6.0), but the CLI reads it from the graph.
	graph["variables"] = map[string]any{"managed": false}
	return graph
}
