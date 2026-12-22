import { loadRace } from '../core/load-guard.js';

/** SSE carries only a revision. Read the authenticated events after our last
 * cursor, and coalesce notifications that arrive while a read is in flight. */
export function followDocChat(faces, sid, onUpdate, onError) {
  let cursor = 0;
  let closed = false;
  let reading = false;
  let again = false;
  let turnOpen = false;
  const refresh = async () => {
    if (closed) return;
    if (reading) { again = true; return; }
    reading = true;
    try {
      const result = await loadRace(faces.transcriptSince
        ? faces.transcriptSince(sid, cursor) : faces.transcript(sid, 40));
      if (closed) return;
      const data = result.data;
      // Go encodes a nil slice as null when there are no events after the cursor.
      const empty = data?.events === null;
      const events = empty ? [] : data?.events;
      if (result.status !== 200 || !Array.isArray(events)) {
        const error = new Error(data?.error || String(result.status));
        error.status = result.status;
        throw error;
      }
      const incremental = Number.isSafeInteger(data.sessionSeq) && data.transcriptSince === cursor;
      const append = incremental && cursor > 0;
      // A stale cursor is answered with transcriptSince=0 and a full snapshot.
      if (!append) turnOpen = false;
      for (const event of events) {
        if (!event) continue;
        if (event.type === 'turn/start') turnOpen = true;
        if (['turn/end', 'turn/error', 'notice/error'].includes(event.type)) turnOpen = false;
      }
      // Core's state.running may be false even during an accepted asynchronous turn.
      const state = data.state ?? (faces.state && (await loadRace(faces.state(sid))).data);
      if (closed) return;
      onUpdate(events, append, turnOpen || state?.running === true);
      // Older endpoints ignore ?since. Do not invent a cursor from the last
      // visible item, which can differ from the session's revision.
      cursor = Number.isSafeInteger(data.sessionSeq) ? data.sessionSeq : 0;
    } catch (err) {
      if (!closed) onError(err);
    } finally {
      reading = false;
      if (again && !closed) { again = false; void refresh(); }
    }
  };
  const stream = faces.watchTranscript?.(sid, () => cursor, refresh);
  return {
    refresh,
    poll() { if (!stream || stream.needsPoll()) void refresh(); },
    close() { closed = true; stream?.close(); },
  };
}
