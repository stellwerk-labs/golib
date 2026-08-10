package hmessaging

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	ProtocolVersionV1    = "1"
	CommandTypeCreateJob = "create-job"

	EventsStreamName         = "PO_EVENTS"
	EventsSubjectPattern     = "io.platform-orchestrator.>"
	RunnerCommandsStreamName = "PO_RUNNER_COMMANDS"
	RunnerEventsStreamName   = "PO_RUNNER_EVENTS"
	DeadLettersStreamName    = "PO_DEAD_LETTERS"
	DeadLetterSubjectPrefix  = "po.dlq"
)

// CreateJobCommand is the transport-neutral payload for a runner deployment
// command. Keeping this contract with the envelope avoids coupling runners to
// either orchestrator service's internal model packages.
type CreateJobCommand struct {
	JobID         string                 `json:"job_id"`
	Namespace     string                 `json:"namespace"`
	Configuration map[string]interface{} `json:"configuration"`
}

type CommandEnvelope struct {
	ProtocolVersion string          `json:"protocol_version"`
	CommandID       string          `json:"command_id"`
	OrganizationID  string          `json:"organization_id"`
	RunnerID        string          `json:"runner_id"`
	DeploymentID    string          `json:"deployment_id,omitempty"`
	Type            string          `json:"type"`
	CreatedAt       time.Time       `json:"created_at"`
	ExpiresAt       time.Time       `json:"expires_at,omitempty"`
	Payload         json.RawMessage `json:"payload"`
}

type EventEnvelope struct {
	ProtocolVersion string          `json:"protocol_version"`
	EventID         string          `json:"event_id"`
	CommandID       string          `json:"command_id,omitempty"`
	OrganizationID  string          `json:"organization_id"`
	RunnerID        string          `json:"runner_id"`
	DeploymentID    string          `json:"deployment_id,omitempty"`
	Type            string          `json:"type"`
	CreatedAt       time.Time       `json:"created_at"`
	Payload         json.RawMessage `json:"payload"`
}

func RunnerCommandSubject(organizationID, runnerID string) (string, error) {
	if err := ValidateSubjectToken("organization id", organizationID); err != nil {
		return "", err
	}
	if err := ValidateSubjectToken("runner id", runnerID); err != nil {
		return "", err
	}
	return fmt.Sprintf("po.v1.orgs.%s.runners.%s.commands", organizationID, runnerID), nil
}

func RunnerEventSubject(organizationID, runnerID, eventType string) (string, error) {
	if err := ValidateSubjectToken("organization id", organizationID); err != nil {
		return "", err
	}
	if err := ValidateSubjectToken("runner id", runnerID); err != nil {
		return "", err
	}
	if err := ValidateSubjectToken("event type", eventType); err != nil {
		return "", err
	}
	return fmt.Sprintf("po.v1.orgs.%s.runners.%s.events.%s", organizationID, runnerID, eventType), nil
}

func DeadLetterSubject(subject string) (string, error) {
	if strings.TrimSpace(subject) == "" {
		return "", fmt.Errorf("original subject must not be empty")
	}
	return DeadLetterSubjectPrefix + "." + subject, nil
}
