package casebundle_test

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	casebundle "github.com/894x/llm-test-studio/data/cases"
	"github.com/894x/llm-test-studio/internal/casecodec"
	"github.com/894x/llm-test-studio/internal/domain"
	"github.com/894x/llm-test-studio/internal/jsonpointer"
	"github.com/894x/llm-test-studio/internal/protocols/openaichat"
	"github.com/894x/llm-test-studio/internal/protocols/openairesponses"
	"github.com/894x/llm-test-studio/internal/protocols/runtime"
	"github.com/894x/llm-test-studio/internal/testspec"
)

type namedContractReply struct {
	status int
	body   string
	sse    bool
}

type namedContractTransport func(runtime.Request) runtime.Response

func (send namedContractTransport) Send(_ context.Context, request runtime.Request) (runtime.Response, error) {
	return send(request), nil
}

func runNamedContract(
	t *testing.T,
	name string,
	protocol domain.Protocol,
	replies ...namedContractReply,
) testspec.Result {
	t.Helper()
	path := "named-compat/" + name + "/case.json"
	raw, err := fs.ReadFile(casebundle.Bundle, path)
	if err != nil {
		t.Fatal(err)
	}
	item, err := casecodec.DecodeFilesystemCase(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := item.SpecFor(protocol)
	if err != nil {
		t.Fatal(err)
	}
	module := runtime.Module(openaichat.New())
	if protocol == domain.ProtocolOpenAIResponses {
		module = openairesponses.New()
	}
	var index int
	observation := module.Execute(t.Context(), runtime.Execution{
		Spec: spec,
		Inputs: testspec.ResolvedInputs{
			JSONValues: map[string]json.RawMessage{}, Files: map[string]testspec.FileBinding{},
		},
		Transport: namedContractTransport(func(request runtime.Request) runtime.Response {
			if index >= len(replies) {
				t.Fatalf("unexpected request %d to %s", index, request.Path)
			}
			reply := replies[index]
			index++
			contentType := "application/json"
			if reply.sse {
				contentType = "text/event-stream"
			}
			return runtime.Response{
				Started: time.Now(),
				HTTP: &http.Response{
					StatusCode: reply.status,
					Header:     http.Header{"Content-Type": []string{contentType}},
					Body:       io.NopCloser(strings.NewReader(reply.body)),
				},
			}
		}),
	})
	if index != len(replies) {
		t.Fatalf("sent %d requests, wanted %d; issues: %+v", index, len(replies), observation.Issues)
	}
	return testspec.Result{Observation: observation, Verdict: spec.Evaluate(observation)}
}

func TestKimi31NamedToolChoiceRequiresTargetedParameterError(t *testing.T) {
	const paramError = `{"error":{"type":"invalid_request_error","param":"tool_choice",` +
		`"message":"Specifying a named function with tool_choice is not supported for this model"}}`
	const docError = `{"error":{"type":"invalid_request_error",` +
		`"message":"tool_choice 'specified' is incompatible with thinking enabled"}}`
	for _, sample := range []struct {
		name, body string
		status     int
		passed     bool
	}{
		{name: "gateway error with param", status: 400, body: paramError, passed: true},
		{name: "documented message", status: 422, body: docError, passed: true},
		{name: "accepted", status: 200, body: `{"choices":[]}`},
		{name: "authentication", status: 401, body: paramError},
		{name: "limit", status: 429, body: paramError},
		{name: "server", status: 503, body: paramError},
		{name: "unstructured", status: 400, body: `{"message":"tool_choice incompatible with thinking"}`},
		{
			name: "not a parameter error", status: 400,
			body: strings.Replace(paramError, "invalid_request_error", "server_error", 1),
		},
		{
			name: "different field", status: 400,
			body: strings.Replace(paramError, `"param":"tool_choice"`, `"param":"tools"`, 1),
		},
	} {
		t.Run(sample.name, func(t *testing.T) {
			result := runNamedContract(t, "tool_choice_function", domain.ProtocolOpenAIChat, namedContractReply{
				status: sample.status, body: sample.body,
			})
			if (result.Verdict.Status == testspec.VerdictPassed) != sample.passed {
				t.Fatalf("unexpected verdict: %+v", result.Verdict)
			}
			switch sample.status {
			case 401, 429, 503:
				if !testspec.HasEvidenceGap(result.Verdict) {
					t.Fatalf("unavailable parameter evidence: %+v", result.Verdict)
				}
			}
			assertNamedRequest(t, result.Observation.Exchanges[0], "/tool_choice/function/name", "lookup_label")
		})
	}
}

func TestKimi31NamedStrictSchemaVisibleAnswerSemantics(t *testing.T) {
	const valid = `{"item":"apricot","count":12}`
	const withExtra = `{"item":"apricot","count":12,"note":"fresh"}`
	const invalidSchema = `{"error":{"type":"invalid_request_error",` +
		`"message":"Invalid request: response_format.json_schema.schema must be an object"}}`
	for _, sample := range []struct {
		name, answer, finish string
		allowExtra, closed   bool
	}{
		{name: "exact fixture", answer: valid, finish: "stop", allowExtra: true, closed: true},
		{name: "extra field", answer: withExtra, finish: "stop", allowExtra: true},
		{name: "incorrect field type", answer: `{"item":"apricot","count":"12"}`, finish: "stop"},
		{name: "incorrect enum", answer: `{"item":"peach","count":12}`, finish: "stop"},
		{name: "incorrect value", answer: `{"item":"apricot","count":13}`, finish: "stop"},
		{name: "missing required", answer: `{"item":"apricot"}`, finish: "stop"},
		{name: "markdown", answer: "```json\n" + valid + "\n```", finish: "stop"},
		{name: "trailing text", answer: valid + " done", finish: "stop"},
		{name: "truncated", answer: valid, finish: "length"},
	} {
		t.Run(sample.name, func(t *testing.T) {
			const schemaPath = "/response_format/json_schema/schema"
			completion := namedContractReply{status: 200, body: `{"choices":[{"finish_reason":` +
				strconv.Quote(sample.finish) + `,"message":{"reasoning_content":` + strconv.Quote(valid) +
				`,"content":` + strconv.Quote(sample.answer) + `}}]}`}
			open := runNamedContract(t, "json_schema_strict", domain.ProtocolOpenAIChat, completion)
			if (open.Verdict.Status == testspec.VerdictPassed) != sample.allowExtra {
				t.Fatalf("omitted additionalProperties: %+v", open.Verdict)
			}
			if _, found := namedRequestValue(t, open.Observation.Exchanges[0], schemaPath+"/additionalProperties"); found {
				t.Fatal("open schema did not omit additionalProperties")
			}
			closed := runNamedContract(
				t, "json_schema_strict_with_no_additional", domain.ProtocolOpenAIChat,
				namedContractReply{status: 400, body: invalidSchema}, completion,
			)
			if (closed.Verdict.Status == testspec.VerdictPassed) != sample.closed {
				t.Fatalf("additionalProperties false: %+v", closed.Verdict)
			}
			assertNamedRequest(t, closed.Observation.Exchanges[0], schemaPath, "not an object")
			assertNamedRequest(t, closed.Observation.Exchanges[1], schemaPath+"/additionalProperties", false)
		})
	}
	for _, admission := range []namedContractReply{
		{status: 200, body: `{"choices":[]}`},
		{status: 400, body: `{"error":{"type":"invalid_request_error","message":"bad model"}}`},
		{status: 429, body: invalidSchema},
	} {
		validOutput := namedContractReply{status: 200, body: `{"choices":[{"finish_reason":"stop",` +
			`"message":{"content":` + strconv.Quote(valid) + `}}]}`}
		result := runNamedContract(
			t, "json_schema_strict_with_no_additional", domain.ProtocolOpenAIChat, admission, validOutput,
		)
		want := testspec.VerdictFailed
		if admission.status == 429 {
			want = testspec.VerdictIndeterminate
		}
		if result.Verdict.Status != want {
			t.Fatalf("step 1 masked step 0 (%+v): %+v", admission, result.Verdict)
		}
	}
	for _, sample := range []struct {
		name  string
		reply namedContractReply
		want  testspec.VerdictStatus
	}{
		{
			name: "null content",
			reply: namedContractReply{status: 200, body: `{"choices":[{"finish_reason":"stop",` +
				`"message":{"content":null}}]}`},
			want: testspec.VerdictFailed,
		},
		{
			name:  "missing content",
			reply: namedContractReply{status: 200, body: `{"choices":[{"finish_reason":"stop","message":{}}]}`},
			want:  testspec.VerdictFailed,
		},
		{
			name:  "authentication unavailable",
			reply: namedContractReply{status: 401, body: `{"error":{"message":"unauthorized"}}`},
			want:  testspec.VerdictIndeterminate,
		},
		{
			name:  "rate limited",
			reply: namedContractReply{status: 429, body: `{"error":{"message":"rate limited"}}`},
			want:  testspec.VerdictIndeterminate,
		},
	} {
		t.Run(sample.name, func(t *testing.T) {
			open := runNamedContract(t, "json_schema_strict", domain.ProtocolOpenAIChat, sample.reply)
			closed := runNamedContract(
				t, "json_schema_strict_with_no_additional", domain.ProtocolOpenAIChat,
				namedContractReply{status: 400, body: invalidSchema}, sample.reply,
			)
			for name, result := range map[string]testspec.Result{"open schema": open, "closed schema": closed} {
				if result.Verdict.Status != sample.want {
					t.Errorf("%s: verdict = %s, want %s", name, result.Verdict.Status, sample.want)
				}
				if testspec.HasEvidenceGap(result.Verdict) != (sample.want == testspec.VerdictIndeterminate) {
					t.Errorf("%s: unexpected evidence gap decision: %+v", name, result.Verdict)
				}
			}
		})
	}
}

func TestKimi31NamedNamespaceRequiresOneCompleteCallItem(t *testing.T) {
	const call = `{"type":"function_call","namespace":"fixture_registry","name":"lookup_label",` +
		`"call_id":"c_1","arguments":"{\"label\":\"cerulean\"}"}`
	const doesNotMatch = `{"type":"function_call","name":"lookup_label",` +
		`"call_id":"c_1","arguments":"{\"label\":\"cerulean\"}"}`
	wrap := func(items string) string { return `{"status":"completed","output":[` + items + `]}` }
	for _, mode := range []domain.Protocol{domain.ProtocolOpenAIChat, domain.ProtocolOpenAIResponses} {
		t.Run(string(mode), func(t *testing.T) {
			for _, sample := range []struct {
				name, body string
				status     int
				passed     bool
			}{
				{name: "actual call", status: 200, body: wrap(call), passed: true},
				{name: "legal namespace rejected", status: 400, body: `{"error":{"message":"function name is invalid"}}`},
				{name: "ordinary call", status: 200, body: wrap(doesNotMatch)},
				{name: "empty id", status: 200, body: wrap(strings.Replace(call, `"c_1"`, `"  "`, 1))},
				{name: "wrong label", status: 200, body: wrap(strings.Replace(call, "cerulean", "blue", 1))},
				{name: "fields split across items", status: 200, body: wrap(doesNotMatch +
					`,{"type":"function_call","namespace":"fixture_registry","name":"other"}`)},
				{name: "prose", status: 200, body: wrap(`{"type":"message","content":[` +
					`{"type":"output_text","text":"fixture_registry lookup_label cerulean"}]}`)},
			} {
				t.Run(sample.name, func(t *testing.T) {
					result := runNamedContract(t, "tool_namespace", mode, namedContractReply{
						status: sample.status, body: sample.body,
					})
					want := testspec.VerdictFailed
					if sample.passed {
						want = testspec.VerdictPassed
					}
					if result.Verdict.Status != want {
						t.Fatalf("unexpected verdict: %+v", result.Verdict)
					}
					exchange := result.Observation.Exchanges[0]
					if exchange.Path != "/v1/responses" {
						t.Fatalf("request path = %q", exchange.Path)
					}
					assertNamedRequest(t, exchange, "/tools/0/name", "fixture_registry")
					assertNamedRequest(t, exchange, "/tools/0/tools/0/name", "lookup_label")
				})
			}
		})
	}
}

const namedBlueChoice = `"choices":[{"message":{"role":"assistant","content":"BLUE"},"finish_reason":"stop"}]`

func TestKimi31NamedFingerprintRequiresNonblankString(t *testing.T) {
	for _, sample := range []struct {
		name, body string
		status     int
		passed     bool
	}{
		{
			name: "actual fingerprint", status: 200, passed: true,
			body: `{` + namedBlueChoice + `,"system_fingerprint":"fp_fixture"}`,
		},
		{name: "rejected", status: 400, body: `{"error":{"message":"unsupported"}}`},
		{name: "no Chat answer", status: 200, body: `{"system_fingerprint":"fp_fixture"}`},
		{name: "missing", status: 200, body: `{` + namedBlueChoice + `}`},
		{name: "null", status: 200, body: `{` + namedBlueChoice + `,"system_fingerprint":null}`},
		{name: "empty", status: 200, body: `{` + namedBlueChoice + `,"system_fingerprint":""}`},
		{name: "whitespace", status: 200, body: `{` + namedBlueChoice + `,"system_fingerprint":" \t"}`},
		{name: "number", status: 200, body: `{` + namedBlueChoice + `,"system_fingerprint":7}`},
	} {
		t.Run(sample.name, func(t *testing.T) {
			result := runNamedContract(
				t, "openai_sdk_fingerprint", domain.ProtocolOpenAIChat,
				namedContractReply{status: sample.status, body: sample.body},
			)
			assertNamedCompatibilityVerdict(t, result, sample.passed)
		})
	}
}

func TestKimi31NamedConversationRequiresChatCompletion(t *testing.T) {
	for _, sample := range []struct {
		name, body string
		status     int
		passed     bool
	}{
		{name: "answered", status: 200, body: `{` + namedBlueChoice + `}`, passed: true},
		{name: "rejected", status: 400, body: `{"error":{"message":"unsupported extension"}}`},
		{name: "acknowledged only", status: 200, body: `{"conversation_request_id":"named-compat-trace-01"}`},
		{name: "wrong answer", status: 200, body: `{` + strings.Replace(namedBlueChoice, "BLUE", "RED", 1) + `}`},
		{name: "truncated", status: 200, body: `{` + strings.Replace(namedBlueChoice, `"stop"`, `"length"`, 1) + `}`},
	} {
		t.Run(sample.name, func(t *testing.T) {
			result := runNamedContract(
				t, "params_conversation_request_id", domain.ProtocolOpenAIChat,
				namedContractReply{status: sample.status, body: sample.body},
			)
			assertNamedCompatibilityVerdict(t, result, sample.passed)
			assertNamedRequest(
				t, result.Observation.Exchanges[0], "/conversation_request_id", "named-compat-trace-01",
			)
		})
	}
}

func TestKimi31NamedResponsesBackgroundRequiresCompletedBackgroundStream(t *testing.T) {
	const created = "event: response.created\n" +
		`data: {"type":"response.created","response":{"id":"resp_fixture","status":"in_progress","background":true}}` +
		"\n\n"
	const terminal = `{"id":"resp_fixture","status":"completed","background":true,"output":[` +
		`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"BLUE"}]}]}`
	const completed = "event: response.completed\n" +
		`data: {"type":"response.completed","response":` + terminal + "}\n\n"
	for _, mode := range []domain.Protocol{domain.ProtocolOpenAIChat, domain.ProtocolOpenAIResponses} {
		for _, sample := range []struct {
			name   string
			reply  namedContractReply
			passed bool
		}{
			{
				name: "background stream", passed: true,
				reply: namedContractReply{status: 200, body: created + completed, sse: true},
			},
			{
				name:  "rejected",
				reply: namedContractReply{status: 400, body: `{"error":{"message":"unsupported extension"}}`},
			},
			{name: "JSON only", reply: namedContractReply{status: 200, body: terminal}},
			{name: "created only", reply: namedContractReply{status: 200, body: created, sse: true}},
			{name: "foreground stream", reply: namedContractReply{
				status: 200, sse: true,
				body: strings.ReplaceAll(created+completed, `"background":true`, `"background":false`),
			}},
			{name: "foreground creation", reply: namedContractReply{
				status: 200, sse: true,
				body: strings.Replace(created, `"background":true`, `"background":false`, 1) + completed,
			}},
			{name: "missing terminal flag", reply: namedContractReply{
				status: 200, sse: true,
				body: created + strings.Replace(completed, `,"background":true`, "", 1),
			}},
			{name: "mismatched IDs", reply: namedContractReply{
				status: 200, body: created + strings.Replace(completed, "resp_fixture", "resp_other", 1), sse: true,
			}},
			{name: "missing answer", reply: namedContractReply{
				status: 200, body: created + strings.Replace(completed, `"BLUE"`, `""`, 1), sse: true,
			}},
		} {
			t.Run(string(mode)+"/"+sample.name, func(t *testing.T) {
				result := runNamedContract(t, "responses_background", mode, sample.reply)
				assertNamedCompatibilityVerdict(t, result, sample.passed)
				exchange := result.Observation.Exchanges[0]
				if exchange.Path != "/v1/responses" {
					t.Fatalf("request path = %q", exchange.Path)
				}
				assertNamedRequest(t, exchange, "/background", true)
				assertNamedRequest(t, exchange, "/stream", true)
			})
		}
	}
}

func TestKimi31NamedResponsesCompactionRequiresEncryptedOutputItem(t *testing.T) {
	const item = `{"type":"compaction","encrypted_content":"fixture"}`
	wrap := func(items string) string { return `{"status":"completed","output":[` + items + `]}` }
	for _, mode := range []domain.Protocol{domain.ProtocolOpenAIChat, domain.ProtocolOpenAIResponses} {
		for _, sample := range []struct {
			name, body string
			status     int
			passed     bool
		}{
			{name: "compaction after reasoning", status: 200, body: wrap(`{"type":"reasoning"},` + item), passed: true},
			{name: "rejected", status: 400, body: `{"error":{"message":"unsupported extension"}}`},
			{name: "empty output", status: 200, body: wrap("")},
			{
				name: "ordinary message", status: 200,
				body: wrap(`{"type":"message","content":[{"type":"output_text","text":"BLUE"}]}`),
			},
			{name: "wrong item type", status: 200, body: wrap(strings.Replace(item, `"compaction"`, `"reasoning"`, 1))},
			{name: "blank ciphertext", status: 200, body: wrap(strings.Replace(item, `"fixture"`, `" "`, 1))},
			{name: "numeric ciphertext", status: 200, body: wrap(strings.Replace(item, `"fixture"`, `3`, 1))},
			{
				name: "separate items", status: 200,
				body: wrap(`{"type":"compaction"},{"type":"reasoning","encrypted_content":"fixture"}`),
			},
			{name: "incomplete", status: 200, body: strings.Replace(wrap(item), `"completed"`, `"incomplete"`, 1)},
		} {
			t.Run(string(mode)+"/"+sample.name, func(t *testing.T) {
				result := runNamedContract(
					t,
					"params_compact_type",
					mode,
					namedContractReply{status: sample.status, body: sample.body},
				)
				assertNamedCompatibilityVerdict(t, result, sample.passed)
				exchange := result.Observation.Exchanges[0]
				if exchange.Path != "/v1/responses" {
					t.Fatalf("request path = %q", exchange.Path)
				}
				assertNamedRequest(t, exchange, "/input/1/type", "compaction_trigger")
				assertNamedRequest(t, exchange, "/store", false)
			})
		}
	}
}

func assertNamedCompatibilityVerdict(t *testing.T, result testspec.Result, passed bool) {
	t.Helper()
	want := testspec.VerdictFailed
	if passed {
		want = testspec.VerdictPassed
	}
	if result.Verdict.Status != want {
		t.Fatalf("verdict = %s, want %s: %+v", result.Verdict.Status, want, result.Verdict)
	}
}

func namedRequestValue(t *testing.T, exchange testspec.Exchange, pointer string) (any, bool) {
	t.Helper()
	var body any
	if err := json.Unmarshal(exchange.RequestBody, &body); err != nil {
		t.Fatal(err)
	}
	return jsonpointer.Lookup(body, pointer)
}

func assertNamedRequest(t *testing.T, exchange testspec.Exchange, pointer string, want any) {
	t.Helper()
	if got, found := namedRequestValue(t, exchange, pointer); !found || got != want {
		t.Fatalf("request %s = %v, want %v", pointer, got, want)
	}
}
