//go:build linux

// Package mpris exposes the player on D-Bus so the desktop can drive it:
// media keys, panel widgets, playerctl and the lock screen all speak MPRIS and
// none of them can see a TUI otherwise.
package mpris

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	objectPath = "/org/mpris/MediaPlayer2"
	rootIface  = "org.mpris.MediaPlayer2"
	playIface  = "org.mpris.MediaPlayer2.Player"
)

type Server struct {
	conn  *dbus.Conn
	props *prop.Properties
	ctl   Controls

	mu        sync.Mutex // guards what D-Bus calls read
	last      State
	published bool
	// what Play or Pause asked for, until the player can be heard again
	asked   bool
	askedAt time.Time
}

// askedFor is how long a request stands for the state not yet published.
const askedFor = time.Second

// toggleTo plays or pauses, unless that is already so or on its way.
func (s *Server) toggleTo(playing bool) *dbus.Error {
	s.mu.Lock()
	now := s.last.Playing
	if time.Since(s.askedAt) < askedFor {
		now = s.asked
	}
	if now == playing {
		s.mu.Unlock()
		return nil
	}
	s.asked, s.askedAt = playing, time.Now()
	s.mu.Unlock()
	return toDBusError(s.ctl.PlayPause())
}

// toggle is the key that plays or pauses, whichever is next.
func (s *Server) toggle() *dbus.Error {
	s.mu.Lock()
	now := s.last.Playing
	if time.Since(s.askedAt) < askedFor {
		now = s.asked
	}
	s.asked, s.askedAt = !now, time.Now()
	s.mu.Unlock()
	return toDBusError(s.ctl.PlayPause())
}

// take is what of st is new to publish.
func (s *Server) take(st State) changes {
	c := changed(s.lastState(), st, s.published)
	s.published = true
	return c
}

// remember records the state just published.
func (s *Server) remember(st State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// the player has been heard since what was asked of it
	if st.Playing != s.last.Playing {
		s.askedAt = time.Time{}
	}
	s.last = st
}

func (s *Server) lastState() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// Publish claims the bus name and exports the player. A desktop without a
// session bus is normal — a TTY, a container, a remote shell — so the caller
// treats an error as "no MPRIS" rather than as a failure to start.
func Publish(ctl Controls) (*Server, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil, err
	}

	s := &Server{conn: conn, ctl: ctl}

	if err := conn.Export(rootHandler{s}, objectPath, rootIface); err != nil {
		conn.Close()
		return nil, err
	}
	if err := conn.ExportWithMap(playerHandler{s}, playerNameMap, objectPath, playIface); err != nil {
		conn.Close()
		return nil, err
	}

	props, err := prop.Export(conn, objectPath, s.propSpec())
	if err != nil {
		conn.Close()
		return nil, err
	}
	s.props = props

	node := &introspect.Node{
		Name: objectPath,
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{Name: rootIface, Methods: introspect.Methods(rootHandler{s}),
				Properties: props.Introspection(rootIface)},
			{Name: playIface, Methods: playerMethods(s),
				Properties: props.Introspection(playIface)},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(node), objectPath,
		"org.freedesktop.DBus.Introspectable"); err != nil {
		conn.Close()
		return nil, err
	}

	// The spec allows several instances of one player; take the plain name when
	// it is free and fall back to a pid-suffixed one rather than stealing it.
	name := "org.mpris.MediaPlayer2.amtui"
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		name = fmt.Sprintf("%s.instance%d", name, os.Getpid())
		if reply, err = conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
			conn.Close()
			return nil, err
		}
		if reply != dbus.RequestNameReplyPrimaryOwner {
			conn.Close()
			return nil, fmt.Errorf("mpris: could not claim %s", name)
		}
	}
	return s, nil
}

func (s *Server) Close() {
	if s != nil && s.conn != nil {
		s.conn.Close()
	}
}

func (s *Server) propSpec() map[string]map[string]*prop.Prop {
	ro := func(v any) *prop.Prop {
		return &prop.Prop{Value: v, Writable: false, Emit: prop.EmitTrue}
	}
	return map[string]map[string]*prop.Prop{
		rootIface: {
			"CanQuit":             ro(true),
			"CanRaise":            ro(false), // there is no window to raise
			"HasTrackList":        ro(false),
			"Identity":            ro("amtui"),
			"DesktopEntry":        ro("amtui"),
			"SupportedUriSchemes": ro([]string{}),
			"SupportedMimeTypes":  ro([]string{}),
		},
		playIface: {
			"PlaybackStatus": ro("Stopped"),
			"LoopStatus":     ro("None"),
			"Rate":           ro(1.0),
			"Shuffle":        ro(false),
			"Metadata":       ro(map[string]dbus.Variant{}),
			"Volume": {
				Value: 1.0, Writable: true, Emit: prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					v, ok := c.Value.(float64)
					if !ok {
						return dbus.MakeFailedError(fmt.Errorf("volume must be a double"))
					}
					return toDBusError(s.ctl.SetVolume(int(clamp(v, 0, 1) * 100)))
				},
			},
			"Position":      ro(int64(0)),
			"MinimumRate":   ro(1.0),
			"MaximumRate":   ro(1.0),
			"CanGoNext":     ro(true),
			"CanGoPrevious": ro(true),
			"CanPlay":       ro(true),
			"CanPause":      ro(true),
			"CanSeek":       ro(true),
			"CanControl":    ro(true),
		},
	}
}

// Update publishes a new snapshot. Only what actually changed is written, since
// every write emits PropertiesChanged and Position ticks 30 times a second.
func (s *Server) Update(st State) {
	if s == nil || s.props == nil {
		return
	}
	c := s.take(st)
	if c.status {
		s.props.SetMust(playIface, "PlaybackStatus", statusOf(st))
	}
	if c.volume {
		s.props.SetMust(playIface, "Volume", float64(st.Volume)/100)
	}
	if c.loop {
		s.props.SetMust(playIface, "LoopStatus", loopStatus(st.Repeat))
	}
	if c.shuffle {
		s.props.SetMust(playIface, "Shuffle", st.Shuffle)
	}
	if c.metadata {
		s.props.SetMust(playIface, "Metadata", metadata(st))
	}
	if c.seekable {
		s.props.SetMust(playIface, "CanSeek", !st.Live)
	}
	// Position is read on demand by clients, not signalled, so it is set
	// without emitting. A jump gets an explicit Seeked signal instead.
	s.props.SetMust(playIface, "Position", st.Position.Microseconds())
	if jumped(s.last.Position, st.Position) && st.TrackID == s.last.TrackID {
		s.conn.Emit(objectPath, playIface+".Seeked", st.Position.Microseconds())
	}
	s.remember(st)
}

type rootHandler struct{ s *Server }

func (h rootHandler) Raise() *dbus.Error { return nil } // CanRaise is false
func (h rootHandler) Quit() *dbus.Error {
	h.s.ctl.Quit()
	return nil
}

// playerNameMap renames Go methods to their D-Bus names.
var playerNameMap = map[string]string{"SeekBy": "Seek"}

// playerMethods reports the interface under the names actually exported, so
// introspection matches what a client can call.
func playerMethods(s *Server) []introspect.Method {
	methods := introspect.Methods(playerHandler{s})
	for i, m := range methods {
		if name, ok := playerNameMap[m.Name]; ok {
			methods[i].Name = name
		}
	}
	return methods
}

type playerHandler struct{ s *Server }

func (h playerHandler) PlayPause() *dbus.Error { return h.s.toggle() }
func (h playerHandler) Next() *dbus.Error      { return toDBusError(h.s.ctl.Next()) }
func (h playerHandler) Previous() *dbus.Error  { return toDBusError(h.s.ctl.Prev()) }

// Play and Pause are separate methods in the spec, but the engine only offers a
// toggle, so they act on the state we last published rather than blindly
// toggling — a Pause on an already-paused player must not start it.
func (h playerHandler) Play() *dbus.Error  { return h.s.toggleTo(true) }
func (h playerHandler) Pause() *dbus.Error { return h.s.toggleTo(false) }

// Stop has no equivalent: MusicKit has no stop, and pausing is the closest
// honest thing.
func (h playerHandler) Stop() *dbus.Error { return h.Pause() }

// SeekBy is exported as Seek. The Go name differs because a method called
// Seek taking an int64 trips vet's io.Seeker check.
func (h playerHandler) SeekBy(offset int64) *dbus.Error {
	last := h.s.lastState()
	if last.Live {
		return nil
	}
	target := last.Position + time.Duration(offset)*time.Microsecond
	return toDBusError(h.s.ctl.SeekTo(max(0, min(target, last.Duration))))
}

func (h playerHandler) SetPosition(_ dbus.ObjectPath, position int64) *dbus.Error {
	last := h.s.lastState()
	if last.Live {
		return nil
	}
	target := time.Duration(position) * time.Microsecond
	return toDBusError(h.s.ctl.SeekTo(max(0, min(target, last.Duration))))
}

func (h playerHandler) OpenUri(string) *dbus.Error {
	return dbus.MakeFailedError(fmt.Errorf("amtui cannot open URIs"))
}
