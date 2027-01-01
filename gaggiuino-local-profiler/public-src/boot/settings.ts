// Boot step (#1615): the Settings page -- backup, dev database tools, API
// token card, machines, setup wizard, MQTT/notify/MCP/machine-control and
// shot-default cards. Moved verbatim out of main.ts's DOMContentLoaded
// handler; run through runStep() so a missing element only skips this step.
import { openBackupExportModal, openBackupRestoreModal } from '../components/backup-modal.js';
import { openShotDonation } from '../components/shot-donation.js';
import { exportDevDb, importDevDb } from '../components/status.js';
import { openMachineForm, saveMachineForm, testMachineForm, createMachineIngestToken, copyMachineIngestToken, onThemeCustomColorAChange,
         onThemeCustomColorBChange, onThemeGradientToggleChange, onMachineTypeChange } from '../components/machines-settings.js';
import { openSetupWizard, closeSetupWizard } from '../views/setup-wizard.js';
import { setMqttTransport, saveMqttSettings, applyMqttToMachine } from '../components/mqtt-settings.js';
import { saveNotifySwitch } from '../components/notify-settings.js';
import { saveMcpSettings } from '../components/mcp-settings.js';
import { saveMachineControlSetting } from '../components/machine-control.js';
import { saveShotDefaultsSettings } from '../components/shot-defaults-settings.js';
import { saveBeanFreshnessSettings, resetBeanFreshnessSettings, refreshBeanFreshnessScope } from '../components/bean-freshness-settings.js';
import { copyApiToken, toggleApiToken } from '../components/api-token-card.js';

export function wireSettings(): void {
  // Cancel/confirm handlers are wired fresh by openBackupExportModal()/
  // openBackupRestoreModal() every time the modal opens (see
  // components/backup-modal.ts) -- no separate wiring needed here, same
  // convention #scanModal uses (its "Schließen" button is wired once, in
  // main.ts, but this modal's actions depend on which flow opened it).
  document.getElementById('backupRestoreInput')!.addEventListener('change', e => { void openBackupRestoreModal(e.target as HTMLInputElement); });
  document.getElementById('backupDownloadBtn')!.addEventListener('click', openBackupExportModal);
  document.getElementById('donationOpenBtn')?.addEventListener('click', openShotDonation);
  document.getElementById('devExportDbBtn')?.addEventListener('click', () => { void exportDevDb(); });
  document.getElementById('devImportDbInput')?.addEventListener('change', e => {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    if (file) void importDevDb(file);
    input.value = '';
  });
  document.getElementById('apiTokenCopyBtn')!.addEventListener('click', copyApiToken);
  document.getElementById('apiTokenShowBtn')?.addEventListener('click', toggleApiToken);
  document.getElementById('addMachineBtn')?.addEventListener('click', () => openMachineForm(null));
  document.getElementById('machineFormSaveBtn')?.addEventListener('click', () => { void saveMachineForm(); });
  document.getElementById('machineFormTestBtn')?.addEventListener('click', () => { void testMachineForm(); });
  document.getElementById('restartSetupWizardBtn')?.addEventListener('click', () => openSetupWizard());
  document.getElementById('setupWizardModal')?.addEventListener('click', e => {
    if ((e.target as HTMLElement).id === 'setupWizardModal') closeSetupWizard();
  });
  document.getElementById('machineFormType')?.addEventListener('change', onMachineTypeChange);
  document.getElementById('machineIngestTokenBtn')?.addEventListener('click', () => { void createMachineIngestToken(); });
  document.getElementById('machineIngestCopyBtn')?.addEventListener('click', copyMachineIngestToken);
  document.getElementById('machineThemeCustomA')?.addEventListener('input', onThemeCustomColorAChange);
  document.getElementById('machineThemeCustomB')?.addEventListener('input', onThemeCustomColorBChange);
  document.getElementById('machineThemeGradientToggle')?.addEventListener('change', onThemeGradientToggleChange);
  document.querySelectorAll<HTMLElement>('#mqttTransportToggle [data-mqtt-transport]').forEach(btn => {
    btn.addEventListener('click', () => setMqttTransport(btn.dataset.mqttTransport!));
  });
  document.getElementById('mqttSaveBtn')?.addEventListener('click', () => { void saveMqttSettings(); });
  document.getElementById('mqttApplyToMachineBtn')?.addEventListener('click', () => { void applyMqttToMachine(); });
  document.getElementById('notifySettingsList')?.addEventListener('change', ev => { void saveNotifySwitch(ev.target as HTMLInputElement); });
  document.getElementById('mcpSettingsList')?.addEventListener('change', () => { void saveMcpSettings(); });
  // #1324: opt-in machine control saves immediately on toggle (there is no Save button).
  document.getElementById('machineControlEnabled')?.addEventListener('change', () => { void saveMachineControlSetting(); });
  document.getElementById('shotDefaultsSaveBtn')?.addEventListener('click', () => { void saveShotDefaultsSettings(); });
  document.getElementById('bfSaveBtn')?.addEventListener('click', saveBeanFreshnessSettings);
  document.getElementById('bfResetBtn')?.addEventListener('click', resetBeanFreshnessSettings);
  // #1977: the scope picker decides which window set the four day fields edit.
  document.getElementById('bfLevel')?.addEventListener('change', refreshBeanFreshnessScope);
}
