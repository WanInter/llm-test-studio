package casebundle_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	casebundle "github.com/894x/llm-test-studio/data/cases"
	"github.com/894x/llm-test-studio/internal/casecodec"
	"github.com/894x/llm-test-studio/internal/domain"
	"github.com/894x/llm-test-studio/internal/protocols/openaichat"
	"github.com/894x/llm-test-studio/internal/protocols/runtime"
	"github.com/894x/llm-test-studio/internal/testspec"
)

func TestKimi31NamedFixedParameters(t *testing.T) {
	for _, fixed := range []struct {
		field   string
		allowed float64
		invalid float64
	}{
		{field: "temperature", allowed: 1, invalid: 0.6},
		{field: "top_p", allowed: 0.95, invalid: 0.7},
		{field: "presence_penalty", allowed: 0, invalid: 0.5},
		{field: "frequency_penalty", allowed: 0, invalid: 0.5},
	} {
		t.Run(fixed.field, func(t *testing.T) {
			_, spec := kimi31NamedSpec(t, "named-compat/params_"+fixed.field)
			accepted := kimi31ChatReply("length", "", 32)
			fieldMessage := fmt.Sprintf(`{"error":{"type":"invalid_request_error","message":"%s must be fixed"}}`, fixed.field)
			rejected := kimi31Reply{status: 400, body: fmt.Sprintf(
				`{"error":{"code":"invalid_input","param":"%s","type":"invalid_request_error"}}`,
				fixed.field,
			)}
			cases := []struct {
				name    string
				allowed kimi31Reply
				invalid kimi31Reply
				want    testspec.VerdictStatus
			}{
				{name: "field parameter", allowed: accepted, invalid: rejected, want: testspec.VerdictPassed},
				{
					name: "field message", allowed: accepted,
					invalid: kimi31Reply{status: 422, body: fieldMessage}, want: testspec.VerdictPassed,
				},
				{name: "allowed rejected", allowed: rejected, invalid: rejected, want: testspec.VerdictFailed},
				{name: "invalid accepted", allowed: accepted, invalid: accepted, want: testspec.VerdictFailed},
				{
					name: "other explicit parameter", allowed: accepted,
					invalid: kimi31Reply{status: 400, body: fmt.Sprintf(
						`{"error":{"param":"messages","message":"%s is not valid in this envelope"}}`, fixed.field,
					)},
					want: testspec.VerdictFailed,
				},
				{
					name: "other field in message", allowed: accepted,
					invalid: kimi31Reply{status: 400, body: fmt.Sprintf(
						`{"error":{"message":"Field messages must be valid to use %s"}}`, fixed.field,
					)},
					want: testspec.VerdictFailed,
				},
				{
					name: "generic bad request", allowed: accepted,
					invalid: kimi31Reply{status: 400, body: `{"error":{"message":"Invalid request"}}`},
					want:    testspec.VerdictFailed,
				},
				{
					name:    "allowed rate-limited",
					allowed: kimi31Reply{status: 429, body: `{"error":{"message":"rate limited"}}`},
					invalid: rejected,
					want:    testspec.VerdictIndeterminate,
				},
				{
					name:    "invalid authorization failure",
					allowed: accepted,
					invalid: kimi31Reply{status: 401, body: `{"error":{"message":"authorization unavailable"}}`},
					want:    testspec.VerdictIndeterminate,
				},
				{
					name:    "invalid rate-limited",
					allowed: accepted,
					invalid: kimi31Reply{status: 429, body: `{"error":{"message":"rate limited"}}`},
					want:    testspec.VerdictIndeterminate,
				},
				{
					name:    "invalid service unavailable",
					allowed: accepted,
					invalid: kimi31Reply{status: 503, body: `{"error":{"message":"service unavailable"}}`},
					want:    testspec.VerdictIndeterminate,
				},
				{
					name:    "real failure survives unrelated outage",
					allowed: rejected,
					invalid: kimi31Reply{status: 503, body: `{"error":{"message":"service unavailable"}}`},
					want:    testspec.VerdictFailed,
				},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					obs := runKimi31NamedSpec(t, spec, []kimi31Reply{accepted, tc.allowed, tc.invalid})
					checkKimi31RequestValues(t, obs, fixed.field, []any{nil, fixed.allowed, fixed.invalid})
					checkKimi31Verdict(t, spec, obs, tc.want)
				})
			}
		})
	}
}

func TestKimi31NamedStop(t *testing.T) {
	_, spec := kimi31NamedSpec(t, "named-compat/params_stop_array")
	full := kimi31ChatReply("stop", "alpha|ENDMARK|omega", 16)
	truncated := kimi31ChatReply("stop", "alpha", 12)
	rejected := kimi31Reply{status: 400, body: `{"error":{"type":"invalid_request_error","param":"stop"}}`}
	for _, tc := range []struct {
		name  string
		index int
		reply kimi31Reply
		want  testspec.VerdictStatus
	}{
		{name: "correct", index: 4, reply: rejected, want: testspec.VerdictPassed},
		{name: "wrong baseline", index: 0, reply: truncated, want: testspec.VerdictFailed},
		{name: "leaked marker", index: 1, reply: full, want: testspec.VerdictFailed},
		{name: "six accepted", index: 2, reply: full, want: testspec.VerdictFailed},
		{name: "32 bytes rejected", index: 3, reply: rejected, want: testspec.VerdictFailed},
		{name: "33 bytes accepted", index: 4, reply: full, want: testspec.VerdictFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replies := []kimi31Reply{full, truncated, rejected, full, rejected}
			replies[tc.index] = tc.reply
			obs := runKimi31NamedSpec(t, spec, replies)
			checkKimi31RequestValues(t, obs, "stop", []any{
				nil,
				[]any{"|NEVER1|", "|NEVER2|", "|NEVER3|", "|NEVER4|", "|ENDMARK|"},
				[]any{"a1", "a2", "a3", "a4", "a5", "a6"},
				[]any{strings.Repeat("\u754c", 10) + "aa"},
				[]any{strings.Repeat("\u754c", 10) + "aaa"},
			})
			checkKimi31Verdict(t, spec, obs, tc.want)
		})
	}
	_, stringSpec := kimi31NamedSpec(t, "named-compat/params_stop_string")
	obs := runKimi31NamedSpec(t, stringSpec, []kimi31Reply{full, truncated, rejected})
	checkKimi31RequestValues(t, obs, "stop", []any{nil, "|ENDMARK|", float64(24)})
	checkKimi31Verdict(t, stringSpec, obs, testspec.VerdictPassed)
}

func TestKimi31NamedCacheKeyAndReasoning(t *testing.T) {
	_, cache := kimi31NamedSpec(t, "named-compat/params_prompt_cache_key")
	accepted := kimi31ChatReply("length", "OK", 32)
	keyError := kimi31Reply{status: 400, body: `{"error":{"type":"new_api_error","code":"invalid_request","param":"","message":"json: cannot unmarshal number into Go struct field GeneralOpenAIRequest.prompt_cache_key of type string"}}`}
	obs := runKimi31NamedSpec(t, cache, []kimi31Reply{accepted, keyError})
	checkKimi31RequestValues(t, obs, "prompt_cache_key", []any{"named-compat-shape", float64(12)})
	checkKimi31Verdict(t, cache, obs, testspec.VerdictPassed)
	acceptedWithError := kimi31Reply{status: 200, body: strings.TrimSuffix(accepted.body, "}") + `,"error":{}}`}
	obs = runKimi31NamedSpec(t, cache, []kimi31Reply{acceptedWithError, keyError})
	checkKimi31Verdict(t, cache, obs, testspec.VerdictFailed)

	_, effort := kimi31NamedSpec(t, "named-compat/params_reasoning_effort")
	effortError := kimi31Reply{status: 422, body: `{"error":{"type":"invalid_request_error","param":"reasoning_effort"}}`}
	obs = runKimi31NamedSpec(t, effort, []kimi31Reply{accepted, accepted, accepted, accepted, effortError, effortError})
	checkKimi31RequestValues(t, obs, "reasoning_effort", []any{nil, "low", "high", "max", "unsupported_effort", float64(1)})
	checkKimi31Verdict(t, effort, obs, testspec.VerdictPassed)
}

func TestKimi31NamedBudgetAdmission(t *testing.T) {
	const primary = "max_completion_tokens"
	const deprecated = "max_tokens"
	_, spec := kimi31NamedSpec(t, "named-compat/max_tokens_max")
	accepted := kimi31ChatReply("length", "", 16)
	rejected := kimi31Reply{status: 400, body: `{"error":{"type":"invalid_request_error","param":"max_completion_tokens"}}`}
	obs := runKimi31NamedSpec(t, spec, []kimi31Reply{accepted})
	checkKimi31RequestValues(t, obs, primary, []any{float64(16385)})
	checkKimi31RequestValues(t, obs, deprecated, []any{nil})
	checkKimi31Verdict(t, spec, obs, testspec.VerdictPassed)
	obs = runKimi31NamedSpec(t, spec, []kimi31Reply{rejected})
	checkKimi31Verdict(t, spec, obs, testspec.VerdictFailed)

	const path = "../explicit-cases/kimi-k3.1-pro/output-budget/case.json"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	boundary, spec := decodeKimi31NamedSpec(t, path, raw)
	if boundary.Default || !boundary.Enabled || boundary.ExecutionMode != domain.CaseExecutionAutomatic {
		t.Fatal("isolated million token case must be executable without being a default case")
	}
	for _, observed := range []kimi31Reply{accepted, rejected} {
		obs = runKimi31NamedSpec(t, spec, []kimi31Reply{accepted, observed})
		checkKimi31RequestValues(t, obs, primary, []any{float64(1048576), float64(1048577)})
		checkKimi31RequestValues(t, obs, deprecated, []any{nil, nil})
		checkKimi31Verdict(t, spec, obs, testspec.VerdictPassed)
	}
	obs = runKimi31NamedSpec(t, spec, []kimi31Reply{rejected, accepted})
	checkKimi31Verdict(t, spec, obs, testspec.VerdictFailed)
}

func TestKimi31NamedSmallBudgets(t *testing.T) {
	for _, tc := range []struct {
		name, field string
		budget      int
	}{
		{name: "max_tokens", field: "max_tokens", budget: 16},
		{name: "max_tokens_min", field: "max_tokens", budget: 1},
		{name: "max_tokens_min_completion", field: "max_completion_tokens", budget: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, spec := kimi31NamedSpec(t, "named-compat/"+tc.name)
			replies := []kimi31Reply{kimi31ChatReply("length", "", tc.budget)}
			values := []any{float64(tc.budget)}
			if tc.budget == 1 {
				replies = append(replies, kimi31Reply{status: 400, body: fmt.Sprintf(
					`{"error":{"type":"invalid_request_error","message":"%s must be an integer from 1 to 1048576"}}`,
					tc.field,
				)})
				values = append(values, float64(0))
			}
			obs := runKimi31NamedSpec(t, spec, replies)
			checkKimi31RequestValues(t, obs, tc.field, values)
			checkKimi31Verdict(t, spec, obs, testspec.VerdictPassed)

			replies[0] = kimi31ChatReply("stop", "", tc.budget)
			obs = runKimi31NamedSpec(t, spec, replies)
			checkKimi31Verdict(t, spec, obs, testspec.VerdictFailed)
		})
	}
}

func TestKimi31NamedSamplingCompatibility(t *testing.T) {
	for _, tc := range []struct {
		field         string
		values        []any
		acceptedCount int
	}{
		{field: "min_p", values: []any{float64(0), 0.15, float64(1), -0.01, 1.01}, acceptedCount: 3},
		{field: "top_k", values: []any{float64(0), float64(1), float64(20), float64(-2)}, acceptedCount: 3},
		{field: "repetition_penalty", values: []any{float64(1), 1.2, float64(0)}, acceptedCount: 2},
		{
			field: "logit_bias", acceptedCount: 1,
			values: []any{map[string]any{"17": float64(1)}, []any{float64(1), float64(2)}},
		},
		{field: "seed", values: []any{float64(42), 0.5}, acceptedCount: 1},
	} {
		t.Run(tc.field, func(t *testing.T) {
			item, spec := kimi31NamedSpec(t, "named-compat/params_"+tc.field)
			if item.Dimension != "channel.compatibility" || spec.EvidenceGate != testspec.GateExchange {
				t.Fatalf("dimension and gate = %q, %q, want channel.compatibility, exchange", item.Dimension, spec.EvidenceGate)
			}
			accepted := kimi31ChatReply("stop", "OK", 96)
			rejected := kimi31Reply{status: 400, body: fmt.Sprintf(`{"error":{"param":%q}}`, tc.field)}
			unavailable := kimi31Reply{status: 503, body: rejected.body}
			replies := make([]kimi31Reply, len(tc.values))
			for i := range replies {
				replies[i] = rejected
				if i < tc.acceptedCount {
					replies[i] = accepted
				}
			}

			obs := runKimi31NamedSpec(t, spec, replies)
			checkKimi31RequestValues(t, obs, tc.field, tc.values)
			checkKimi31RequestValues(t, obs, "max_completion_tokens", make([]any, len(replies)))
			checkKimi31RequestValues(t, obs, "max_tokens", make([]any, len(replies)))
			checkKimi31Verdict(t, spec, obs, testspec.VerdictPassed)

			for _, same := range []struct {
				name  string
				reply kimi31Reply
			}{
				{name: "all accepted", reply: accepted},
				{name: "all rejected", reply: rejected},
			} {
				t.Run(same.name, func(t *testing.T) {
					uniform := make([]kimi31Reply, len(replies))
					for i := range uniform {
						uniform[i] = same.reply
					}
					obs := runKimi31NamedSpec(t, spec, uniform)
					checkKimi31Verdict(t, spec, obs, testspec.VerdictFailed)
				})
			}

			type scenario struct {
				name  string
				reply kimi31Reply
				want  testspec.VerdictStatus
			}
			positive := []scenario{
				{name: "rejected", reply: rejected, want: testspec.VerdictFailed},
				{name: "truncated", reply: kimi31ChatReply("length", "OK", 96), want: testspec.VerdictFailed},
				{name: "blank text", reply: kimi31ChatReply("stop", " \n", 96), want: testspec.VerdictFailed},
				{
					name:  "valid choice with error envelope",
					reply: kimi31Reply{status: 200, body: strings.TrimSuffix(accepted.body, "}") + `,"error":{}}`},
					want:  testspec.VerdictFailed,
				},
			}
			negative := []scenario{
				{
					name: "named field from validation message",
					reply: kimi31Reply{status: 422, body: fmt.Sprintf(
						`{"error":{"param":null,"message":"Field %s must have a valid value"}}`, tc.field,
					)},
					want: testspec.VerdictPassed,
				},
				{
					name: "named field from JSON decode error",
					reply: kimi31Reply{status: 400, body: fmt.Sprintf(
						`{"error":{"param":"","message":"json: cannot unmarshal array into Go struct field Request.%s of type int"}}`,
						tc.field,
					)},
					want: testspec.VerdictPassed,
				},
				{name: "accepted", reply: accepted, want: testspec.VerdictFailed},
				{
					name: "wrong explicit parameter overrides message",
					reply: kimi31Reply{status: 400, body: fmt.Sprintf(
						`{"error":{"param":"messages","message":"%s must be valid"}}`, tc.field,
					)},
					want: testspec.VerdictFailed,
				},
				{
					name: "other field in message",
					reply: kimi31Reply{status: 400, body: fmt.Sprintf(
						`{"error":{"message":"Field messages must be valid to use %s"}}`, tc.field,
					)},
					want: testspec.VerdictFailed,
				},
				{
					name:  "generic bad request",
					reply: kimi31Reply{status: 400, body: `{"error":{"message":"Invalid request"}}`},
					want:  testspec.VerdictFailed,
				},
			}
			blocked := []scenario{
				{name: "unavailable", reply: unavailable, want: testspec.VerdictIndeterminate},
				{
					name: "unauthorized", reply: kimi31Reply{status: 401, body: rejected.body},
					want: testspec.VerdictIndeterminate,
				},
				{
					name: "rate limited", reply: kimi31Reply{status: 429, body: rejected.body},
					want: testspec.VerdictIndeterminate,
				},
			}
			for i := range replies {
				scenarios := negative
				if i < tc.acceptedCount {
					scenarios = positive
				}
				for _, probe := range slices.Concat(scenarios, blocked) {
					t.Run(fmt.Sprintf("step_%d/%s", i, probe.name), func(t *testing.T) {
						variant := slices.Clone(replies)
						variant[i] = probe.reply
						obs := runKimi31NamedSpec(t, spec, variant)
						checkKimi31Verdict(t, spec, obs, probe.want)
					})
				}
			}
			t.Run("failure survives unrelated outage", func(t *testing.T) {
				variant := slices.Clone(replies)
				variant[0] = rejected
				variant[len(variant)-1] = unavailable
				obs := runKimi31NamedSpec(t, spec, variant)
				checkKimi31Verdict(t, spec, obs, testspec.VerdictFailed)
			})
		})
	}
}

type kimi31Reply struct {
	status int
	body   string
}

type kimi31Transport struct {
	replies []kimi31Reply
	calls   int
}

func (transport *kimi31Transport) Send(_ context.Context, req runtime.Request) (runtime.Response, error) {
	if transport.calls >= len(transport.replies) {
		return runtime.Response{}, fmt.Errorf("unexpected request %d", transport.calls+1)
	}
	reply := transport.replies[transport.calls]
	transport.calls++
	return runtime.Response{
		Started: time.Now(), RequestBody: req.Body.Body,
		HTTP: &http.Response{StatusCode: reply.status, Body: io.NopCloser(strings.NewReader(reply.body))},
	}, nil
}

func kimi31ChatReply(finish, text string, usage int) kimi31Reply {
	const body = `{"choices":[{"finish_reason":%q,"message":{"role":"assistant","content":%q}}],` +
		`"usage":{"completion_tokens":%d}}`
	return kimi31Reply{status: 200, body: fmt.Sprintf(body, finish, text, usage)}
}

func kimi31NamedSpec(t *testing.T, directory string) (domain.TestCase, testspec.Spec) {
	t.Helper()
	path := directory + "/case.json"
	raw, err := fs.ReadFile(casebundle.Bundle, path)
	if err != nil {
		t.Fatal(err)
	}
	return decodeKimi31NamedSpec(t, path, raw)
}

func decodeKimi31NamedSpec(t *testing.T, path string, raw []byte) (domain.TestCase, testspec.Spec) {
	t.Helper()
	item, err := casecodec.DecodeFilesystemCase(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := item.SpecFor(domain.ProtocolOpenAIChat)
	if err != nil {
		t.Fatal(err)
	}
	return item, spec
}

func runKimi31NamedSpec(t *testing.T, spec testspec.Spec, replies []kimi31Reply) testspec.Observation {
	t.Helper()
	inputs, err := testspec.ValidateInputs(spec.Inputs, nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &kimi31Transport{replies: replies}
	obs := openaichat.New().Execute(context.Background(), runtime.Execution{
		Spec: spec, Inputs: inputs, Transport: transport,
	})
	if len(obs.Exchanges) != len(replies) {
		t.Fatalf("got %d exchanges, want %d: %+v", len(obs.Exchanges), len(replies), obs.Issues)
	}
	for i, exchange := range obs.Exchanges {
		if exchange.Method != http.MethodPost || exchange.Path != "/v1/chat/completions" {
			t.Fatalf("step %d used %s %s, want POST /v1/chat/completions", i, exchange.Method, exchange.Path)
		}
	}
	return obs
}

func checkKimi31RequestValues(t *testing.T, obs testspec.Observation, field string, values []any) {
	t.Helper()
	for i, want := range values {
		var body map[string]any
		if err := json.Unmarshal(obs.Exchanges[i].RequestBody, &body); err != nil {
			t.Fatal(err)
		}
		actual, present := body[field]
		if present != (want != nil) || !reflect.DeepEqual(actual, want) {
			t.Fatalf("step %d field %s = %#v (present: %v), want %#v", i, field, actual, present, want)
		}
	}
}

func checkKimi31Verdict(t *testing.T, spec testspec.Spec, obs testspec.Observation, want testspec.VerdictStatus) {
	t.Helper()
	verdict := spec.Evaluate(obs)
	if verdict.Status != want {
		t.Fatalf("verdict = %s, want %s: %+v", verdict.Status, want, verdict.Assertions)
	}
}
