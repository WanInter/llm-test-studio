package apiaudit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/894x/llm-test-studio/internal/testspec"
)

func TestEvidenceGateCLISummary(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("not JSON"))
	}))
	defer server.Close()
	config := RunConfig{Suite: "openai-chat", BaseURL: server.URL, APIKey: "test", Timeout: time.Second}
	results := []CaseResult{}
	for _, gate := range []string{testspec.GateObservation, testspec.GateExchange} {
		spec := testspec.Spec{EvidenceGate: gate, Inputs: map[string]testspec.Input{}, Request: testspec.Request{Body: json.RawMessage(`{}`)}, Assertions: []testspec.Assertion{}}
		if gate == testspec.GateExchange {
			spec.Assertions = append(spec.Assertions, testspec.Assertion{ID: "ok", Source: "http.status", Operator: "equals", Value: json.RawMessage(`200`)})
		}
		planned := PlannedRun{Case: CaseDefinition{ID: gate, Protocol: config.Suite, Spec: spec}, Model: "offline-model", ResultID: gate}
		result, err := RunCase(context.Background(), server.Client(), config, planned)
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, result)
	}
	report := BuildReport(config, results)
	if len(report.Results) != 2 || report.Overall != "review" || report.Summary.Unknown != 2 || report.Summary.Observed != 0 || report.Summary.Fail != 0 || report.Summary.Pass != 0 {
		t.Fatalf("wrong CLI counts: %+v", report.Summary)
	}
}

func TestEvidenceGateCLIOptionalObservation(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"invalid_parameter"}}`))
	}))
	defer server.Close()
	config := RunConfig{Suite: "openai-chat", BaseURL: server.URL, APIKey: "test", Timeout: time.Second}
	spec := testspec.Spec{EvidenceGate: testspec.GateObservation, Inputs: map[string]testspec.Input{}, Request: testspec.Request{Body: json.RawMessage(`{}`)}, Assertions: []testspec.Assertion{}}
	planned := PlannedRun{Case: CaseDefinition{ID: "optional", Protocol: config.Suite, Spec: spec}, Model: "offline-model", ResultID: "optional"}
	observed, err := RunCase(context.Background(), server.Client(), config, planned)
	if err != nil || observed.Status != StatusObserved {
		t.Fatalf("observed=%+v err=%v", observed, err)
	}
	passed := CaseResult{Status: StatusPass}
	for _, row := range []struct {
		results        []CaseResult
		overall        string
		pass, observed int
	}{
		{[]CaseResult{observed}, "review", 0, 1},
		{[]CaseResult{passed, observed}, "qualified", 1, 1},
		{[]CaseResult{passed, {Status: StatusObserved}}, "review", 1, 1},
		{[]CaseResult{observed, {Status: StatusUnknown}}, "review", 0, 1},
		{[]CaseResult{observed, {Status: StatusFail}}, "rejected", 0, 1},
	} {
		report := BuildReport(config, row.results)
		if report.Overall != row.overall || report.Summary.Observed != row.observed || report.Summary.Pass != row.pass {
			t.Fatal(report.Overall, report.Summary)
		}
	}
}
