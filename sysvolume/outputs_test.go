package sysvolume

import (
	"testing"

	"github.com/jfreymuth/pulse/proto"
)

// Asahi's raw speaker sink has no protection and is normally hidden.
func TestRawSpeakersAreNeverOffered(t *testing.T) {
	got := offered(proto.GetSinkInfoListReply{
		{SinkName: "alsa_output.platform-sound.RawSpeakers"},
		{SinkName: "audio_effect.j604-convolver", Device: "MacBook Speakers"},
		{SinkName: "bt"},
	}, "bt")
	if len(got) != 2 || got[0].Label != "MacBook Speakers" || got[0].Current || got[1].Label != "bt" || !got[1].Current {
		t.Errorf("%+v", got)
	}
}
