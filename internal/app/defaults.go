package app

import "guanka/internal/domain"

// defaultCriteria matches 总体方案 §9. One semicolon-separated clause is one row.
var defaultCriteria = map[domain.Phase][]string{
	domain.PhaseRequirement: {"每条需求有编号和可检验的验收标准", "不做的事写明"},
	domain.PhasePrototype:   {"每条需求都能在原型里找到对应页面", "关键流程能走通"},
	domain.PhaseDesign:      {"每条需求都落到模块、接口和表", "任务能独立认领、有完成标准"},
	domain.PhaseDevelopment: {"任务全部完成", "自测和单元测试通过", "代码已评审"},
	domain.PhaseTesting:     {"用例按需求编号覆盖", "严重缺陷清零", "遗留问题有结论"},
	domain.PhaseRelease:     {"生产部署完成并核验", "回滚方案演练过"},
}
