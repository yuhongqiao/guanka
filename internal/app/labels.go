package app

func reviewLabel(versionCode, phase string) string {
	names := map[string]string{
		"requirement": "需求阶段",
		"prototype":   "原型阶段",
		"design":      "方案阶段",
		"development": "开发阶段",
		"testing":     "测试阶段",
		"release":     "上线阶段",
	}
	name := names[phase]
	if name == "" {
		name = phase
	}
	if versionCode == "" {
		return name
	}
	return versionCode + " " + name
}
