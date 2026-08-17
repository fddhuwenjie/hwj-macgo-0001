package clock

import "time"

// Clock 可注入时钟接口。
type Clock interface {
	Now() time.Time
}

// RealClock 使用系统时间。
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now()
}

// FakeClock 测试用固定时钟。
type FakeClock struct {
	T time.Time
}

func (f FakeClock) Now() time.Time {
	return f.T
}
