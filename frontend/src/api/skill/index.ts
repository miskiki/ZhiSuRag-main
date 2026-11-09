import { get } from "../../utils/request";

// Skill信息
export interface SkillInfo {
  name: string;
  description: string;
}

const reportSkillNames: Readonly<Record<string, string>> = {
  'report-monitoring': '周监测分析报告',
  'report-employment': '就业分析报告',
  'report-bottom-line': '兜底保障分析报告',
}

export function skillDisplayName(name: string): string {
  return Object.hasOwn(reportSkillNames, name) ? reportSkillNames[name] : name
}

// Instruction-only built-in skills are available without a sandbox.
// A selected sandbox additionally contributes its installed script skills.
export function listSkills(sandboxConfigId?: string) {
  return get<{ data: SkillInfo[]; skills_available?: boolean }>('/api/v1/skills', {
    params: sandboxConfigId ? { sandbox_config_id: sandboxConfigId } : {},
  });
}
