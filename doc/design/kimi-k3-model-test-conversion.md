# Kimi K3.1 Pro：外部探针 → OpenAI Chat 转换矩阵（审阅稿）

**决策对象**：哪些源测试可保真转成 Case，哪些只能保存样本，哪些不应进入本协议。不是对整个 Kimi API 的全面契约审计。下列状态描述设计可行性，不是执行结果、覆盖率或供应商认证。2026-12-01；目标 `40bc16a7`；未执行真实推理、未制作 Case/Suite。

## 证据与阅读方式

源根 `/Users/mageia/Sync/MageiaWork/Clients/Waninter/llm-relay-test/skills/kimi-k3-model-test`；R=`scripts/run_kimi_k3_tests.py`，B=`scripts/binary_acceptance.py`，Q=`scripts/run_capability_questions.py`，TC=`references/supplier-admission-k31.md`。每行首列给出文件别名及行号。目标根 `/Users/mageia/Sync/MageiaWork/Clients/Waninter/llm-test-studio`。`scripts/probe_catalog.json:2–46` 确定源组别；`references/test-matrix.md` 仅是解释，和代码不一致时保留差异。报告应保留原始 sampling 和现行 acceptance 两列：观测 WARN/SKIP、阻塞、没执行、证据不足均不能自动变成 PASS；历史失败不得重算。401/402/403、429、5xx、超时、错误模型路由默认不能充当参数拒绝，坏 key 专项除外。

**官方依据（2026-12-01 实际读取公开文档，不是调用模型）**：

|编号|直接 URL|支持的判断及限制|
|---|---|---|
|D1|https://platform.kimi.ai/docs/api/models-overview.md|表格明确包含 `kimi-k3.1-pro`；上下文 1M；thinking 参数不支持；effort low/high/max，缺省 max；temperature=1、top_p=.95、n=1、两种 penalty=0 固定；修改返回错误。切换 effort 影响前缀缓存。|
|D2|https://platform.kimi.ai/docs/api/chat.md|Chat/流式 usage、最终 usage chunk、JSON object/schema、partial；implicit TTL 5m/1h（默认 5m，档位独立），读写 token 有不同含义；Chat 不回显 mode/ttl。`max_tokens` 已弃用，未据此推断与新字段同传的优先级。|
|D3|https://platform.kimi.ai/docs/guide/use-tool-choice.md|auto/required/none；要求至少有一个可调用工具；指定函数对象和 thinking 不兼容（400），故不能从泛用 forced 正向格推断公共 K3 应接受。|
|D4|https://platform.kimi.ai/docs/guide/use-dynamic-tool-loading.md|消息内 `system.tools` 可注入完整定义；不等于所有布局×choice 组合均有相同保证。|
|D5|https://platform.kimi.ai/docs/guide/use-kimi-vision-model.md|K3.1 Pro 有视觉能力；图片 data URL、上传后 `ms://` 引用；页面明确公网 URL 图片不支持。不要把视频输入等同于任意公网视频 URL 必可取回。|
|D6|https://platform.kimi.ai/docs/guide/kimi-k3-1-pro-quickstart.md|K3.1 Pro 的基本调用、推理强度、视觉、动态工具、结构化输出、Partial Mode、1M context 与当前限制；精确型号参数仍以 D1 为准。|

除上述能直接找到的事实，下面的**具体提示答案、次数、拒绝状态集、SSE 审计细节、延迟/命中阈值、供应商扩展**均是源测试目标或业务约定，不自动视为官方承诺。Kimi Code 历史端点、公共平台与候选中转三者分开；同名不证明同模型、同配置。普通网关私有扩展必须先取得该端点声明。排除：源未涉及的完整 1M token 边界、其余参数组合、上传/文件生命周期、鉴权轮换、渠道归因/真实扣费等；不将 `/models` 当作身份测试替代品。

**目标表达图例**（后文的缩写明确指定 source/operator，并非新 DSL）：

- H = `http.status` + `equals`/`in` 或 `gte/lt`；RSP = `response` + JSON Pointer；U = 原始 `usage`；TXT = `text`（原文，按行选择 `trim`）；M = `metrics`；S = `stream.completed equals true`；X = `requests`（`/i/http_status`、`/i/response`、`/i/events`、`/i/stream_completed`、`/i/metrics`）。ERR = H in [400,422] **且** RSP `/error` type object；它本身不排除额度、鉴权、服务或超时等阻断，必须另查完整错误正文和传输证据。不要求逐字错误文案，若子项要求字段归属则另核。正例按各行验证角色、choices、内容/工具、finish 和 usage，不以 2xx 代替。数组先验长度再 `each`，避免空集真。
- `internal/testspec/assertion.go:32–145,326–404` 支持 `all/any/each`、`expected_from`、`unique`、`sum_equals`；`assertion_collection.go:12–58` 有 `trim/json/json_types` 等转换。`text` 可先 `json` 再取指针；其他 source 通常先 pointer 后 transform；参数字符串可在完整 pointer 后 `json` 与整个对象或候选对象比对。`spec.go:decodeValue` 用普通 Go JSON 解码，不能检查 duplicate key；`type=integer` 会把 `1.0` 这类 JSON number 当作数学整数，不能代替源 Python `type(value) is int` 的字面类型检查。无断言时 verdict 是 not_applicable（`assertion.go:147`），观察 Case 应留证据而非跑一条永真断言。负例须离线确认错误正文被捕获；支持 failure_status 不等于能把任意缺失自动归因。
- `internal/protocols/openaichat/module.go:37–137`：默认 POST `/v1/chat/completions`；独立 `models.list` 为 GET；输入文件仅 create 且无 workflow。`internal/testspec/spec_test.go:50–55,109` 禁 authored method/path/headers/body.model，演示 `$response`。`runtime/sequence.go:12–82` 可 delay、`reuse_request_from`、引用之前的 response；仅本 Case，非动态重试、任意脚本或跨运行 join。`internal/testspec/types.go:124–144` 交换记录包含响应体、events、可选脱敏响应头；`internal/protocol/cache_usage.go:4–8` 有两档 Msh 数值指标。是否实际采集 header 要核对 Run 能力与 truncated 标记。
- `internal/protocols/openaichat/stream.go:29–220` 聚合 deltas、finish/ID、首片段、最终 usage；events 最多 256，Go JSON 解码不等价于源逐字节 UTF-8/空行审计。缺帧、截断不能证明原始流合规。`internal/testspec/input.go:140` 限 PNG/JPEG image_data_url，不用巨型内联字符串或客户字节规避绑定。
- **策略**：T0 是本轮纯静态设计/后续离线验证；表中 T1 短功能、T2 入站负例、T3 重复/缓存/媒体高成本/性能。默认=建议纳入日常子集（执行仍需授权），手动=opt-in，禁用=不建可执行 gate。`partial` 只可发布明确标名的子目标；`deferred` 有路径待夹具/成本；`blocked` 需能力或证据；`documentation conflict` 必须分产品/分契约，不能改提示或删除字段后算原格通过。表按源 ID 计，不把一个源 ID 误当一个目标 Case。

## Runner：29 默认（源分组，不是建议全部自动跑）

|源 ID / 定位|请求、资产与关键预期（分号分隔独立子格）|目标表达与理由|层/建议|状态|
|---|---|---|---|---|
|basic R1364–1398,B2357–2364|单条 `Reply with exactly: K3_OK`，无 stream；恰一 assistant，trim 后精确 K3_OK，model 字符串、usage 对象|单请求：H、TXT trim equals、RSP type/length_equals/equals；不是测试真实身份|T1 默认|convertible|
|usage-fields R738–760,1408–1498|USAGE_OK；prompt/completion 非负整数；四个缓存位置至少一条证据（见下）；0 有效。追踪 ID 优先五个头，其次 error.request_id、response.error.request_id、request_id/requestId/id，不从前缀猜来源；畸形容器不能当缺失|单请求：U type/gte、any，RSP type/non_empty，X header 与 body 分支；四个缓存位置要逐一校验所有已返回值及 cached≤prompt，再把“至少一个位置有证据”作为独立要求。目标 `type=integer` 会接受 `1.0`，不能复刻源 Python 的 JSON 整数字面量检查；已协商头才可证，保留来源|T1 手动|partial|
|structured R1499–1530,1789–1823,B2365–2379|schema(strict、禁止额外键)及 json_object（允许额外键），均须 stop、assistant、原始正文 JSON 对象 city=Paris、number 数值42|两单请求：TXT json/equals 或逐 pointer equals，RSP；重复键会丢，不能声称复现严格解析器|T1 手动|partial|
|tools R2100–2139,B1773–1828|省略 choice，北京天气→注册 get_weather，type=function、非空唯一 ID、严格 JSON 仅 city 且北京同义词、finish=tool_calls|单请求 RSP each/type/unique、arguments json/对象核对；重复键及字符串归一差异需原文复核|T1 手动|partial|
|tools-parallel R2661–2724,B1773–1828|auto，一问北京天气+东京时间；须两个不同工具 get_weather/get_time，各自正确 city、唯一非空 ID，finish=tool_calls；单调用不能算并行成功|单请求 RSP length_equals/unique/each、any 处理乱序，参数同 tools；这是多调用选择而非服务器物理并发证明|T1 手动|partial|
|tools-dynamic R1868–2088|calculate 同一声明：消息内/顶层 × omit/required 共四格；单调用、ID、名称、参数 schema 与23×47、finish；从有效 omit 优先 scoped 否则顶层，最多回填一次→stop、无新调用、明确肯定1081；scoped_required 的特定参数拒绝可作组合兼容证据而非支持|独立格+选定布局 sequence，X 各步，`$response` 整 assistant（含 reasoning）及 call id，TXT regex；不能编排条件优先级/自动回退，不用四个格任一 PASS 顶替其他|T1 手动|partial|
|stream R2725–2748,B2004起|stream=true，问 STREAM_OK，不加 stream_options；有可见 delta、事件、terminal finish、同身份、DONE，raw 帧合法；不可要求此格返回 usage|单请求 S、TXT non_empty、RSP finish、M stream_frames/stream_response_ids/stream_data_after_done、issues；不能证明原字节帧完整|T1 手动|partial|
|reasoning R2971–3062|同题 1+1，两格 disabled/enabled。disabled 回答且无可见推理，或源默认接受有明确 cannot disable 的400/422并且 enabled 成功；严格开关要求 disabled 正例。enabled 可见 trace 仅观察|单请求拆分，H、RSP/ TXT non_empty、M reasoning_visible、错误信息；D1 明示公共 K3 不用 thinking，两个原请求都不能当通用正例，omit 不是同格|T1 禁用|documentation conflict|
|image-base64 R294–305,3364–3429,B1740–1750|一张已验证 kimi-k3-grid-a.png，image_url data URL，逐行六色 yellow,blue,red,green,magenta,cyan；合法 stop、归一后全串相等（不接受子串/换序）|单请求 file input + H、RSP、TXT 锚定 regex；源查找范围还包括 `/Users/mageia/Sync/MageiaWork/Clients/Waninter/llm-relay-test/assets/`。实现前必须在该实际搜索路径复核大小、SHA-256 和视觉真值，再配置目标资产解析器；本矩阵不复制资产|T1 手动|deferred|
|video-base64 R294–305,3364–3429|完整已验 kimi-k3-dog-beach.mp4 → video_url data URL，stop 且精确 beach；不能替换成 URL、JPEG 或 token 增量|无 MP4 file binding；H/TXT equals 只能在能发送原件后用|T3 禁用|blocked|
|responses-protocol R2841–2910|/responses 普通+SSE，object/id/status、message/output_text/usage、created→终态；failed/incomplete 是协议终态不是任务成功|非 Chat 路由；本协议无合适 source/operator，不伪造 Chat body|T1 禁用|out of scope|
|anthropic-protocol R2911–2970|/messages 普通+SSE，x-api-key + anthropic-version，message/id/assistant/text block/stop_reason/usage、message_start→message_stop|非 Chat，头和协议生命周期不同；不支持/无适用断言|T1 禁用|out of scope|
|tool-choice-matrix R2140–2255,B1773–1828|六格：forced 对象→恰 get_time(Tokyo)；required 在不要调用的题面仍调用；同题 implicit 对照；auto 允许选择；字面 default 非标准，证据充分的参数拒绝≠支持；none 无调用、非空正文。各调用检查注册名、city、ID、终态；required 成功不代表 forced 成功|六单请求/X；RSP equals/unique/each、TXT non_empty、ERR；D3 指出 thinking 下 forced 应拒绝，旧 sample 的 WARN 与 acceptance 及公网适用性分列。不能默认要求 forced 正向|T1 手动|documentation conflict|
|stop-sequence R4970–5108|固定水果列表，stop 为字符串 `、橘子` 与单元素数组两格，正文 trim 精确 `苹果、香蕉`、finish=stop；明确出现停止串是另一失败，length/content_filter 为证据不足|两单请求 H、TXT trim equals/not_contains、RSP finish；区分提前耗尽与语义违规|T1 默认|convertible|
|stream-integrity R5557–5601,B2004起|另发 include_usage=true；完整终止、最后 usage、ID 一致、reasoning/正文/tool 任一非空活动，拒绝非法 delta、重复 DONE、终止后数据、错序；服务错误和 malformed 分开|S、M stream_final_usage_count/stream_finish_count/stream_data_after_done/stream_invalid_delta_count/stream_response_ids、X events、issues；缺严格 UTF-8 和全部原帧|T1 手动|partial|
|usage-consistency R5602–5700|单次 count1..20；非负整型 prompt+completion=total；四个 cached 字段若出现均≤prompt；reasoning 另报不重复相加，不由此强加≤completion。可选 detail 容器缺失/null 是未知，显式空 child 非法；可比计数差异单列|单请求 U type/gte、sum_equals、lte expected_from、any 分缺失/null/object；每个已返回计数及 cached 上界都要逐项校验，不能只接受首个有效位置。目标 `type=integer` 会接受 `1.0`，与源 Python 整数字面量判据不同；按原始 usage，非真实计费|T1 手动|partial|
|response-id-uniqueness R5109–5191|同一非流式请求三次，每次非空 ID 且互异；created 同秒合法，不证明重放|sequence 两次 reuse；X length_equals 3，并逐 exchange 核验 `/http_status` 为 2xx、`/response/id` type=string 且 regex 含非空白字符，再对未 trim 的原 ID 做 `unique /response/id`。只用 non_empty 会误收对象/数组/纯空白，错误响应也不能通过；只在单次 sequence 内比较|T1 手动|convertible|
|max-completion-tokens R5711–5799|count 1..500：仅 max_completion_tokens=48；双传 max_tokens=512 和新字段48；负值 -1 独立。前两格整数0..48、非空 finish 且 count=48 或 length；提前 stop 不算触边。负例 ERR|三个单请求 U type/gte/lte、RSP finish/all/any、ERR；目标 `type=integer` 不等同于源 JSON 整数字面量。2026-11-02 的 Kimi Code `k3` 历史样本在单传和双传均上报51，另一历史端点分别上报48和512；两格都必须保留产品/日期和原数值，字面超限仍失败但不推断真实生成量，也不发明容差|T1/T2 手动|partial|
|error-handling R5448–5556|invalid_model、messages 字符串、空 messages、temperature 字符串、max_tokens=-1、top_p=1.5、temperature=3；另坏 key→401/403，429 仅自然观察。禁止 200+error 假成功|六个 body 负例 H + RSP /error type；坏模型须独立 Run 路由，坏 key 独立隔离凭据，不能写 Case；不可制造限流或接受任意服务器失败|T2 手动|partial|
|image-public-url R3331–3363,3364–3429|单个不泄题的受控 HTTPS image_url；默认精确 hand，合法 stop；无夹具/URL 含答案不发请求；不证明远端实际抓取|可构造单请求 H/TXT 锚定 regex；D5 明确公网图片非公共平台支持形式，仅对声明扩展的供应商人工启用|T1 禁用|documentation conflict|
|param-passthrough R5192–5304,B42–51|同一短题16格：正向 temperature=0、top_p=.1、seed=42、stop=[OK]、max_tokens=1、presence_penalty=2、frequency_penalty=2、n=2、logit_bias={"0":-100}、json_object；负向 temperature=-1/3、top_p=1.5、max_tokens=-1；观察 max_tokens=0、repetition_penalty=2|拆单请求记录 H/RSP choice、finish/usage、ERR；D1 五个固定参数与泛型正向目标抵触。Kimi profile 下单独解释；负例4格可复用；同状态不证明透传或效果|T1/T2 禁用|documentation conflict|
|model-identity R4902–4969|固定分词题取 prompt_tokens；自述题取正文；均 omit thinking，不请求官方；无同条件基准|两观察 Case U type、TXT non_empty 仅作为采样字段；即使均吻合也不能鉴定真实后端型号|T1 手动|partial|
|tool-enum-strict R52–98,2256–2441|strict kvv_walle_case，required、thinking=enabled、max_tokens=2048，普通+SSE，恰一次命名调用，finish=tool_calls，arguments 仅 value，逐字符属于 R52–71 的完整枚举（保留重复项、前导空格、字面反斜杠）；SSE 重组且 DONE|RSP length_equals、arguments json/in（对象列表，非 trim）、S；D1 不支持原样 thinking；保留原组合与不带字段的另案，不声称后者复现前者|T1 禁用|documentation conflict|
|invalid-param-reject R2446–2595|六体 × {非流式、stream=true+include_usage=true} 共12格：rf-type bogus；rf-schema 仅 name 无 schema；rf-object 无 json_schema；tc-absent required 无 tools；tc-empty required+[]；tc-type 有合法天气工具但 choice=bogus。每笔 ERR，不以 200 错误帧当作准入拒绝|非流式与 SSE 分开审查。非流式可按 H in + RSP `/error` type object；SSE 错误帧可能因目标合并顶层字段而丢失或伪造 `/error`，混合 choices、字段冲突、截断和尾随事件均需反例。ERR 本身也不排除错误正文中的鉴权/额度/服务阻断；未补齐前 SSE 格不进完整准入 gate|T2 手动|partial|
|json-schema-strict R1531–1585,1632–1788|相同 Alice/30/person 原始转义、low、1024、strict=true 串行10次；每次200、恰一 choice、stop；原始正文直接解 JSON，禁止围栏、重复键、非有限数、漏/多字段；age 整数值，name 精确|Plan 串行或受步数限制时分 Run；每样本 H、RSP length_equals、TXT json/equals、json_valid；默认解码无法严查重复键，10/10 需外汇总，不能把单次 PASS 当全部|T3 手动|partial|
|completion-budget R99–146,2749–2835|固定高推理长题，high，SSE include_usage，max_completion_tokens=64/128/256 三格；源先检查完整流，再判超限，最后要求 length；完整 stop 但超 cap 仍失败。HTTP/传输、解码、缺 DONE/finish 或流完整性故障会停止后续档。未触边不判超额|核心计数可用 H/S/RSP finish、U integer/lte、M final usage，但 `type=integer` 仍非源字面类型。独立三笔或普通 sequence 只是新采样设计，不能复刻源停止条件和跨档 WARN；比例/差额可外算，严格 stream 审计仍缺，不证明计费/实际生成量|T1 手动|partial|
|output-controls R5800–5893|同题计数 max_tokens=48，仅 n=1/2 不同；n1 一个 assistant、index0、计数≤48且触边；泛型 n2 两项、唯一 index0/1，聚合 usage 非逐项；Kimi profile 反向要求结构化拒绝并核归属|两单请求 U lte、RSP length_equals/unique、ERR；D1 n 固定1，应选 Kimi 口径，泛型 n2 PASS 不适用；不能混算|T1/T2 手动|documentation conflict|
|video-public-url R3331–3429|单个受控不泄题 HTTPS video_url；stop 且固定 flower（或预验指定真值），无夹具零请求；独立于内联|单请求 H、RSP、TXT 锚定 regex；URL 字符串可表达，不需要 MP4 file binding；需受控资产/端点声明，不能由 URL 识别证明下载链路|T3 手动|deferred|
|param-passthrough-kimi R5305–5447,B42–51|16格：temperature 1/0、top_p .95/.1、presence_penalty 0/2、frequency_penalty 0/2、n 1/2 五对（前允许后一律限制）；另 temperature -1/3、top_p 1.5、max_tokens -1 四负；logit_bias {"0":-100}、max_tokens=0 两项官方历史差异观察|每格单请求：允许 H、RSP choices 长度1、index0、assistant；限制/非法 ERR，字段归属另存；两观察不 gate。D1 支持固定值而非所有错误体或私有产品细节；不证明真实透传|T1/T2 手动|convertible|

## Runner：6 个可选、4 个 legacy

|源 ID / 定位|请求与关键预期|目标表达与理由|层/建议|状态|
|---|---|---|---|---|
|cache R3587–4066|standard：新 nonce、4000词，cold→完整 exact→三次同前缀变尾，间隔3s；threshold：4000/8000/16000 词各一 batch，按实报 token；retention：warm 后等60/600秒再查；baseline：1500词校准→约2000 token 前缀、每笔约2048–2560，串行5笔，含冷笔 Σcached/Σprompt≥.39 或≥同条件官方值×.5。分别报告 exact/prefix hit、缺字段/0，不能以快代表命中|sequence delay/reuse，固定 nonce 作 Run input 保证组内相同/组间新鲜；X 各步 U cached>0，计量需保存全部样本；无跨 Run 求比/校准器，无 sticky header；TTL 另见问卷|T3 手动|partial|
|performance R171–211,4067–4494|single：默认10样本/并发1/32词/256输出、完整 SSE usage；baseline：校准4000词，每档20样本、1024输出。六档 token 范围/配置并发/P50/P90秒：<8K/60/2/5，8–16K/50/3/6，16–32K/40/4/8，32–64K/15/6/12，64–128K/10/8/16，128–256K/5/10/20。K3 家族 TPOT P50 参考20秒；按实际 profile/温度留档（Kimi 对照1而非通用.7）；并发设定非实际并发保证|Plan 分档，单请求 M ttft_ms/tpot_ms/e2e_ms、U completion、S；成功样本统计 min/P50/P95/max/mean，档内 P50/P90、OTPS=completion/total秒，TPOT=(total−TTFT)/(completion−1)。非同条件不可比较；无 Case 级样本筛选/分位 gate，不把缺样本当低延迟|T3 手动|partial|
|upstream-fingerprint R4495–4877|默认30次，流/非流分组，预算16，并发1；仅同模式及有效 thinking 比较 ID 样式、可见 reasoning、usage schema、prompt token、服务错误/不完整流；不要将样式数当上游数|Plan 两模式+观察，RSP /id、U type、M/S；分布与真实渠道须外证，差异不是路由证明|T3 手动|partial|
|context-window R5985–6055|4000/16000/32000 个词递增长输入，尾部 Reply with OK，预算1024；逐格一个 assistant、trim OK、stop、无 error；记录最大成功词档、真实 prompt_tokens|三单请求/Plan：H、RSP length_equals/equals、TXT trim equals、U；仅证明指定输入能得到答案，不等于保留开头、1M 窗口或实际截断点；待授权长输入|T3 手动|deferred|
|reasoning-effort R212–222,6080–6277|100人帽子同题，low/high/max 默认每档3次，max_completion_tokens=131072；比较 reasoning_tokens，全部缺失才用可见 reasoning_chars；缺样本、均值、倒序/重叠分别记录|Plan 三档观察，U type/gte、RSP reasoning 字段；单请求无分布聚合；D1 证明枚举而非样本单调，更不能证明透传|T3 手动|partial|
|web-search R223–293,6283–6502|七形：web_search_options={}、带 search_context_size=medium、builtin_function $web_search、tools web_search、web_search_preview、GLM web_search.enable、enable_search=true；找 annotations/citations/url_citation/search_results/web_search_results/references 非空；区分拒称搜索、工具调用、回填假结果后的看到/采纳/怀疑|单请求+人工选中工具的 sequence，X `$response`、RSP non_empty、TXT；非 Kimi 形仅网关观察，引用/注入均不证明服务器真的搜索或从未搜索，不设因果 gate|T3 手动|partial|
|image R3065–3310|legacy 色块，本地已验 PNG，image_url/file 两形；思考参数阻碍时只 omit 作对照，识别六色与原组合独立|`image_url` 可用单请求 file binding + H/TXT regex；源 `file` 格实际写 `file.file_data`，目标只允许 `image_url.url`，该格仍阻塞。不能自动选择条件重试，替代形与 hash 需单列；不代替 image-base64|T1 禁用|partial|
|video R3065–3310|legacy MP4 作 video_url/image_url/file；同题纯文本基线，stop 有效答案且 prompt_tokens 增量≥32，只是计入上下文的代理指标，不是 beach 识别；必要时 omit thinking 对照|不支持 MP4 绑定；U type/gte 及人工求差只做历史解释；不能以换帧/换 URL 解锁|T3 禁用|blocked|
|media-public-url R3430–3586|受控图 image_url/file 两形、视频 video_url/image_url/file 三形，各自识别 hand/flower；分开标准形、替代形、缺 fixture、HTTP 拒绝、识别错；不接受“任何一形200”|五单请求 H、RSP、TXT regex；非标准形/公网为扩展，按端点声明手动；历史报告明确各形，不升级为公共能力|T3 禁用|partial|
|media-input-pair R5894–5984|同一受控不泄题 JPEG：先 GET 获取完整资源，再同题分别传公网 URL/下载的 base64，看两格是否 stop 且识别 hand；不能用不同图替代|手动预取/验 hash 后分别 URL 单请求及 file 单请求；H、TXT、RSP。Chat 不会先 GET，file 不可放 sequence，需外部保同源证据|T1 禁用|partial|

## 观察问卷（原程序不做 PASS/FAIL）

下表的 operator 只列采集或人工解释可用的字段。采用无断言 Case 或单独标名的事实子断言，输出“观察到/未观察到/无法判定”，不把问题本身改成准入 gate。

|源 ID / 定位|请求与期望证据|目标表达与理由|层/建议|状态|
|---|---|---|---|---|
|q1-cache-write Q520–646|默认 TTL fresh 冷+标作 repeat；读 cache_write_tokens、cache_creation_input_tokens、两档 Msh 写头及 cached_tokens；写>0 是写入证据，未知≠0|观察 sequence/X、U type/gt、M 两档。Q535 每次重生 nonce，所谓 warm 不是字节相同；复现源样本与修正后 reuse 对照必须分别命名|T3 手动|partial|
|q2-cache-1h Q647–716|implicit 1h 两笔；1h 头>0 表示写入该档，同时记录5m、总写、repeat读。仅总写/2xx不能归档，更不证明满1h留存|观察 X、U/M gt，实时时间另测；同 nonce 问题，单凭拒绝需区分服务与参数|T3 手动|partial|
|q3-ttl-support Q845–947|复用 omitted 默认格、1h 或补1h；可选 /responses echo；代码在单独1h成功时也可设置 accepted_5m=true。没有显式 5m 证据；echo/写档不等于经过 TTL 后还能命中|Chat 两单请求仅作观察，RSP/U/M；新增显式5m对照须标新设计；跨协议 echo 排除，不能从1h推出5m实测|T3 手动|partial|
|q4-usage-cache-write Q717–768|复用 Q1 冷样本或独立补采；区分 prompt_tokens_details.cache_write_tokens 整数（含0）、cache_creation_input_tokens 备选、缺失/受阻|观察单请求 U type/exists；标明路径来源，字段存在≠正写入；复用证据不重复付费|T3 手动|convertible|
|q5-cache-headers Q769–844|复用全部成功缓存样本，仅无成功样本时补一次；两档字段分别跨样本汇总，5m 只在第一笔、1h 只在第二笔也算两档均出现；解析整数字段，0 不等于不存在|每个样本可观察 X response_headers.values 和 M 两档指标，但“两档均出现”必须在问卷层跨样本汇总，不能用单 Case 的同响应双头断言替代；需 header evidence 未截断，否则未知|T3 手动|partial|
|q6-openai-protocol Q948–1027|同题普通+SSE；普通 chat.completion/choices/assistant/finish、整数 usage；流有事件、finish、DONE；不可把两路全遇 429 判为协议不支持|两观察 Case，RSP type/equals、U type、S/M；回答仅指采样协议特征，不鉴定型号或语义精度|T1 手动|convertible|
|q7-anthropic-protocol Q1028–1124|/messages 普通+流、x-api-key/version；type/id/assistant/非空 text block/stop_reason/input/output usage，message_start→stop|不支持 Chat 表达，无适用 source/operator；不以 Chat OK 回答此题|T1 禁用|out of scope|
|q8-partial-prefix Q1125–1242|末 assistant `1\n2\n3\n` partial:true，判首行4/从1重起/原样echo/不明；400/422 后才尝试 prefix:true。Q1178起 fallback 实际 post_json 重复传 endpoint，与 Q245 签名不符|单请求观察 TXT regex/equals；人工条件执行第二个格，记录源调用缺陷，不继承其失败作为供应商结论；D2 只支持 partial 资料|T1 手动|partial|
|q9-ttft Q1243–1323,1480起|春天一句话，默认10个串行 SSE；分可见正文首字与任意首片，P50/P90/P95/P99，失败单计|Plan + 观察 S/M ttft_ms，源 Q125–131 排序 round 索引；目标 TTFT 也可由 reasoning/tool 触发，不等于 visible 首字，无样本级等价双时间/分位 gate|T3 手动|partial|
|q10-accuracy Q96–110,1324–1425|同一8题×默认1次×候选/官方独立凭据：17×23+5=396、strawberry r=3、排序1,3,9,15、日期2026-04-15、倒序FEDCBA、348×27=9396、位和15、词数9。忽略空白/大小写比较；分端点计正确率与差距，受阻不是答错|Plan 独立 Run，TXT 锚定 regex/equals；外部按 task/repeat 对齐汇总，无当前同条件官方样本不出差值；不能借用历史基线|T3 手动|partial|

## 供应商固定规格：7 个评分项，不是十个通用探针

TC 文档只有 TC01、TC05 各分 A/B，TC02、03、04 没有独立 B 编号；它们的对照均列在原行。所有样本保持固定原文、指定预算、重复次数，不复用相似 runner 结果。阻断/未跑/待语义复核/明确不支持与真实失败分别列出。

|源 ID / 定位|请求与独立评分|目标表达与理由|层/建议|状态|
|---|---|---|---|---|
|TC01A TC16–25|同余题；low/high/max 各串行3次，再省略字段1次，非流8192；200、stop、数值423，Markdown 包住正确答案仍算 A 正确；997/1998 不对|Plan 10样本，与 B 共用同一响应，H/RSP、TXT regex 只判无歧义格式，含解释须复核数学结论；分档/总分外算|T3 手动|partial|
|TC01B TC16–25|上述同一10份，不另发；原始 message.content 必须精确字符串423（含前后空格、Markdown 都不行）|同一 Case 独立 assertion ID，RSP /choices/0/message/content equals `"423"`，不 trim；每档和总分另取逐断言，不能只看合并 verdict|T3 手动|partial|
|TC02 TC29–38|强制要求查北京天气但 choice=none；low/8192、非流3+流1。不得有工具，stop、非空可见合理解释、不得编天气。对照：none+只回复OK；原题移除 tools/choice；可选 required→结果回填|单请求/sequence H、RSP not_exists/null/length_equals 0、TXT non_empty、S/X events；不得将 reasoning 当正文；事实性解释人工复核，控制组单列|T3 手动|partial|
|TC03 TC40–49|原题 23*47、消息内 system.tools 仅 Calculator，low/8192 串行3次；HTTP 200、finish=tool_calls、名称、可解析 expr 等价算式；只答1081不算。顶层同工具 omit、required 各1次|单请求+Plan，H=200、RSP equals/length_gte、arguments json、regex 覆盖固定等价写法，其他算式人工核对（不执行不可信表达式）。同 D4；明确不支持按业务 gate 决定|T3 手动|partial|
|TC04 TC53–62|disabled/max_tokens=2048，OK/你好/23×47/一句春天各1；若声明支持须 stop、非空正文、可见 reasoning 缺失/null/空；对照 enabled+2048、disabled+max_completion_tokens=8192、基础低 effort|单请求 H/RSP/TXT、any、M reasoning_visible 辅助；D1 公共平台不支持 thinking。声明不支持记 UNSUPPORTED，不删字段重跑算成功，不证明内部不思考|T1 禁用|documentation conflict|
|TC05A TC64–77|完整 known-shapes-4s.mp4、15s.mp4 各2次，low/8192；前白底红方黄圆 ALPHA 11、后蓝方绿三角 BETA 22，stop+可识别两段。客户原视频/上游抽帧追踪另项，PNG只能诊断|无 MP4 binding、指定 zip/原件/逐帧真值缺失；未来 H/TXT/人工审片，不以海滩视频/截断 base64 替代；客户个案继续 NOT_RUN/REVIEW|T3 禁用|blocked|
|TC05B TC79–82|同15s素材另2次，独立评分；640×360/24fps/360帧，180帧边界约7.5s硬切；必须正向描述该时间点附近的直接切换，明确编造交叉溶解、文字重叠为失败；模棱两可 REVIEW|无原片/MP4能力；只有“未声称溶解”仍不够，还需人工核对约7.5s硬切的正向描述。不得用 TXT not_contains（例如“没有溶解”会误判）代人工时序核对，不能由 A 正确推出 B 正确|T3 禁用|blocked|

## 不进入 Case 的执行与证据边界

|源 ID / 定位|请求/资产、目标预期|目标表达与理由|层/建议|状态|
|---|---|---|---|---|
|burn_chutes scripts/burn_chutes.sh:4–14,82起|Kimi-K3-TEE，多 worker 默认10，跑至额度/鉴权/接口停止，429/5xx/网络持续告警退避|不支持：不同型号、耗尽额度无有界业务断言；无适用 operator|T3 禁用|out of scope|
|burn_modal_glm53 scripts/burn_modal_glm53.sh:2–15,24起|Modal GLM-5.3 循环轮换提示/温度/effort/预算/流式，认证失败或连续429停止|不支持：型号不符、长稳耗尽不是 Chat Case；无适用 operator|T3 禁用|out of scope|
|burn_morphllm scripts/burn_morphllm.sh:4–14,81起|morph-kimik3-fast 默认8 worker，持续请求/TSV 聚合，额度/异常处理|不支持：非目标模型且无限费用风险；无适用 operator；不得移植为默认 Plan|T3 禁用|out of scope|
|historical-baseline baselines/official-kimi-code-20261112/README.md:1–13|2026-11-12 Kimi Code k3/k3.1-pro/highspeed，采集时默认22项非当前29；原始 JSON/HTML 有正文/推理，SHA 与安全结构摘要另存|只参考已脱敏结构、日期、产品与采样方法，不导入原件、request ID、回答或可关联数据；无运行/断言。历史拒绝、429、缺字段不是新 gate|T0 禁用|out of scope|
|measure_video_ttft scripts/measure_video_ttft.py:33–53,78–118,132–222|独立辅助脚本：同题纯文字/完整 dog-beach MP4 各默认10次 SSE，256输出；`first_byte_ms` 实际到首个可解析的非 DONE `data:` JSON，`ttft_ms` 可由 reasoning_content 或正文触发；另记 total、prompt_tokens、min/median/P90/max、视频P90与文本比值及8秒线；成功HTTP数和可测样本数分开|目标 `ttfb_ms` 是 HTTP 首响应字节，TTFT 还可由工具分片触发，三者时间点不同。文本 Plan 的 M ttft_ms/ttfb_ms 只能作不同口径观察；视频绑定和跨组统计缺失，不能用它们复判源8秒线；不复用其端点/Key 文件|T3 禁用|blocked|

**横切边界与反例**：

1. 自定义入站 header（含 sticky session）与可读响应头是两件事。不能用 `$input` 把 key 塞进 message/header；坏 key、坏 model 隔离到单独 Run，未授权不执行。非 Chat 两个协议及 Q3 echo 均不改 path 绕过。
2. 公网 URL 不是 file input，也不是 URL 抓取证明；预检 HTTPS、无用户信息/查询/片段/答案及其 slug，缺夹具不发请求。内联按 R294–305 核对 SHA-256、上限、MIME；known-shapes 附件另需逐帧验证。仅编码后字节变大、HTTP 200 或任意正向关键词都不是视觉真值。
3. `unique` 只能比较一次 Observation 中可见数组；序列可验证三笔 ID，而不能验证多个 Run 的全局唯一。TXT `json_valid` 与对象比对可拦 fence/错类型/多键，但 `{"age":0,"age":30,"name":"Alice"}` 是会被普通解码覆盖的反例。完整严格 JSON 需独立重复键检查或人工查原文；SSE 亦不能从有限解析事件补出原始字节。
4. Q1/Q2 重新生成前缀的“warm”与 R cache 的真正 exact repeat 不同；Q3 默认5m与显式5m不同。写头>0只说明该样本报告写档，不证明 TTL 实际保持；延迟降低不是命中。读计数来源：`usage.prompt_tokens_details.cached_tokens`、`usage.input_tokens_details.cached_tokens`、`usage.cached_tokens`、`usage.cache_read_input_tokens`。写计数不与读计数混用；等待测试可能刷新 TTL；必须固定 effort、前缀、渠道，隔离刷新链。跨样本门限/官方对照不冒充单笔断言。
5. 统计用 Plan/Run 管理并发、重复、预算和端点，外部受控汇总保留分母、失败/受阻数、分位算法、单位、配置；不将不完整流混入成功分布。本稿不设计无限压测、旁路追踪、凭据分发、归因爬取、历史报告再评分或渲染器迁移。`request_diagnostics.py`、`protocol_sse.py`、`binary_acceptance.py`、`failure_observations.py` 等是判读依赖，不另计探针；`measure_video_ttft.py` 是独立辅助测量，非 catalog ID，另见下述辅助范围。

## 目标组织与后续验收（均未执行）

建议沿用 `data/cases/openai-chat/<directory>/case.json`，新目录 `K31-relay-<源id>-<格>-<wire>`，key 前缀 `kimi-k31-relay.`，例如 `kimi-k31-relay.invalid-param-reject.rf-schema.stream`。先以已存在 `data/cases/kimi-k3.1-pro/case-inventory.md`、协议 Case、`data/suites/openai-chat/kimi-k3.1-pro.suite-profiles.json` 逐一核对**固定 body、模式、断言、成本及数据来源**。完全等价者是否复用现存 Case 需在实现范围中明确；不得仅因名称相近就复用 ID。确需新增时，在首次定稿生成一个显式 UUID（随机 UUID 或仓库既有 UUIDv5 约定均可），写入后持续保持稳定；后续更名或内容修订不得重新推导或替换 ID，也不重用旧 ID 改断言含义。此稿未生成 UUID。

新增时优先 schema 3，必填具体 `description`，或现存 schema 2 无 description；`definitions['openai-chat']` 明确 inputs、request.body、assertions；不写 model、baseURL、credential、负载，Run 选 Kimi K3.1 Pro+目标渠道。Suite schema 1 仅按顺序引用 `case_id`、显式 inputs/bindings。建议独立 manifest `data/suites/openai-chat/kimi-k31-relay.suite-profiles.json`，避免覆盖现有模型 manifest。每个 profile 的 directory/key 唯一；不加未生效的模型选择字段。

|建议 profile 后缀|入选与排除|
|---|---|
|smoke|basic、stop 两形；小而可审，不收 partial/观察项替代完整 gate|
|admission-negative|非法参数的非流式格、预算负数、已获确认的 Kimi 固定参数负格，去重复，不含坏 key/模型与诱发限流；SSE 格须先通过完整错误帧、混合帧、截断和服务阻断反例，否则不进完整 gate|
|tool-and-stream|独立命名已可验证的工具、流式事实子目标；严格原始证据未补齐前不作为完整原探针|
|supplier-fixed|TC01A/B 同样本与 TC02/03 原题和对照；语义审核、聚合分开；不放冲突 TC04 和缺资产 TC05|
|observation|问卷 Chat 部分、型号/参数/指纹等仅留证，不和自动准入混跑|
|media-manual、cache-manual、performance-manual|分别绑验真资产、新鲜前缀/等待、经批准的有上限 Plan；不自动运行；两种样本产品、费用上限与重试策略先审定|

后续实现需先检查 dry-run 的 Case UUID 是否复用、冲突/禁用行未入日常、同一响应能否独立评分、错误体/SSE/重复键/缺证据反例，分别用本地假 transport 回归。建议在目标根：

```sh
python3 .agents/skills/api-boundary-test-case-design/scripts/audit_case_coverage.py data/cases/openai-chat --key-prefix kimi-k31-relay.
python3 .agents/skills/api-boundary-test-case-design/scripts/build_scenario_suites.py --cases-root data/cases/openai-chat --suites-root data/suites/openai-chat --manifest data/suites/openai-chat/kimi-k31-relay.suite-profiles.json
# 仅在实现另获批准并审阅预览后，以同样参数 --write 生成，再用 --check 核对。
python3 -m unittest discover -s .agents/skills/api-boundary-test-case-design/tests
go test ./internal/testspec ./internal/protocols/openaichat ./internal/protocols ./internal/application/casecatalog ./internal/application/suitecatalog ./internal/application/runs
git diff --check
```

### 实现审阅时需要保真的细节

- 源 R52–71 `TOOL_ENUM_VALUES` 全部成员（JSON 字符串转义表示，非实际换行/Tab；重复值有意保留）：`[" true","\\ntrue","  false","\\rnull","\\ttrue","  null","  true","  false","\\r","\\n","\\t"," ","  "," a"," they"," \\n\\r\\t ","\\","\\t\\n\\r"]`。逐个对象候选做 `in` 比较，不能对 value 做 trim/lower。公开 K3 的 thinking 冲突仍存在。
- R1408–1430 五个候选响应头依次是 `x-studio-request-id`、`x-request-id`、`request-id`、`x-trace-id`、`x-oneapi-request-id`；只保留标明来源、合规脱敏的证据。`internal/testspec/input.go:13,132–141` file 上限 1 MiB，R5894 起源 GET JPEG 可至5 MiB；即使后续有同图，超过 1 MiB 也不能说原尺寸已测。
- `internal/testspec/spec.go:97` 单 sequence 可有 32 个附加 step，因此十次固定请求也可用 initial+9 个复用 step、X length_equals 10、逐响应分别评分；这不解决重复 JSON 键检测。R3782–3841 的 retention 等待是自 warm 后的 60/600 秒检查点（第二段实际 sleep 540 秒，不是再等600秒）。R6612–6616 基准温度选 1.0 的条件是显式 `kimi-code-k3` profile，而非模型名称自动选择；`performance` 不得以历史文档替代实际参数。

## 数量与核对

|计数单位|convertible|partial|deferred|blocked|out of scope|documentation conflict|合计|
|---|---:|---:|---:|---:|---:|---:|---:|
|runner default|4|14|2|1|2|6|29|
|runner optional|0|5|1|0|0|0|6|
|runner legacy|0|3|0|1|0|0|4|
|问卷|2|7|0|0|1|0|10|
|固定评分项|0|4|0|2|0|1|7|
|主要测试小计|6|33|3|4|3|7|56|
|三个 burn、基线归档、独立视频测量|0|0|0|1|4|0|5|
|**全矩阵**|**6**|**33**|**3**|**5**|**7**|**7**|**61**|

核对方法：用 JSON 读取 `scripts/probe_catalog.json` 三组有序 ID，用 Python AST 静态读取 Q81–92 的 `QUESTIONS`（不导入 runner），从 TC 的 `###` 标题去重提取正式评分编号；再加源目录实际列出的三个 burn、一个历史归档组、一个独立 TTFT 程序。逐行第一列首词与这份清单比较，按末列状态计数。所有复合格的详情归所属 ID，不把 12 次非法体变体或 10 次复测当作 12/10 个 runner，也不把 A/B 的同批响应计算两次费用。状态是基于各行所引源码、目标表达能力及 D1–D6 的设计判读，不是源系统给出的历史状态。
