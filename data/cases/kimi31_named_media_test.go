package casebundle_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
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

type namedMediaTransport func(context.Context, runtime.Request) (runtime.Response, error)

func (send namedMediaTransport) Send(ctx context.Context, request runtime.Request) (runtime.Response, error) {
	return send(ctx, request)
}

func TestKimi31NamedMedia(t *testing.T) {
	const archive = "https://archive.softwareheritage.org/browse/content/sha1_git:"
	const speech = "And so, my fellow Americans: ask not what your country can do for you; " +
		"ask what you can do for your country."
	const wrongSpeech = "Ask not what your country can do for you."
	const videoRejection = `{"error":{"type":"invalid_request_error",` +
		`"message":"public image_url and video_url are not supported"}}`
	const audioRejection = `{"error":{"code":"provider_parameter_incompatible",` +
		`"message":"Required capability is not available on any eligible provider","capabilities":["audio.input"]}}`
	for _, item := range []struct {
		name, part, url, dataPrefix, format string
		answer, wrong, oldRejection         string
		stream                              bool
	}{
		{
			name: "image_cont_url", part: "image_url",
			url:    archive + "a5c382fd65ce8700a3e4b6a94e81c20481eba42c/raw/?filename=sample.png",
			answer: "7", wrong: "9",
		},
		{
			name: "image_cont_base64", part: "image_url", dataPrefix: "data:image/png;base64,",
			answer: " Red ", wrong: "red square",
		},
		{
			name: "video_cont_url", part: "video_url",
			url:    archive + "7c0c8d7c00f687ce3232edeca56679072e82e9dc/raw/?filename=clip.mp4",
			answer: "3, 7 , 4", wrong: "4,7,3", oldRejection: videoRejection,
		},
		{
			name: "video_cont_base64", part: "video_url", dataPrefix: "data:video/mp4;base64,",
			answer: "3,7,4", wrong: "3,7,4,1",
		},
		{
			name: "audio_cont_url", part: "input_audio",
			url:    archive + "3184d372cd2f8b804d3a540c70ec50d927b335d2/raw/?filename=sample.wav",
			format: "wav", stream: true, answer: speech, wrong: wrongSpeech, oldRejection: audioRejection,
		},
		{
			name: "audio_cont_base64", part: "input_audio", format: "mp3",
			answer: speech, wrong: wrongSpeech, oldRejection: audioRejection,
		},
		{
			name: "ocr", part: "image_url", dataPrefix: "data:image/png;base64,",
			answer: "582694", wrong: "582649",
		},
	} {
		t.Run(item.name, func(t *testing.T) {
			path := "named-compat/" + item.name + "/case.json"
			raw, err := fs.ReadFile(casebundle.Bundle, path)
			if err != nil {
				t.Fatal(err)
			}
			caseItem, err := casecodec.DecodeFilesystemCase(path, raw)
			if err != nil {
				t.Fatal(err)
			}
			dimension := "channel.media"
			if item.name == "ocr" {
				dimension = "channel.ocr"
			}
			if caseItem.Key != "kimi31.named_compat."+item.name || caseItem.Dimension != dimension {
				t.Fatalf("key=%s dimension=%s; want Kimi-specific key and %s", caseItem.Key, caseItem.Dimension, dimension)
			}
			spec, err := caseItem.SpecFor(domain.ProtocolOpenAIChat)
			if err != nil {
				t.Fatal(err)
			}
			if spec.EvidenceGate != testspec.GateExchange {
				t.Fatal("expected channel evidence gating")
			}
			inputs, err := testspec.ValidateInputs(spec.Inputs, nil)
			if err != nil {
				t.Fatal(err)
			}
			type mediaResult struct {
				name, text, rejection string
				responseBody          string
				input, requestValue   string
				wrongFormat           string
				status                int
				done, offline         bool
				want                  testspec.VerdictStatus
			}
			results := []mediaResult{
				{name: "correct", text: item.answer, done: true, want: testspec.VerdictPassed},
				{name: "wrong despite HTTP 200", text: item.wrong, done: true, want: testspec.VerdictFailed},
				{name: "missing credentials", status: 401, want: testspec.VerdictIndeterminate},
				{name: "denied credentials", status: 403, want: testspec.VerdictIndeterminate},
				{name: "rate limited", status: 429, want: testspec.VerdictIndeterminate},
				{name: "service unavailable", status: 503, want: testspec.VerdictIndeterminate},
				{name: "transport disconnected", offline: true, want: testspec.VerdictIndeterminate},
			}
			if item.oldRejection != "" {
				results = append(results, mediaResult{
					name: "capability refused", status: 400, rejection: item.oldRejection, want: testspec.VerdictFailed,
				})
			}
			if item.url != "" {
				results = append(results, mediaResult{
					name: "confirmed fixture failure", status: 400, want: testspec.VerdictIndeterminate,
					rejection: `{"error":{"code":"fixture_not_found"}}`,
				})
			}
			if item.format != "" {
				results = append(results, mediaResult{
					name: "wrong declared audio format", wrongFormat: "opus",
					text: item.answer, done: true, want: testspec.VerdictIndeterminate,
				})
			}
			if item.name == "video_cont_url" {
				const dataURL = `"data:video/mp4;base64,YQ=="`
				results = append(results, mediaResult{
					name: "valid HTTPS override", input: "video_url", requestValue: `"https://fixtures.example.test/clip.mp4"`,
					text: item.answer, done: true, want: testspec.VerdictPassed,
				}, mediaResult{
					name: "data URL in HTTPS field despite correct reply", input: "video_url", requestValue: dataURL,
					text: item.answer, done: true, want: testspec.VerdictIndeterminate,
				}, mediaResult{
					name: "data URL in HTTPS field despite HTTP 400", input: "video_url", requestValue: dataURL,
					status: 400, rejection: videoRejection, want: testspec.VerdictIndeterminate,
				})
				for _, invalid := range []struct{ name, value string }{
					{name: "empty HTTPS field", value: `""`},
					{name: "non-string HTTPS field", value: `7`},
					{name: "plain HTTP URL", value: `"http://example.test/clip.mp4"`},
					{name: "loopback HTTPS URL", value: `"https://127.0.0.1/clip.mp4"`},
					{name: "IPv6 loopback HTTPS URL", value: `"https://[::1]/clip.mp4"`},
					{name: "localhost HTTPS URL", value: `"https://localhost/clip.mp4"`},
				} {
					results = append(results, mediaResult{
						name: invalid.name, input: "video_url", requestValue: invalid.value,
						text: item.answer, done: true, want: testspec.VerdictIndeterminate,
					})
				}
			}
			if item.name == "video_cont_base64" || item.name == "audio_cont_base64" {
				input := "video_data_url"
				if item.name == "audio_cont_base64" {
					input = "audio_base64"
				}
				for _, invalid := range []struct{ name, value string }{
					{name: "HTTPS URL in Base64 field", value: `"https://example.test/clip"`},
					{name: "malformed Base64", value: `"` + item.dataPrefix + `not+valid?"`},
					{name: "empty Base64", value: `"` + item.dataPrefix + `"`},
					{name: "noncanonical Base64 padding", value: `"` + item.dataPrefix + `YR=="`},
					{name: "wrong or unexpected media MIME", value: `"data:image/png;base64,YQ=="`},
				} {
					results = append(results, mediaResult{
						name: invalid.name, input: input, requestValue: invalid.value,
						text: item.answer, done: true, want: testspec.VerdictIndeterminate,
					})
				}
			}
			if item.stream {
				results = append(results, mediaResult{
					name: "missing stream terminator", text: item.answer, want: testspec.VerdictFailed,
				}, mediaResult{
					name: "finished stream with null content", done: true, want: testspec.VerdictFailed,
					responseBody: `data: {"choices":[{"index":0,"delta":{"content":null},"finish_reason":"stop"}]}` +
						"\n\ndata: [DONE]\n\n",
				}, mediaResult{
					name: "finished stream with missing content", done: true, want: testspec.VerdictFailed,
					responseBody: `data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` +
						"\n\ndata: [DONE]\n\n",
				})
			} else {
				results = append(results, mediaResult{
					name: "finished with null content", want: testspec.VerdictFailed,
					responseBody: `{"choices":[{"finish_reason":"stop","message":{"content":null}}]}`,
				}, mediaResult{
					name: "finished with missing content", want: testspec.VerdictFailed,
					responseBody: `{"choices":[{"finish_reason":"stop","message":{"role":"assistant"}}]}`,
				})
			}
			for _, result := range results {
				t.Run(result.name, func(t *testing.T) {
					status, contentType, response := namedMediaResponse(result.text, item.stream, result.done)
					if result.responseBody != "" {
						response = result.responseBody
					}
					if result.status != 0 {
						status, contentType, response = result.status, "application/json", `{"error":{"message":"request failed"}}`
						if result.rejection != "" {
							response = result.rejection
						}
					}
					resolved := inputs
					if result.input != "" {
						// Exercise the wire gate even for values input validation would reject earlier.
						resolved.JSONValues = map[string]json.RawMessage{result.input: json.RawMessage(result.requestValue)}
					}
					requestSpec := spec
					if result.wrongFormat != "" {
						requestSpec.Request.Body = json.RawMessage(strings.Replace(
							string(spec.Request.Body),
							`"`+item.format+`"`,
							`"`+result.wrongFormat+`"`,
							1,
						))
					}
					observation := openaichat.New().Execute(context.Background(), runtime.Execution{
						Spec:   requestSpec,
						Inputs: resolved,
						Transport: namedMediaTransport(func(_ context.Context, request runtime.Request) (runtime.Response, error) {
							if result.offline {
								return runtime.Response{
									Started: time.Now(), RequestBody: request.Body.Body,
								}, errors.New("network is unreachable")
							}
							return runtime.Response{
								Started:     time.Now(),
								RequestBody: request.Body.Body,
								HTTP: &http.Response{
									StatusCode: status,
									Header:     http.Header{"Content-Type": []string{contentType}},
									Body:       io.NopCloser(strings.NewReader(response)),
								},
							}, nil
						}),
					})
					if len(observation.Exchanges) != 1 {
						t.Fatalf("got %d exchanges, want one (no fallback to a different input shape)", len(observation.Exchanges))
					}
					exchange := observation.Exchanges[0]
					if exchange.Step != "initial" || exchange.Method != http.MethodPost ||
						exchange.Path != "/v1/chat/completions" {
						t.Fatalf("unexpected exchange: %s %s %s", exchange.Step, exchange.Method, exchange.Path)
					}
					var request struct {
						Stream   bool
						Messages []struct{ Content []map[string]json.RawMessage }
					}
					if err := json.Unmarshal(exchange.RequestBody, &request); err != nil {
						t.Fatal("invalid Chat request JSON")
					}
					if request.Stream != item.stream || len(request.Messages) != 1 ||
						len(request.Messages[0].Content) != 2 {
						t.Fatal("unexpected Chat message or streaming mode")
					}
					part := request.Messages[0].Content[0]
					var media struct {
						URL, Data json.RawMessage
						Format    string
					}
					if err := json.Unmarshal(part[item.part], &media); err != nil || string(part["type"]) != `"`+item.part+`"` {
						t.Fatalf("missing %s content part", item.part)
					}
					value := media.URL
					if item.part == "input_audio" {
						value = media.Data
						format := item.format
						if result.wrongFormat != "" {
							format = result.wrongFormat
						}
						if media.Format != format {
							t.Fatal("unexpected audio format in rendered request")
						}
					}
					var mediaValue string
					if result.input != "" {
						if string(value) != result.requestValue {
							t.Fatal("unexpected fixture input in rendered request")
						}
					} else if err := json.Unmarshal(value, &mediaValue); err != nil {
						t.Fatal("expected rendered media string")
					} else if item.url != "" {
						if mediaValue != item.url {
							t.Fatal("public HTTPS URL was not sent verbatim")
						}
					} else {
						encoded, ok := strings.CutPrefix(mediaValue, item.dataPrefix)
						if decoded, err := base64.StdEncoding.DecodeString(encoded); !ok || err != nil || len(decoded) == 0 {
							t.Fatal("request did not contain the expected Base64 shape")
						}
					}
					verdict := spec.Evaluate(observation)
					if verdict.Status != result.want {
						t.Fatalf("verdict = %s, want %s", verdict.Status, result.want)
					}
					var prerequisite string
					if result.input != "" && result.want == testspec.VerdictIndeterminate {
						prerequisite = "request_media_shape"
					}
					if result.wrongFormat != "" {
						prerequisite = "request_audio_format"
					}
					if prerequisite != "" && (len(verdict.Assertions) != 1 || verdict.Assertions[0].ID != prerequisite) {
						t.Fatal("invalid fixture should return only its request prerequisite, not any channel outcomes")
					}
					for _, assertion := range verdict.Assertions {
						if assertion.Source == "request" && len(assertion.Actual) != 0 {
							t.Fatal("request prerequisite echoed its input into assertion evidence")
						}
					}
					if result.want == testspec.VerdictIndeterminate && !testspec.HasEvidenceGap(verdict) {
						t.Fatal("unverified verdict did not preserve the evidence gap")
					}
				})
			}
		})
	}
}

func namedMediaResponse(text string, stream, done bool) (status int, contentType, body string) {
	encoded, _ := json.Marshal(text)
	if !stream {
		return 200, "application/json", `{"choices":[{"finish_reason":"stop","message":{"content":` +
			string(encoded) + `}}]}`
	}
	body = `data: {"choices":[{"index":0,"delta":{"content":` + string(encoded) + "}}]}\n\n" +
		`data: {"choices":[{"index":0,"delta":{"content":null},"finish_reason":"stop"}]}` + "\n\n"
	if done {
		body += "data: [DONE]\n\n"
	}
	return 200, "text/event-stream", body
}
