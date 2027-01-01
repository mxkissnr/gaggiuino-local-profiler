import { describe, it, expect, vi } from 'vitest';

// Arrow keys step through the shots, but not behind an open dialog.

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const selectShot = vi.hoisted(() => vi.fn());
vi.mock('../public-src/components/sidebar.js', async (orig) => ({ ...await orig<object>(), selectShot, sortedShots: () => [{ id: 1 }, { id: 2 }] }));

type Key = (e: { key: string }) => void;
const keys: Key[] = [];
g.document = {
  addEventListener: (type: string, fn: Key) => { if (type === 'keydown') keys.push(fn); },
  removeEventListener: () => {}, getElementById: () => null, querySelectorAll: () => [], querySelector: () => null, body: {}, documentElement: {},
};

const { S } = await import('../public-src/state/index.js');
const { attachDialogKeyboard } = await import('../public-src/components/dialog-a11y.js');
const { wireAppShell } = await import('../public-src/boot/shell.js');

describe('arrow keys', () => {
  it('do nothing while a dialog is open', () => {
    // The page's elements do not exist here; the key handler is wired first.
    expect(() => wireAppShell()).toThrow();
    S.currentMode = 'shots';
    S.primaryShotId = 1;
    const press = () => { keys.forEach(k => k({ key: 'ArrowRight' })); };

    const dialog = attachDialogKeyboard({ querySelectorAll: () => [], setAttribute() {}, hasAttribute: () => false, focus() {} } as unknown as HTMLElement, () => {});
    press();
    expect(selectShot).not.toHaveBeenCalled();

    dialog.release();
    press();
    expect(selectShot).toHaveBeenCalledWith(2);
  });
});
