// URL import, import-provider settings and barcode/QR scanner sections of the
// Library view, split out of views/library.ts. Pure move + type port
// (Part of #1115); no behavior change.
import { S } from '../../state/index.js';
import type { AppState, BarcodeDetectorLike } from '../../state/index.js';
import * as timerRegistry from '../../state/timers.js';
import { t } from '../../i18n.js';
import { importFromUrl as apiImportFromUrl, importFromPaste as apiImportFromPaste, getImportSettings, saveImportSettings } from '../../api/system.js';
import * as libraryApi from '../../api/library.js';
import { esc, html, joinHtml, safeHttpUrl, toIsoDateInput, formatDecimal, localDecimal } from '../../utils.js';
import { showToast } from '../../components/toast.js';
import { WARNING_ICON_SVG } from '../../icons.js';
import { parseGlpQrParams } from '../../glp-qr.js';
import type { BarcodeFormat } from 'barcode-detector/ponyfill';
import * as library from '../library.js';

// Circular with library.ts (it re-exports this module): the bean-form helpers
// are only read at run time, never copied at module load.

// BarcodeDetector is not in TypeScript's DOM lib yet (see BarcodeDetectorLike
// in state/index.ts); this only types the constructor GLP calls.
declare const BarcodeDetector: new (options: { formats: string[] }) => BarcodeDetectorLike;

// Injected by go/cmd/frontend-build (the image path) as the hashed same-origin
// zxing reader wasm; undefined under the Vite dev server.
declare const __GLP_ZXING_WASM__: string | undefined;

// The generated import schema is loose (extraBrewRecipes is Record<string,
// never>[]), so these name the response shape the URL importers actually
// return (go/internal/library import handlers).
interface ImportVariant {
  title?: string;
  price: number;
}

interface ExtraRecipe {
  name: string;
  targetDose_g?: number | null;
  targetYield_g?: number | null;
  targetTime_s?: number | null;
  waterTemp_c?: number | null;
}

interface UrlImportData {
  source?: string | null;
  importedAt?: string | number | null;
  imageUrl?: string | null;
  sourceUrl?: string | null;
  name?: string;
  roaster?: string;
  notes?: string;
  origins?: { code: string; percent?: number }[];
  origin?: string;
  variety?: string;
  process?: string;
  decaf?: boolean;
  flavors?: string[];
  roastType?: string;
  region?: string;
  altitude_m?: number | string;
  importer?: string;
  harvest?: string;
  producer?: string;
  brewTempC?: number | string | null;
  brewRatio?: string;
  brewTimeS?: number | string | null;
  brewNotes?: string;
  price_eur?: number | string;
  /** The shop's currency when it is not EUR; the price is then left empty. */
  priceCurrency?: string;
  importMethod?: string | null;
  duplicateWarning?: { name: string } | null;
  extraBrewRecipes?: ExtraRecipe[] | null;
  variants?: ImportVariant[];
  productDataUrl?: string | null;
}

interface ImportProvider {
  id: string;
  label: string;
  hostSuffix: string;
  enabled: boolean;
}

interface ImportSettings {
  providers: ImportProvider[];
  customShopifyDomains: string[];
}

// state/index.ts's AppState carries the url-import source fields but not the
// three scratch fields the bean form's save path reads back off S; this
// section owns those, reached through one typed view of S (same pattern as
// views/library/baskets.ts).
type ImportState = Pick<AppState, '_urlImportSource' | '_urlImportedAt' | '_urlImportSourceUrl'> & {
  _urlImportImageUrl?: string | null;
  _urlImportExtraRecipes?: ExtraRecipe[] | null;
  _importSettings?: ImportSettings;
};
function _state(): ImportState {
  return S;
}

// Bean-form fields are <input>/<select>/<textarea>; only the shared .value
// (and .checked for the decaf box) API is used.
function _field(id: string): HTMLInputElement {
  return document.getElementById(id) as HTMLInputElement;
}

// ── URL import ────────────────────────────────────────────────────────────
// The URL of the request a shop blocked. Set only from that request, so
// editing the input afterwards cannot change which parser the paste runs.
let _pasteSourceUrl: string | null = null;

export function toggleUrlImport(): void {
  const row = _field('urlImportRow');
  const visible = row.style.display !== 'none';
  row.style.display = visible ? 'none' : 'flex';
  if (visible) _hidePastePanel();
  else _field('urlImportInput').focus();
}

function _hidePastePanel(): void {
  _pasteSourceUrl = null;
  const text = document.getElementById('urlImportPasteText') as HTMLTextAreaElement | null;
  if (text) text.value = '';
  const row = document.getElementById('urlImportPasteRow');
  if (row) row.style.display = 'none';
  for (const id of ['urlImportPasteInvalid', 'urlImportPasteTooLarge', 'urlImportPastePartial']) {
    const el = document.getElementById(id);
    if (el) el.style.display = 'none';
  }
  const msg = row?.querySelector<HTMLElement>('.lib-url-paste-msg');
  if (msg) msg.style.display = '';
}

// Shows the paste path for a shop that refused automatic requests. `partial`
// means the product page still filled the form and only the product data was
// blocked, so the paste steps are an add-on and the panel is skipped when the
// shop gave no product-data URL. Never built with innerHTML: the URL is
// untrusted and goes through safeHttpUrl.
function _showShopBlocked(sourceUrl: string, productDataUrl: string | null | undefined, partial = false): boolean {
  const href = safeHttpUrl(productDataUrl);
  if (partial && !href) return false;
  const row = document.getElementById('urlImportPasteRow');
  const steps = document.getElementById('urlImportPasteSteps');
  const manual = document.getElementById('urlImportPasteManual');
  const link = document.getElementById('urlImportPasteLink') as HTMLAnchorElement | null;
  if (!row || !steps || !manual || !link) return false;
  if (href) {
    _pasteSourceUrl = sourceUrl;
    link.href = href;
    steps.style.display = 'flex';
    manual.style.display = 'none';
  } else {
    _pasteSourceUrl = null;
    steps.style.display = 'none';
    manual.style.display = '';
  }
  const msg = row.querySelector<HTMLElement>('.lib-url-paste-msg');
  const partialEl = document.getElementById('urlImportPastePartial');
  if (msg) msg.style.display = partial ? 'none' : '';
  if (partialEl) partialEl.style.display = partial ? '' : 'none';
  row.style.display = 'flex';
  return true;
}

// One hint line under the import notice; shown even when the method label is
// empty, because the hint is exactly what the user must read.
function _appendImportHint(text: string): void {
  const el = document.getElementById('beanFormImportNotice');
  if (!el) return;
  el.insertAdjacentHTML('beforeend', html`<div class="lib-import-notice-hint">${esc(text)}</div>`);
  el.style.display = '';
}

// The fetch and paste paths share this: both end in the same form filling and
// variant picker. `sourceUrl` is the URL the shop blocked, or null for a paste.
function _fillFromImport(data: UrlImportData, sourceUrl: string | null): void {
  const input = _field('urlImportInput');
  const finish = (variant: ImportVariant | null): void => {
    _hidePastePanel();
    _applyUrlImport(data, variant);
    input.value = '';
    _field('urlImportRow').style.display = 'none';
    if (data.priceCurrency) _appendImportHint(t('lib_import_foreign_price', data.priceCurrency));
    // A generic shop can block only the product JSON: the page still filled the
    // form (Max, 05.11.), and the product data holds more than the page, so the
    // paste path stays offered next to the filled form.
    if (data.productDataUrl && sourceUrl && _showShopBlocked(sourceUrl, data.productDataUrl, true)) {
      _appendImportHint(t('lib_url_shop_blocked_partial'));
    }
  };
  if (Array.isArray(data.variants) && data.variants.length > 1) openVariantPicker(data.variants, finish, data.priceCurrency);
  else finish(null);
}

export async function importFromUrl(): Promise<void> {
  const input = _field('urlImportInput');
  const btn   = document.querySelector<HTMLButtonElement>('#urlImportRow .btn')!;
  const url   = input.value.trim();
  if (!url) return;
  _hidePastePanel();
  btn.textContent = t('lib_url_importing');
  btn.disabled = true;
  try {
    const r = await apiImportFromUrl(url);
    if (r.status === 400) {
      showToast(t('lib_url_unsupported'));
      return;
    }
    // A proxy can answer 502 itself with any body, so only the code counts; an
    // unreadable body falls through to the generic error below.
    if (r.status === 502) {
      const body = await r.json().catch(() => null) as { code?: string; productDataUrl?: string } | null;
      if (body?.code === 'shop_rate_limited') {
        _showShopBlocked(url, body.productDataUrl ?? null);
        return;
      }
    }
    if (!r.ok) throw new Error();
    const data = await r.json() as UrlImportData;
    _fillFromImport(data, url);
  } catch {
    showToast(t('lib_url_error'));
  } finally {
    btn.textContent = t('lib_url_btn');
    btn.disabled = false;
  }
}

// Parses product data the user copied out of a browser for a shop that blocks
// automatic requests. Runs the same parser and form filling as a fetch; the
// pasted text stays in the field when it is rejected, and nothing is stored.
export async function importFromPaste(): Promise<void> {
  const sourceUrl = _pasteSourceUrl;
  if (!sourceUrl) return;
  const text = (document.getElementById('urlImportPasteText') as HTMLTextAreaElement | null)?.value ?? '';
  const btn = document.getElementById('urlImportPasteBtn') as HTMLButtonElement | null;
  const invalid = document.getElementById('urlImportPasteInvalid');
  const tooLarge = document.getElementById('urlImportPasteTooLarge');
  if (invalid) invalid.style.display = 'none';
  if (tooLarge) tooLarge.style.display = 'none';
  if (btn) {
    btn.textContent = t('lib_url_importing');
    btn.disabled = true;
  }
  try {
    const r = await apiImportFromPaste(sourceUrl, text);
    if (r.status === 413) {
      if (tooLarge) tooLarge.style.display = '';
      return;
    }
    if (r.status === 400) {
      if (invalid) invalid.style.display = '';
      return;
    }
    if (!r.ok) throw new Error();
    const data = await r.json() as UrlImportData;
    _fillFromImport(data, null);
  } catch {
    showToast(t('lib_url_error'));
  } finally {
    if (btn) {
      btn.textContent = t('lib_url_paste_btn');
      btn.disabled = false;
    }
  }
}

// Shops commonly offer several sizes at different prices — a chosen variant's
// price/weight override the parser's own best-guess price_eur (based on
// Shopify's arbitrary "default" variant) so the price actually matches what
// the user is recording as stock_g.
const BUILTIN_IMPORT_METHODS = new Set(['builtin:kaffeebraun', 'builtin:hoppenworth-ploch', 'builtin:elbgold']);

// Labels the method that produced the pre-filled data so the user knows how
// much to trust it — a built-in shop parser is well-tested, while the
// generic fallbacks (custom Shopify domain, guessed Shopify endpoint,
// JSON-LD, bare OpenGraph tags) are best-effort and worth double-checking.
function _importMethodLabel(method: string | null | undefined, host: string | null | undefined): string | null {
  if (!method) return null;
  if (BUILTIN_IMPORT_METHODS.has(method)) return t('lib_import_method_builtin', host || '');
  if (method === 'custom-shopify')  return t('lib_import_method_custom_shopify', host || '');
  if (method === 'generic-shopify') return t('lib_import_method_generic_shopify', host || '');
  if (method === 'jsonld')          return t('lib_import_method_jsonld', host || '');
  if (method === 'opengraph')       return t('lib_import_method_opengraph', host || '');
  return null;
}

function _renderImportNotice(method: string | null | undefined, host: string | null | undefined): void {
  const el = document.getElementById('beanFormImportNotice');
  if (!el) return;
  const label = _importMethodLabel(method, host);
  if (!label) { el.style.display = 'none'; el.innerHTML = html``; return; }
  const unverified = !BUILTIN_IMPORT_METHODS.has(method!);
  el.innerHTML = html`<div>${esc(label)}</div>${unverified ? html`<div class="lib-import-notice-hint">${esc(t('lib_import_unverified_hint'))}</div>` : html``}`;
  el.style.display = '';
}

// Non-blocking hint that the parsed bean looks like one already in the
// library (same source URL previously imported, or same name+roaster) — the
// user decides whether to still import (e.g. a fresh bag of the same bean).
function _renderDuplicateWarning(duplicateWarning: { name: string } | null | undefined): void {
  const el = document.getElementById('beanFormDuplicateWarning');
  if (!el) return;
  if (!duplicateWarning) { el.style.display = 'none'; el.innerHTML = html``; return; }
  // #811: icon rendered here rather than baked into the translated string.
  // duplicateWarning.name is user/import data — escaped, since this is now innerHTML.
  el.innerHTML = html`${WARNING_ICON_SVG} ${esc(t('lib_import_duplicate_warning', duplicateWarning.name))}`;
  el.style.display = '';
}

// #451: opt-in Brew Guide recipe candidates (e.g. "Milky Espresso") the
// backend surfaced alongside the bean's own brewTempC/brewRatio block —
// rendered as checkboxes, actually created in saveBean() only for whichever
// ones stay checked at save time.
function _renderExtraRecipeCandidates(extraRecipes: ExtraRecipe[] | null | undefined): void {
  const el = document.getElementById('beanFormExtraRecipes');
  if (!el) return;
  if (!Array.isArray(extraRecipes) || !extraRecipes.length) {
    el.style.display = 'none'; el.innerHTML = html``;
    return;
  }
  const sub = (r: ExtraRecipe): string => [
    r.targetDose_g != null && r.targetYield_g != null ? `${localDecimal(r.targetDose_g)}g → ${localDecimal(r.targetYield_g)}g` : null,
    r.targetTime_s != null ? `${r.targetTime_s}s` : null,
    r.waterTemp_c != null ? `${localDecimal(r.waterTemp_c)}°C` : null,
  ].filter(Boolean).join(' · ');
  el.innerHTML = html`<div class="section-title">${esc(t('lib_import_extra_recipes_title'))}</div>${joinHtml(extraRecipes.map((r, i) => html`
      <label class="lib-import-extra-recipe-row">
        <input type="checkbox" data-extra-recipe-idx="${esc(i)}" checked>
        <span>${esc(r.name)} <span class="lib-import-extra-recipe-sub">${esc(sub(r))}</span></span>
      </label>`))}`;
  el.style.display = '';
}

function _applyUrlImport(data: UrlImportData, variant: ImportVariant | null): void {
  S._urlImportSource    = data.source    || null;
  S._urlImportedAt      = data.importedAt || null;
  _state()._urlImportImageUrl  = data.imageUrl  || null;
  S._urlImportSourceUrl = data.sourceUrl || null;
  library.openBeanForm();
  _state()._urlImportExtraRecipes = Array.isArray(data.extraBrewRecipes) ? data.extraBrewRecipes : null;
  _renderImportNotice(data.importMethod, data.source);
  _renderDuplicateWarning(data.duplicateWarning);
  _renderExtraRecipeCandidates(data.extraBrewRecipes);
  if (data.name)    _field('beanFormName').value    = data.name;
  if (data.roaster) _field('beanFormRoaster').value = data.roaster;
  if (data.notes)   _field('beanFormNotes').value   = data.notes;
  if (Array.isArray(data.origins) && data.origins.length) library.setFormOrigins({ origins: data.origins });
  else if (data.origin) library.setFormOrigins({ origin: data.origin });
  if (data.variety) _field('beanFormVariety').value = data.variety;
  if (data.process) _field('beanFormProcess').value = data.process;
  if (data.decaf)   _field('beanFormDecaf').checked = true;
  if (Array.isArray(data.flavors) && data.flavors.length) library.setFormFlavors(data.flavors);
  if (data.roastType) _field('beanFormRoastType').value = data.roastType;
  if (data.region)    _field('beanFormRegion').value    = data.region;
  if (data.altitude_m) _field('beanFormAltitude').value = String(data.altitude_m);
  if (data.importer)   _field('beanFormImporter').value = data.importer;
  if (data.harvest)    _field('beanFormHarvest').value  = data.harvest;
  // #433: the backend has parsed producer/brew-guide fields for a while —
  // this function just never copied them into the form.
  if (data.producer)   _field('beanFormProducer').value   = data.producer;
  if (data.brewTempC != null) _field('beanFormBrewTemp').value  = String(data.brewTempC);
  if (data.brewRatio)         _field('beanFormBrewRatio').value = data.brewRatio;
  if (data.brewTimeS != null) _field('beanFormBrewTime').value  = String(data.brewTimeS);
  if (data.brewNotes)         _field('beanFormBrewNotes').value = data.brewNotes;
  if (variant && !data.priceCurrency) {
    _field('beanFormPrice').value = (variant.price / 100).toFixed(2);
  } else if (data.price_eur) {
    _field('beanFormPrice').value = String(data.price_eur);
  }
}

// The click handler currently bound to #variantPickerConfirm. Kept so a
// re-open removes the previous one before adding the new one — otherwise
// opening the picker twice without confirming leaves the first handler attached
// and one confirm fires onPick several times (#1614 slice 4).
let _variantPickerConfirmHandler: (() => void) | null = null;

// Exported as a test hook (like _runScanLoop/_submitManualScan below) so the
// picker's handler management can be exercised directly.
export function openVariantPicker(variants: ImportVariant[], onPick: (variant: ImportVariant) => void, currency?: string): void {
  const [firstVariant] = variants;
  if (!firstVariant) return;
  const row  = document.getElementById('variantPickerRow');
  const list = document.getElementById('variantPickerList');
  const confirmBtn = document.getElementById('variantPickerConfirm');
  if (!row || !list || !confirmBtn) { onPick(firstVariant); return; }
  list.innerHTML = joinHtml(variants.map((v, i) => html`
    <label class="lib-variant-picker-option">
      <input type="radio" name="variantPick" value="${esc(i)}" ${i === 0 ? html`checked` : html``}>
      ${esc(v.title || '?')} — ${esc(formatDecimal(v.price / 100, 2))} ${esc(currency || '€')}
    </label>`));
  row.style.display = '';
  if (_variantPickerConfirmHandler) confirmBtn.removeEventListener('click', _variantPickerConfirmHandler);
  const handler = (): void => {
    const idx = Number(list.querySelector<HTMLInputElement>('input[name="variantPick"]:checked')?.value || 0);
    row.style.display = 'none';
    confirmBtn.removeEventListener('click', handler);
    if (_variantPickerConfirmHandler === handler) _variantPickerConfirmHandler = null;
    onPick(variants[idx] ?? firstVariant);
  };
  _variantPickerConfirmHandler = handler;
  confirmBtn.addEventListener('click', handler);
}

// ── Import provider settings ────────────────────────────────────────────────
export async function toggleImportSettings(): Promise<void> {
  const row = _field('importSettingsRow');
  const visible = row.style.display !== 'none';
  row.style.display = visible ? 'none' : 'flex';
  if (!visible) await _loadAndRenderImportSettings();
}

async function _loadAndRenderImportSettings(): Promise<void> {
  const r = await getImportSettings();
  if (!r.ok) { showToast(t('error_generic', r.status)); return; }
  const data = await r.json() as ImportSettings;
  _state()._importSettings = data;
  _renderImportSettingsPanel(data);
}

function _renderImportSettingsPanel(data: ImportSettings): void {
  const providersEl = _field('importSettingsProviders');
  const customEl    = _field('importSettingsCustomList');
  // A provider switch applies at once, so it is a toggle, not a form checkbox
  // (#1962, docs/DESIGN.md "Switches"). The wrapper is a <span> because the row
  // itself is already the <label>.
  providersEl.innerHTML = joinHtml(data.providers.map(p => html`
    <label class="lib-import-settings-provider">
      <span class="toggle-switch"><input type="checkbox" data-provider-id="${esc(p.id)}" ${p.enabled ? html`checked` : html``}><span class="toggle-track"></span></span>
      ${esc(p.label)} <span class="lib-import-settings-host">(${esc(p.hostSuffix)})</span>
    </label>`));
  providersEl.querySelectorAll<HTMLInputElement>('input[type="checkbox"]').forEach(cb => {
    cb.addEventListener('change', () => { void _saveProviderToggle(cb.dataset.providerId!, cb.checked); });
  });
  customEl.innerHTML = data.customShopifyDomains.length
    ? joinHtml(data.customShopifyDomains.map(d => html`
        <div class="lib-import-settings-domain">
          <span>${esc(d)}</span>
          <button class="lib-import-settings-remove" data-domain="${esc(d)}" aria-label="${esc(t('lib_import_settings_remove'))}">×</button>
        </div>`))
    : html`<div class="lib-form-hint">${esc(t('lib_import_settings_none'))}</div>`;
  customEl.querySelectorAll<HTMLButtonElement>('.lib-import-settings-remove').forEach(btn => {
    btn.addEventListener('click', () => { void _removeCustomShopifyDomain(btn.dataset.domain!); });
  });
}

async function _saveProviderToggle(providerId: string, enabled: boolean): Promise<void> {
  const current = _state()._importSettings || { providers: [], customShopifyDomains: [] };
  const disabledProviders = current.providers
    .map(p => p.id === providerId ? { ...p, enabled } : p)
    .filter(p => !p.enabled)
    .map(p => p.id);
  const r = await saveImportSettings({ disabledProviders, customShopifyDomains: current.customShopifyDomains });
  if (!r.ok) {
    showToast(t('error_generic', r.status));
    // Repaint from the stored settings, so the switch that just moved shows
    // what the server still has.
    _renderImportSettingsPanel(current);
    return;
  }
  await _loadAndRenderImportSettings();
}

export async function addCustomShopifyDomain(): Promise<void> {
  const input = _field('importSettingsDomainInput');
  const domain = input.value.trim();
  if (!domain) return;
  const current = _state()._importSettings || { providers: [], customShopifyDomains: [] };
  const domains = [...new Set([...current.customShopifyDomains, domain])];
  const r = await saveImportSettings({ customShopifyDomains: domains });
  if (r.ok) {
    input.value = '';
    await _loadAndRenderImportSettings();
  } else {
    showToast(t('lib_import_settings_invalid_domain'));
  }
}

async function _removeCustomShopifyDomain(domain: string): Promise<void> {
  const current = _state()._importSettings || { providers: [], customShopifyDomains: [] };
  const domains = current.customShopifyDomains.filter(d => d !== domain);
  const r = await saveImportSettings({ customShopifyDomains: domains });
  if (r.ok) await _loadAndRenderImportSettings();
  else showToast(t('error_generic', r.status));
}

// ── Barcode / QR scanner ──────────────────────────────────────────────────
// The formats the scanner asks for: the retail codes an Open Food Facts lookup
// needs plus the two 2D codes GLP's own QR/Data-Matrix stickers use.
const SCAN_FORMATS: BarcodeFormat[] = ['ean_13', 'ean_8', 'upc_a', 'upc_e', 'qr_code', 'data_matrix'];

/**
 * Resolve the barcode decoder: the native `BarcodeDetector` where the browser
 * has one (Android/desktop Chrome), otherwise the `barcode-detector` ponyfill,
 * which is only ever dynamically imported here so a browser with the native API
 * never downloads its chunk or wasm (iOS/WebKit is the target).
 */
async function _createScanDetector(): Promise<BarcodeDetectorLike> {
  if ('BarcodeDetector' in window) {
    return new BarcodeDetector({ formats: SCAN_FORMATS });
  }
  const { BarcodeDetector: PonyfillBarcodeDetector, prepareZXingModule } =
    await import('barcode-detector/ponyfill');
  // zxing-wasm resolves its reader wasm from a CDN by default, which the CSP's
  // connect-src 'self' blocks. The image build copies the wasm into assets/ and
  // injects its relative URL (the onnxruntime pattern in segment-core.ts); the
  // relative URL is what keeps it working under HA ingress.
  if (typeof __GLP_ZXING_WASM__ === 'string') {
    prepareZXingModule({
      overrides: {
        locateFile: (path: string, prefix: string) =>
          path.endsWith('.wasm') ? new URL(__GLP_ZXING_WASM__, import.meta.url).href : prefix + path,
      },
    });
  }
  // Instantiate eagerly so a wasm that fails to load rejects here and is caught
  // below, rather than leaving the scan loop on a decoder that never runs.
  await prepareZXingModule({ fireImmediately: true });
  return new PonyfillBarcodeDetector({ formats: SCAN_FORMATS });
}

export async function openScanModal(): Promise<void> {
  const modal  = document.getElementById('scanModal') as HTMLElement;
  const video  = document.getElementById('scanVideo') as HTMLVideoElement;
  const status = document.getElementById('scanStatus') as HTMLElement;
  const hint   = document.getElementById('scanTextHint');
  status.textContent = t('scan_searching');
  status.className = '';
  if (hint) hint.hidden = true;
  video.classList.add('scan-video-off');
  modal.classList.add('open');
  // navigator.mediaDevices only exists in a secure context, so a plain http://
  // origin (e.g. the Companion app's internal URL) can never open the camera:
  // say so up front rather than failing with the generic scan error (#1536).
  if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
    status.textContent = t('scan_needs_https');
    status.className = 'error';
    if (hint) hint.hidden = false;
    return;
  }
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' } });
  } catch (e) {
    // No camera: the modal (opened above) stays open so the manual-entry form
    // remains usable; this only reports the camera failure. Log the error and
    // name a denied/blocked permission specifically instead of the generic
    // scan error (#1536).
    console.error('Barcode scan camera failed:', e);
    const name = (e as { name?: string }).name;
    if (name === 'NotAllowedError' || name === 'SecurityError') {
      status.textContent = t('scan_camera_denied');
      if (hint) hint.hidden = false;
    } else {
      status.textContent = t('scan_error');
    }
    status.className = 'error';
    return;
  }
  // closeScanModal() while the permission prompt was up: this invocation is
  // stale, so release the stream it just obtained and don't start a loop.
  if (!modal.classList.contains('open')) {
    stream.getTracks().forEach(track => track.stop());
    return;
  }
  timerRegistry.set('_scanStream', stream);
  video.srcObject = stream;
  video.classList.remove('scan-video-off');
  let detector: BarcodeDetectorLike;
  try {
    detector = await _createScanDetector();
  } catch (e) {
    // No native detector and the ponyfill import/wasm failed: keep the modal
    // open so manual entry stays usable, and release the camera.
    console.error('Barcode scan decoder unavailable:', e);
    timerRegistry.dispose('_scanStream');
    video.srcObject = null;
    video.classList.add('scan-video-off');
    status.textContent = t('scan_not_supported');
    status.className = 'error';
    return;
  }
  // closeScanModal() while the ponyfill chunk/wasm loaded cleared or replaced
  // the registered stream: this invocation is stale, so release its stream.
  if (timerRegistry.get('_scanStream') !== stream) {
    stream.getTracks().forEach(track => track.stop());
    return;
  }
  S._scanActive   = true;
  timerRegistry.set('_scanDetector', detector);
  void _runScanLoop();
}

export function closeScanModal(): void {
  S._scanActive = false;
  timerRegistry.dispose('_scanStream');
  (document.getElementById('scanModal') as HTMLElement).classList.remove('open');
  const video = document.getElementById('scanVideo') as HTMLVideoElement;
  video.srcObject = null;
  video.classList.add('scan-video-off');
}

export async function _runScanLoop(): Promise<void> {
  const video  = document.getElementById('scanVideo') as HTMLVideoElement;
  const status = document.getElementById('scanStatus') as HTMLElement;
  while (S._scanActive) {
    await new Promise(r => setTimeout(r, 300));
    if (!S._scanActive) break;
    try {
      const codes = await timerRegistry.get('_scanDetector')!.detect(video);
      const [firstCode] = codes;
      if (!firstCode) continue;
      const raw = firstCode.rawValue;
      // eslint-disable-next-line require-atomic-updates -- this loop-exit flag is idempotent; closeScanModal() setting it concurrently to the same false value is harmless
      S._scanActive = false;
      await _handleScanResult(raw, status);
    } catch { /* frame not ready yet */ }
  }
}

// Manual entry for the scanner: runs the same lookup a camera hit runs, so it
// works whenever the modal is open, including when the camera or decoder is
// unavailable. Accepts the retail code lengths the scanner handles (EAN-8 to ITF-14).
export function _submitManualScan(): void {
  const input  = document.getElementById('scanManualInput') as HTMLInputElement | null;
  const status = document.getElementById('scanStatus') as HTMLElement;
  const raw = (input?.value ?? '').trim();
  if (!/^\d{8,14}$/.test(raw)) {
    status.textContent = t('scan_invalid_code');
    status.className = 'error';
    return;
  }
  // Mirror a camera hit: stop the scan loop, then run the shared lookup path.
  S._scanActive = false;
  void _handleScanResult(raw, status);
}

// Photo fallback for the scanner (#1536): the live camera needs a secure
// context, but a still photo can be read from any origin. The phone's camera
// app (opened via a `capture` file input) needs no HTTPS, and the same decoder
// the live loop uses reads the code from the picture.
export async function _handleScanPhoto(file: File): Promise<void> {
  const status = document.getElementById('scanStatus') as HTMLElement;
  status.textContent = t('scan_searching');
  status.className = '';
  let detector: BarcodeDetectorLike;
  try {
    detector = await _createScanDetector();
  } catch (e) {
    console.error('Barcode scan decoder unavailable:', e);
    status.textContent = t('scan_not_supported');
    status.className = 'error';
    return;
  }
  try {
    const bitmap = await createImageBitmap(file);
    const codes = await detector.detect(bitmap);
    if (typeof bitmap.close === 'function') bitmap.close();
    const [firstCode] = codes;
    if (!firstCode) {
      status.textContent = t('scan_photo_no_code');
      status.className = 'error';
      return;
    }
    // A photo hit replaces a live scan hit exactly like manual entry does.
    S._scanActive = false;
    await _handleScanResult(firstCode.rawValue, status);
  } catch (e) {
    console.error('Barcode scan from photo failed:', e);
    status.textContent = t('scan_error');
    status.className = 'error';
  }
}

// A slug is either hyphen-joined lowercase words
// ("beverages-and-beverages-preparations") or a language-prefixed Open Food
// Facts tag ("en:coffees"). A plain lowercase note ("organic", "fairtrade")
// is not a slug and is kept.
function _isCategorySlug(segment: string): boolean {
  return /^[a-z0-9]+(?:-[a-z0-9]+)+$/.test(segment) || /^[a-z]{2}:[a-z0-9-]+$/.test(segment);
}

// Open Food Facts' categories reach Notes as machine slugs, which are not
// human-readable and never belong in a bean's Notes. Drop only slug-shaped
// segments and keep the human-readable labels (e.g. "Organic"); the result
// stays empty when nothing readable is left (#1543). Exported for its test.
export function humanReadableNotes(notes: string | undefined): string {
  return (notes ?? '')
    .split(',')
    .map(segment => segment.trim())
    .filter(segment => segment !== '' && !_isCategorySlug(segment))
    .join(', ');
}

export async function _handleScanResult(raw: string, status: HTMLElement): Promise<void> {
  const glp = parseGlpQrParams(raw);
  if (glp) {
    closeScanModal();
    library.openBeanForm();
    if (glp.name)      _field('beanFormName').value      = glp.name;
    if (glp.roaster)   _field('beanFormRoaster').value   = glp.roaster;
    if (glp.roastDate) _field('beanFormRoastDate').value = toIsoDateInput(glp.roastDate);
    if (glp.notes)     _field('beanFormNotes').value     = glp.notes;
    status.textContent = t('scan_glp_imported');
    status.className = 'found';
    return;
  }
  // EAN/UPC → Open Food Facts, via the backend proxy: the CSP's connect-src
  // is locked to 'self' (deliberate hardening, see go/internal/auth's CSP), so a direct
  // browser fetch to world.openfoodfacts.org is always blocked. The proxy
  // (go/internal/library (barcode scan)) distinguishes "not found" (404) from any other
  // failure so this can show a specific message instead of one silent
  // catch-all error.
  status.textContent = t('scan_searching');
  try {
    const r = await libraryApi.scanBarcode(raw);
    if (r.status === 404) {
      status.textContent = t('scan_not_found');
      status.className = 'error';
      await new Promise(res => setTimeout(res, 1800));
      closeScanModal();
      library.openBeanForm();
      return;
    }
    if (!r.ok) throw new Error(`scan lookup failed: ${r.status}`);
    const { name, roaster, notes } = await r.json() as { name?: string; roaster?: string; notes?: string };
    status.textContent = t('scan_found', name || raw);
    status.className = 'found';
    await new Promise(res => setTimeout(res, 1000));
    closeScanModal();
    library.openBeanForm();
    if (name)    _field('beanFormName').value    = name;
    if (roaster) _field('beanFormRoaster').value = roaster;
    const humanNotes = humanReadableNotes(notes);
    if (humanNotes) _field('beanFormNotes').value = humanNotes;
  } catch (e) {
    console.error('Barcode scan lookup failed:', e);
    status.textContent = t('scan_error');
    status.className = 'error';
    await new Promise(res => setTimeout(res, 1800));
    closeScanModal();
    library.openBeanForm();
  }
}
