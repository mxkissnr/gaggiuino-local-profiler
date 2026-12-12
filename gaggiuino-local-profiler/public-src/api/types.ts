import type { components, paths } from './schema.gen.js';
import type { ShotDatapoints } from '../utils.js';

// Domain types for the GLP REST API (#1110, package A3a).
//
// schema.gen.ts is generated from go/internal/system/openapi.yaml, which is
// contract-grade for the shot payloads (#1103): the Annotation and Shot
// schemas document every field the Go handlers serve, and HydratedShot
// covers the list/detail projections. ShotAnnotation/Shot/HydratedShot below
// therefore alias the generated schemas; the only hand-written override is
// `datapoints`, whose per-series array shapes the spec models as an open
// object on purpose (go/internal/shots/model.go's Shot is a map[string]any).

// Re-exported so call sites importing the API domain types have one surface;
// the datapoints shape itself lives in utils.ts (kept there because
// shot-curves.ts maps lazy-fetched curves through it without an import cycle).
export type { ShotDatapoints };

/** A shot's user-supplied annotation (`shot.annotation`), per openapi.yaml's Annotation. */
export type ShotAnnotation = components['schemas']['Annotation'];

/** POST /api/shots/{id}/annotate response (#1411). */
export type AnnotateResult = components['schemas']['AnnotateResult'];

/**
 * The rectangle a photo was cropped to, as fractions of the uncropped
 * original's width/height (#1845). Present exactly when the original is stored.
 */
export type ImageCrop = components['schemas']['ImageCrop'];

/**
 * POST /api/shots/{id}/annotate body. The generated Annotation schema types
 * `dose` as number|null and `roastDate` as a non-null string, but the manual
 * panel and both dial-in wizards pass the raw form value (string or number) and
 * the panel's possibly-null roast date straight through; name what the endpoint
 * actually receives so the callers need no cast (see #1103).
 */
export type ShotAnnotationInput = Omit<ShotAnnotation, 'dose' | 'roastDate'> & {
  dose?: string | number | null;
  roastDate?: string | null;
};

/**
 * A hydrated shot record as the backend serves it (go/internal/shots/model.go
 * hydrateFields): the fixed shots-table columns, the decoded machine payload,
 * and the joined annotation.
 */
export type Shot = Omit<components['schemas']['Shot'], 'datapoints'> & {
  /**
   * Hand-written override: the spec models the machine curve series as an open
   * object, but the views read typed per-series arrays (utils.ts ShotDatapoints).
   */
  datapoints?: ShotDatapoints;
};

/**
 * A shot row as GET /api/shots (metadata only, no `datapoints`) and
 * GET /api/shots/{id} (full, plus `previousShot`) serve it, per openapi.yaml's
 * HydratedShot.
 */
export type HydratedShot = Omit<components['schemas']['HydratedShot'], 'datapoints' | 'previousShot'> & {
  /** Hand-written override: see Shot.datapoints above. */
  datapoints?: ShotDatapoints;
  /** Hand-written override so previousShot keeps the typed Shot, not the generated open-datapoints shape. */
  previousShot?: HydratedShot | null;
};

/** A shot's derived figures (#2312), served by GET /api/shots/{id} and its previousShot. */
export type ShotMetrics = components['schemas']['ShotMetrics'];

/**
 * The shot-row fields the topbar's coffee-history panel reads from
 * `S.allShots` (#1351): the metadata projection plus the joined annotation.
 * `image` is the stored-photo signal and `score` the hydrated score, so both
 * stay optional here — a metadata row may carry neither.
 */
export interface HistoryShot {
  id: number;
  timestamp: number;
  score?: number | null;
  image?: string | null;
  annotation?: ShotAnnotation | null;
}

/**
 * GET/POST /api/shots/defaults (#654) — the per-install values pre-filled
 * into a brand-new shot's annotation panel. Mirrors
 * go/internal/shots/defaults.go's stored blob exactly (all seven keys are
 * always present; nil values stay null, the string stays "").
 */
export type ShotDefaults = components['schemas']['ShotDefaults'];

// ── Orders (go/internal/orders) ──────────────────────────────────────────

export type Order = components['schemas']['Order'];
export type MenuItem = components['schemas']['MenuItem'];
export type OrdersSettings = components['schemas']['OrdersSettings'];
/** Map of haUserId → notify service name ("notify.mobile_app_phone"). */
export type NotifyMapping = components['schemas']['NotifyMapping'];
/** GET/PUT /api/notify/settings (#2359): the Notifications card's values, served while orders are off too. */
export type NotifySettings = components['schemas']['NotifySettings'];
/** PUT /api/notify/settings body: only the keys being changed. */
export type NotifySettingsUpdate = components['schemas']['NotifySettingsUpdate'];

/**
 * POST /api/orders/settings body — a partial update: the backend only writes
 * the keys present in the body, so omitting `enabled` keeps the stored value
 * (and skips the shop-open/closed broadcast). Each saver therefore sends just
 * the fields it owns instead of round-tripping the whole settings blob.
 */
export type OrdersSettingsUpdate = OrdersSettings;

/** One entry of GET /api/orders/queue-eta's `positions` map. */
export type QueuePosition = components['schemas']['QueuePosition'];

/**
 * GET /api/orders/queue-eta — mirrors go/internal/orders/service.go's
 * QueueEta: rolling prep-time estimate plus a queue position for every
 * pending order.
 */
export type QueueEta = components['schemas']['QueueEta'];

/**
 * One row of GET /api/orders/milk-stock: a library milk entity plus the two
 * order-derived fields go/internal/orders' handler adds.
 */
export type MilkStock = components['schemas']['MilkStock'];

/** One row of GET /api/orders/stats's `customers`. */
export type OrderCustomerStat = components['schemas']['OrderCustomerStat'];

/** GET /api/orders/stats — completed-order rollups (go/internal/orders' stats handler). */
export type OrderStats = components['schemas']['OrderStats'];

/** One HA notify service (go/internal/ha's NotifyService). */
export type NotifyService = components['schemas']['NotifyService'];

/** GET /api/orders/notify-mapping — per-HA-user mapping plus the known customer names. */
export type NotifyMappingView = components['schemas']['NotifyMappingView'];

// ── Library (go/internal/library) ────────────────────────────────────────

export type Bean = components['schemas']['Bean'];
export type Grinder = components['schemas']['Grinder'];
export type Basket = components['schemas']['Basket'];
export type PuckScreen = components['schemas']['PuckScreen'];
export type Recipe = components['schemas']['Recipe'];
export type Milk = components['schemas']['Milk'];

// Request bodies for the bag-queue endpoints (#1122) — generated from
// go/internal/system/openapi.yaml so api/library.ts never hand-maintains
// these shapes (maintainer review point 6).
export type NewBagInput = components['schemas']['NewBagInput'];
export type BagUpdateInput = components['schemas']['BagUpdateInput'];
export type ReorderBagsInput = components['schemas']['ReorderBagsInput'];
export type FreezePortionsInput = components['schemas']['FreezePortionsInput'];
export type ThawPortionInput = components['schemas']['ThawPortionInput'];
export type AdjustFrozenPortionInput = components['schemas']['AdjustFrozenPortionInput'];

/** GET /api/library — the whole snapshot the Library tab renders from. */
export type CoffeeLibrary = components['schemas']['Library'];

// ── Machines (go/internal/machines) ──────────────────────────────────────

export type Machine = components['schemas']['Machine'];

/**
 * A machine profile as GET/POST/PUT /api/machine/profile[/{id}] carries it.
 * Covers both shapes the app touches: the Gaggiuino one
 * (name/phases/recipe/globalStopConditions/...) and the GaggiMate one
 * gaggimate-profile-editor.ts uses (label/description/temperature/phases).
 */
export type MachineProfile = components['schemas']['MachineProfile'];

/** GET /api/machine/profiles — the profile list plus its offline/stale flag. */
export type MachineProfileList = components['schemas']['MachineProfileList'];

/** GET /api/machine/settings — the opaque per-machine settings blob (only `releaseChannel` is read today). */
export type MachineSystemSettings = components['schemas']['MachineSystemSettings'];

/** GET /api/machine/firmware/version — the machine's OTA status. */
export type FirmwareVersion = components['schemas']['FirmwareVersion'];

/** GET /api/machine/firmware/progress — one poll of the OTA progress. */
export type FirmwareProgress = components['schemas']['FirmwareProgress'];

/** POST/PUT /api/machines body — the fields the Settings machine form sends. */
export type MachineSaveInput = components['schemas']['MachineSaveInput'];
/** GET /api/machines/{id}/delete-preview: what a machine delete removes (#2316). */
export type MachineDeletePreview = components['schemas']['MachineDeletePreview'];

/** GET/POST /api/machine/control/settings — the opt-in machine-control toggle (#1324). */
export type MachineControlSettings = components['schemas']['MachineControlSettings'];

/** GET /api/live/data's machineControl snapshot for the default machine (#1324). */
export type MachineControlState = components['schemas']['MachineControlState'];

// ── Machine settings backups (go/internal/machinebackups, #1878) ────────

/** One stored backup, metadata only (GET /api/machine/backups). machineId may name a deleted machine. */
export type MachineBackup = components['schemas']['MachineBackup'];
export type MachineBackupKind = MachineBackup['kind'];
/** GET /api/machine/backups/{id}: the entry plus its secret-free document (input of the C1 compare engine). */
export type MachineBackupDetail = components['schemas']['MachineBackupDetail'];
export type MachineBackupDocument = MachineBackupDetail['document'];
/** GET/PUT /api/machine/backups/settings: one machine's schedule and retention. */
export type MachineBackupSettings = components['schemas']['MachineBackupSettings'];
export type MachineBackupSchedule = MachineBackupSettings['schedule'];
/** The documented error body of the backup routes. */
export type MachineBackupErrorBody = components['schemas']['MachineBackupError'];
export type MachineBackupErrorCode = MachineBackupErrorBody['code'];
export type MachineBusyReason = NonNullable<MachineBackupErrorBody['reason']>;
/** POST /api/machine/backups body (Back up now). */
export type MachineBackupCreateInput = paths['/api/machine/backups']['post']['requestBody']['content']['application/json'];
/** POST /api/machine/backups/upload body. */
export type MachineBackupUploadInput = paths['/api/machine/backups/upload']['post']['requestBody']['content']['application/json'];
/** POST /api/machine/backups/{id}/restore body and its 200 answer. */
export type MachineBackupRestoreInput = paths['/api/machine/backups/{id}/restore']['post']['requestBody']['content']['application/json'];
export type MachineBackupRestoreResult = paths['/api/machine/backups/{id}/restore']['post']['responses'][200]['content']['application/json'];
/** DELETE /api/machine/backups/{id} answer. */
export type MachineBackupDeleteResult = paths['/api/machine/backups/{id}']['delete']['responses'][200]['content']['application/json'];
/** X-GLP-Secrets of the download: whether the file holds the machine's secrets in plain text. */
export type MachineBackupSecrets = NonNullable<paths['/api/machine/backups/{id}/download']['get']['responses'][200]['headers']['X-GLP-Secrets']>;

// ── MQTT (go/internal/mqtt) ──────────────────────────────────────────────

/**
 * GET/POST /api/mqtt/settings response (go/internal/mqtt's SettingsView): the
 * redacted view — it reports `hasPassword` instead of the stored password,
 * which is never echoed back (#1050).
 */
export type MqttSettings = components['schemas']['MqttSettings'];

/**
 * POST /api/mqtt/settings request body: the fields the Settings form sends.
 * Only `transport` is required; `password`/`clearPassword` are write-only and
 * omitting `password` keeps the stored one (#1050/#1062).
 */
export type MqttSettingsInput = components['schemas']['MqttSettingsInput'];

// ── MCP (go/internal/mcp, #1196/#1288) ───────────────────────────────────
//
// Both shapes already live in the generated schema.gen.ts (the /api/mcp/settings
// path and the two schemas were added with the OpenAPI spec by #1291), so this
// file only re-exports them — schema.gen.ts is auto-generated from
// go/internal/system/openapi.yaml and must not be hand-edited.

/**
 * GET/POST /api/mcp/settings response (go/internal/mcp's SettingsView): the
 * stored toggles plus `developerToolsAvailable`, which reports whether this
 * build offers the developer tools at all (the GLP_DEV_BUILD channel).
 */
export type McpSettings = components['schemas']['McpSettings'];

/**
 * POST /api/mcp/settings request body. All three toggles are required
 * booleans and the body replaces the stored settings; `allowDeveloperTools:
 * true` is rejected with a 400 on a non-dev build.
 */
export type McpSettingsInput = components['schemas']['McpSettingsInput'];

// ── Shared UI preferences (go/internal/system, #1375) ────────────────────
//
// The /api/ui-prefs GET/PUT path and its inline `{ [key: string]: unknown }`
// payload/response were generated with the endpoint (schema.gen.ts, part 1).
// There is no named component schema to re-export, so this alias derives the
// merged-map type straight from `paths`; public-src/ui-prefs.ts and
// api/system.ts use it. schema.gen.ts is auto-generated and must not be
// hand-edited.
export type UiPrefs = paths['/api/ui-prefs']['get']['responses'][200]['content']['application/json'];
