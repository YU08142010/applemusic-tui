package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/charmbracelet/x/ansi"
)

func TestPeakHoldRisesInstantlyAndDecays(t *testing.T) {
	var peaks [32]float64
	bands := [32]float64{}
	bands[0] = 0.9

	decayPeaks(&peaks, bands)
	if peaks[0] != 0.9 {
		t.Fatalf("peak did not follow the band up: %.3f, want 0.9", peaks[0])
	}

	bands[0] = 0.1
	decayPeaks(&peaks, bands)
	if peaks[0] >= 0.9 {
		t.Errorf("peak %.3f did not decay", peaks[0])
	}
	if peaks[0] <= 0.1 {
		t.Errorf("peak %.3f decayed past the band in a single frame", peaks[0])
	}
}

func TestPeakHoldNeverGoesNegative(t *testing.T) {
	var peaks [32]float64
	var bands [32]float64
	for i := 0; i < 500; i++ {
		decayPeaks(&peaks, bands)
	}
	for i, p := range peaks {
		if p < 0 {
			t.Fatalf("peaks[%d] = %.3f, want >= 0", i, p)
		}
	}
}

func TestSimulatedBandsStayInRange(t *testing.T) {
	for _, playing := range []bool{true, false} {
		for step := 0; step < 200; step++ {
			bands := simulatedBands(float64(step)/30, playing)
			for i, v := range bands {
				if v < 0 || v > 1 || math.IsNaN(v) {
					t.Fatalf("simulatedBands(playing=%v)[%d] = %v, want 0..1", playing, i, v)
				}
			}
		}
	}
}

func TestSimulatedBandsCollapseWhenPaused(t *testing.T) {
	playingSum, pausedSum := 0.0, 0.0
	for step := 0; step < 60; step++ {
		p := simulatedBands(float64(step)/30, true)
		q := simulatedBands(float64(step)/30, false)
		for i := range p {
			playingSum += p[i]
			pausedSum += q[i]
		}
	}
	if pausedSum >= playingSum*0.5 {
		t.Errorf("paused bands (%.2f) did not collapse below playing (%.2f)", pausedSum, playingSum)
	}
}

// Its shape depends on nothing but how far the track has played.
func TestProgressBarIsOneEvenBar(t *testing.T) {
	m := model{}
	for _, filled := range []int{0, 7, 20} {
		if got := ansi.Strip(m.progressBar(20, float64(filled))); got != strings.Repeat("▅", 20) {
			t.Errorf("progressBar(20, %d) = %q", filled, got)
		}
	}
}

func TestBandsLevelIsMean(t *testing.T) {
	var bands [32]float64
	for i := range bands {
		bands[i] = 0.5
	}
	if got := bandsLevel(bands); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("bandsLevel() = %.4f, want 0.5", got)
	}
}

func TestBassLevelUsesLowBandsOnly(t *testing.T) {
	var bands [32]float64
	bands[0], bands[1], bands[2], bands[3] = 1, 1, 1, 1
	if got := bassLevel(bands); math.Abs(got-1) > 1e-9 {
		t.Errorf("bassLevel(low=1) = %.4f, want 1", got)
	}
	var high [32]float64
	for i := 8; i < 32; i++ {
		high[i] = 1
	}
	if got := bassLevel(high); got != 0 {
		t.Errorf("bassLevel(high only) = %.4f, want 0", got)
	}
}

func TestQueueTitleShowsPositionAndRemaining(t *testing.T) {
	m := model{st: engine.State{
		QueuePos: 1,
		Pos:      30 * time.Second,
		Queue: []engine.Track{
			{Duration: 3 * time.Minute},
			{Duration: 4 * time.Minute},
			{Duration: 5 * time.Minute},
		},
	}}
	got := m.queueTitle()
	if !strings.Contains(got, "2/3") {
		t.Errorf("queueTitle() = %q, want it to contain \"2/3\"", got)
	}
	// 4:00 current track minus 0:30 played, plus 5:00 remaining = 8:30.
	if !strings.Contains(got, "8:30") {
		t.Errorf("queueTitle() = %q, want it to contain \"8:30\"", got)
	}
}

func TestQueueTitleEmptyQueue(t *testing.T) {
	m := model{st: engine.State{QueuePos: -1}}
	if got := m.queueTitle(); got != "QUEUE" {
		t.Errorf("queueTitle() = %q, want \"QUEUE\"", got)
	}
}

func TestFmtLongTimeAddsHours(t *testing.T) {
	if got := fmtLongTime(90 * time.Minute); got != "1:30:00" {
		t.Errorf("fmtLongTime(90m) = %q, want \"1:30:00\"", got)
	}
	if got := fmtLongTime(8*time.Minute + 30*time.Second); got != "8:30" {
		t.Errorf("fmtLongTime(8m30s) = %q, want \"8:30\"", got)
	}
}
