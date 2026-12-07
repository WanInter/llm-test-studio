package jobcontract

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/894x/llm-test-studio/internal/domain"
)

func TestChatResponsesOperationRequiresCapabilityOnlyWhenSelected(t *testing.T) {
	const native = `{"inputs":{},"request":{"body":{"input":"hi"}},"assertions":[]}`
	const routed = `{"operation":"responses.create","inputs":{},"request":{"body":{"input":"hi"}},"assertions":[]}`
	legacy := completeTaskCapabilities()
	legacy.Protocols = append(legacy.Protocols, string(domain.ProtocolOpenAIResponses))
	legacy.Features = slices.DeleteFunc(legacy.Features, func(feature string) bool {
		return feature == FeatureOpenAIChatResponsesCreate
	})
	for _, kind := range []Kind{KindRun, KindComparison} {
		t.Run(string(kind), func(t *testing.T) {
			spec := comparisonSpec(t, 2)
			if kind == KindRun {
				run := preparedRunFixture(t)
				spec.Kind, spec.Spec = KindRun, Payload{Run: &run}
			}
			if !legacy.SupportsJob(spec) {
				t.Fatal("ordinary Chat requires the new capability")
			}
			for _, run := range spec.PreparedRuns() {
				entry := &run.Snapshot.Entries[0]
				entry.CaseDefinitions[0].Definitions[domain.ProtocolOpenAIResponses] = json.RawMessage(native)
				entry.CaseDefinitions[0].Definitions[domain.ProtocolOpenAIChat] = json.RawMessage(routed)
			}
			assertConfiguredFeatureRequired(t, spec, FeatureOpenAIChatResponsesCreate)
		})
	}
	run := preparedRunFixture(t)
	selected := domain.ProtocolOpenAIResponses
	run.Snapshot.Channel.Protocol = selected
	run.Snapshot.Model.Protocol = selected
	run.Snapshot.PlanDocument.Protocol = selected
	run.Snapshot.Mapping.Protocols = []domain.Protocol{selected}
	entry := &run.Snapshot.Entries[0]
	entry.Suite.Protocol = selected
	entry.CaseDefinitions[0].Definitions = domain.ProtocolDefinitions{
		selected: json.RawMessage(native), domain.ProtocolOpenAIChat: json.RawMessage(routed),
	}
	spec := comparisonSpec(t, 2)
	spec.Kind, spec.Spec = KindRun, Payload{Run: &run}
	if err := spec.Validate(); err != nil {
		t.Fatal(err)
	}
	if !legacy.SupportsJob(spec) {
		t.Fatal("native Responses requires the new capability due to an unselected Chat definition")
	}
}
