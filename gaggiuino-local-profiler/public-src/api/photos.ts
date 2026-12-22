import { apiFetch } from './fetch.js';

// The photo route contract shared by every photo field (#1845). `imageUrl` is
// the route of one bean, grinder, basket, puck screen or shot photo.

/** The photo; `no-cache` revalidates it (an unchanged one just costs a 304). */
export function getPhoto(imageUrl: string, revalidate = true): Promise<Response> {
  return revalidate ? apiFetch(imageUrl, { cache: 'no-cache' }) : apiFetch(imageUrl);
}

/** The uncropped original stored with the photo. */
export function getPhotoOriginal(imageUrl: string): Promise<Response> {
  return apiFetch(`${imageUrl}?original=1`, { cache: 'no-cache' });
}

/** Store a new photo, which drops any original; `sticker` marks a cut-out (beans only, #1884). */
export function uploadPhoto(imageUrl: string, photo: Blob, sticker = false): Promise<Response> {
  return apiFetch(sticker ? `${imageUrl}?sticker=1` : imageUrl, {
    method: 'POST',
    headers: { 'Content-Type': photo.type },
    body: photo,
  });
}

/** Store the uncropped original of the photo just uploaded, with its crop (`x,y,w,h`). */
export function uploadPhotoOriginal(imageUrl: string, original: Blob, crop: string): Promise<Response> {
  return apiFetch(`${imageUrl}?original=1&crop=${crop}`, {
    method: 'POST',
    headers: { 'Content-Type': 'image/jpeg' },
    body: original,
  });
}

/** Crop the stored original again (`x,y,w,h`). */
export function recropPhoto(imageUrl: string, crop: string): Promise<Response> {
  return apiFetch(`${imageUrl}?crop=${crop}`, { method: 'POST' });
}
