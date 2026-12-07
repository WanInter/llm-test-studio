package casecodec

import (
	"encoding/json"
	"testing"

	"github.com/894x/llm-test-studio/internal/domain"
)

func TestFilesystemEvidenceGateRoundTrip(t *testing.T) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(legacyCaseFixture(t), &doc); err != nil {
		t.Fatal(err)
	}
	for _, gate := range []string{`null`, `""`, `"observation"`, `"exchange"`} {
		var definitions map[string]json.RawMessage
		if err := json.Unmarshal(doc["definitions"], &definitions); err != nil {
			t.Fatal(err)
		}
		var def map[string]json.RawMessage
		if err := json.Unmarshal(definitions["openai-chat"], &def); err != nil {
			t.Fatal(err)
		}
		def["evidence_gate"] = json.RawMessage(gate)
		raw, err := json.Marshal(def)
		if err != nil {
			t.Fatal(err)
		}
		definitions["openai-chat"] = raw
		doc["definitions"], err = json.Marshal(definitions)
		if err != nil {
			t.Fatal(err)
		}
		input, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		c, err := DecodeFilesystemCase("case.json", input)
		if gate == `null` || gate == `""` {
			if err == nil {
				t.Fatalf("accepted %s", gate)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		output, err := EncodeFilesystemCase(c)
		if err != nil {
			t.Fatal(err)
		}
		reopened, err := DecodeFilesystemCase("roundtrip.json", output)
		if err != nil {
			t.Fatal(err)
		}
		spec, err := reopened.SpecFor(domain.ProtocolOpenAIChat)
		if err != nil || `"`+spec.EvidenceGate+`"` != gate || reopened.Revision != c.Revision {
			t.Fatal(gate, spec.EvidenceGate, err)
		}
	}
}
