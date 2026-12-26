import { fetchShotDetail } from './api/shots.js';
import type { HydratedShot, ShotMetrics } from './api/types.js';
import { mapShotDatapoints } from './utils.js';
import type { ShotDatapoints, ShotSeries } from './utils.js';

// Per-shot curve cache (#957). GET /api/shots now returns metadata-only rows
// (no `datapoints`), so the sample series a shot's charts / exports need is
// fetched lazily per shot from GET /api/shots/{id} and
// memoised here. One in-flight fetch per id (the Map holds the Promise, not
// the resolved value), so N callers asking for the same shot at once share
// one request, and re-opening a shot fires none.

const _pending  = new Map<number, Promise<ShotDatapoints>>(); // id -> Promise<datapoints-shaped object>
const _resolved = new Map<number, ShotDatapoints>(); // id -> settled datapoints object (sync reads)

/** The score facts GET /api/shots/{id} serves next to the curve (#2310): why a
 *  sub-5-bar shot's pressure part was scored against its profile ('profile')
 *  or left out ('omitted'), and whether nothing was extracted. */
export interface ScoreHints {
  pressureNote: 'profile' | 'omitted' | null;
  noExtraction: boolean;
}

const _hints = new Map<number, ScoreHints>(); // id -> hints of the fetched detail response
const _metrics = new Map<number, ShotMetrics>(); // id -> metrics of the fetched detail response (#2312)
// #2474: id -> why the last detail fetch failed (HTTP status, null = no answer).
const _failed = new Map<number, number | null>();

function _setMetrics(id: number, m: ShotMetrics | null | undefined): void {
  if (m) _metrics.set(id, m);
  else _metrics.delete(id);
}

function _hintsOf(shot: HydratedShot): ScoreHints {
  return { pressureNote: shot.pressureNote ?? null, noExtraction: shot.noExtraction === true };
}

// Bounded concurrency for ensureCurves(): the comparative-advice panel and
// the analytics machine-comparison can ask for dozens of curves at once, and
// firing them all in parallel would stampede the add-on.
const CONCURRENCY = 6;

function _store(id: number, promise: Promise<ShotDatapoints>): Promise<ShotDatapoints> {
  _pending.set(id, promise);
  void promise.then(
    v => { if (_pending.get(id) === promise) _resolved.set(id, v || {}); },
    () => {},
  );
  return promise;
}

// Merges the top-level gaggimateBleScale flag into the datapoints object so
// mapShotDatapoints can use it for the chart weight label. Needed for shots
// synced before bleScaleConnected was added to the datapoints themselves.
function _mergeScaleFlag(shot: HydratedShot): ShotDatapoints {
  const dp = shot.datapoints || {};
  if (shot.gaggimateBleScale != null && dp.bleScaleConnected == null) {
    dp.bleScaleConnected = shot.gaggimateBleScale;
  }
  return dp;
}

function _fetchCurve(id: number, detail = fetchShotDetail(id)): Promise<ShotDatapoints> {
  return detail
    .then(({ shot, status }) => {
      if (!shot) { _pending.delete(id); _failed.set(id, status); return {}; } // transient — allow a later retry
      // The detail endpoint already ships the previous same-profile shot in
      // full — seed it so the auto-compare ghost curve is instant too.
      if (shot.previousShot && shot.previousShot.id != null && shot.previousShot.datapoints) {
        primeCurve(shot.previousShot.id, _mergeScaleFlag(shot.previousShot), _hintsOf(shot.previousShot), shot.previousShot.metrics);
      }
      _hints.set(id, _hintsOf(shot));
      _setMetrics(id, shot.metrics);
      return _mergeScaleFlag(shot);
    })
    .catch(() => {
      _pending.delete(id); // don't cache a transient failure
      _failed.set(id, null); // no answer at all
      return {};
    });
}

// getShotCurve(id) -> Promise resolving to the raw datapoints object
// ({} when the shot has none or the fetch failed). Memoised per id.
export function getShotCurve(id: number | null | undefined): Promise<ShotDatapoints> {
  if (id == null) return Promise.resolve({});
  const existing = _pending.get(id);
  if (existing) return existing;
  _failed.delete(id); // a new attempt; a failure is recorded again if it fails
  return _store(id, _fetchCurve(id));
}

// fetchShotWithCurve(id) -> the shot itself, null when it could not be loaded;
// the same response fills the curve cache (#2628).
export async function fetchShotWithCurve(id: number): Promise<HydratedShot | null> {
  const detail = fetchShotDetail(id);
  _failed.delete(id);
  void _store(id, _fetchCurve(id, detail));
  try { return (await detail).shot; } catch { return null; }
}

// ensureCurves(ids) -> resolves once every id's curve is cached, at most
// CONCURRENCY fetches in flight. Deduped and null-safe.
export async function ensureCurves(ids: (number | null | undefined)[] | null | undefined): Promise<void> {
  const todo = [...new Set((ids || []).filter(id => id != null))];
  let cursor = 0;
  async function worker() {
    while (cursor < todo.length) {
      await getShotCurve(todo[cursor++]);
    }
  }
  await Promise.all(Array.from({ length: Math.min(CONCURRENCY, todo.length) }, worker));
}

// primeCurve(id, datapoints, hints?, metrics?) -> seed the cache from a full shot object
// already in hand (a detail fetch's previousShot), with its score hints and metrics.
export function primeCurve(id: number | null | undefined, datapoints: ShotDatapoints | null | undefined, hints?: ScoreHints, metrics?: ShotMetrics | null): void {
  if (id == null) return;
  _failed.delete(id);
  if (hints) _hints.set(id, hints);
  else _hints.delete(id);
  _setMetrics(id, metrics);
  void _store(id, Promise.resolve(datapoints || {}));
}

// evictCurve(id) -> drop a cached curve (shot trashed / permanently deleted).
export function evictCurve(id: number | null | undefined): void {
  _pending.delete(id as number);
  _resolved.delete(id as number);
  _hints.delete(id as number);
  _metrics.delete(id as number);
  _failed.delete(id as number);
}

// getRawCurve(id) -> the cached raw datapoints object, or null if the curve
// isn't resolved yet. Sync — callers that can't await (or tolerate a miss).
export function getRawCurve(id: number | null | undefined): ShotDatapoints | null {
  return _resolved.get(id as number) ?? null;
}

// getScoreHints(id) -> the score hints the detail fetch served with this
// shot's curve, or null until it resolved (and for a curve primed without).
export function getScoreHints(id: number | null | undefined): ScoreHints | null {
  return _hints.get(id as number) ?? null;
}

// getCurveError(id) -> why the last detail fetch for this id failed
// ({ status }, status null when the request got no answer), or null when it
// did not fail (never fetched, in flight, loaded) (#2474).
export function getCurveError(id: number | null | undefined): { status: number | null } | null {
  if (id == null || !_failed.has(id)) return null;
  return { status: _failed.get(id) ?? null };
}

// getShotMetrics(id) -> the metrics the detail fetch served with this shot's
// curve (#2312), or null until it resolved (and for a curve primed without).
export function getShotMetrics(id: number | null | undefined): ShotMetrics | null {
  return _metrics.get(id as number) ?? null;
}

// getCachedShotData(id) -> the mapped XY form (mirror of utils.getShotData),
// or null if the curve isn't cached yet.
export function getCachedShotData(id: number | null | undefined): ShotSeries | null {
  const raw = getRawCurve(id);
  return raw ? mapShotDatapoints(raw) : null;
}

// __resetCurveCacheForTests clears the cache — vitest only.
export function __resetCurveCacheForTests() {
  _pending.clear();
  _resolved.clear();
  _hints.clear();
  _metrics.clear();
  _failed.clear();
}
