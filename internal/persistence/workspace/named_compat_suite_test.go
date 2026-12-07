package workspace

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/894x/llm-test-studio/internal/application/runs"
	"github.com/894x/llm-test-studio/internal/credentials"
	"github.com/894x/llm-test-studio/internal/domain"
	"github.com/894x/llm-test-studio/internal/protocol"
	"github.com/894x/llm-test-studio/internal/testspec"
)

func TestNamedCompatibilityQuickTaskIncludesAllPublishedGroups(t *testing.T) {
	ctx := t.Context()
	repository, err := OpenCatalog(t.TempDir(), CatalogOptions{})
	if err != nil {
		t.Fatal(err)
	}
	suites, err := repository.ListSuites(ctx)
	if err != nil {
		t.Fatal(err)
	}
	listed := []domain.Suite{}
	for _, suite := range suites {
		if strings.Contains(suite.Key, ".named-compat.") {
			listed = append(listed, suite)
		}
	}
	if len(listed) != 1 || listed[0].Name != "Kimi-Waninter-接口兼容性 · 全量测试" {
		t.Fatalf("expected one selectable named compatibility suite, found %d", len(listed))
	}
	full := listed[0]

	// These are the Suite IDs stored in plans created with v2.0.0.
	oldIDs := []string{
		"8f4a81d7-6ac6-5fcc-8146-65867ea55044", "095275a7-5681-5b28-b8f1-7850a6d7ceef",
		"7ff3d178-e075-58c1-a955-5c100fa92ece", "1245a1b7-0584-5319-9931-9b495719e8fb",
		"37d44409-81b0-56f4-8983-07f2aaa608de", "9efbb3fa-ca3b-5dcd-b558-692d4b2fd4f9",
		"495a5823-f446-5275-baf8-20b00c276744", "445c9f87-88fd-5dcc-a876-95b778da2b1d",
	}
	members := []domain.CaseRef{}
	inputs := []domain.SuiteInput{}
	responseCases := map[string]bool{}
	for _, id := range oldIDs {
		old, err := repository.GetSuite(ctx, id)
		if err != nil {
			t.Fatalf("resolve v2.0.0 suite %s: %v", id, err)
		}
		members = append(members, old.Cases...)
		inputs = append(inputs, old.Inputs...)
		if old.Protocol == domain.ProtocolOpenAIResponses {
			for _, member := range old.Cases {
				responseCases[member.CaseID] = true
			}
		}
	}
	if len(members) != 58 || !slices.Equal(full.Cases, members) || !reflect.DeepEqual(full.Inputs, inputs) {
		t.Fatal("merged suite changed the published case order or input bindings")
	}

	preparer, err := runs.NewPreparer(runs.PreparationDependencies{
		Repository: Runtime{Catalog: repository}, QuickTasks: repository,
		Credentials: credentials.NewMemoryStore(), Clock: &filesystemRuntimeClock{next: full.CreatedAt},
		Environment: func() domain.EnvironmentSnapshot {
			return domain.EnvironmentSnapshot{
				OS: "linux", Arch: "amd64", Region: "local", NetworkEgress: "direct",
				AppVersion: "test", EngineVersion: "test",
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(preparer.Close)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if string(body["model"]) != `"test"` || r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("suite member lost the selected model or credential")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/gateway" + protocol.OpenAIChatPath:
			if body["messages"] == nil {
				t.Error("Chat endpoint received a non-Chat body")
			}
			// Supply the references needed to render the next tool-history request.
			io.WriteString(w, `{"choices":[{"message":{
				"content":"OK","reasoning_content":"fixture","tool_calls":[{"id":"call_1"}]
			}}]}`)
		case "/gateway" + protocol.OpenAIResponsesPath:
			if body["input"] == nil {
				t.Error("Responses endpoint received a non-Responses body")
			}
			switch {
			case string(body["background"]) == "true":
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: "+`{"type":"response.created","response":{"id":"r1"}}`+"\n\n")
				io.WriteString(w, "data: "+`{"type":"response.completed","response":{"id":"r1",`+
					`"background":true,"status":"completed","output":[{"type":"message",`+
					`"content":[{"type":"output_text","text":"BLUE"}]}]}}`+"\n\n")
			case body["tools"] != nil:
				io.WriteString(w, `{"status":"completed","output":[{"type":"function_call",
					"namespace":"fixture_registry","name":"lookup_label","call_id":"c1","arguments":"{\"label\":\"cerulean\"}"}]}`)
			default:
				io.WriteString(w, `{"status":"completed","output":[{"type":"compaction","encrypted_content":"fixture"}]}`)
			}
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	prepared, lease, err := preparer.BuildQuickTask(ctx, runs.QuickTaskCommand{
		SuiteID: full.ID, Model: "test", RequestTimeoutSeconds: 30,
		BaseURL: server.URL + "/gateway/v1/chat/completions", APIKey: "test-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	entries := prepared.Snapshot.Entries
	if len(entries) != 1 || len(entries[0].CaseDefinitions) != len(members) {
		t.Fatal("expected one quick-task entry containing every case")
	}
	run, err := domain.NewRun(prepared.Meta, prepared.PlanID, prepared.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	entry := entries[0]
	executor := runs.NewProtocolExecutor(server.Client().Transport)
	seen := map[string]bool{}
	requests := map[string]int{}
	err = executor.Execute(ctx, runs.ExecutionRequest{
		Run: run, Entry: entry, Cases: entry.CaseDefinitions, Credential: lease,
	}, func(result runs.ResultDraft) error {
		if seen[result.CaseID] || result.Observation == nil || len(result.Observation.Exchanges) == 0 {
			return fmt.Errorf("duplicate or unexecuted case %s", result.CaseID)
		}
		seen[result.CaseID] = true
		path := protocol.OpenAIChatPath
		if responseCases[result.CaseID] {
			path = protocol.OpenAIResponsesPath
			if result.Observation.Protocol != protocol.OpenAIResponses {
				return fmt.Errorf("Responses case %s reported protocol %s", result.CaseID, result.Observation.Protocol)
			}
			if result.Verification.Status != testspec.VerdictPassed {
				return fmt.Errorf("Responses case %s: %s", result.CaseID, result.Verification.Status)
			}
		}
		for _, exchange := range result.Observation.Exchanges {
			if exchange.Path != path {
				return fmt.Errorf("case %s used %s, want %s", result.CaseID, exchange.Path, path)
			}
			requests[path]++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 58 || requests[protocol.OpenAIChatPath] != 95 || requests[protocol.OpenAIResponsesPath] != 3 {
		t.Fatalf("executed %d cases: %v", len(seen), requests)
	}
}
