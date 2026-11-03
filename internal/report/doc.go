// Package report 实现分析报告能力：文件判型、双车道取数、证据核验与文档渲染。
//
// 本包是一个自包含的业务模块，与既有系统通过依赖倒置衔接：
//
//	handler → report → {profile, doc, source, verify, render}
//	                       ↓
//	              自定义窄接口（不 import 业务层）
//
// 三条硬约束（见 docs/superpowers/plans/2026-11-02-analysis-report-plan.md）：
//
//  1. 不修改 internal/application/service/chat_pipeline，普通模式的问答链路不受影响。
//  2. 新工具不进入 internal/agent/tools.DefaultAllowedTools()，既有智能体行为不变。
//  3. 不共用 container 中建立的 DuckDB :memory: 单例，避免并发建表互相干扰。
//
// 前两条由 import 方向保证（本包不 import 业务层，业务层通过容器调用本包），
// 第三条由 source/tabular 自己持有连接保证。arch_test.go 固化了这些约束。
package report
