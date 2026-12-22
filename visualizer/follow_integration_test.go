//go:build linux && integration

package visualizer

import (
	"context"
	"encoding/binary"
	"math"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// play runs pacat into the temporary output until stopped.
func play(t *testing.T, sink string, amplitude float64) *exec.Cmd {
	t.Helper()
	pcm := make([]byte, 48000*4*20)
	for i := 0; i < len(pcm)/4; i++ {
		v := uint16(int16(amplitude * math.Sin(float64(i)*0.06)))
		binary.LittleEndian.PutUint16(pcm[i*4:], v)
		binary.LittleEndian.PutUint16(pcm[i*4+2:], v)
	}
	cmd := exec.Command("pacat", "-d", sink, "--rate=48000", "--channels=2", "--format=s16le")
	cmd.Stdin = strings.NewReader(string(pcm))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd
}

func peak(t *testing.T, source Source, d time.Duration) float64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	out, buf, total := 0.0, make([]float32, 4096), 0
	for {
		n, err := source.Read(ctx, buf)
		if err != nil {
			break
		}
		total += n
		for _, v := range buf[:n] {
			out = max(out, math.Abs(float64(v)))
		}
	}
	if total == 0 {
		t.Fatal("no samples at all")
	}
	return out
}

// A temporary null output is used, so nothing is audible.
func TestLiveOnlyTheChosenStreamIsHeard(t *testing.T) {
	const sink = "amtui_follow_test"
	id, err := exec.Command("pactl", "load-module", "module-null-sink", "sink_name="+sink).Output()
	if err != nil {
		t.Skip("no sound server:", err)
	}
	t.Cleanup(func() { _ = exec.Command("pactl", "unload-module", strings.TrimSpace(string(id))).Run() })

	quiet := play(t, sink, 0)
	play(t, sink, 12000) // another application
	source, err := openStreamSource(func(pid int) bool { return pid == quiet.Process.Pid })
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	time.Sleep(time.Second)
	peak(t, source, 200*time.Millisecond) // drop what was queued
	if got := peak(t, source, time.Second); got != 0 {
		t.Fatalf("another application's sound was captured: peak %v", got)
	}
	_ = quiet.Process.Kill()
	if got := peak(t, source, 2*time.Second); got != 0 {
		t.Fatalf("after our stream went away: peak %v", got)
	}

	// and a stream that appears later is picked up
	source.Close()
	var later int
	source, err = openStreamSource(func(pid int) bool { return pid == later })
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	later = play(t, sink, 6000).Process.Pid
	time.Sleep(1500 * time.Millisecond)
	peak(t, source, 200*time.Millisecond)
	if got := peak(t, source, time.Second); got < 0.05 || got > 0.3 {
		t.Fatalf("our stream: peak %v, want about 0.18", got)
	}
}
