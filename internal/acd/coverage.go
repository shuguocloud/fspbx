package acd

import (
	"context"
)

// SkillCoverage 队列单个技能要求的坐席覆盖情况。
type SkillCoverage struct {
	SkillKey string `json:"skillKey"`
	MinLevel int64  `json:"minLevel"`
	// Total 满足该技能等级的在线坐席数（不含离线）
	Total int `json:"total"`
	// Idle 其中处于空闲、可立即接听的坐席数
	Idle int `json:"idle"`
}

// SkillCoverageResult 队列技能要求覆盖自检结果。
type SkillCoverageResult struct {
	// Skills 逐条技能要求的覆盖明细
	Skills []SkillCoverage `json:"skills"`
	// EligibleTotal 同时满足全部技能要求的在线坐席数
	EligibleTotal int `json:"eligibleTotal"`
	// EligibleIdle 同时满足全部要求且空闲的坐席数（为 0 表示呼叫只能一直排队）
	EligibleIdle int `json:"eligibleIdle"`
}

// QueueSkillCoverage 统计队列各技能要求与整体可接听坐席数，用于配置自检。
//
// 语义与撮合一致：技能要求为「全部满足」；离线坐席不参与接听，因此不计入 Total。
func (e *Engine) QueueSkillCoverage(ctx context.Context, queueNo string) (*SkillCoverageResult, error) {
	if err := e.available(); err != nil {
		return nil, err
	}
	skills, err := e.GetQueueSkills(ctx, queueNo)
	if err != nil {
		return nil, err
	}
	states, err := e.AgentStates(ctx)
	if err != nil {
		return nil, err
	}

	res := &SkillCoverageResult{Skills: make([]SkillCoverage, 0, len(skills))}
	for _, sk := range skills {
		item := SkillCoverage{SkillKey: sk.SkillKey, MinLevel: sk.MinLevel}
		for _, st := range states {
			if st.Status == StatusOffline {
				continue
			}
			if level, ok := st.Skills[sk.SkillKey]; ok && level >= sk.MinLevel {
				item.Total++
				if st.Status == StatusIdle {
					item.Idle++
				}
			}
		}
		res.Skills = append(res.Skills, item)
	}

	for _, st := range states {
		if st.Status == StatusOffline {
			continue
		}
		ok := true
		for _, sk := range skills {
			if level, exists := st.Skills[sk.SkillKey]; !exists || level < sk.MinLevel {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		res.EligibleTotal++
		if st.Status == StatusIdle {
			res.EligibleIdle++
		}
	}

	return res, nil
}
