# Built-in case and media provenance

This statement applies to the built-in case definitions, load profiles, fixtures, and media embedded in case payloads under `data/cases/`.

- Unless otherwise attributed below, the material was created by 894x for LLM Test Studio or generated for the project with AI-assisted tools.
- To the extent copyright or related rights apply, the project-owned material is distributed under Apache-2.0 with the rest of the repository.
- The material is intended to contain no customer data, confidential data, production credentials, or third-party personal data.
- URLs hosted on third-party infrastructure are delivery locations, not claims that the host owns or licenses the material. Such URLs may be replaced or become unavailable.

Contributors adding a case or media fixture must document its source and license, identify AI-assisted or synthetic material when applicable, confirm that it can be redistributed, and remove credentials or personal data before submission.

Before a public release, externally hosted fixtures should be moved to project-controlled storage or made configurable so reproducible tests do not depend on an unrelated host.

## Named compatibility cases

The red square and OCR digits are project-generated images. The digit image and sequence video also use the repository's Apache-2.0 `fixtures/number-7.png` and `fixtures/number-sequence-3-7-4.mp4` from revision `ce036f81aabd6a056095c1188112203eb7f2705f`. The inline video is a smaller transcode of the same sequence.

The two audio inputs use the 11-second [whisper.cpp JFK sample](https://github.com/ggml-org/whisper.cpp/blob/b0a11594aec50892a02cd8d129eee2dfe93a8bb8/samples/jfk.wav) from Kennedy's inaugural address. The [JFK Library recording record](https://www.jfklibrary.org/asset-viewer/archives/jfkwha-001) identifies the recording as public domain in the United States. The inline MP3 is a transcode of the original WAV.

The Kimi K3.1 channel cases use Software Heritage's raw-content HTTPS URLs with neutral filenames. Anonymous GETs without custom headers returned HTTP 200 and byte-for-byte matches to the original assets. The archive returns the MP4 and WAV as attachments with the listed filenames, not with media-specific content types. These are fixture checks, not channel test results. All remote media inputs can be overridden with neutral HTTPS URLs serving the same bytes.

| Filename | Git blob SHA-1 | GET Content-Type | Bytes | SHA-256 |
| --- | --- | --- | ---: | --- |
| `sample.png` | `a5c382fd65ce8700a3e4b6a94e81c20481eba42c` | `image/png` | 11803 | `5afc094c795fc75bfd774def799845057a70d3fb9983e91f9318d6488305d55a` |
| `clip.mp4` | `7c0c8d7c00f687ce3232edeca56679072e82e9dc` | `application/octet-stream` | 201918 | `de6b570be693b409ff6f8c5df78405615a99ce47a2dd6a9705a94dcb48d1a116` |
| `sample.wav` | `3184d372cd2f8b804d3a540c70ec50d927b335d2` | `application/octet-stream` | 352078 | `59dfb9a4acb36fe2a2affc14bacbee2920ff435cb13cc314a08c13f66ba7860e` |

## Kimi Vendor Verifier material

The `KVV-prompt-tokens-assistant-hello-stream` request and token baseline are
adapted from the `assistant_hello` record in Moonshot AI's
[Kimi-Vendor-Verifier at 66092cf](https://github.com/MoonshotAI/Kimi-Vendor-Verifier/blob/66092cf444c97356c0e11c5078c67116390615d9/testdata/prompt_token_cases/cases.jsonl).
The upstream MIT copyright and permission notice is preserved in
[`kimi-k3/KVV-MIT-LICENSE.txt`](kimi-k3/KVV-MIT-LICENSE.txt). The request is
unchanged except for the stream flag that upstream adds at execution time; the
assertion uses upstream's current inclusive `[99, 102]` tolerance. It is an
upstream baseline, not a guarantee for every model or deployment template.

The eight `KVV-partial-*-stream` requests are adapted from
[`cases.partial.jsonl` at the same 66092cf revision](https://github.com/MoonshotAI/Kimi-Vendor-Verifier/blob/66092cf444c97356c0e11c5078c67116390615d9/testdata/prompt_token_cases/cases.partial.jsonl).
The original records, including their upstream token baselines, are retained in
[`kimi-k3/kvv-partial.jsonl`](kimi-k3/kvv-partial.jsonl) under the same MIT notice.
Requests add only `stream=true`; absent and empty content/reasoning fields
remain distinct. As of 2026-11-11, the project's assertions check continuation
format and stream completeness, not token counts or fixed answer values. The
separate tokenizer/template comparison Cases are unchanged. See the bounded
[Partial policy](kimi-k3/kvv-partial-coverage.md).

The ten `JSON-partial-*` Cases use independently authored synthetic prompts
and product data. They adopt the JSON prefill workflow described in the
[official Partial guide](https://platform.kimi.ai/docs/api/partial), not copied
KVV fixtures or captured provider responses. Their scenarios and assertion
semantics are documented in [`kimi-k3/json-partial-coverage.md`](kimi-k3/json-partial-coverage.md).

Other KVV compatibility cases are project-authored synthetic cases derived
from documented behavior or KVV scenario ideas, rather than copied fixtures.
