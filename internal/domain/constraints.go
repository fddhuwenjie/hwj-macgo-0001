package domain

import (
	"math"
	"sort"
	"time"
)

// TemperatureFits 检查批次温区是否在药箱能力范围内。
func TemperatureFits(boxMin, boxMax, batchMin, batchMax float64) bool {
	return batchMin >= boxMin && batchMax <= boxMax
}

// IsTemperatureBreach 判断读数是否超出温区范围，并返回超限幅度（取绝对值）。
func IsTemperatureBreach(value, minTemp, maxTemp float64) (bool, float64) {
	if value < minTemp {
		return true, math.Abs(value - minTemp)
	}
	if value > maxTemp {
		return true, math.Abs(value - maxTemp)
	}
	return false, 0
}

// RiskSummary 风险摘要条目
type RiskSummary struct {
	TaskID              string
	BoxID               string
	Status              TaskStatus
	Deadline            time.Time
	MaxBreachMagnitude  float64       // 最大超限幅度
	TotalBreachDuration time.Duration // 持续时长（所有超限读数时间跨度）
	RemainingTime       time.Duration // 到货剩余时间
}

// ComputeRiskSummaries 根据任务和读数计算风险摘要，并按超限幅度降序、持续时长降序、剩余时间升序排序。
func ComputeRiskSummaries(tasks []*Task, boxes map[string]*Box, readings map[string][]*TemperatureReading, now time.Time) []RiskSummary {
	summaries := make([]RiskSummary, 0)
	for _, task := range tasks {
		if task.Status != TaskInTransit && task.Status != TaskReview {
			continue
		}
		box := boxes[task.BoxID]
		if box == nil {
			continue
		}
		list := readings[task.ID]
		if len(list) == 0 {
			continue
		}
		var maxMag float64
		var breachStart *time.Time
		var breachEnd *time.Time
		hasBreach := false
		for _, r := range list {
			if r == nil {
				continue
			}
			breached, mag := IsTemperatureBreach(r.Value, box.MinTemp, box.MaxTemp)
			if breached {
				if mag > maxMag {
					maxMag = mag
				}
				if !hasBreach {
					breachStart = &r.Time
					hasBreach = true
				}
				breachEnd = &r.Time
			}
		}
		if !hasBreach {
			continue
		}
		duration := time.Duration(0)
		if breachStart != nil && breachEnd != nil {
			duration = breachEnd.Sub(*breachStart)
		}
		remaining := task.Deadline.Sub(now)
		if remaining < 0 {
			remaining = 0
		}
		summaries = append(summaries, RiskSummary{
			TaskID:              task.ID,
			BoxID:               task.BoxID,
			Status:              task.Status,
			Deadline:            task.Deadline,
			MaxBreachMagnitude:  maxMag,
			TotalBreachDuration: duration,
			RemainingTime:       remaining,
		})
	}
	sort.SliceStable(summaries, func(i, j int) bool {
		if summaries[i].MaxBreachMagnitude != summaries[j].MaxBreachMagnitude {
			return summaries[i].MaxBreachMagnitude > summaries[j].MaxBreachMagnitude
		}
		if summaries[i].TotalBreachDuration != summaries[j].TotalBreachDuration {
			return summaries[i].TotalBreachDuration > summaries[j].TotalBreachDuration
		}
		return summaries[i].RemainingTime < summaries[j].RemainingTime
	})
	return summaries
}
