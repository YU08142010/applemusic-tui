//go:build linux

package visualizer

import (
	"os"
	"testing"

	"github.com/jfreymuth/pulse/proto"
)

func sinkInput(index uint32, pid string, corked bool) *proto.GetSinkInputInfoReply {
	return &proto.GetSinkInputInfoReply{
		SinkInputIndex: index, SinkIndex: 7, Corked: corked,
		Properties: proto.PropList{"application.process.id": proto.PropListString(pid)},
	}
}

func TestOnlyOurOwnStreamIsPicked(t *testing.T) {
	mine := func(pid int) bool { return pid == 10 || pid == 11 }
	for _, test := range []struct {
		name   string
		inputs proto.GetSinkInputInfoListReply
		want   uint32
		found  bool
	}{
		{"nothing", nil, 0, false},
		{"only others", proto.GetSinkInputInfoListReply{sinkInput(1, "99", false), {SinkInputIndex: 2}}, 0, false},
		{"ours among others", proto.GetSinkInputInfoListReply{sinkInput(3, "10", false), sinkInput(9, "99", false)}, 3, true},
		{"playing before paused", proto.GetSinkInputInfoListReply{sinkInput(3, "10", false), sinkInput(4, "11", true)}, 3, true},
		{"newest", proto.GetSinkInputInfoListReply{sinkInput(5, "11", false), sinkInput(3, "10", false)}, 5, true},
	} {
		got := pickInput(test.inputs, mine)
		if (got != nil) != test.found || (got != nil && got.SinkInputIndex != test.want) {
			t.Errorf("%s: picked %+v", test.name, got)
		}
	}
}

func TestDescendantsAreOurs(t *testing.T) {
	parents := map[int]int{40: 30, 30: 20, 20: 1, 50: 1, 60: 60}
	parent := func(pid int) int { return parents[pid] }
	for pid, want := range map[int]bool{40: true, 20: true, 30: true, 50: false, 60: false, 70: false, 1: false} {
		if got := descendsFrom(pid, 20, parent); got != want {
			t.Errorf("descendsFrom(%d) = %t", pid, got)
		}
	}
	if parentPID(os.Getpid()) != os.Getppid() {
		t.Errorf("parentPID = %d, want %d", parentPID(os.Getpid()), os.Getppid())
	}
}
