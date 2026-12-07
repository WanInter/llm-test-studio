# 接口兼容性测试集

在桌面功能测试中选择 **Kimi-Waninter-接口兼容性 · 全量测试**，绑定同一个模型和网关，即可一次运行全部 58 项。55 项走 Chat Completions，另外 3 项走 Responses；网关、凭据和模型需要支持两种端点。下表按主题解释结果，无需分别启动。每个 `case.json` 提供请求、输入和断言，CLI key 为 `named_compat.<原名>`。编号变体是本测试集的定义。

范围：运行时绑定的 OpenAI 兼容渠道，`POST /v1/chat/completions` 和 `POST /v1/responses`。没有一个参考模型同时承诺所有列出的功能。以下矩阵覆盖给定名称，不代表完整的供应商 API 契约。T1 为短请求，T2 包含准入边界或预期拒绝，T3 为缓存等相对高成本实验。这些用例均非默认 Case。

| 主题 | 数量 | 名称和判据 |
|---|---:|---|
| 基础对话与流式 | 7 | `normal`、`normal2` 分别使用字符串和文本块；`system_only`、`multi_system`、`multi_turn` 检查指定答案或回放历史中的值。`stream_last_chunk` 检查最后一帧的 `finish_reason` 及 `[DONE]`；`stream_usage_repeated` 检查整条流中恰好一帧非空 usage，且是结束后的独立汇总帧。T1。 |
| 结构化输出 | 5 | `json_object` / `json_object2` 对比扁平、嵌套的 JSON 业务值；`json_schema` 检查非严格 Schema。`json_schema_strict_with_no_additional` 必须返回严格匹配对象；`json_schema_strict` 仅移除 `additionalProperties:false`，预期明确的 Schema 拒绝。建议在同一模型上成对运行。T1/T2。 |
| 工具调用 | 14 | `tool_calling1..4`：默认单函数、流式带类型参数、候选中选对函数、同轮两种调用；`tool_choice_function`：强制命名函数。`tool_choice_none1..4`：普通文本、单工具冲突、多工具冲突、流式冲突，均禁止调用且检查文本。`tool_choice_required1..4`：提示偏向文本、空实参、多候选、流式有参，检查调用和解码后的实参。`reasoning_tool_history` 回放真实首轮调用和推理字段，再核对工具结果对应的最终文本。T1。 |
| 多模态与 OCR | 7 | `audio_cont_base64` / `audio_cont_url` 检查音频内容，`image_cont_base64` / `image_cont_url` 检查图片内容，`video_cont_base64` / `video_cont_url` 检查按时间顺序出现的内容；`ocr` 精确转写合成图上的编号。图片使用 `image_url`，音频 URL 和视频按用例中注明的扩展形状发送。素材及预期值详见对应 Case。T1。 |
| 生成参数与输出预算 | 16 | `max_tokens` 验证实际截断；`max_tokens_min` / `max_tokens_min_completion` 分别检查旧、新预算字段的最小正值和零；`max_tokens_max` 按目标上限 M 验证 M / M+1。`params_frequency_penalty`、`params_presence_penalty`、`params_temperature`、`params_top_p`，以及扩展 `params_min_p`、`params_top_k`、`params_repetition_penalty` 检查选定值和越界拒绝。`params_logit_bias`、`params_seed`、`params_reasoning_effort` 检查形状和非法取值；`params_stop_string` / `params_stop_array` 用无 stop 的对照请求核对截断。T1/T2。 |
| 提示缓存 | 4 | `params_prompt_cache_key` 检查短请求接纳字符串键、拒绝错误类型；`params_prompt_cache` / `params_prompt_cache_with_key` 分别重放无键、带键请求；`long_cache` 检查更长的公共前缀。命中依据是响应中可核对的 `cached_tokens`，快响应本身不算命中。键的接纳为 T1/T2，复用为 T3。 |
| 标识与网关扩展 | 2 | `openai_sdk_fingerprint` 将名称解释为 OpenAI SDK 的可选响应字段 `system_fingerprint`：字段缺失/null 时证据不足，错误类型失败；Studio 没有调用 Python SDK，也不从指纹认证模型身份。`params_conversation_request_id` 将名称解释为顶层同名字符串扩展，只检查该输入下能完成请求。T1。 |
| Responses 专项 | 3 | `params_compact_type` 使用显式 `compaction_trigger`，要求输出包含带密文的 `compaction` 项。`responses_background` 用 `background:true, stream:true` 跟到同一响应 ID 的 `response.completed` 和最终文本；不含轮询、重连或取消。`tool_namespace` 核对同一个函数调用项的命名空间、函数名、调用 ID 和参数。T1。 |

## 运行与判读

在仓库根目录预览一条请求（不会联网或消耗模型配额）：

```sh
go run ./cmd/llm-test-studio audit run --suite openai-chat \
  --cases-root data/cases/named-compat --case named_compat.normal \
  --model preview --base-url https://example.test/v1 --dry-run --format human
```

CLI 的 `--suite` 是连接协议。要预览整套，将上例的 `--case named_compat.normal` 换为 `--all-cases`，保留 `--cases-root data/cases/named-compat` 与 `--suite openai-chat`。此入口包含全部 58 项，无需再运行一次 `openai-responses`。去掉 `--dry-run` 实测会执行多步对照、缓存和媒体请求；所有步骤都执行时共 98 次 HTTP 请求。

- **模型与分词器**：`max_tokens_max` 的默认值只代表 Case 指定的参考模型；换模型时要一起改 M 和 M+1。`logit_bias` 的 token ID 也与分词器相关。采样参数的准入对照不能证明实际采样分布发生特定改变。
- **缓存**：使用允许缓存、能返回缓存计数的路由，注意冷启动前提；重复使用同一随机种子或缓存路由变化可能影响命中。单次未命中是这次实验的观测，不能推断整个端点不支持缓存。
- **供应商扩展**：`min_p`、`top_k`、`repetition_penalty`、推理字段回放、视频及音频 URL 按各 Case 注明的兼容变体验证。在不宣称支持的模型上，不能把这些失败计入其 OpenAI 标准接口缺陷。
- **版本**：单套件沿用 Case schema 3、Suite schema 1，使用独立的 Suite ID 和原有 58 个 Case ID。v2.0.0 发布的八个 Suite 从可选目录退役，旧计划仍按原 ID、成员和输入解析，历史报告不重算。远程运行全量套件需要支持 `openai_chat_responses_create` 的新版 runner；两项流式检查仍需要 `chat_stream_frames`。无需数据迁移。降级到 v2.0.0 后，新建计划里的全量套件引用不能由旧目录解析；旧版仍可运行它自带的八个套件。

## 依据

2026-12-07 核对的协议及来源；网关自定义字段的解释按上表，不能由官方文档反推其私有语义。

- [Chat Completions](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create)、[结构化输出](https://developers.openai.com/api/docs/guides/structured-outputs)、[函数调用](https://developers.openai.com/api/docs/guides/function-calling)、[提示缓存](https://developers.openai.com/api/docs/guides/prompt-caching)。
- [Python SDK 的 ChatCompletion 响应类型](https://github.com/openai/openai-python/blob/main/src/openai/types/chat/chat_completion.py)、[流式用量分片定义](https://github.com/openai/openai-python/blob/main/src/openai/types/chat/chat_completion_stream_options_param.py)。
- [Responses 后台模式](https://developers.openai.com/api/docs/guides/background)、[显式压缩](https://developers.openai.com/api/docs/guides/compaction)、[DeepSeek 工具调用时的推理字段](https://api-docs.deepseek.com/guides/thinking_mode/#tool-calls)。其他供应商和素材来源见对应 Case 的描述。
