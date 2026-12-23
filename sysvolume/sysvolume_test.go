package sysvolume

import (
	"slices"
	"testing"

	"github.com/jfreymuth/pulse/proto"
)

const norm = proto.VolumeNorm

func TestPercentIsTheLoudestChannel(t *testing.T) {
	for _, test := range []struct {
		in   proto.ChannelVolumes
		want int
	}{
		{proto.ChannelVolumes{norm, norm}, 100},
		{proto.ChannelVolumes{norm / 4, norm / 2}, 50},
		{proto.ChannelVolumes{3277, 3277}, 5},
		{proto.ChannelVolumes{norm * 6 / 5}, 120},
		{nil, 0},
	} {
		if got := percent(test.in); got != test.want {
			t.Errorf("percent(%v) = %d, want %d", test.in, got, test.want)
		}
	}
}

func TestScaleKeepsTheBalance(t *testing.T) {
	got := scale(proto.ChannelVolumes{norm / 4, norm / 2}, 100)
	if !slices.Equal(got, proto.ChannelVolumes{norm / 2, norm}) {
		t.Errorf("scaled = %v", got)
	}
	// Silent channels have no balance to keep.
	got = scale(proto.ChannelVolumes{0, 0}, 50)
	if !slices.Equal(got, proto.ChannelVolumes{norm / 2, norm / 2}) {
		t.Errorf("from silence = %v", got)
	}
}

func TestSilenceKeepsTheBalance(t *testing.T) {
	s := &System{}
	v := proto.ChannelVolumes{proto.Volume(proto.VolumeNorm), proto.Volume(proto.VolumeNorm / 2)}
	silent := s.next(v, 0)
	got := s.next(silent, 100)
	if got[0] != v[0] || got[1] != v[1] {
		t.Errorf("%v", got)
	}
}
