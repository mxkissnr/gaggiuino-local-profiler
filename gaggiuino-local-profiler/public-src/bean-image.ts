import { getPhoto } from './api/photos.js';
import { pathSeg } from './api/fetch.js';
import { shotImageUrl } from './api/shots.js';

// Bean/grinder/shot images require the auth token, so <img src="api/...">
// can't be used directly — fetch as a blob and hand back an object URL
// instead. Cached per entity for the page lifetime; photos can be
// re-uploaded/removed, so invalidate*Image() clears a stale cache entry.
// 'bean:<id>' | 'grinder:<id>' | 'basket:<id>' | 'puckscreen:<id>' |
// 'shot:<id>' | 'shotthumb:<id>' -> Promise<string|null>
// A dropped entry's object URL is deliberately not revoked: a still-displayed
// <img> and an in-flight load both need it, and the leak is negligible because
// photos change rarely.
const _cache = new Map<string, Promise<string | null>>();

function _load(key: string, url: string): Promise<string | null> {
  if (_cache.has(key)) return _cache.get(key)!;
  const p = (async () => {
    try {
      // no-cache: a photo a browser stored under the old 24 h lifetime must be revalidated, not served from that still-fresh entry (an unchanged photo just costs a 304).
      const r = await getPhoto(url);
      if (!r.ok) return null;
      return URL.createObjectURL(await r.blob());
    } catch { return null; }
  })();
  _cache.set(key, p);
  return p;
}

// #2628: the library lists render at boot on every page. Their photos (hundreds
// of KB) wait until the <img> comes near the screen, so on a slow connection
// they do not compete with the open shot.
export function whenNearScreen(img: HTMLImageElement, load: () => void): void {
  if (typeof IntersectionObserver === 'undefined') { load(); return; }
  const observer = new IntersectionObserver(entries => {
    if (!entries.some(e => e.isIntersecting)) return;
    observer.disconnect();
    load();
  }, { rootMargin: '300px' });
  observer.observe(img);
}

export function loadBeanImageBlobUrl(beanId: unknown): Promise<string | null> {
  return _load(`bean:${beanId as string}`, `api/library/bean/${pathSeg(beanId as string)}/image`);
}

// The server's thumbnail long edge in pixels (img.ThumbEdge).
const THUMB_EDGE = 320;

// The bean photo for a list or shelf <img>: the thumbnail when it covers the
// box on this screen, else the full photo. A box in a hidden view has no size
// and takes the thumbnail; the view renders again when it is opened.
export function loadBeanImageFor(img: HTMLImageElement, beanId: unknown): Promise<string | null> {
  const edge = Math.max(img.clientWidth, img.clientHeight) * globalThis.devicePixelRatio;
  if (!(edge <= THUMB_EDGE)) return loadBeanImageBlobUrl(beanId);
  return _load(`beanthumb:${beanId as string}`, `api/library/bean/${pathSeg(beanId as string)}/image?thumb=1`);
}

export function loadGrinderImageBlobUrl(grinderId: unknown): Promise<string | null> {
  return _load(`grinder:${grinderId as string}`, `api/library/grinder/${pathSeg(grinderId as string)}/image`);
}

export function invalidateGrinderImage(grinderId: unknown): void {
  _cache.delete(`grinder:${grinderId as string}`);
}

export function invalidateBeanImage(beanId: unknown): void {
  _cache.delete(`bean:${beanId as string}`);
  _cache.delete(`beanthumb:${beanId as string}`);
}

// #635: basket/puck screen photos — same pattern as bean/grinder images.
export function loadBasketImageBlobUrl(basketId: unknown): Promise<string | null> {
  return _load(`basket:${basketId as string}`, `api/library/basket/${pathSeg(basketId as string)}/image`);
}

export function invalidateBasketImage(basketId: unknown): void {
  _cache.delete(`basket:${basketId as string}`);
}

export function loadPuckScreenImageBlobUrl(puckScreenId: unknown): Promise<string | null> {
  return _load(`puckscreen:${puckScreenId as string}`, `api/library/puckscreen/${pathSeg(puckScreenId as string)}/image`);
}

export function invalidatePuckScreenImage(puckScreenId: unknown): void {
  _cache.delete(`puckscreen:${puckScreenId as string}`);
}

export function loadShotImageBlobUrl(shotId: number): Promise<string | null> {
  return _load(`shot:${shotId}`, shotImageUrl(shotId));
}

// #1351: the server serves a smaller thumbnail with ?thumb=1 (falling back to
// the full image) — used by the coffee-history spiral so a long shot history
// stays cheap to draw.
export function loadShotThumbBlobUrl(shotId: number): Promise<string | null> {
  return _load(`shotthumb:${shotId}`, `${shotImageUrl(shotId)}?thumb=1`);
}

export function invalidateShotImage(shotId: number): void {
  // #1351/#1539: the thumbnail is cached under its own key, so a replaced shot
  // photo must drop both entries.
  _cache.delete(`shot:${shotId}`);
  _cache.delete(`shotthumb:${shotId}`);
}

// The cache-key prefixes every library photo is loaded under; a null key list
// (a library-image event that addresses no single entity) drops them all.
const LIBRARY_PHOTO_PREFIXES = ['bean:', 'beanthumb:', 'grinder:', 'basket:', 'puckscreen:'] as const;

// #1539: the server addresses a changed photo by the cache key it was loaded
// under (bean:<id>, grinder:<id>, basket:<id>, puckscreen:<id>), so a
// library-image event drops exactly those entries. A null/absent list drops
// every library photo key (but never the shot photos).
export function invalidateImageKeys(keys?: readonly string[] | null): void {
  if (keys == null) {
    for (const key of [..._cache.keys()]) {
      if (LIBRARY_PHOTO_PREFIXES.some(prefix => key.startsWith(prefix))) _cache.delete(key);
    }
    return;
  }
  for (const key of keys) {
    _cache.delete(key);
    if (key.startsWith('bean:')) _cache.delete(key.replace('bean:', 'beanthumb:'));
  }
}
