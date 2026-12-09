# Kimi-Waninter-接口兼容性 · 全量测试

在功能测试中选择此套件，将待验收渠道绑定到 **Kimi K3.1 Pro**。这是显式选择的测试配置，不会根据模型名推断上游身份或自动换规则。**58 项全部必测**，55 项 Chat、3 项原生 Responses；全部步骤执行时共 96 次 HTTP 交互。章末的百万 token 边界不在全量套件中。

## 读结果

| 范围 | 项数 | 能从结果回答什么 |
|---|---:|---|
| `channel.media` | 6 | 图片、视频、音频各测公网 HTTPS 和 Base64。**必须 6/6** 才达到渠道双形态要求。不可用或未运行的必测项不从分母扣除。 |
| `channel.ocr` | 1 | 单独核对 OCR；不能用它补一个未通过的媒体形态。 |
| `kimi.contract` | 32 | 对照 K3.1 Pro 对应端点的固定参数、结构化输出、工具及预算规则。负例通过表示输入按预期被拒绝。具体生成内容仅针对本夹具。 |
| `channel.compatibility` | 16 | 7 项消息与流式兼容性，加上 5 项 Chat 参数、会话标识、响应指纹、后台流与压缩产物。这 9 项按渠道要求验收；扩展未获支持也计渠道失败。 |
| `channel.cache` | 3 | 冷读后重放，检查本次是否命中。一次未命中不能证明服务从不缓存。 |

看导出报告时，用 `entries[].cases[].key` 和 `case_id` 对应 `request_results[]`。按 `observation.exchanges[].step` 查看原始请求形态、地址、响应和状态，再看 `verification.assertions` 的来源与 JSON Pointer。只看末次 HTTP 状态不足以判定多步测试。报告中的「已验证通过率」与「通过 / 必测」是两种口径：如媒体三项通过、两项失败、一项证据不足，双形态要求是 **3/6**，不是 3/5。

全套使用 `evidence_gate: exchange`。遇到鉴权、限流、5xx、网络故障或已确认的夹具故障时，受影响步骤未验证；用例仍在必测分母内，其他步骤已证实的失败也保留。单请求媒体用例先验证调用者实际提交的请求形态，例如 URL 栏填了 data URI 时不具备公网 URL 测试前提。普通 400/422 不是环境豁免。预期参数拒绝需要字段证据，不能用错误的参数、401 或 500 凑成负例。

五个渠道采样参数用例不再发送 `max_completion_tokens: 32`，避免推理消耗小预算后没有可见回复；实际 token 用量可能增加。合法取值用例验证请求被接纳并产生完整的 Chat 回复，不验证采样分布或生成可复现性。

## 变更与旧样本

下表中的裸名称均对应新版 `kimi31.named_compat.<名称>`；旧 key 为 `named_compat.<名称>`。参考证据为 **W.ai - Base / kimi-k3.1-pro**，运行 ID `f78851c2-00eb-42a3-8fec-c5bf85092e52`。原报告结论：**58 项，98 次 HTTP，37 通过、20 失败、1 未判定**。以下为逐步证据复核，不是新版渠道实测或重算后的报告。

### 渠道媒体与 OCR

| 用例 | 请求及期望（均为 `initial`） | 原交换及业务断言 |
|---|---|---|
| `image_cont_url` | 公网 PNG URL，读出 `7` | 200、`stop`、`7`；通过 |
| `image_cont_base64` | PNG data URL，白底方块颜色 `red` | 200、`stop`、`Red`；通过 |
| `video_cont_url` | 公网 MP4 URL，按顺序读出 `3,7,4` | 400，渠道明确拒绝公网视频；失败 |
| `video_cont_base64` | MP4 data URL，同一数字顺序 | 200、`stop`、`3,7,4`；通过 |
| `audio_cont_url` | `input_audio.data` 为公网 WAV，保留 `format`，流式完整转写 | 400、`provider_parameter_incompatible`，无 `audio.input` 提供方；渠道未接纳，未进入转写 |
| `audio_cont_base64` | `input_audio.data` 为裸 MP3 Base64，保留 `format`，非流式完整转写 | 同为 400、`provider_parameter_incompatible`；渠道未接纳 |
| `ocr` | PNG data URL，精确读出 `582694` | 200、`stop`、`582694`；单列通过 |

原媒体证据为 **3/6，未达标**，加 OCR 则 **4/7**。HTTP 200、增加的 token 或任意正文均不能代替业务答案。客户端不下载 URL 转 Base64、不转 `ms://`、不改形态重试。URL 默认值现在按内容寻址，不在路径、文件名或提示中提供答案；素材字节和来源见[素材清单](../PROVENANCE.md)。原图像对使用不同图片，音频对还有格式和流式设置差异，因此不能仅据这对请求归因为传输方式。

### 参数、工具与扩展

| 用例 | 原设计 → K3.1 Pro 设计 | 旧交换能证明什么；哪些仍待实测 |
|---|---|---|
| `params_temperature`、`params_top_p` | 通用连续区间 → 各测省略、固定值 `1.0` / `0.95`、受限值 `0.6` / `0.7` | 两个受限值原样本均 400；显式固定值未测。 |
| `params_presence_penalty`、`params_frequency_penalty` | 通用 `[-2,2]` → 两个字段分别省略、显式 `0`、拒绝 `0.5` | 原 `-2/0.5/2` 均被拒；两种显式 `0` 待实测。 |
| `max_tokens_max` | GPT-4o mini 弃用字段 `max_tokens=16384/16385` → 主字段 `max_completion_tokens=16385` 普通准入 | 原两次均 200，只是旧字段的证据。K3 主字段默认 131072、可配置至 1048576；普通探针不证明上界或实际输出长度。 |
| `max_tokens`、`max_tokens_min`、`max_tokens_min_completion` | 保留 `max_tokens=16/1`、`max_completion_tokens=1` 的实际截断与整数计量。两个最小值用例分别保留零的字段拒绝 | 旧样本 `16→16`、两次 `1→1` 且为 `length`，不强求可见正文。两个零在该渠道均 400，不外推所有产品。 |
| `params_stop_string` | 保持无 stop 的完整基准 → 设置字符串后精确返回前缀、标记不泄露 → 数值错类型的字段拒绝 | 原 `alpha\|ENDMARK\|omega` → `alpha`，错型 400。 |
| `params_stop_array` | 旧 5 项负例 → 5 项合法且精确截断，6 个短串拒绝；另测 `界`×10 + `aa` / `aaa`（32/33 个 UTF-8 字节） | 原四项截断成功、五个短串 200；不是六项或 33 字节的证据，新边界待实测。 |
| `params_reasoning_effort` | 可绑定单一档位 → 省略、`low/high/max` 分别接纳，未知字符串和数值拒绝 | 原有 `low` 成功、未知枚举 400；其余待实测。接受省略不证明后端内部真的用了默认 `max`。 |
| `params_min_p`、`params_top_k`、`params_repetition_penalty` | 渠道须接纳用例中的合法取值，并以指向被测参数的错误拒绝越界值 | `min_p=-0.01/1.01`、`top_k=-2`、`repetition_penalty=0` 被接纳；不能据此判定字段生效或被忽略。 |
| `params_logit_bias`、`params_seed` | 渠道须接纳 bias 对象和整数 seed，分别拒绝数组和非整数 seed | 原对象被拒，`seed=42` 为 200/32 tokens/`length`，`0.5` 为 400；不能证明确定性或分词器行为。 |
| `tool_choice_function` | 强制命名调用成功 → 始终思考模型正确拒绝该对象；不改成 `required` | 原 400 明确指向 `tool_choice`。正确拒绝不表示支持强制命名函数。 |
| `json_schema_strict`、`json_schema_strict_with_no_additional` | 两个合法 schema 均须输出原始 JSON，检查 `item=apricot`、整数 `count=12`。省略 `additionalProperties` 可有可无额外键；显式 `false` 禁止额外键。另以非对象 schema 作真负例 | 两个合法请求原均 200、`stop`、正确字段；不要求省略时必须返回额外键。无效 schema 的新负例待实测。 |
| `params_prompt_cache_key` | 字符串接纳与数值字段拒绝；移除对短回复必须 `stop` 的要求 | 原字符串为 200、`OK`、32 tokens、`length`；数值为 400。键类型正确不证明缓存命中。 |
| `params_prompt_cache`、`params_prompt_cache_with_key`、`long_cache` | 保留相同已渲染请求的冷读、重放和真实计量；阈值分别 1024、1024、8192 cached tokens | 旧重放分别为 3968、3968、11648，首轮均为 0；不证明 TTL 或键带来收益。 |
| `tool_namespace` | 继续作为 Responses 正例，要求同一 `function_call` 项有正确的 `fixture_registry`、`lookup_label`、非空 `call_id` 和 `label=cerulean` | 原 400 声称函数名无效。这项**仍是失败**，不能定位拒绝层。 |
| `responses_background`、`params_compact_type` | 后台流须成功完成并返回后台标识；压缩须成功完成，且同一 `compaction` 条目含非空密文 | 旧分别 400 `not_supported` / `invalid_input`。这两项按渠道扩展要求计分。 |
| `openai_sdk_fingerprint`、`params_conversation_request_id` | 成功响应须包含非空字符串指纹，成功响应里缺失或空白计失败；带会话标识的请求须取得有效 Chat 回复 | 原指纹缺失；带会话字段获得回答不证明身份、透传或存储。 |
| `reasoning_tool_history` | 移除 DeepSeek `thinking` 开关，按 Kimi 方式完整回传首轮 assistant 消息、工具结果和调用 ID | 原 DeepSeek 形状在本渠道通过；不据此给新版形状补记通过。 |
| `normal`、`normal2`、`multi_system`、`multi_turn`、`system_only`、`stream_last_chunk`、`stream_usage_repeated` | 保留通用对话、历史回放与 SSE 帧级证据，按渠道兼容夹具验收 | 原七项通过；不代表测过其他输入形状。 |
| `json_object`、`json_object2`、`json_schema`、`tool_calling1..4`、`tool_choice_none1..4`、`tool_choice_required1..4` | 保留 JSON 业务值，以及默认/auto、none、required 的工具名、实参、调用/禁止调用和流式终态等原有正向语义 | 这些原用例通过；不证明所有模型或所有提示都产生相同内容。 |

## 运行、证据与兼容

所选主套件 key 为 `openai-chat.named-compat.kimi-k3.1-pro`；地址、凭据和模型由运行时绑定。原生 Responses 三项仍发往同一网关的 `/v1/responses`，其余走 `/v1/chat/completions`。表单提供五个媒体输入、`logit_bias` 与 `prompt_cache_key`；Kimi 固定边界由用例本身控制。没有额外输入也能预览。

```sh
# 全套预览：只渲染首步，不联网，也不对模型能力打分
go run ./cmd/llm-test-studio audit run --suite openai-chat \
  --cases-root data/cases/named-compat --all-cases --model kimi-k3.1-pro \
  --base-url https://example.test/v1 --dry-run --format human

# 独立预算边界预览，不属于常规全量入口
go run ./cmd/llm-test-studio audit run --suite openai-chat \
  --cases-root data/explicit-cases/kimi-k3.1-pro \
  --case kimi31.chat.max_completion_tokens_million_boundary --model kimi-k3.1-pro \
  --base-url https://example.test/v1 --dry-run --format human

go test ./internal/persistence/workspace -run TestNamedCompatibility -count=1
go test ./data/cases -run TestKimi31Named -count=1
```

独立预算探针以短提示发 `1048576` 和 `1048577`。前者验准入；后者保存实际状态和响应，不把「配置上限」与「输入+输出超上下文时自动降限」混成保证某一种 HTTP 结果。文档没有规定两类校验的先后，短回复也不证明实际生成了百万 token。**两步均待渠道实测。**

旧 v2.1.0 全量 Suite ID `a27a74c3-c193-5c39-b2b3-f36b97fffa67`、v2.0.0 八个分组和原 `named_compat.*` Case 保留已发布定义；历史计划、用户覆盖和已归档结论不按新规则重算。旧通用边界及严格 Responses 扩展可用旧计划或显式旧 Case key 运行。新用例需支持 `exchange_evidence_gate` 的 runner；跨端点和 Chat 流帧检查继续使用原有能力。无需数据迁移，旧二进制不支持新判定字段，降级后请使用对应版本的套件/工作区备份。

契约核对日期 **2026-12-08**：[K3.1 Pro 限制](https://platform.kimi.ai/docs/guide/kimi-k3-1-pro-quickstart.md)、[型号参数](https://platform.kimi.ai/docs/api/models-overview.md)、[Chat API](https://platform.kimi.ai/docs/api/chat.md)、[工具选择](https://platform.kimi.ai/docs/guide/use-tool-choice.md)、[结构化输出](https://platform.kimi.ai/docs/guide/response_format.md)、[视觉输入](https://platform.kimi.ai/docs/guide/use-kimi-vision-model.md)、[Responses API](https://platform.kimi.ai/docs/api/responses.md)。原生媒体文档不豁免渠道 URL/Base64 的业务要求。本次只做离线预览、合成回归和旧证据复核，没有新渠道实测。
