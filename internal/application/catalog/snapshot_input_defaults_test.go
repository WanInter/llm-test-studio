package catalog

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/894x/llm-test-studio/internal/domain"
)

func TestQuickCaseOptionsKeepOnlyDeclaredValues(t *testing.T) {
	defaults, operations, err := quickCaseOptions([]TestCaseSummary{
		{ID: "declared", Definitions: domain.ProtocolDefinitions{
			domain.ProtocolOpenAIChat:      json.RawMessage(`{"inputs":{"flag":{"default":false},"empty":{"default":null},"bare":{"type":"string"}},"request":{"body":{}}}`),
			domain.ProtocolOpenAIResponses: json.RawMessage(`{"inputs":{"bare":{"type":"string"}}}`),
		}},
		{ID: "none", Definitions: domain.ProtocolDefinitions{domain.ProtocolOpenAIChat: json.RawMessage(`{"operation":"models.list","inputs":{}}`)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(defaults)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"declared":{"openai-chat":{"empty":null,"flag":false}}}`; string(encoded) != want {
		t.Fatalf("defaults = %s, want %s", encoded, want)
	}
	if len(operations) != 1 || operations["none"][domain.ProtocolOpenAIChat] != "models.list" {
		t.Fatalf("operations = %v", operations)
	}
	if _, _, err := quickCaseOptions([]TestCaseSummary{{Definitions: domain.ProtocolDefinitions{domain.ProtocolOpenAIChat: json.RawMessage(`{`)}}}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt definition error = %v", err)
	}
}
