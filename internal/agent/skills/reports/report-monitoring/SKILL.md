---
name: report-monitoring
description: 根据用户材料生成、编写或编制周监测分析报告。用户主动指定此技能时优先使用；仅询问监测概念、比较报告、否定生成或引用材料内的关键词时不触发。
---
# 周监测分析报告

1. 使用 read_skill 读取本技能的 template.yaml，或调用 read_report_template(template_id="monitoring")，以其 sections、indicators、guideline 作为唯一模板规范，不自行臆造章节清单。
2. 使用本轮已授权材料、知识库和检索工具，不扩展材料范围。确认地区、期间和必要材料；无法确定时用对话澄清。
3. 按章节撰写完整 Markdown 报告，保留数据来源、核验口径和缺失说明。没有数据时说明缺失，不编造数字，不把建议伪装成事实。
   全文采用分级标题和连续公文段落。将统计值、单位、地区排名、分组明细和预警名单写进正文，禁止 Markdown 或 HTML 表格。每节先写核实的总体结果，再写地区或分组差异及有依据的工作提示。
4. 完成时调用 finalize_report，title 优先用用户指定标题，否则用模板 document_title，body_markdown 只含标题、章节、正文、必要来源说明。本轮已预选模板时省略 template_id，否则传 "monitoring"。开场引导语放 intro，后续询问放 outro，不能混入正文。
5. finalize_report 成功即完成回复；不得再重复生成另一份正文。Word/PDF 导出和保存由用户在回答下方操作，本技能不启动后台报告任务，不自动入知识库，不执行脚本。
