package sysvolume

import (
	"errors"
	"slices"
	"testing"

	"github.com/jfreymuth/pulse/proto"
)

// server is a sound server with two outputs, the first the default.
type server struct {
	volumes map[string]proto.ChannelVolumes
	stream  string // the output amtui's stream is on, "" for no stream
	moves   []string
}

func (f *server) Close() {}

func (f *server) sink(name string) *proto.GetSinkInfoReply {
	index := map[string]uint32{"speakers": 1, "phones": 2}[name]
	return &proto.GetSinkInfoReply{SinkIndex: index, SinkName: name, ChannelVolumes: slices.Clone(f.volumes[name])}
}

func (f *server) RawRequest(req proto.RequestArgs, rpl proto.Reply) error {
	switch r := req.(type) {
	case *proto.GetSinkInputInfoList:
		if f.stream != "" {
			index := uint32(proto.Undefined) // on no output
			if f.volumes[f.stream] != nil {
				index = f.sink(f.stream).SinkIndex
			}
			*rpl.(*proto.GetSinkInputInfoListReply) = proto.GetSinkInputInfoListReply{{
				SinkInputIndex: 9, SinkIndex: index,
				Properties: proto.PropList{"application.process.id": proto.PropListString("1")},
			}}
		}
	case *proto.GetSinkInfo:
		name := r.SinkName
		switch {
		case r.SinkIndex == 1 || name == defaultSink:
			name = "speakers"
		case r.SinkIndex == 2:
			name = "phones"
		case f.volumes[name] == nil:
			return errors.New("no such sink")
		}
		*rpl.(*proto.GetSinkInfoReply) = *f.sink(name)
	case *proto.GetSinkInfoList:
		*rpl.(*proto.GetSinkInfoListReply) = proto.GetSinkInfoListReply{f.sink("speakers"), f.sink("phones")}
	case *proto.SetSinkVolume:
		f.volumes[r.SinkName] = r.ChannelVolumes
	case *proto.MoveSinkInput:
		f.stream = r.DeviceName
		f.moves = append(f.moves, r.DeviceName)
	}
	return nil
}

func twoOutputs() (*System, *server) {
	half, full := proto.Volume(proto.VolumeNorm/2), proto.Volume(proto.VolumeNorm)
	f := &server{stream: "speakers", volumes: map[string]proto.ChannelVolumes{
		"speakers": {full, half}, "phones": {half, half},
	}}
	s := New()
	s.client, s.Mine = f, func(int) bool { return true }
	return s, f
}

// With nothing playing there is no stream to go by: the keys stay with the
// output that was picked.
func TestTheVolumeStaysWithThePickedOutputWithoutAStream(t *testing.T) {
	s, f := twoOutputs()
	if err := s.Move("phones"); err != nil {
		t.Fatal(err)
	}
	f.stream = ""
	if level, _, _ := s.Get(); level != 50 {
		t.Errorf("level %d", level)
	}
	delete(f.volumes, "phones") // unplugged
	if level, _, err := s.Get(); err != nil || level != 100 {
		t.Errorf("level %d, %v", level, err)
	}
}

func TestMovingToTheDefaultGivesUpThePick(t *testing.T) {
	s, f := twoOutputs()
	_ = s.Move("phones")
	if err := s.Move(""); err != nil {
		t.Fatal(err)
	}
	f.stream = ""
	if level, _, _ := s.Get(); level != 100 || !slices.Equal(f.moves, []string{"phones", "speakers"}) {
		t.Errorf("level %d, moves %v", level, f.moves)
	}
}

// Silencing an output and then leaving it does not leave it silent for every
// other program.
func TestAMutedOutputGetsItsLevelBackWhenLeft(t *testing.T) {
	s, f := twoOutputs()
	before := slices.Clone(f.volumes["speakers"])
	_ = s.Set(0)
	_ = s.Move("phones")
	if !slices.Equal(f.volumes["speakers"], before) {
		t.Errorf("speakers left at %v", f.volumes["speakers"])
	}
	if percent(f.volumes["phones"]) != 50 {
		t.Errorf("phones at %d", percent(f.volumes["phones"]))
	}
}

func TestOneOutputsBalanceIsNotGivenToAnother(t *testing.T) {
	s, f := twoOutputs()
	_ = s.Set(100) // the speakers' balance is now known
	_ = s.Move("phones")
	f.volumes["phones"] = proto.ChannelVolumes{0, 0}
	_ = s.Set(100)
	if v := f.volumes["phones"]; v[0] != v[1] {
		t.Errorf("phones %v", v)
	}
}
