package goutils

import "time"

// AddMonths 按日历月相加（与 SQL DATE_ADD(t, INTERVAL n MONTH) 语义一致）：
// 先对"当月1日"做月份偏移避免日号溢出，再将日号夹到目标月最后一天，保留时分秒和纳秒。
// 例如 2026-01-31 + 1个月 = 2026-02-28（而非 time.AddDate 归一化出的 2026-03-03）。
func AddMonths(t time.Time, months int) time.Time {
	target := time.Date(t.Year(), t.Month()+time.Month(months), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	lastDay := target.AddDate(0, 1, -1).Day()
	return time.Date(target.Year(), target.Month(), min(t.Day(), lastDay), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}
