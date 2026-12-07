package testspec

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	GateExchange    = "exchange"
	GateObservation = "observation"
)

// Evaluate runs a new execution's authored policy. Stored verdicts are data,
// not inputs to this evaluator.
func (spec Spec) Evaluate(observation Observation) Verdict {
	if spec.EvidenceGate == "" {
		return Evaluate(spec.Assertions, observation)
	}
	steps := []string{"initial"}
	if spec.Workflow != nil {
		for _, step := range spec.Workflow.Steps {
			steps = append(steps, step.ID)
		}
	}
	gate := exchangeEvidence{
		blocked:              make([]bool, len(steps)),
		requestPrerequisites: spec.EvidenceGate == GateExchange && spec.Workflow == nil,
	}
	indices := make(map[string]int, len(steps))
	for i, step := range steps {
		indices[step] = i
		gate.blocked[i] = i >= len(observation.Exchanges) || unavailableExchange(observation.Exchanges[i])
	}
	for _, issue := range observation.Issues {
		i, found := indices[issue.Stage]
		if !found && len(steps) != 1 {
			continue
		}
		switch issue.Code {
		case "timeout", "cancelled", "transport_error", "response_read_failed", "stream_read_failed", "fixture_unavailable":
			gate.blocked[i] = true
		}
	}
	for _, blocked := range gate.blocked {
		gate.anyBlocked = gate.anyBlocked || blocked
	}
	if spec.EvidenceGate == GateObservation && gate.anyBlocked {
		verdict := Verdict{Status: VerdictIndeterminate, Assertions: []AssertionResult{}}
		for i, blocked := range gate.blocked {
			if blocked {
				verdict.Assertions = append(verdict.Assertions, AssertionResult{
					ID: steps[i], Source: "requests", Pointer: "/" + strconv.Itoa(i),
					Status: VerdictIndeterminate, Reason: "evidence_unavailable",
				})
			}
		}
		return verdict
	}
	filtered := []Issue{}
	for _, issue := range observation.Issues {
		i, found := indices[issue.Stage]
		if !gate.blocked[i] || (!found && len(steps) != 1) {
			filtered = append(filtered, issue)
		}
	}
	observation.Issues = filtered
	gate.hasUsableIssue = len(filtered) > 0
	verdict := evaluate(spec.Assertions, evaluation{Observation: observation, gate: &gate})
	if spec.EvidenceGate == GateObservation {
		if verdict.Status == VerdictPassed || verdict.Status == VerdictNotApplicable {
			return Verdict{Status: VerdictNotApplicable, Assertions: []AssertionResult{}}
		}
		verdict.Status = VerdictIndeterminate
	}
	return verdict
}

func unavailableExchange(exchange Exchange) bool {
	if exchange.HTTPStatus == nil {
		return true
	}
	status := *exchange.HTTPStatus
	switch {
	case status == 401 || status == 403 || status == 429 || status >= 500 && status < 600:
		return true
	case status == 400 || status == 422:
		// Only explicit machine-readable fixture failures qualify. URL rejection,
		// missing audio providers and free-form error messages remain evidence.
		var body struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(exchange.Response, &body) == nil {
			return body.Error.Code == "fixture_unavailable" || body.Error.Code == "fixture_not_found" || body.Error.Code == "fixture_expired"
		}
	}
	return false
}

type exchangeEvidence struct {
	requestPrerequisites bool
	blocked              []bool
	anyBlocked           bool
	hasUsableIssue       bool
}

func (assertion Assertion) eachExchange() bool {
	return assertion.Source == "requests" && assertion.Pointer == "" && len(assertion.Each) != 0
}

func (gate exchangeEvidence) reason(source, pointer string) string {
	blocked := gate.blocked[len(gate.blocked)-1]
	switch source {
	case "item":
		return "" // The collection's source has already been gated.
	case "issues":
		blocked = gate.anyBlocked && !gate.hasUsableIssue
	case "requests":
		part, _, _ := strings.Cut(strings.TrimPrefix(pointer, "/"), "/")
		i, err := strconv.Atoi(part)
		if err != nil || i < 0 || i >= len(gate.blocked) {
			blocked = gate.anyBlocked
		} else {
			blocked = gate.blocked[i]
		}
	}
	if blocked {
		return "evidence_unavailable"
	}
	return ""
}
