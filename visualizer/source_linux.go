//go:build linux

package visualizer

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jfreymuth/pulse"
	"github.com/jfreymuth/pulse/proto"
)

// Only the sound of this program's own browser is captured. PipeWire and
// PulseAudio can record a single application's stream from the monitor of the
// output it plays to; the stream comes and goes with playback, so it is looked
// for again and again.

const (
	pulseSampleRate     = 48_000
	pulseChannels       = 2
	pulseLatencySeconds = 0.03
	pulseQueueDepth     = 8
	pulseClientTimeout  = 3 * time.Second
	pulseFollowInterval = 500 * time.Millisecond
	// silence sent while there is nothing to capture, so the bars fall
	pulseSilenceInterval = 50 * time.Millisecond
)

// Own is whether a process is this one or was started by it.
func Own(pid int) bool { return descendsFrom(pid, os.Getpid(), parentPID) }

func openSystemSource() (Source, error) { return openStreamSource(Own) }

// openStreamSource captures the playback stream of a process that mine accepts.
func openStreamSource(mine func(pid int) bool) (Source, error) {
	client, err := pulse.NewClient(
		pulse.ClientApplicationName("amtui"),
		pulse.ClientTimeout(pulseClientTimeout),
	)
	if err != nil {
		return nil, fmt.Errorf("connect to PulseAudio server: %w", err)
	}

	done := make(chan struct{})
	cleanup := newSourceCleanupCoordinator(done, client.Close)
	format := Format{SampleRate: pulseSampleRate, Channels: pulseChannels}
	source, err := newPCMSource("PIPEWIRE", format, pulseQueueDepth, cleanup.close)
	if err != nil {
		client.Close()
		return nil, err
	}
	go follow(source, client, mine, done)
	return source, nil
}

func follow(source *pcmSource, client *pulse.Client, mine func(int) bool, done chan<- struct{}) {
	defer close(done)

	var stream *pulse.RecordStream
	var input, sink uint32
	drop := func() {
		if stream != nil {
			stream.Close()
			stream = nil
		}
	}
	defer drop()

	look := time.NewTicker(pulseFollowInterval)
	defer look.Stop()
	quiet := time.NewTicker(pulseSilenceInterval)
	defer quiet.Stop()
	silence := make([]float32, pulseSampleRate*pulseChannels/20) // 50ms

	for {
		var inputs proto.GetSinkInputInfoListReply
		if err := client.RawRequest(&proto.GetSinkInputInfoList{}, &inputs); err != nil {
			source.fail(fmt.Errorf("PulseAudio server connection: %w", err))
			return
		}
		found := pickInput(inputs, mine)
		if found == nil || found.SinkInputIndex != input || found.SinkIndex != sink {
			drop()
		}
		if found != nil && stream == nil {
			// The stream may vanish between the two requests; the next look
			// tries again.
			if s, err := recordInput(source, client, found); err == nil {
				stream, input, sink = s, found.SinkInputIndex, found.SinkIndex
			}
		}

	wait:
		for {
			select {
			case <-source.done:
				return
			case <-look.C:
				break wait
			case <-quiet.C:
				if stream == nil {
					_, _ = source.write(silence)
				}
			}
		}
	}
}

func recordInput(source *pcmSource, client *pulse.Client, input *proto.GetSinkInputInfoReply) (*pulse.RecordStream, error) {
	var sink proto.GetSinkInfoReply
	if err := client.RawRequest(&proto.GetSinkInfo{SinkIndex: input.SinkIndex}, &sink); err != nil {
		return nil, err
	}
	stream, err := client.NewRecord(
		pulse.Float32Writer(source.write),
		pulse.RecordStereo,
		pulse.RecordSampleRate(pulseSampleRate),
		pulse.RecordLatency(pulseLatencySeconds),
		pulse.RecordMediaName("amtui visualizer"),
		pulse.RecordRawOption(func(r *proto.CreateRecordStream) {
			r.SourceIndex = sink.MonitorSourceIndex
			r.DirectOnInputIndex = input.SinkInputIndex
			// never be moved on to everything else when the stream ends
			r.NoMove = true
		}),
	)
	if err != nil {
		return nil, err
	}
	stream.Start()
	return stream, nil
}

// pickInput returns the newest of our streams, preferring one that is playing.
func pickInput(inputs proto.GetSinkInputInfoListReply, mine func(int) bool) *proto.GetSinkInputInfoReply {
	var best *proto.GetSinkInputInfoReply
	for _, in := range inputs {
		pid, err := strconv.Atoi(in.Properties["application.process.id"].String())
		if err != nil || !mine(pid) {
			continue
		}
		if best == nil || (best.Corked && !in.Corked) ||
			(best.Corked == in.Corked && in.SinkInputIndex > best.SinkInputIndex) {
			best = in
		}
	}
	return best
}

func descendsFrom(pid, ancestor int, parent func(int) int) bool {
	// the limit guards against a process table that changes while it is read
	for i := 0; i < 32 && pid > 1; i++ {
		if pid == ancestor {
			return true
		}
		pid = parent(pid)
	}
	return false
}

// parentPID reads /proc; 0 means unknown.
func parentPID(pid int) int {
	status, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	_, rest, ok := bytes.Cut(status, []byte("\nPPid:"))
	if !ok {
		return 0
	}
	line, _, _ := bytes.Cut(rest, []byte("\n"))
	n, _ := strconv.Atoi(string(bytes.TrimSpace(line)))
	return n
}
