package config

import (
	"math"
	"testing"
	"time"
)

func TestRefreshEvery(t *testing.T) {
	tests := []struct {
		name    string
		minutes int
		want    time.Duration
	}{
		{name: "off", minutes: 0, want: 0},
		{name: "negative is off", minutes: -5, want: 0},
		{name: "minutes", minutes: 30, want: 30 * time.Minute},
		{name: "too long for a duration", minutes: math.MaxInt, want: math.MaxInt64 / time.Minute * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (&Config{RefreshInterval: tt.minutes}).RefreshEvery(); got != tt.want {
				t.Errorf("RefreshEvery() = %v, want %v", got, tt.want)
			}
		})
	}
}
