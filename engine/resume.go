package engine

// Picking up where the last run left off, and what there is to say about a song.

import (
	"encoding/json"
	"fmt"
	"time"
)

// resumeJS loads the queue and leaves it stopped. The player takes no position
// for a song it has not loaded, so where to start is held until it is played.
const resumeJS = `(() => {
  const mk = MusicKit.getInstance();
  const ids = %s, index = %d;
  // something chosen before the restore got its turn is left to play
  if (window.__amtuiPlayGeneration) return true;
  const generation = window.__amtuiPlayGeneration = 1;
  window.__amtuiStation = false;
  window.__amtuiResume = { generation, index, id: ids[index], pos: %f };
  const fail = (e) => {
    if (window.__amtuiPlayGeneration !== generation) return;
    window.__amtuiResume = null;
    window.__amtuiErr = 'resume: ' + ((e && e.message) || e);
  };
  try { mk.autoplayEnabled = window.__amtuiAutoplay === true; } catch (e) {}
  // the ids are in the order they were played in
  if (mk.shuffleMode === 1) window.__amtuiShuffleOwed = true;
  try { mk.shuffleMode = 0; } catch (e) {}
  try {
    const pending = mk.setQueue({ songs: ids, startWith: index, startPlaying: false });
    if (pending && pending.catch) pending.catch(fail);
  } catch (e) { fail(e); }
  return true;
})()`

// ResumeQueue loads these songs with ids[index] at pos, without playing.
func (e *Engine) ResumeQueue(ids []string, index int, pos time.Duration) error {
	if index < 0 || index >= len(ids) {
		return fmt.Errorf("no song %d in a list of %d", index, len(ids))
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	return e.do(fmt.Sprintf(resumeJS, list, index, pos.Seconds()))
}

// SongInfo is what the catalog says about a song. Unknown parts are "".
type SongInfo struct {
	Album    string `json:"album"`
	Released string `json:"released"`
	Genre    string `json:"genre"`
	Composer string `json:"composer"`
}

// SongInfo reads about a catalog or library song.
func (e *Engine) SongInfo(id string) (SongInfo, error) {
	var out SongInfo
	err := e.api(&out, `const b = await ask('/v1/catalog/' + sf + '/songs/' + await catalog(%s));
      const a = ((b.data || [])[0] || {}).attributes;
      if (!a) throw new Error('no information for this song');
      return { album: a.albumName || '', released: a.releaseDate || '',
        genre: (a.genreNames || []).find((g) => g !== 'Music') || '', composer: a.composerName || '' };`, id)
	return out, err
}
