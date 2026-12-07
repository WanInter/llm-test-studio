# 待发布

当前正式版本为 [v2.0.0](v2.0.0.md)。后续尚未发布的变更记录于此。

- 58 项接口兼容性测试合并为一个可选套件 **Kimi-Waninter-接口兼容性 · 全量测试**：同一模型、网关和凭据下执行 55 项 Chat Completions 和 3 项原生 Responses 检查。原 v2.0.0 八个套件的已保存引用继续有效，无需迁移。远程运行新套件需更新 runner；降级和使用方式见[测试矩阵](../../data/cases/named-compat/coverage.md)。
