// Package sysvolume reads and sets the volume of the output in use through the
// PulseAudio protocol, which PipeWire speaks too.
package sysvolume

import (
	"math"
	"sync"
	"time"

	"github.com/jfreymuth/pulse"
	"github.com/jfreymuth/pulse/proto"
)

// defaultSink is resolved by the server on every request, so switching to
// headphones is followed without doing anything here.
const defaultSink = "@DEFAULT_SINK@"

const timeout = time.Second

// System is the volume of one output. It connects when first used and again
// after an error, so a restarted sound server is picked up.
type System struct {
	sink string
	// Mine says whether a process is amtui's own: the volume is then that of
	// the output its sound goes to. Set before first use.
	Mine func(pid int) bool

	mu     sync.Mutex
	client connection
	heard  proto.ChannelVolumes // the last that was not silence
	of     string               // the output heard is of
	zeroed string               // the output set to 0 from here, "" for none
	picked string               // the output chosen, "" for the default
	last   string               // the output the stream was last on, "" for the default
}

// connection is what System needs of the connection; tests stand in for it.
type connection interface {
	RawRequest(proto.RequestArgs, proto.Reply) error
	Close()
}

// next is the volumes that put current at level. Silence has no balance, so
// the one from before it is used.
func (s *System) next(current proto.ChannelVolumes, level int) proto.ChannelVolumes {
	if loudest(current) > 0 {
		s.heard = append(s.heard[:0], current...)
	} else if len(s.heard) == len(current) {
		current = s.heard
	}
	return scale(current, level)
}

// New controls the output in use: the default until Mine finds another.
func New() *System { return &System{sink: defaultSink} }

// Get returns the level in percent and whether the output is muted.
func (s *System) Get() (level int, muted bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, err := s.info()
	if err != nil {
		return 0, false, err
	}
	return percent(info.ChannelVolumes), info.Mute, nil
}

// Set changes the level, keeping the balance between channels, and unmutes.
func (s *System) Set(level int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, err := s.info()
	if err != nil {
		return err
	}
	if s.of != info.SinkName { // another output's balance is its own
		s.of, s.heard = info.SinkName, nil
	}
	if level > 0 {
		s.zeroed = ""
	} else if loudest(info.ChannelVolumes) > 0 {
		s.zeroed = info.SinkName
	}
	err = s.client.RawRequest(&proto.SetSinkVolume{
		SinkIndex: proto.Undefined, SinkName: info.SinkName,
		ChannelVolumes: s.next(info.ChannelVolumes, level),
	}, nil)
	if err == nil && info.Mute {
		err = s.client.RawRequest(&proto.SetSinkMute{SinkIndex: proto.Undefined, SinkName: info.SinkName}, nil)
	}
	if err != nil {
		s.drop()
	}
	return err
}

// Close disconnects.
func (s *System) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drop()
}

func (s *System) drop() {
	if s.client != nil {
		s.client.Close()
		s.client = nil
	}
}

func (s *System) info() (proto.GetSinkInfoReply, error) {
	var info proto.GetSinkInfoReply
	if s.client == nil {
		c, err := pulse.NewClient(pulse.ClientApplicationName("amtui"), pulse.ClientTimeout(timeout))
		if err != nil {
			return info, err
		}
		s.client = c
	}
	ask := proto.GetSinkInfo{SinkIndex: proto.Undefined, SinkName: s.sink}
	found := false
	if s.Mine != nil {
		var inputs proto.GetSinkInputInfoListReply
		if err := s.client.RawRequest(&proto.GetSinkInputInfoList{}, &inputs); err == nil {
			// a paused stream may be on no output at all
			if mine := s.own(inputs); len(mine) > 0 && mine[0].SinkIndex != proto.Undefined {
				ask, found = proto.GetSinkInfo{SinkIndex: mine[0].SinkIndex}, true
			}
		}
	}
	// with no stream to go by, the output picked, or else the one the stream
	// was on, is still the one meant
	if !found {
		for _, name := range []*string{&s.picked, &s.last} {
			if *name == "" {
				continue
			}
			if err := s.client.RawRequest(&proto.GetSinkInfo{SinkIndex: proto.Undefined, SinkName: *name}, &info); err == nil {
				return info, nil
			}
			*name = "" // it is gone
		}
	}
	err := s.client.RawRequest(&ask, &info)
	if err != nil {
		s.drop()
	} else if found {
		// one on the default output follows the default when that changes
		var usual proto.GetSinkInfoReply
		s.last = info.SinkName
		if s.client.RawRequest(&proto.GetSinkInfo{SinkIndex: proto.Undefined, SinkName: s.sink}, &usual) == nil && usual.SinkName == info.SinkName {
			s.last = ""
		}
	}
	return info, err
}

func loudest(v proto.ChannelVolumes) proto.Volume {
	var out proto.Volume
	for _, c := range v {
		out = max(out, c)
	}
	return out
}

// percent is the loudest channel on the scale the desktop shows.
func percent(v proto.ChannelVolumes) int {
	return int(math.Round(float64(loudest(v)) * 100 / float64(proto.VolumeNorm)))
}

// scale moves the loudest channel to level and the others in proportion.
func scale(v proto.ChannelVolumes, level int) proto.ChannelVolumes {
	target := math.Round(float64(max(level, 0)) * float64(proto.VolumeNorm) / 100)
	old := loudest(v)
	out := make(proto.ChannelVolumes, len(v))
	for i, c := range v {
		if old == 0 {
			out[i] = proto.Volume(target)
		} else {
			out[i] = proto.Volume(math.Round(float64(c) * target / float64(old)))
		}
	}
	return out
}
