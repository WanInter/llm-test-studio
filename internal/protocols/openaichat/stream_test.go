package openaichat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	casebundle "github.com/894x/llm-test-studio/data/cases"
	"github.com/894x/llm-test-studio/internal/protocol"
	"github.com/894x/llm-test-studio/internal/protocols/runtime"
	"github.com/894x/llm-test-studio/internal/testspec"
)

func TestExecuteStreamNullTextDeltas(t *testing.T) {
	// Match the content-or-reasoning check in the built-in stream integrity case.
	assertions := []testspec.Assertion{{ID: "stream-output", Any: []testspec.Assertion{
		{ID: "visible", Source: "text", Operator: "non_empty", Transform: "trim"},
		{ID: "reasoning", Source: "response", Pointer: "/choices/0/message/reasoning_content",
			Operator: "non_empty", Transform: "trim"},
	}}}
	for _, test := range []struct {
		name          string
		deltas        []string
		finishDelta   string
		wantMessage   string
		wantText      string
		wantReasoning float64
		wantVerdict   testspec.VerdictStatus
	}{
		{
			name:          "reasoning only",
			deltas:        []string{`{"content":null,"reasoning_content":"Think"}`, `{"reasoning_content":"ing"}`},
			finishDelta:   `{"content":null,"reasoning_content":null}`,
			wantMessage:   `{"content":null,"reasoning_content":"Thinking"}`,
			wantReasoning: 1,
			wantVerdict:   testspec.VerdictPassed,
		},
		{
			name:        "visible only",
			deltas:      []string{`{"content":"Hel"}`, `{"content":"lo"}`},
			finishDelta: `{"content":null}`,
			wantMessage: `{"content":"Hello"}`,
			wantText:    "Hello",
			wantVerdict: testspec.VerdictPassed,
		},
		{
			name:          "reasoning alias and visible output",
			deltas:        []string{`{"reasoning":"Think"}`, `{"reasoning":"ing","content":"OK"}`},
			finishDelta:   `{"reasoning":null,"content":null}`,
			wantMessage:   `{"content":"OK","reasoning":"Thinking"}`,
			wantText:      "OK",
			wantReasoning: 1,
			wantVerdict:   testspec.VerdictPassed,
		},
		{
			name:        "explicit null without prior text",
			finishDelta: `{"content":null,"reasoning_content":null,"reasoning":null}`,
			wantMessage: `{"content":null,"reasoning":null,"reasoning_content":null}`,
			wantVerdict: testspec.VerdictFailed,
		},
		{
			name:        "empty and omitted values",
			deltas:      []string{`{"content":"","reasoning_content":""}`},
			finishDelta: `{"reasoning_content":null}`,
			wantMessage: `{"content":"","reasoning_content":null}`,
			wantVerdict: testspec.VerdictFailed,
		},
		{
			name: "unrelated and nested null values still overwrite",
			deltas: []string{
				`{"refusal":"old","metadata":{"content":"old"},"tool_calls":[{"index":0,"id":"call",` +
					`"type":"function","function":{"name":"lookup","content":"old","arguments":"{"}}]}`,
				`{"refusal":null,"metadata":{"content":null},"tool_calls":[{"index":0,` +
					`"function":{"content":null,"arguments":"}"}}]}`,
			},
			finishDelta: `{}`,
			wantMessage: `{"metadata":{"content":null},"refusal":null,"tool_calls":[{"function":` +
				`{"arguments":"{}","content":null,"name":"lookup"},"id":"call","index":0,"type":"function"}]}`,
			wantVerdict: testspec.VerdictFailed,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			const chunk = `{"id":"chat-1","model":"model","choices":[{"index":0,"delta":`
			const usage = `{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5}`
			var stream strings.Builder
			for _, delta := range test.deltas {
				stream.WriteString("data: " + chunk + delta + "}]}\n\n")
			}
			finish := chunk + test.finishDelta + `,"finish_reason":"stop"}]}`
			stream.WriteString("data: " + finish + "\n\n")
			stream.WriteString(`data: {"choices":[],"usage":` + usage + "}\n\n")
			stream.WriteString("data: [DONE]\n\n")

			driver := New()
			spec := driver.Descriptor().DefaultSpec
			spec.Request.Body = json.RawMessage(`{"messages":[{"role":"user","content":"Hello"}],"stream":true}`)
			observation := driver.Execute(context.Background(), runtime.Execution{
				Spec: spec,
				Transport: moduleTransport(func(context.Context, runtime.Request) (runtime.Response, error) {
					return runtime.Response{Started: time.Now(), HTTP: &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
						Body:       io.NopCloser(strings.NewReader(stream.String())),
					}}, nil
				}),
			})
			if verdict := testspec.Evaluate(assertions, observation); verdict.Status != test.wantVerdict {
				t.Errorf("stream output verdict = %s, want %s: %s", verdict.Status, test.wantVerdict, observation.Response)
			}
			var response struct {
				Choices []struct {
					Message json.RawMessage `json:"message"`
				} `json:"choices"`
			}
			if err := json.Unmarshal(observation.Response, &response); err != nil || len(response.Choices) != 1 {
				t.Fatalf("invalid observed response: %s (%v)", observation.Response, err)
			}
			if got := string(response.Choices[0].Message); got != test.wantMessage {
				t.Errorf("message = %s, want %s", got, test.wantMessage)
			}
			if observation.Text == nil || *observation.Text != test.wantText {
				t.Errorf("observed text = %v, want %q", observation.Text, test.wantText)
			}
			if got := observation.Metrics["reasoning_visible"]; got != test.wantReasoning {
				t.Errorf("reasoning_visible = %v, want %v", got, test.wantReasoning)
			}
			if observation.StreamCompleted == nil || !*observation.StreamCompleted || len(observation.Issues) != 0 {
				t.Fatalf("expected a complete stream without issues: %+v", observation)
			}
			if observation.Metrics[protocol.StreamFinalUsageMetric] != 1 || observation.Metrics["total_tokens"] != 5 {
				t.Errorf("final usage was not recorded: %v", observation.Metrics)
			}
			if len(observation.Exchanges) != 1 || len(observation.Exchanges[0].Events) != len(test.deltas)+2 {
				t.Fatalf("expected one exchange with all JSON events: %+v", observation.Exchanges)
			}
			if got := string(observation.Exchanges[0].Events[len(test.deltas)]); got != finish {
				t.Errorf("raw finish event = %s, want %s", got, finish)
			}
		})
	}
}

func TestStreamFinalUsagePlacement(t *testing.T) {
	content := `{"choices":[{"index":0,"delta":{"content":"OK"}}]}`
	finish := `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
	usage := `{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}`
	separate := `{"choices":[],"usage":` + usage + `}`
	merged := `{"choices":[{"index":0,"delta":{"content":"OK"},"finish_reason":"stop"}],"usage":` + usage + `}`
	mergedEmpty := `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":` + usage + `}`
	mergedLength := `{"choices":[{"index":0,"delta":{},"finish_reason":"length"}],"usage":` + usage + `}`
	mergedTools := `{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}],"usage":` + usage + `}`
	nullUsage := `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":null}`
	invalidUsage := `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":42}`
	early := `{"choices":[{"index":0,"delta":{"content":"OK"}}],"usage":` + usage + `}`
	for _, test := range []struct {
		name          string
		events        []string
		wantUsage     float64
		wantComplete  bool
		wantAfterEnd  float64
		wantAfterDone float64
	}{
		{name: "separate", events: []string{content, finish, separate, "[DONE]"}, wantUsage: 1, wantComplete: true},
		{name: "merged", events: []string{merged, "[DONE]"}, wantUsage: 1, wantComplete: true},
		{name: "merged empty delta", events: []string{mergedEmpty, "[DONE]"}, wantUsage: 1, wantComplete: true},
		{name: "merged length", events: []string{mergedLength, "[DONE]"}, wantUsage: 1, wantComplete: true},
		{name: "merged tools", events: []string{mergedTools, "[DONE]"}, wantUsage: 1, wantComplete: true},
		{name: "missing", events: []string{content, finish, "[DONE]"}, wantComplete: true},
		{name: "early only", events: []string{early, finish, "[DONE]"}, wantComplete: true},
		{name: "usage before finish", events: []string{separate, finish, "[DONE]"}, wantComplete: true},
		{name: "null usage", events: []string{nullUsage, "[DONE]"}, wantComplete: true},
		{name: "invalid usage", events: []string{invalidUsage, "[DONE]"}, wantComplete: true},
		{
			name: "duplicate separate", events: []string{content, finish, separate, separate, "[DONE]"},
			wantUsage: 2, wantComplete: true,
		},
		{name: "merged and separate", events: []string{merged, separate, "[DONE]"}, wantUsage: 2, wantComplete: true},
		{name: "merged interrupted", events: []string{merged}, wantUsage: 1},
		{
			name: "content after merged", events: []string{merged, content, "[DONE]"},
			wantUsage: 1, wantComplete: true, wantAfterEnd: 1,
		},
		{
			name: "data after done", events: []string{merged, "[DONE]", separate},
			wantUsage: 2, wantComplete: true, wantAfterDone: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stream strings.Builder
			for _, event := range test.events {
				stream.WriteString("data: " + event + "\n\n")
			}
			observation := runtime.NewObservation("openai-chat")
			parseStream(runtime.Response{
				Started: time.Now(),
				HTTP:    &http.Response{Body: io.NopCloser(strings.NewReader(stream.String()))},
			}, &observation)
			if got := observation.Metrics[protocol.StreamFinalUsageMetric]; got != test.wantUsage {
				t.Fatalf("final usage count = %v, want %v", got, test.wantUsage)
			}
			if observation.StreamCompleted == nil || *observation.StreamCompleted != test.wantComplete {
				t.Fatalf("stream completion = %v, want %v", observation.StreamCompleted, test.wantComplete)
			}
			if got := observation.Metrics["stream_content_after_finish"]; got != test.wantAfterEnd {
				t.Fatalf("content after finish = %v, want %v", got, test.wantAfterEnd)
			}
			if got := observation.Metrics["stream_data_after_done"]; got != test.wantAfterDone {
				t.Fatalf("data after DONE = %v, want %v", got, test.wantAfterDone)
			}
			if test.wantUsage == 1 && !json.Valid(observation.Usage) {
				t.Fatalf("final usage was not preserved: %s", observation.Usage)
			}
		})
	}
}

func TestNamedCompatStreamCases(t *testing.T) {
	const content = `{"choices":[{"index":0,"delta":{"content":"BLUE"}}],"usage":null}`
	const finish = `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":null}`
	const counts = `{"prompt_tokens":5,"completion_tokens":1,"total_tokens":6}`
	const usage = `{"choices":[],"usage":` + counts + `}`
	for _, tc := range []struct {
		name, caseName string
		frames         []string
		want           testspec.VerdictStatus
	}{
		{
			name: "last choice", caseName: "stream_last_chunk",
			frames: []string{content, finish, "[DONE]"}, want: testspec.VerdictPassed,
		}, {
			name: "extra empty frame", caseName: "stream_last_chunk",
			frames: []string{content, finish, `{"choices":[]}`, "[DONE]"}, want: testspec.VerdictFailed,
		}, {
			name: "missing done", caseName: "stream_last_chunk",
			frames: []string{content, finish}, want: testspec.VerdictFailed,
		}, {
			name: "usage once", caseName: "stream_usage_repeated",
			frames: []string{content, finish, usage, "[DONE]"}, want: testspec.VerdictPassed,
		}, {
			name: "usage on content and final", caseName: "stream_usage_repeated",
			frames: []string{strings.Replace(content, "null", counts, 1), finish, usage, "[DONE]"},
			want:   testspec.VerdictFailed,
		}, {
			name: "two usage chunks", caseName: "stream_usage_repeated",
			frames: []string{content, finish, usage, usage, "[DONE]"}, want: testspec.VerdictFailed,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "named-compat/" + tc.caseName + "/case.json"
			raw, err := casebundle.Bundle.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var item struct {
				Definitions map[string]json.RawMessage `json:"definitions"`
			}
			if err := json.Unmarshal(raw, &item); err != nil {
				t.Fatal(err)
			}
			spec, err := testspec.Decode(item.Definitions["openai-chat"])
			if err != nil {
				t.Fatal(err)
			}
			stream := "data: " + strings.Join(tc.frames, "\n\ndata: ") + "\n\n"
			observation := New().Execute(t.Context(), runtime.Execution{
				Spec: spec,
				Transport: moduleTransport(func(context.Context, runtime.Request) (runtime.Response, error) {
					return runtime.Response{Started: time.Now(), HTTP: &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": {"text/event-stream"}},
						Body:       io.NopCloser(strings.NewReader(stream)),
					}}, nil
				}),
			})
			if got := testspec.Evaluate(spec.Assertions, observation); got.Status != tc.want {
				t.Fatalf("verdict = %+v, want %s", got, tc.want)
			}
		})
	}
}

func TestStreamNullDeltas(t *testing.T) {
	first := `{"choices":[{"index":0,"delta":{"content":"Hello","reasoning_content":"Part one"}}]}`
	second := `{"choices":[{"index":0,"delta":{"content":" world","reasoning_content":" and two"}}]}`
	nullDelta := `{"choices":[{"index":0,"delta":{"content":null,"reasoning_content":null}}]}`
	finish := `{"choices":[{"index":0,"delta":{},"finish_reason":"length"}]}`
	nullFinish := `{"choices":[{"index":0,"delta":{"content":null,"reasoning_content":null},"finish_reason":"length"}]}`

	for _, test := range []struct {
		name          string
		events        []string
		wantContent   string
		wantReasoning string
	}{
		{
			name:          "null on finish",
			events:        []string{nullDelta, first, second, nullFinish},
			wantContent:   `"Hello world"`,
			wantReasoning: `"Part one and two"`,
		},
		{
			name:          "null between fragments",
			events:        []string{first, nullDelta, second, finish},
			wantContent:   `"Hello world"`,
			wantReasoning: `"Part one and two"`,
		},
		{
			name:          "explicit null without fragments",
			events:        []string{nullDelta, finish},
			wantContent:   "null",
			wantReasoning: "null",
		},
		{
			name:   "omitted fields",
			events: []string{finish},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			stream := "data: " + strings.Join(test.events, "\n\ndata: ") + "\n\ndata: [DONE]\n\n"
			observation := runtime.NewObservation("openai-chat")
			parseStream(runtime.Response{
				Started: time.Now(),
				HTTP:    &http.Response{Body: io.NopCloser(strings.NewReader(stream))},
			}, &observation)

			var response struct {
				Choices []struct {
					Message map[string]json.RawMessage `json:"message"`
				} `json:"choices"`
			}
			if err := json.Unmarshal(observation.Response, &response); err != nil {
				t.Fatalf("decode aggregated response: %v", err)
			}
			if len(response.Choices) != 1 {
				t.Fatalf("expected one choice, got %s", observation.Response)
			}
			message := response.Choices[0].Message
			if got := string(message["content"]); got != test.wantContent {
				t.Errorf("message.content JSON = %q, want %q", got, test.wantContent)
			}
			if got := string(message["reasoning_content"]); got != test.wantReasoning {
				t.Errorf("message.reasoning_content JSON = %q, want %q", got, test.wantReasoning)
			}
		})
	}
}
