package sysvolume

// Which output amtui's own sound goes to, and moving it to another. Only the
// streams of amtui's browser move; the system's default is left alone.

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/jfreymuth/pulse/proto"

	"github.com/YU08142010/applemusic-tui/textsafe"
)

// Output is a place sound can go.
type Output struct {
	Name, Label string
	Current     bool // where amtui's sound goes now
}

// ErrSilent is moving the sound when nothing of amtui's is playing or paused.
var ErrSilent = errors.New("play something first")

// own is the streams of a process that s.Mine accepts, the one to go by first:
// playing before paused, then the newest.
func (s *System) own(inputs proto.GetSinkInputInfoListReply) []*proto.GetSinkInputInfoReply {
	var out []*proto.GetSinkInputInfoReply
	for _, in := range inputs {
		pid, err := strconv.Atoi(in.Properties["application.process.id"].String())
		if err != nil || s.Mine == nil || !s.Mine(pid) {
			continue
		}
		out = append(out, in)
	}
	slices.SortFunc(out, func(a, b *proto.GetSinkInputInfoReply) int {
		if a.Corked != b.Corked {
			if b.Corked {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.SinkInputIndex, a.SinkInputIndex)
	})
	return out
}

// Outputs lists where sound can go.
func (s *System) Outputs() ([]Output, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.info() // the output amtui is on, else the default
	if err != nil {
		return nil, err
	}
	var sinks proto.GetSinkInfoListReply
	if err := s.client.RawRequest(&proto.GetSinkInfoList{}, &sinks); err != nil {
		s.drop()
		return nil, err
	}
	return offered(sinks, current.SinkName), nil
}

// offered is the sinks to choose from.
func offered(sinks proto.GetSinkInfoListReply, current string) []Output {
	var out []Output
	for _, k := range sinks {
		// Asahi's raw speaker sink has no protection and is normally hidden.
		if strings.HasSuffix(k.SinkName, "RawSpeakers") {
			continue
		}
		label := k.Device
		if label == "" {
			label = k.SinkName
		}
		out = append(out, Output{Name: k.SinkName, Label: textsafe.Line(label), Current: k.SinkName == current})
	}
	return out
}

// Move sends amtui's sound to the output of that name, "" for the default,
// which also gives the choice back to the system.
func (s *System) Move(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	left, err := s.info()
	if err != nil {
		return err
	}
	to := name
	if to == "" {
		// the sound server takes a move to the default as no choice at all
		var def proto.GetSinkInfoReply
		if err := s.client.RawRequest(&proto.GetSinkInfo{SinkIndex: proto.Undefined, SinkName: defaultSink}, &def); err != nil {
			s.drop()
			return err
		}
		to = def.SinkName
	}
	var inputs proto.GetSinkInputInfoListReply
	if err := s.client.RawRequest(&proto.GetSinkInputInfoList{}, &inputs); err != nil {
		s.drop()
		return err
	}
	mine := s.own(inputs)
	if len(mine) == 0 && name != "" {
		return ErrSilent
	}
	for _, in := range mine {
		err := s.client.RawRequest(&proto.MoveSinkInput{
			SinkInputIndex: in.SinkInputIndex, DeviceIndex: proto.Undefined, DeviceName: to,
		}, nil)
		if err != nil {
			return err // a stream may just have ended; the connection is fine
		}
	}
	s.picked = name
	s.last = ""
	// an output silenced from here and then left is not left silent
	if s.zeroed == left.SinkName && left.SinkName != to && s.of == s.zeroed && loudest(left.ChannelVolumes) == 0 && loudest(s.heard) > 0 {
		if err := s.client.RawRequest(&proto.SetSinkVolume{
			SinkIndex: proto.Undefined, SinkName: s.zeroed, ChannelVolumes: s.heard,
		}, nil); err != nil {
			return err
		}
	}
	s.zeroed = ""
	return nil
}
