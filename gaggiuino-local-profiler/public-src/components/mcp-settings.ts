// AI-assistant (MCP) Settings card (#1288, part of #1196). The MCP server
// was previously switched on through the Home Assistant add-on options; it
// now reads/writes its own /api/mcp/settings blob and this always-visible
// card is the only place to turn it on. Loaded once at app init (boot/data.ts),
// same as notify-settings.ts. The developer-tools row only exists on the
// GLP_DEV_BUILD channel — GET reports developerToolsAvailable and the row
// stays hidden (and its value stays false) everywhere else.
import { getMcpSettings, postMcpSettings } from '../api/mcp.js';
import type { McpSettingsInput } from '../api/types.js';
import { t } from '../i18n.js';
import { showToast } from './toast.js';

// Remembered from the last GET so the disable logic and the save agree on
// whether the developer tools are part of this build at all.
let _developerToolsAvailable = false;

type McpKey = 'enabled' | 'allowWrite' | 'allowDeveloperTools';

function box(list: HTMLElement, key: McpKey): HTMLInputElement | null {
  return list.querySelector<HTMLInputElement>(`[data-mcp-key="${key}"]`);
}

// Write and developer tools only apply while the server itself is on, and the
// developer row is only shown on a build that offers it.
export function renderMcpSettingsCard(): void {
  const list = document.getElementById('mcpSettingsList');
  if (!list) return;
  const devRow = document.getElementById('mcpDevRow');
  if (devRow) devRow.style.display = _developerToolsAvailable ? '' : 'none';
  const on = box(list, 'enabled')?.checked ?? false;
  const write = box(list, 'allowWrite');
  const dev = box(list, 'allowDeveloperTools');
  if (write) write.disabled = !on;
  if (dev) dev.disabled = !on;
}

// What the server holds, to put the switches back after a failed save.
let _stored: McpSettingsInput = { enabled: false, allowWrite: false, allowDeveloperTools: false };

function _show(list: HTMLElement, values: McpSettingsInput): void {
  for (const key of ['enabled', 'allowWrite', 'allowDeveloperTools'] as const) {
    const input = box(list, key);
    if (input) input.checked = values[key] === true;
  }
  renderMcpSettingsCard();
}

export async function loadMcpSettingsCard(): Promise<void> {
  const list = document.getElementById('mcpSettingsList');
  if (!list) return;
  const settings = await getMcpSettings().catch(() => null);
  if (!settings) return;
  _developerToolsAvailable = settings.developerToolsAvailable === true;
  _stored = {
    enabled: settings.enabled === true,
    allowWrite: settings.allowWrite === true,
    allowDeveloperTools: _developerToolsAvailable && settings.allowDeveloperTools === true,
  };
  _show(list, _stored);
}

// #2632: each switch saves at once, like the other settings pages. One save
// runs at a time, and a failed one puts the switches back.
let _saving: Promise<void> = Promise.resolve();

export function saveMcpSettings(): Promise<void> {
  renderMcpSettingsCard();
  _saving = _saving.then(_save);
  return _saving;
}

async function _save(): Promise<void> {
  const list = document.getElementById('mcpSettingsList');
  if (!list) return;
  const body: McpSettingsInput = {
    enabled: box(list, 'enabled')?.checked ?? false,
    allowWrite: box(list, 'allowWrite')?.checked ?? false,
    // the row is hidden unless the build offers the tools, and hidden means off
    allowDeveloperTools: _developerToolsAvailable && (box(list, 'allowDeveloperTools')?.checked ?? false),
  };
  const r = await postMcpSettings(body).catch(() => null);
  if (r?.ok) { _stored = body; return; }
  _show(list, _stored);
  showToast(r ? t('error_generic', r.status) : t('gm_toast_save_error'));
}
