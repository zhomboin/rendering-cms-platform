package auth

import (
	"slices"
	"time"
)

type LoginLockoutDecision struct {
	Locked      bool
	Duration    time.Duration
	LockedUntil time.Time
}

type loginLockoutRule struct {
	window   time.Duration
	limit    int
	duration time.Duration
}

var loginLockoutRules = []loginLockoutRule{
	{window: 5 * time.Minute, limit: 5, duration: 5 * time.Minute},
	{window: 15 * time.Minute, limit: 10, duration: 15 * time.Minute},
	{window: time.Hour, limit: 20, duration: 24 * time.Hour},
}

func EvaluateLoginLockout(now time.Time, recentFailures []time.Time) LoginLockoutDecision {
	var decision LoginLockoutDecision
	failures := slices.Clone(recentFailures)
	slices.SortFunc(failures, time.Time.Compare)
	for _, rule := range loginLockoutRules {
		// 以触发阈值的失败事件为起点计算解锁时间，整个锁定期保留有效。
		for i := len(failures) - 1; i >= rule.limit-1; i-- {
			latest := failures[i]
			lockedUntil := latest.Add(rule.duration)
			if !lockedUntil.After(now) || !lockedUntil.After(decision.LockedUntil) {
				break
			}
			if latest.Sub(failures[i-rule.limit+1]) <= rule.window {
				decision = LoginLockoutDecision{
					Locked:      true,
					Duration:    rule.duration,
					LockedUntil: lockedUntil,
				}
				break
			}
		}
	}
	return decision
}

func lockoutHistoryStart(now time.Time) time.Time {
	var lookback time.Duration
	for _, rule := range loginLockoutRules {
		lookback = max(lookback, rule.duration+rule.window)
	}
	return now.Add(-lookback)
}
