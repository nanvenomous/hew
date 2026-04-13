package config

const (
	DefaultTemporalAddr   = "localhost:7233"
	DefaultOllamaURL      = "http://localhost:11434"
	DefaultOllamaModel    = "gemma4:26b"
	DefaultPostgresURL    = "postgres://hew:hew@localhost:5432/hew?sslmode=disable"
	DockerHostGatewayName = "host.docker.internal"
	TemporalUIPort        = "8233"
	TemporalUIBase        = "http://localhost:" + TemporalUIPort
)

func WorkflowURL(workflowID, runID string) string {
	return TemporalUIBase + "/namespaces/default/workflows/" + workflowID + "/" + runID
}
