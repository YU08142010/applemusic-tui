package engine

// Emptying the queue.

// clearUpNextJS takes out every song still to come. The song listened to is the
// one the player stands on, is on its way to, or holds restored.
const clearUpNextJS = `(() => {
  ` + heldAtJS + `
  const q = MusicKit.getInstance().queue;
  if (!q || !q.items) return true;
  let at = q.position;
  if (window.__amtuiJumpRunning &&
      (window.__amtuiJumpQueue | 0) === (window.__amtuiPlayGeneration | 0)) {
    at = Math.max(at, window.__amtuiJumpTarget);
  } else if (window.__amtuiResume) {
    at = Math.max(at, heldAt(q, window.__amtuiResume));
  }
  for (let i = q.items.length - 1; i > at; i--) q.remove(i);
  return true;
})()`

// clearQueueJS stops and empties the queue. A new generation drops every jump
// and recovery still waiting on the old one.
const clearQueueJS = `(() => {
  const mk = MusicKit.getInstance();
  window.__amtuiPlayGeneration = (window.__amtuiPlayGeneration | 0) + 1;
  window.__amtuiResume = null;
  window.__amtuiStation = false;
  if (window.__amtuiShuffleOwed || window.__amtuiShuffleHeld) {
    window.__amtuiShuffleOwed = false;
    window.__amtuiShuffleHeld = 0;
    try { mk.shuffleMode = 1; } catch (e) {}
  }
  const fail = (e) => { window.__amtuiErr = 'clear: ' + ((e && e.message) || e); };
  (async () => {
    try { await mk.stop(); } catch (e) {}
    await mk.clearQueue();
  })().catch(fail);
  return true;
})()`

// ClearUpNext takes out the songs still to come; the playing one goes on.
func (e *Engine) ClearUpNext() error { return e.do(clearUpNextJS) }

// ClearQueue stops playback and empties the queue.
func (e *Engine) ClearQueue() error { return e.do(clearQueueJS) }
