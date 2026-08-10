package hmessaging

import (
	"encoding/json"
	"testing"
)

func TestRunnerSubjects(t *testing.T) {
	command, err := RunnerCommandSubject("nhl", "runner-01")
	if err != nil {
		t.Fatal(err)
	}
	if command != "po.v1.orgs.nhl.runners.runner-01.commands" {
		t.Fatalf("RunnerCommandSubject() = %q", command)
	}
	event, err := RunnerEventSubject("nhl", "runner-01", "logs")
	if err != nil {
		t.Fatal(err)
	}
	if event != "po.v1.orgs.nhl.runners.runner-01.events.logs" {
		t.Fatalf("RunnerEventSubject() = %q", event)
	}
	if _, err := RunnerCommandSubject("bad.org", "runner-01"); err == nil {
		t.Fatal("RunnerCommandSubject() accepted a subject wildcard boundary")
	}
	if _, err := RunnerEventSubject("nhl", "runner-01", ">"); err == nil {
		t.Fatal("RunnerEventSubject() accepted a wildcard event type")
	}
}

func TestCreateJobCommandWireContract(t *testing.T) {
	payload, err := json.Marshal(CreateJobCommand{
		JobID:         "job-1",
		Namespace:     "default",
		Configuration: map[string]interface{}{"replicas": float64(1)},
	})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"job_id", "namespace", "configuration"} {
		if _, ok := fields[name]; !ok {
			t.Fatalf("wire payload has no %q field: %s", name, payload)
		}
	}
	if CommandTypeCreateJob != "create-job" {
		t.Fatalf("CommandTypeCreateJob = %q", CommandTypeCreateJob)
	}
}

func TestDeadLetterSubjectPreservesOriginalSubject(t *testing.T) {
	got, err := DeadLetterSubject("io.platform-orchestrator.project-created")
	if err != nil {
		t.Fatal(err)
	}
	if got != "po.dlq.io.platform-orchestrator.project-created" {
		t.Fatalf("DeadLetterSubject() = %q", got)
	}
}
