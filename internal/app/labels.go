package app

import "guanka/internal/domain"

// reviewLabel is the activity text for a review, such as "v1.1 测试关验收".
func reviewLabel(versionCode, phase string) string {
	label := phaseLabel(domain.Phase(phase)) + "关验收"
	if versionCode == "" {
		return label
	}
	return versionCode + " " + label
}
