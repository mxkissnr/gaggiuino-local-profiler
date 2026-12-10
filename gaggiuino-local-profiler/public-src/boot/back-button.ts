// Back button, open layers first (#2275): closes the topmost open sheet,
// dialog, drawer or phone settings page and reports whether there was one,
// so the router keeps the view. Each layer closes the way its own close
// button or Escape does, so a bean form with unsaved edits still asks first.
// Topmost first: the shared dialog stack (detail sheets, confirm dialog, crop
// editor, camera, backup, setup wizard, profile editors), the full-screen
// modals, the bean form over the bean sheet, the phone's More sheet and shot
// drawer, and last a settings sub-page on a phone.
import { S } from '../state/index.js';
import { closeTopDialog } from '../components/dialog-a11y.js';
import { closeFlavorWheel } from '../components/flavor-wheel.js';
import { closeShotDrawer } from '../components/sidebar.js';
import { closeMoreSheet } from '../components/bottom-nav.js';
import { isPhoneSheetWidth } from '../components/sheet-swipe.js';
import { closeDialinWizard } from '../views/dialin-wizard.js';
import { closeProfileDialinWizard } from '../views/profile-dialin-wizard.js';
import { closeGuidedMaint } from '../views/maintenance.js';
import { beanFormOpen, requestCloseBeanForm } from '../views/library/bean-form-sheet.js';
import { requestCloseBeanSheet, sheetBeanId } from '../views/library/bean-sheet.js';
import { closeSettingsPage } from './settings-page.js';

// The full-screen modals open with an inline display:flex.
function _shown(id: string): boolean {
  return document.getElementById(id)?.style.display === 'flex';
}

function _hasClass(id: string, cls: string): boolean {
  return document.getElementById(id)?.classList.contains(cls) === true;
}

function _phoneSettingsPageOpen(): boolean {
  return S.currentMode === 'settings' && isPhoneSheetWidth()
    && !!document.getElementById('settings-view')?.dataset.page;
}

const LAYERS: ReadonlyArray<readonly [isOpen: () => boolean, close: () => void]> = [
  [() => _shown('flavorWheelModal'), closeFlavorWheel],
  [() => _shown('dialinWizardModal'), closeDialinWizard],
  [() => _shown('profileDialinWizardModal'), closeProfileDialinWizard],
  [() => _shown('guidedMaintModal'), closeGuidedMaint],
  [beanFormOpen, () => { requestCloseBeanForm(); }],
  [() => sheetBeanId() !== null, requestCloseBeanSheet],
  [() => _hasClass('moreSheet', 'open'), closeMoreSheet],
  [() => _hasClass('sidebar', 'sidebar-drawer-open'), closeShotDrawer],
  [_phoneSettingsPageOpen, closeSettingsPage],
];

export function closeTopOverlay(): boolean {
  if (closeTopDialog()) return true;
  const layer = LAYERS.find(([isOpen]) => isOpen());
  if (!layer) return false;
  layer[1]();
  return true;
}
