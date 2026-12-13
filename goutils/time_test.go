package goutils

import (
	"testing"
	"time"
)

func TestAddMonths(t *testing.T) {
	location := time.FixedZone("UTC+8", 8*60*60)
	tests := []struct {
		name   string
		time   time.Time
		months int
		want   time.Time
	}{
		{
			name:   "clamps day in shorter month",
			time:   time.Date(2026, time.January, 31, 12, 30, 45, 123456789, location),
			months: 1,
			want:   time.Date(2026, time.February, 28, 12, 30, 45, 123456789, location),
		},
		{
			name:   "handles leap year",
			time:   time.Date(2024, time.January, 31, 0, 0, 0, 0, location),
			months: 1,
			want:   time.Date(2024, time.February, 29, 0, 0, 0, 0, location),
		},
		{
			name:   "supports negative months",
			time:   time.Date(2026, time.March, 31, 8, 0, 0, 0, location),
			months: -1,
			want:   time.Date(2026, time.February, 28, 8, 0, 0, 0, location),
		},
		{
			name:   "crosses year forward",
			time:   time.Date(2026, time.December, 15, 8, 0, 0, 0, location),
			months: 1,
			want:   time.Date(2027, time.January, 15, 8, 0, 0, 0, location),
		},
		{
			name:   "crosses year backward",
			time:   time.Date(2026, time.January, 15, 8, 0, 0, 0, location),
			months: -1,
			want:   time.Date(2025, time.December, 15, 8, 0, 0, 0, location),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AddMonths(tt.time, tt.months)
			if !got.Equal(tt.want) || got.Location() != tt.want.Location() {
				t.Fatalf("AddMonths(%v, %d) = %v, want %v", tt.time, tt.months, got, tt.want)
			}
		})
	}
}
