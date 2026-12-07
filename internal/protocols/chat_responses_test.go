package protocols_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/894x/llm-test-studio/internal/domain"
	"github.com/894x/llm-test-studio/internal/protocol"
	"github.com/894x/llm-test-studio/internal/protocols"
	"github.com/894x/llm-test-studio/internal/testspec"
)

func TestChatResponsesOperationUsesNativeHTTPObservations(t *testing.T) {
	const completed = `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":4,"output_tokens":2}}`
	const stream = `data: {"type":"response.created","response":{"status":"in_progress"}}

data: {"type":"response.output_item.added","output_index":0,"item":{"type":"message","content":[]}}

data: {"type":"response.content_part.added","output_index":0,"content_index":0,"part":{"type":"output_text","text":""}}

data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"ok"}

`
	const responseText = `{"id":"text","source":"response","pointer":"/output/0/content/0/text","operator":"equals","value":"ok"}`
	const streamComplete = `{"id":"done","source":"stream.completed","operator":"equals","value":true}`
	for _, test := range []struct {
		name, body, assertions string
		status, events         int
		verdict                testspec.VerdictStatus
	}{
		{name: "JSON", body: completed, assertions: responseText, status: 200, verdict: testspec.VerdictPassed},
		{name: "SSE", body: stream + `data: {"type":"response.completed","response":` + completed + "}\n\n",
			assertions: responseText + "," + streamComplete, status: 200, events: 5, verdict: testspec.VerdictPassed},
		{name: "truncated SSE", body: stream, assertions: streamComplete, status: 200, events: 4,
			verdict: testspec.VerdictFailed},
		{name: "provider rejection", body: `{"error":{"message":"private-test-api-key","code":"invalid_parameter"}}`,
			assertions: `{"id":"error","source":"response","pointer":"/error/code","operator":"equals","value":"invalid_parameter"}`,
			status:     400, verdict: testspec.VerdictPassed},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != protocol.OpenAIResponsesPath {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer private-test-api-key" {
					t.Error("missing run credential")
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["model"] != "bound-model" ||
					body["input"] != "hello" || body["stream"] != (test.events > 0) {
					t.Errorf("unexpected body %v (%v)", body, err)
				}
				if test.events > 0 {
					w.Header().Set("Content-Type", "text/event-stream")
				}
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.body)
			}))
			defer server.Close()
			client := testClient(t, server, domain.ProtocolOpenAIChat)
			spec := decodeSpec(t, fmt.Sprintf(`{
				"operation":"responses.create","inputs":{},"request":{"body":{"input":"hello","stream":%t}},
				"assertions":[%s]
			}`, test.events > 0, test.assertions))
			result, err := client.Execute(context.Background(), protocols.Execution{Spec: spec})
			if err != nil || result.Verdict.Status != test.verdict {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
			obs := result.Observation
			if obs.Protocol != protocol.OpenAIResponses || obs.Model != "bound-model" || obs.HTTPStatus == nil ||
				*obs.HTTPStatus != test.status || len(obs.Exchanges) != 1 {
				t.Fatalf("unexpected observation: %+v", obs)
			}
			exchange := obs.Exchanges[0]
			if len(exchange.Events) != test.events || len(exchange.Response) == 0 ||
				!strings.Contains(string(exchange.RequestBody), "bound-model") {
				t.Fatalf("unexpected exchange: %+v", exchange)
			}
			if test.events == 0 && obs.StreamCompleted != nil {
				t.Fatal("non-SSE response reported stream completion")
			}
			if test.events > 0 {
				wantComplete := test.verdict == testspec.VerdictPassed
				if obs.StreamCompleted == nil || *obs.StreamCompleted != wantComplete ||
					exchange.StreamCompleted == nil || *exchange.StreamCompleted != wantComplete {
					t.Fatalf("unexpected stream terminal state: %+v", obs)
				}
				incomplete := slices.ContainsFunc(obs.Issues, func(issue testspec.Issue) bool {
					return issue.Code == "stream_incomplete"
				})
				if incomplete == wantComplete {
					t.Fatalf("unexpected stream issues: %+v", obs.Issues)
				}
			}
			if test.status == 200 && test.verdict == testspec.VerdictPassed &&
				(obs.Text == nil || *obs.Text != "ok" || obs.Metrics["prompt_tokens"] != 4 ||
					obs.Metrics["completion_tokens"] != 2 || len(obs.Issues) != 0) {
				t.Fatalf("native Responses observation lost: %+v", obs)
			}
			raw, err := json.Marshal(result)
			if err != nil || strings.Contains(string(raw), "private-test-api-key") {
				t.Fatal("result did not serialize safely")
			}
		})
	}
}

func TestChatResponsesOperationRejectsFileInputsBeforeTransport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("file inputs reached the HTTP transport")
	}))
	defer server.Close()
	client := testClient(t, server, domain.ProtocolOpenAIChat)
	spec := decodeSpec(t, fileSpecJSON)
	spec.Operation = protocol.OperationResponsesCreate
	_, err := client.Execute(context.Background(), protocols.Execution{Spec: spec})
	if !errors.Is(err, testspec.ErrFileInputsUnsupported) {
		t.Fatalf("error = %v, want ErrFileInputsUnsupported", err)
	}
}
