package testspec

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestDecodeEvidenceGate(t *testing.T) {
	for _, field := range []string{`"evidence_gate":null,`, `"evidence_gate":"",`, `"evidence_gate":{},`, `"Evidence_Gate":"observation",`, "", `"evidence_gate":"observation",`} {
		raw := fmt.Sprintf(`{%s"inputs":{},"request":{"body":{}},"assertions":[]}`, field)
		_, err := Decode(json.RawMessage(raw))
		valid := field == "" || field == `"evidence_gate":"observation",`
		if (err == nil) != valid {
			t.Errorf("field=%s err=%v", field, err)
		}
	}
}

func TestSingleExchangeWirePrerequisite(t *testing.T) {
	spec, err := Decode(json.RawMessage(`{"evidence_gate":"exchange","inputs":{},"request":{"body":{}},"assertions":[
		{"id":"answer","source":"text","operator":"equals","value":"correct"},
		{"id":"wire","source":"request","pointer":"/url","operator":"regex","value":"^https://","failure_status":"indeterminate"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	status := 200
	for _, row := range []struct {
		wire, answer string
		want         VerdictStatus
	}{
		{`{"url":"https://media.test/sample"}`, "correct", VerdictPassed},
		{`{"url":"https://media.test/sample"}`, "wrong", VerdictFailed},
		{`{"url":"data:image/png;base64,AA=="}`, "correct", VerdictIndeterminate},
		{`{"url":"data:image/png;base64,AA=="}`, "wrong", VerdictIndeterminate},
		{"", "wrong", VerdictIndeterminate},
	} {
		obs := Observation{Exchanges: []Exchange{{HTTPStatus: &status, RequestBody: json.RawMessage(row.wire)}}, Text: &row.answer}
		got := spec.Evaluate(obs)
		if got.Status != row.want {
			t.Fatalf("%+v: %+v", row, got)
		}
		for _, check := range got.Assertions {
			if check.ID == "wire" && len(check.Actual) != 0 {
				t.Fatal("request precondition echoed the wire input into its verdict")
			}
		}
		if row.want == VerdictIndeterminate {
			if !HasEvidenceGap(got) || len(got.Assertions) != 1 || got.Assertions[0].ID != "wire" {
				t.Fatal(got)
			}
		} else if len(got.Assertions) != 2 || got.Assertions[0].ID != "answer" || got.Assertions[1].ID != "wire" {
			t.Fatal(got)
		}
	}
	wrong := "wrong"
	entry := Exchange{HTTPStatus: &status, RequestBody: json.RawMessage(`{}`)}
	obs := Observation{Exchanges: []Exchange{entry}, Text: &wrong}
	legacy := spec
	legacy.EvidenceGate = ""
	if got := legacy.Evaluate(obs); got.Status != VerdictFailed {
		t.Fatalf("legacy changed: %+v", got)
	}
	spec.Workflow = &Workflow{Mode: "sequence", Steps: []Step{{ID: "next"}}}
	obs.Exchanges = append(obs.Exchanges, entry)
	if got := spec.Evaluate(obs); got.Status != VerdictFailed {
		t.Fatalf("sequence changed: %+v", got)
	}
}

func TestEmptyObservationGateRequiresEveryExchange(t *testing.T) {
	spec := Spec{EvidenceGate: GateObservation, Assertions: []Assertion{}, Workflow: &Workflow{Mode: "sequence", Steps: []Step{{ID: "second"}}}}
	for _, codes := range [][]int{{}, {200}, {401, 200}, {400, 503}, {429, 0}, {400, 200}} {
		obs := Observation{}
		for _, code := range codes {
			entry := Exchange{}
			if code != 0 {
				entry.HTTPStatus = &code
			}
			obs.Exchanges = append(obs.Exchanges, entry)
		}
		got := spec.Evaluate(obs)
		if len(codes) == 2 && codes[1] == 200 && codes[0] == 400 {
			if got.Status != VerdictNotApplicable || len(got.Assertions) != 0 {
				t.Fatal(codes, got)
			}
		} else if got.Status != VerdictIndeterminate || !HasEvidenceGap(got) {
			t.Fatal(codes, got)
		}
		if got := (Spec{}).Evaluate(obs); got.Status != VerdictNotApplicable {
			t.Fatal("legacy", got)
		}
	}
}

func TestExchangeEvidenceGate(t *testing.T) {
	spec, err := Decode(json.RawMessage(`{"evidence_gate":"exchange","inputs":{},"request":{"body":{}},"workflow":{"mode":"sequence","steps":[{"id":"second","request":{"body":{}}}]},"assertions":[{"id":"issues","source":"issues","operator":"length_equals","value":0},{"id":"both","all":[{"id":"positive","source":"requests","pointer":"/0/http_status","operator":"equals","value":200},{"id":"negative","source":"requests","pointer":"/1/http_status","operator":"equals","value":400}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		first, second int
		body          string
		issues        []Issue
		want          VerdictStatus
	}{
		{200, 400, `{}`, nil, VerdictPassed},
		{401, 400, `{}`, nil, VerdictIndeterminate},
		{403, 400, `{}`, nil, VerdictIndeterminate},
		{200, 429, `{}`, nil, VerdictIndeterminate},
		{502, 400, `{}`, []Issue{{Stage: "initial", Code: "invalid_json"}}, VerdictIndeterminate},
		{502, 200, `{}`, nil, VerdictFailed},
		{400, 429, `{"error":{"message":"public URL not supported"}}`, nil, VerdictFailed},
		{400, 500, `{"error":{"code":"no_audio_provider"}}`, nil, VerdictFailed},
		{400, 400, `{"error":{"code":"fixture_expired"}}`, nil, VerdictIndeterminate},
		{400, 400, `{"error":{"message":"fixture_expired"}}`, nil, VerdictFailed},
		{200, 0, `{}`, nil, VerdictIndeterminate},
		{400, 0, `{}`, nil, VerdictFailed},
		{200, 400, `{}`, []Issue{{Stage: "initial", Code: "response_read_failed"}}, VerdictIndeterminate},
		{200, 500, `{}`, []Issue{{Stage: "initial", Code: "invalid_json"}}, VerdictFailed},
	} {
		exchanges := []Exchange{{HTTPStatus: &tt.first, Response: json.RawMessage(tt.body)}}
		if tt.second != 0 {
			exchanges = append(exchanges, Exchange{HTTPStatus: &tt.second})
		}
		observed := Observation{Exchanges: exchanges, Issues: tt.issues}
		if got := spec.Evaluate(observed); got.Status != tt.want {
			t.Errorf("%+v: got %+v", tt, got)
		}
	}
}

func TestEvidenceGateObservationAndLegacy(t *testing.T) {
	spec, err := Decode(json.RawMessage(`{"evidence_gate":"observation","inputs":{},"request":{"body":{}},"assertions":[{"id":"fingerprint","source":"response","pointer":"/system_fingerprint","operator":"non_empty","transform":"trim","failure_status":"indeterminate"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	status := 200
	obs := Observation{Exchanges: []Exchange{{HTTPStatus: &status}}}
	for _, body := range []string{`{}`, `{"system_fingerprint":null}`, `{"system_fingerprint":"  "}`, `{"system_fingerprint":1}`} {
		obs.Response = json.RawMessage(body)
		if got := spec.Evaluate(obs); got.Status != VerdictIndeterminate {
			t.Fatal(body, got)
		}
	}
	obs.Response = json.RawMessage(`{"system_fingerprint":"sample"}`)
	if got := spec.Evaluate(obs); got.Status != VerdictNotApplicable || len(got.Assertions) != 0 {
		t.Fatal(got)
	}
	status = 503
	if got := spec.Evaluate(obs); got.Status != VerdictIndeterminate {
		t.Fatal(got)
	}
	spec.EvidenceGate = ""
	if got := spec.Evaluate(obs); got.Status != VerdictPassed {
		t.Fatalf("legacy assertion changed: %+v", got)
	}
	spec.EvidenceGate = "unrecognized"
	if spec.Validate() == nil {
		t.Fatal("unrecognized gate accepted")
	}
	spec.Assertions = []Assertion{}
	spec.EvidenceGate = GateExchange
	if spec.Validate() == nil {
		t.Fatal("mandatory empty verdict accepted")
	}
}

func TestEvidenceGateEachExchange(t *testing.T) {
	spec, err := Decode(json.RawMessage(`{"evidence_gate":"exchange","inputs":{},"request":{"body":{}},"workflow":{"mode":"sequence","steps":[{"id":"next","request":{"body":{}}}]},"assertions":[{"id":"all_steps","source":"requests","each":[{"id":"ok","source":"item","pointer":"/http_status","operator":"equals","value":200}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := spec.Evaluate(Observation{}); got.Status != VerdictIndeterminate {
		t.Fatal(got)
	}
	for code, want := range map[int]VerdictStatus{200: VerdictIndeterminate, 400: VerdictFailed} {
		obs := Observation{Exchanges: []Exchange{{HTTPStatus: &code}}}
		if got := spec.Evaluate(obs); got.Status != want {
			t.Fatal(code, got)
		}
	}
}
