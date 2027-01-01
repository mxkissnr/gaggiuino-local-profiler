import { t, tHtml } from '../../i18n.js';
import * as libraryApi from '../../api/library.js';
import type { GrindCombo } from '../../api/library.js';
import { getBeanRating } from '../../api/analytics.js';
import type { BeanRating } from '../../api/analytics.js';
import { S } from '../../state/index.js';
import type { ShotMeta } from '../../state/index.js';
import { localeFor, countryName } from '../../constants.js';
import { esc, freshnessBadgeClass, freshnessSourceLabelKey, shouldShowFreshBadge, formatDate, parseRoastDate, isoDateInputToMs, localIsoDate, todayIsoDate, html, joinHtml, safeHttpUrl, formatDecimal, localDecimal } from '../../utils.js';
import type { Html } from '../../utils.js';
import { generateBeanQR } from '../../glp-qr.js';
import { confirmDialog } from '../../components/confirm-dialog.js';
import { showToast } from '../../components/toast.js';
import { miniWheelSvg, flavorChipsHtml } from '../../components/flavor-mini-wheel.js';
import { isBeanMix } from '../../shared/bean-mix.js';
import type { BeanMixPartInput } from '../../shared/bean-mix.js';
import { COFFEE_ICON_SVG, SNOWFLAKE_ICON_SVG, STAR_ICON_SVG, EDIT_ICON_SVG } from '../../icons.js';
import { bagDateText, classifyBeanBags, renderBagCard, _expandedPastSections } from './bags.js';
import { _beanList, _field, _el } from './bean-shared.js';
import { renderBeanProfiles } from './bean-profiles.js';
import { shelfStock, splitStockBar } from './shelf.js';
import type { BeanListRow, OriginBean } from './bean-shared.js';
import * as library from '../library.js';

// #2449: a stored date (ISO, or a legacy DMY roast date) in the UI language;
// text that is no date stays as it is.
function _sheetDate(value: string | null | undefined): string {
  if (!value) return '';
  const d = parseRoastDate(value);
  return d ? formatDate(d, localeFor(S.currentLang)) : value;
}

// Circular with library.ts (it re-exports this module): the namespace is read
// only at call time, never copied at module load.

// qrcode ships no type declarations; name the one call this view makes.
interface QrCodeModule {
  toCanvas(canvas: HTMLCanvasElement, text: string, options: {
    width: number; margin: number; errorCorrectionLevel: string;
    color: { dark: string; light: string };
  }): Promise<unknown>;
}

// The generated Bean.bags item lags the backend: frozenPortion fields are all
// optional in the schema but always present at runtime — name what is read.
// ageDays/freshness are the portion's own age and band, served by the library
// (#2388).
interface FrozenPortion {
  id: number;
  frozenAt: number;
  portionCount: number;
  portionWeight_g: number;
  remainingCount?: number;
  thawedAt?: number;
  ageDays?: number;
  freshness?: string;
}

// Shot rows are metadata-only (ShotMeta); the bean list reads the annotation's
// coffee/grind fields and the timestamp — named here, same convention as
// views/library/recipes.ts's RecipeShotRow.
type BeanShotRow = ShotMeta & {
  annotation: {
    grinder: string;
    grindSetting: string;
    beanId?: number | null;
    coffee?: string | null;
    beanMix?: readonly BeanMixPartInput[] | null;
  };
};
function _shots(): BeanShotRow[] { return S.shots as BeanShotRow[]; }

// Bean origin display — beans predating the blend feature (or ones without an
// origins[] array yet) fall back to the legacy singular `origin` field.
export function originDisplay(bean: OriginBean): string {
  const origins = Array.isArray(bean.origins) && bean.origins.length
    ? bean.origins
    : (bean.origin ? [{ code: bean.origin }] : []);
  return origins.map(o => {
    const label = countryName(o.code, S.currentLang);
    return o.percent != null ? `${label} ${o.percent}%` : label;
  }).join(' + ');
}

// Most recently used grind setting for a bean (#829). Deliberately reads
// S.shots' own annotations rather than bean.knownGrindSettings: that array
// is only written by the Guided Dial-In wizard's explicit "Save known grind"
// button (dialin-wizard.ts's dialinSaveKnownGrind, POST .../known-grind) —
// it stays empty for the common case of a bean that's only ever been
// annotated on normal shots, which would make "last used" silently blank
// for most beans. Same beanId-first, name-fallback matching convention as
// calcBestGrindCombosForBean/suggestGrindDoseForBean's preferMostRecent path
// (#456), and the same "most recent shot for this bean" concept as that
// function's lastForBean — just without its dose/priority-fallback logic,
// since this only ever wants the plain last annotated grind.
// #1837: a mixed shot is skipped — the grind it recorded is the mix's, not
// this bean's on its own, so it says nothing about picking this bean up again.
function lastUsedGrindForBean(bean: BeanListRow, shots: BeanShotRow[]): { grinder: string; grindSetting: string; timestamp: number } | null {
  const name = bean.name?.trim().toLowerCase();
  const match = (shots || [])
    .filter(s => {
      const a = s.annotation || {};
      if (isBeanMix(s.annotation)) return false;
      if (!a.grinder?.trim() || !a.grindSetting) return false;
      return bean.id != null && a.beanId != null
        ? a.beanId === bean.id
        : (a.coffee || '').trim().toLowerCase() === name;
    })
    .sort((a, b) => b.timestamp - a.timestamp)[0];
  return match
    ? { grinder: match.annotation.grinder.trim(), grindSetting: match.annotation.grindSetting, timestamp: match.timestamp }
    : null;
}

// The bag's real calendar age badge, shown in the detail sheet's head. The
// library serves the age, the band and the windows (#2388); the tooltip names
// the source when it is not the global set (#1977).
export function beanFreshBadge(b: BeanListRow): Html {
  const fresh = b.freshness;
  if (!fresh || !shouldShowFreshBadge(b.stock_g, b.remainingG ?? null)) return esc('');
  const sourceKey = freshnessSourceLabelKey(fresh);
  const sourceLabel = sourceKey ? t(sourceKey) : '';
  return html` <span class="${esc(freshnessBadgeClass(fresh.state))}" title="${esc(t('freshness_title', fresh.ageDays, fresh.windows.peakFrom, fresh.windows.peakUntil, sourceLabel))}">${esc(t('freshness_badge', fresh.ageDays))}</span>`;
}

// safeHttpUrl moved to utils.ts (#1626) so every link sink can share it; it
// stays re-exported here for library.ts's existing export list.
export { safeHttpUrl };

type BagRow = NonNullable<BeanListRow['bags']>[number];

const _portionsOf = (bg: BagRow): FrozenPortion[] =>
  (Array.isArray(bg.frozenPortions) ? bg.frozenPortions : []) as FrozenPortion[];

const _portionsLeft = (fp: FrozenPortion): number =>
  Number.isFinite(fp.remainingCount) ? fp.remainingCount as number : fp.portionCount;

const _bagLabel = (bg: BagRow): string => bg.roastDate ? bagDateText(bg.roastDate) : t('lib_bag_no_roast_date');

// #2607: which bag a frozen portion belongs to; nothing to choose with one bag.
function _bagSelect(id: string, bags: readonly BagRow[], selected: number | undefined): Html {
  if (bags.length < 2) return html``;
  return html`<select class="lib-new-bag-input" aria-label="${tHtml('bag_frozen_bag')}" title="${tHtml('bag_frozen_bag')}" id="${esc(id)}">${joinHtml(bags.map(bg =>
    html`<option value="${esc(bg.id)}"${bg.id === selected ? html` selected` : html``}>${esc(bg.remainingG == null ? _bagLabel(bg) : `${_bagLabel(bg)} · ${localDecimal(bg.remainingG)} g`)}</option>`))}</select>`;
}

export function renderBeanCard(b: BeanListRow, beans: BeanListRow[]): Html {
  const bags = Array.isArray(b.bags) ? b.bags : [];
  // consumedG/remainingG (bean-level totals) and every bag's own
  // consumedG/remainingG/current are computed server-side (see
  // decorateBeanStatus, go/internal/library/handlers.go's getLibrary) and
  // attached to every bean/bag on load — no client-side dose replay.
  const totalConsumed = Math.round(b.consumedG ?? 0);
  const remaining = b.remainingG ?? null;
  const { current, upcoming, past } = classifyBeanBags(b);
  const activeBag = current?.bg || null;
  const sourceHref = safeHttpUrl(b.sourceUrl);

  // Stock %/bar is scoped to the CURRENT bag only (how far through the
  // bag actually being drawn from) — the headline g-numbers above stay
  // bean-wide totals (sum across all bags). With frozen stock (#2698) the bar
  // covers loose and frozen together; the sheet header names both in grams.
  let invHtml: Html = html``;
  if (remaining != null || totalConsumed > 0) {
    const isLow = remaining != null && remaining < 100;
    const rem = Math.max(0, remaining ?? 0);
    // #1373/#1408: a bean imported from a shop page links its "reorder" badge
    // back there. safeHttpUrl restricts to http(s) so a stored javascript:/
    // data: value can never become a clickable link.
    const reorderUrl: string | null = isLow ? sourceHref : null;
    const stock = shelfStock(b);
    const split = stock.frozenPct != null;
    const stockPct = split ? Math.round((stock.pct ?? 0) + (stock.frozenPct ?? 0)) : current && current.stockG != null && current.stockG > 0
      ? Math.max(0, Math.min(100, Math.round(((current.remaining ?? 0) / current.stockG) * 100)))
      : 0;
    invHtml = html`<div class="lib-inv-block">
      ${remaining != null ? html`<div class="lib-inv-bar-row">
        ${split ? splitStockBar(stock) : html`<div class="lib-stock-bar-md" title="${esc(stockPct)}%"><div class="lib-stock-bar-fill-md${esc(isLow ? ' low' : '')}" style="width:${esc(stockPct)}%"></div></div>`}
        <span class="lib-inv-pct${esc(isLow ? ' low' : '')}">${esc(stockPct)}%</span>
      </div>` : esc('')}
      <div class="lib-inv-nums">
        ${remaining != null ? html`<span class="lib-inv-remaining${esc(isLow ? ' low' : '')}">${tHtml('lib_inv_remaining', esc(localDecimal(rem)))}</span><span class="lib-inv-sep">·</span>` : esc('')}
        <span class="lib-inv-consumed">${tHtml('lib_inv_consumed', esc(localDecimal(totalConsumed)))}</span>
        ${bags.length > 1 ? html`<span class="lib-inv-sep">·</span><span class="lib-inv-total">${tHtml('lib_inv_bags', bags.length)}</span>` : esc('')}
        ${isLow ? (reorderUrl
          ? html`<a class="btn btn--danger" href="${esc(reorderUrl)}" target="_blank" rel="noopener noreferrer">${tHtml('lib_inv_reorder')}</a>`
          : html`<span class="badge badge--err">${tHtml('lib_inv_reorder')}</span>`) : esc('')}
      </div>
    </div>`;
  }

  const bagHistoryHtml: Html = bags.length >= 1 ? (() => {
    const parts: Html[] = [];
    if (current) parts.push(renderBagCard(b, current, 'current', beans, false));
    // data-bag-drag-list marks the container bags.ts's drag-reorder
    // handler watches for drop targets — only "upcoming" bags participate.
    const upcomingHtml = joinHtml(upcoming.map(entry => renderBagCard(b, entry, 'upcoming', beans, true)));
    if (upcomingHtml) parts.push(html`<div class="lib-bag-drag-list" data-bag-drag-list data-bean-id="${esc(b.id)}">${upcomingHtml}</div>`);
    // Past bags: only rendered once the section has ever been opened for
    // this bean (_expandedPastSections, same Set-backed pattern as
    // _expandedBagCards in library/bags.ts) — a bean with a long bag history still
    // avoids the DOM-build cost until someone actually opens it, but the
    // open/closed state now survives the full renderBeanList() rebuild
    // that clicking ANY bag card triggers (toggleBagCard -> renderBeanList
    // regenerates this whole card's HTML from scratch every time — with
    // the old DOM-only classList/dataset.built approach, clicking a bag
    // card that happened to live INSIDE an opened past section wiped the
    // section back to collapsed, since nothing re-rendered it as open;
    // 2026-09-09 mobile bug report). Material "expansion panel": a
    // chip-style trigger row (chevron rotates via CSS transform) driving
    // a grid-template-rows 0fr/1fr wrapper for a real animated open/close.
    const pastExpanded = _expandedPastSections.has(b.id);
    const pastBagsHtml = pastExpanded ? joinHtml(past.map(entry => renderBagCard(b, entry, 'past', beans, true))) : esc('');
    const pastSection: Html = past.length
      ? html`<button type="button" class="lib-bag-history-toggle${esc(pastExpanded ? ' expanded' : '')}" aria-expanded="${esc(pastExpanded ? 'true' : 'false')}" data-action="toggle-past-bags" data-id="${esc(b.id)}">
           <span class="lib-bag-chevron">▸</span>
           <span>${tHtml('lib_bag_state_past')}</span>
           <span class="badge lib-bag-past-count">${esc(past.length)}</span>
         </button>
         <div class="lib-bag-history-past-wrap${esc(pastExpanded ? ' expanded' : '')}">
           <div class="lib-bag-history-past">${pastBagsHtml}</div>
         </div>`
      : esc('');
    return html`<div class="lib-bag-history">${joinHtml(parts)}</div>${pastSection}`;
  })() : html`<div class="lib-bag-empty-note">${tHtml('lib_bag_empty')}</div>`;

  const locale = localeFor(S.currentLang);
  // #2607: another bag's portions stay reachable while something is left of them.
  const frozenPortions = [
    ...(activeBag ? [activeBag] : []),
    ...bags.filter(bg => bg !== activeBag),
  ].flatMap(bg => _portionsOf(bg).filter(fp => bg === activeBag || _portionsLeft(fp) > 0).map(fp => ({ fp, bg })));
  // #472: date badges include the year (a portion can stay frozen well
  // past 12 months) and, while still frozen, show remaining/total so a
  // single "auftauen" click reads as "pull one portion out", not "close
  // out the whole batch" — matches decrementing thaw-portion server-side.
  const frozenHtml: Html = frozenPortions.length ? html`<div class="lib-frozen-row">${joinHtml(frozenPortions.map(({ fp, bg }) => {
    const frozenStr = formatDate(fp.frozenAt, locale);
    const remaining = _portionsLeft(fp);
    const bagNote: Html = bags.length > 1 ? html` · ${tHtml('bag_frozen_from_bag', esc(_bagLabel(bg)))}` : html``;
    const editForm: Html = html`
      <div id="editFrozenForm${esc(fp.id)}" class="lib-new-bag-form" style="display:none">
        <div class="lib-new-bag-fields">
          <input type="number" class="lib-new-bag-input" aria-label="${tHtml('bag_freeze_count')}" id="editFrozenRemaining${esc(fp.id)}" placeholder="${tHtml('bag_freeze_count')}" min="0" max="${esc(fp.portionCount)}" step="1" value="${esc(remaining)}">
          <input type="number" class="lib-new-bag-input" aria-label="${tHtml('bag_freeze_weight')}" id="editFrozenWeight${esc(fp.id)}" placeholder="${tHtml('bag_freeze_weight')}" min="0.1" max="1000" step="0.1" value="${esc(fp.portionWeight_g)}">
          <input type="date" class="lib-new-bag-input" aria-label="${tHtml('bag_freeze_date')}" id="editFrozenDate${esc(fp.id)}" value="${esc(localIsoDate(fp.frozenAt))}" max="${esc(todayIsoDate())}">
          ${_bagSelect(`editFrozenBag${fp.id}`, bags, bg.id)}
        </div>
        <div class="lib-form-actions">
          <button type="button" class="btn btn--quiet" data-action="close-edit-frozen-form" data-portion-id="${esc(fp.id)}">${tHtml('lib_cancel')}</button>
          <button type="button" class="btn btn--tonal" data-action="save-edit-frozen-form" data-id="${esc(b.id)}" data-portion-id="${esc(fp.id)}">${tHtml('bag_freeze_save')}</button>
        </div>
      </div>`;
    // #477: each portion's own effective age (frozen time counts at a
    // twentieth of the normal rate), served by the library (#2388) — separate
    // from the bag's badge above, which is never discounted by this.
    const fpAge = fp.ageDays ?? null;
    const fpTitle = fpAge != null
      ? `${t('bag_frozen_portion_title', fp.portionCount, localDecimal(fp.portionWeight_g ?? 0))} — ${t('bag_frozen_portion_age', fpAge)}`
      : t('bag_frozen_portion_title', fp.portionCount, localDecimal(fp.portionWeight_g ?? 0));
    // #856: the portion's own effective age is now also a visible badge
    // (reusing the bag-level fresh-badge color tiers), not just a tooltip —
    // without it, a frozen portion looked like it kept ageing at the bag's rate.
    // #1977/#2388: the served band comes from the same resolved window as the
    // bag badge, so a light bean's portion and bag can't land in different bands.
    const fpBand = fpAge != null ? fp.freshness ?? null : null;
    const fpAgeBadge: Html = fpBand
      ? html` <span class="${esc(freshnessBadgeClass(fpBand))}" title="${esc(t('bag_frozen_portion_age', fpAge))}">${esc(t('freshness_badge', fpAge))}</span>`
      : esc('');
    if (fp.thawedAt) {
      const thawedStr = formatDate(fp.thawedAt, locale);
      return html`<span class="badge lib-frozen" title="${esc(fpTitle)}">${tHtml('bag_frozen_thawed_badge', esc(thawedStr))}${bagNote}${fpAgeBadge}</span>
        <button type="button" class="btn btn--quiet btn--icon" data-action="open-edit-frozen-form" data-portion-id="${esc(fp.id)}" title="${tHtml('bag_frozen_edit_btn')}">${EDIT_ICON_SVG}</button>${editForm}`;
    }
    return html`<span class="badge badge--info lib-frozen" title="${esc(fpTitle)}">${SNOWFLAKE_ICON_SVG} ${esc(remaining)}/${esc(fp.portionCount)} ${tHtml('bag_frozen_badge', esc(frozenStr))}${bagNote}${fpAgeBadge}</span>
      <button type="button" class="btn btn--tonal" data-action="thaw-portion" data-bean-id="${esc(b.id)}" data-portion-id="${esc(fp.id)}" title="${tHtml('bag_thaw_btn')}">${tHtml('bag_thaw_btn')}</button>
      <button type="button" class="btn btn--quiet btn--icon" data-action="open-edit-frozen-form" data-portion-id="${esc(fp.id)}" title="${tHtml('bag_frozen_edit_btn')}">${EDIT_ICON_SVG}</button>${editForm}`;
  }))}</div>` : esc('');

  // #2389: the server rates the bean with the bean comparison's rule;
  // fillBeanRating fills this slot.
  const ratingHtml: Html = html`<div data-bean-rating="${esc(b.id)}"></div>`;

  // Only the single best combo is shown — with several grinders/grind
  // settings tested per bean this can get noisy fast, and "the one thing
  // to try next" is more useful at a glance than a ranked list.
  // #2329: the server picks the best combo; fillBestCombo fills this slot.
  const bestComboHtml: Html = html`<div data-best-combo-bean="${esc(b.id)}"></div>`;

  // Last-used grind setting (#829) — separate from bestComboHtml above:
  // that's the highest-*scoring* combo across history, this is simply
  // whatever was dialed in most recently, which is what "what did I have
  // this on last time" actually means when picking up a bean again.
  const lastGrind = lastUsedGrindForBean(b, _shots());
  const lastGrindHtml: Html = lastGrind ? (() => {
    const usedAtMs = lastGrind.timestamp * 1000;
    const ageDays = Math.floor((Date.now() - usedAtMs) / 86400000);
    const dateStr = formatDate(usedAtMs, locale);
    return html`<div class="lib-last-grind-row" title="${esc(t('bean_last_grind_tooltip', dateStr))}">
    <span class="lib-last-grind-label">${tHtml('bean_last_grind_label')}</span>
    <span class="lib-last-grind-value">${esc(t('bean_best_combo_value', lastGrind.grinder, lastGrind.grindSetting))}</span>
    <span class="lib-last-grind-ago">${tHtml('bean_last_grind_ago', ageDays)}</span>
  </div>`;
  })() : esc('');

  const extraParts = [
    b.altitude_m ? t('bean_altitude_display', b.altitude_m) : '',
    b.producer, b.importer ? t('bean_importer_display', b.importer) : '',
    b.harvest ? t('bean_harvest_display', b.harvest) : '',
    b.certification, b.price_eur ? `${formatDecimal(b.price_eur, 2)} €` : '',
    activeBag?.batchNumber ? t('bag_batch_number_display', activeBag.batchNumber) : '',
  ].filter(Boolean);
  const extraHtml: Html = extraParts.length
    ? html`<div class="lib-item-sub lib-item-extra">${joinHtml(extraParts.map((p, i) => i ? html` · ${esc(p)}` : esc(p)))}</div>` : esc('');

  const brewParts = [
    b.brewTempC ? t('bean_brew_temp_display', localDecimal(b.brewTempC)) : '',
    b.brewRatio,
    b.brewTimeS ? t('bean_brew_time_display', b.brewTimeS) : '',
  ].filter(Boolean);
  const brewHtml: Html = brewParts.length || b.brewNotes
    ? html`<div class="lib-item-sub lib-item-brew">${COFFEE_ICON_SVG} ${joinHtml([...brewParts, b.brewNotes].filter(Boolean).map((p, i) => i ? html` · ${esc(p)}` : esc(p)))}</div>`
    : esc('');

  const disabled = b.enabled === false;

  // #1350: the flavours render as an "Aromas" block — the inline mini wheel
  // plus chips that highlight their segment.
  const flavorBlockHtml: Html = (() => {
    const flavors = b.flavors;
    if (!Array.isArray(flavors) || flavors.length === 0) return esc('');
    return html`<div class="lib-sheet-aromas">
      <div class="section-title">${tHtml('lib_sheet_aromas')}</div>
      <div class="lib-sheet-aromas-body">
        <button type="button" class="lib-aroma-wheel" data-action="open-flavor-wheel" data-id="${esc(b.id)}" aria-label="${tHtml('flavor_wheel_btn')}">${miniWheelSvg(flavors, 168)}</button>
        <div class="lib-aroma-chips">${flavorChipsHtml(flavors)}</div>
      </div>
    </div>`;
  })();

  return html`<div class="lib-item${esc(disabled ? ' lib-item-disabled' : '')} lib-item-in-sheet">
    <div class="lib-item-info">
      <div class="lib-item-sub">${joinHtml([
        b.region, b.species, b.variety, b.process, b.roaster, _sheetDate(b.roastDate), b.notes,
      ].filter(Boolean).map((p, i) => i ? html` · ${esc(p)}` : esc(p)))}</div>
      ${extraHtml}
      ${brewHtml}
      ${ratingHtml}
      ${bestComboHtml}
      ${lastGrindHtml}
      ${renderBeanProfiles(b)}
      ${flavorBlockHtml}
      ${invHtml}
      ${frozenHtml}
      ${bagHistoryHtml}
      ${b.source ? html`<div class="lib-item-source">${tHtml('lib_imported_from',
        sourceHref ? html`<a href="${esc(sourceHref)}" target="_blank" rel="noopener">${esc(b.source)}</a>` : esc(b.source),
        esc(_sheetDate(b.importedAt)))}</div>` : esc('')}
    </div>
    <div id="newBagForm${esc(b.id)}" class="lib-new-bag-form" style="display:none">
      <div class="lib-new-bag-fields">
        <input type="date" class="lib-new-bag-input" aria-label="${tHtml('lib_bag_roast_date')}" id="newBagRoastDate${esc(b.id)}" title="${tHtml('lib_bag_roast_date')}" max="${esc(todayIsoDate())}">
        <input type="number" class="lib-new-bag-input" aria-label="${tHtml('lib_bag_stock')}" id="newBagStock${esc(b.id)}" placeholder="${tHtml('lib_bag_stock')}" min="0" max="20000" step="1">
        <input type="text" class="lib-new-bag-input" aria-label="${tHtml('lib_bag_batch_number')}" id="newBagBatchNumber${esc(b.id)}" placeholder="${tHtml('lib_bag_batch_number')}" maxlength="50">
      </div>
      <div class="lib-form-actions">
        <button type="button" class="btn btn--quiet" data-action="close-new-bag" data-id="${esc(b.id)}">${tHtml('lib_cancel')}</button>
        <button type="button" class="btn btn--tonal" data-action="save-new-bag" data-id="${esc(b.id)}">${tHtml('lib_new_bag_save')}</button>
      </div>
    </div>
    <div id="freezeForm${esc(b.id)}" class="lib-new-bag-form" style="display:none">
      <div class="lib-new-bag-fields">
        <input type="number" class="lib-new-bag-input" aria-label="${tHtml('bag_freeze_count')}" id="freezePortionCount${esc(b.id)}" placeholder="${tHtml('bag_freeze_count')}" min="1" max="100" step="1">
        <input type="number" class="lib-new-bag-input" aria-label="${tHtml('bag_freeze_weight')}" id="freezePortionWeight${esc(b.id)}" placeholder="${tHtml('bag_freeze_weight')}" min="0.1" max="1000" step="0.1">
        <input type="date" class="lib-new-bag-input" aria-label="${tHtml('bag_freeze_date')}" id="freezeDate${esc(b.id)}" title="${tHtml('bag_freeze_date')}" value="${esc(todayIsoDate())}" max="${esc(todayIsoDate())}">
        ${_bagSelect(`freezeBag${b.id}`, bags, activeBag?.id)}
      </div>
      <div class="lib-form-actions">
        <button type="button" class="btn btn--quiet" data-action="close-freeze-form" data-id="${esc(b.id)}">${tHtml('lib_cancel')}</button>
        <button type="button" class="btn btn--tonal" data-action="save-freeze-form" data-id="${esc(b.id)}">${tHtml('bag_freeze_save')}</button>
      </div>
    </div>
    <div class="bean-qr-wrap" id="beanQR${esc(b.id)}" style="display:none">
      <canvas id="beanQRCanvas${esc(b.id)}"></canvas>
      <span class="bean-qr-label">${tHtml('bean_qr_label')}</span>
    </div>
  </div>`;
}

export function bestComboRowHtml(combo: GrindCombo): Html {
  return html`<div class="lib-best-combo-row" title="${esc(t('bean_best_combo_tooltip', combo.shotCount))}">
    <span class="lib-best-combo-label">${tHtml('bean_best_combo_label')}</span>
    <span class="lib-best-combo-value">${esc(t('bean_best_combo_value', combo.grinder, combo.grindSetting))}</span>
    <span class="lib-best-combo-score">${tHtml('bean_best_combo_score', combo.avgScore)}</span>
  </div>`;
}

// #2329: fills the bean card's best-combo slot with the server's best combo;
// no combo or a failed request leaves the slot empty.
export async function fillBestCombo(root: ParentNode, bean: { id: number; name?: string | null }): Promise<void> {
  // No slot means this card is not on the page: skip the request entirely.
  const slot = root.querySelector<HTMLElement>(`[data-best-combo-bean="${bean.id}"]`);
  if (!slot) return;
  let combo: GrindCombo | undefined;
  try {
    combo = (await libraryApi.getGrindSuggestion({ beanId: bean.id, bean: bean.name ?? '' }))?.combos[0];
  } catch {
    return;
  }
  if (!combo) return;
  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  slot.innerHTML = bestComboRowHtml(combo);
}

// #2389: the bean card's rating row from the served rating: five stars, the
// mean with one decimal and the rated-shot count as tooltip.
export function ratingRowHtml(rating: number, ratedShots: number): Html {
  return html`<div class="lib-rating-row" title="${esc(t('bean_rating_tooltip', ratedShots))}">
    ${joinHtml(Array.from({ length: 5 }, (_, i) => html`<span class="lib-star${esc(i < Math.round(rating) ? ' on' : '')}">${STAR_ICON_SVG}</span>`))}
    <span class="lib-rating-num">${esc(formatDecimal(rating, 1))}</span>
  </div>`;
}

// #2389: fills the bean card's rating slot with the server's rating on the
// active machine; an unrated bean or a failed request leaves the slot empty.
export async function fillBeanRating(root: ParentNode, bean: { id: number }): Promise<void> {
  // No slot means this card is not on the page: skip the request entirely.
  const slot = root.querySelector<HTMLElement>(`[data-bean-rating="${bean.id}"]`);
  if (!slot) return;
  const id = S.activeMachineId;
  const machine = id === null || id === 'all' ? null : id;
  let served: BeanRating;
  try {
    served = await getBeanRating({ bean: bean.id, machine });
  } catch {
    return;
  }
  if (served.rating == null) return;
  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  slot.innerHTML = ratingRowHtml(served.rating, served.ratedShots);
}

// `roastDate` is only passed right after creating a bean (#1933), so the bag
// form inherits the date the user just typed. Adding a later bag passes no
// date, so it never inherits an old one.
export function openNewBagForm(id: number, roastDate = ''): void {
  const form = document.getElementById(`newBagForm${id}`);
  if (!form) return;
  form.style.display = '';
  if (!roastDate) return;
  const dateInput = document.getElementById(`newBagRoastDate${id}`) as HTMLInputElement | null;
  if (dateInput) dateInput.value = roastDate;
  const stockInput = document.getElementById(`newBagStock${id}`) as HTMLInputElement | null;
  stockInput?.focus();
}

export function closeNewBagForm(id: number): void {
  const form = document.getElementById(`newBagForm${id}`);
  if (form) form.style.display = 'none';
}

export async function deleteBag(beanId: number, bagId: number): Promise<void> {
  const bean = _beanList().find(b => b.id === beanId);
  const bags = Array.isArray(bean?.bags) ? bean?.bags : [];
  if (!bean || bags.length <= 1) return;
  const { current } = classifyBeanBags(bean);
  if (current?.bg.id === bagId) return;
  if (!await confirmDialog(t('lib_bag_delete_confirm'), { confirmLabel: t('lib_btn_delete'), destructive: true })) return;
  const saved = await libraryApi.deleteBeanBag(beanId, bagId);
  if (!saved) { showToast(t('gm_toast_save_error')); return; }
  const idx = _beanList().findIndex(b => b.id === beanId);
  if (idx !== -1) _beanList()[idx] = saved;
  library.renderBeanList();
}

export async function saveNewBag(id: number): Promise<void> {
  const roastDate   = _field(`newBagRoastDate${id}`)?.value.trim() || '';
  const stock_g     = parseFloat(_field(`newBagStock${id}`)?.value) || null;
  const batchNumber = _field(`newBagBatchNumber${id}`)?.value.trim() || '';
  const saved = await libraryApi.addBeanBag(id, { roastDate, stock_g, batchNumber });
  if (!saved) { showToast(t('gm_toast_save_error')); return; }
  closeNewBagForm(id);
  const idx = _beanList().findIndex(b => b.id === id);
  if (idx !== -1) _beanList()[idx] = saved;
  library.renderBeanList();
}

// The form's chosen bag as a request field; empty without a bag selection.
function _chosenBag(selectId: string): { bagId?: number } {
  const bagId = Number(_field(selectId)?.value);
  return bagId ? { bagId } : {};
}

export function openFreezeForm(id: number): void {
  _el(`freezeForm${id}`).style.display = '';
}

export function closeFreezeForm(id: number): void {
  const form = document.getElementById(`freezeForm${id}`);
  if (form) form.style.display = 'none';
}

// Freezes a portion of the chosen bag (default the current one): grams move into a dated frozen pool
// (see bag.frozenPortions in the schema) but stay counted in stock_g — the
// freeze doesn't consume anything, it just slows that portion's own ageing to
// a twentieth of the normal rate (computed in Go, #477/#1953
// — the bag's own badge is never affected by this) until it's thawed.
// frozenAt (#472) comes from the form's date picker (defaults to today, but
// editable for logging a portion frozen in the past) rather than always
// being "now".
export async function saveFreezePortions(id: number): Promise<void> {
  const portionCount    = parseInt(_field(`freezePortionCount${id}`)?.value, 10);
  const portionWeight_g = parseFloat(_field(`freezePortionWeight${id}`)?.value);
  const frozenAt = isoDateInputToMs(_field(`freezeDate${id}`)?.value) ?? Date.now();
  if (!(portionCount > 0) || !(portionWeight_g > 0)) return;
  const saved = await libraryApi.freezeBeanPortions(id, { portionCount, portionWeight_g, frozenAt, ..._chosenBag(`freezeBag${id}`) });
  if (!saved) { showToast(t('gm_toast_save_error')); return; }
  closeFreezeForm(id);
  const idx = _beanList().findIndex(b => b.id === id);
  if (idx !== -1) _beanList()[idx] = saved;
  library.renderBeanList();
}

// Thaws one portion (#472) from a frozen-portion batch's remaining count —
// e.g. pulling a single 18.5g vacuum-sealed portion out before a shot,
// leaving the rest still frozen. The batch only stamps thawedAt (and its
// badge switches to the closed-out "thawed" style) once remainingCount
// reaches 0 server-side.
export async function thawPortion(beanId: number, portionId: number): Promise<void> {
  const saved = await libraryApi.thawBeanPortion(beanId, { portionId, count: 1 });
  if (!saved) { showToast(t('gm_toast_save_error')); return; }
  const idx = _beanList().findIndex(b => b.id === beanId);
  if (idx !== -1) _beanList()[idx] = saved;
  library.renderBeanList();
}

export function openEditFrozenForm(portionId: number): void {
  const el = document.getElementById(`editFrozenForm${portionId}`);
  if (el) el.style.display = '';
}

export function closeEditFrozenForm(portionId: number): void {
  const el = document.getElementById(`editFrozenForm${portionId}`);
  if (el) el.style.display = 'none';
}

// Corrects a frozen-portion entry after the fact (#472) — wrong count,
// weight, or freeze date entered when it was first frozen. Raising
// remainingCount back above 0 on an already-thawed batch re-opens it
// (server clears thawedAt); this is the only place that can happen from.
// Deliberately client-driven: this manual library edit is separate from shot
// annotation saves, which book milk and frozen-portion stock server-side
// (#1411) — hence adjustFrozenPortion is kept for this caller.
export async function saveEditFrozenForm(beanId: number, portionId: number): Promise<void> {
  const remainingCount  = parseInt(_field(`editFrozenRemaining${portionId}`)?.value, 10);
  const portionWeight_g = parseFloat(_field(`editFrozenWeight${portionId}`)?.value);
  const frozenAt = isoDateInputToMs(_field(`editFrozenDate${portionId}`)?.value);
  const body: Record<string, number> = {};
  if (Number.isFinite(remainingCount)) body.remainingCount = remainingCount;
  if (portionWeight_g > 0) body.portionWeight_g = portionWeight_g;
  if (frozenAt != null) body.frozenAt = frozenAt;
  const saved = await libraryApi.adjustFrozenPortion(beanId, { portionId, ...body, ..._chosenBag(`editFrozenBag${portionId}`) });
  if (!saved) { showToast(t('gm_toast_save_error')); return; }
  closeEditFrozenForm(portionId);
  const idx = _beanList().findIndex(b => b.id === beanId);
  if (idx !== -1) _beanList()[idx] = saved;
  library.renderBeanList();
}

export function toggleBeanQR(id: number): void {
  const wrap = _el(`beanQR${id}`);
  if (!wrap) return;
  if (wrap.style.display !== 'none') { wrap.style.display = 'none'; return; }
  const bean = _beanList().find(b => b.id === id);
  if (!bean) return;
  wrap.style.display = 'flex';
  const canvas = _el(`beanQRCanvas${id}`) as HTMLCanvasElement;
  const label = wrap.querySelector('.bean-qr-label');
  // qrcode is a dynamic import now (#797) — the label doubles as a loading
  // indicator while its chunk downloads, restored once the canvas is drawn
  // (or the attempt fails).
  if (label) label.textContent = t('bean_qr_loading');
  // toCanvas() with no callback returns a Promise — without this .catch(),
  // a rejection (e.g. QR data-capacity exceeded by a long notes field) was
  // an unhandled rejection: the canvas stayed silently blank, no error ever
  // reached the user.
  // @ts-expect-error -- qrcode ships no type declarations
  const qrModule = import('qrcode') as Promise<{ default: QrCodeModule }>;
  qrModule.then(({ default: QRCode }) =>
    // #814: this was drawn INVERTED — dark: '#e4e4e7' on light: '#18181b' means
    // light modules on a dark ground, to match the dark theme. The QR spec
    // assumes dark-on-light, and while many scanners cope with inversion,
    // plenty of older and simpler ones do not: a code that fails to scan on
    // someone's phone is a functional defect, not a theming preference.
    // Fixed polarity in both themes, deliberately NOT theme-aware.
    QRCode.toCanvas(canvas, generateBeanQR(bean), { width: 140, margin: 2, errorCorrectionLevel: 'L', color: { dark: '#000000', light: '#ffffff' } })
  ).then(() => {
    if (label) label.textContent = t('bean_qr_label');
  }).catch(() => {
    wrap.style.display = 'none';
    if (label) label.textContent = t('bean_qr_label');
    showToast(t('bean_qr_error'));
  });
}

