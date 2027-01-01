/// <reference types="vite/client" />

// Ambient declarations for the cross-module entry points main.ts wires onto
// `window` (kept off direct imports to avoid circular deps). i18n.ts declares
// the translation/view entry points in its own `declare global` block; these
// are the remaining ones the components/ tree calls.
interface Window {
  loadData?: () => void | Promise<void>;
  loadLibrary?: () => void | Promise<void>;
  flushAutoSave?: () => void;
  switchMode?: (mode: string) => void;
  closeBeanSheet?: () => void;
  closeFlavorWheel?: () => void;
  connectLiveStream?: () => void;
  disconnectLiveStream?: () => void;
  trashShot?: (id: number) => void;
  selectShot?: (id: number) => void;
  startOrdersPolling?: () => void;
  stopOrdersPolling?: () => void;
  renderMachinesList?: () => void;
  populateRefSelector?: () => void;
  loadMaintenanceView?: () => void;
  loadAchievementsView?: () => void;
  setAccentTheme?: (key: string) => void;
  initAnalytics?: () => void;
  renderDialin?: () => void;
  renderBeanList?: () => void;
  renderGrinderList?: () => void;
  onAllShotMetaLoaded?: (() => void) | null;
  goToShot?: (id: number) => void;
}
