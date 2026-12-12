// #2280: the machine form's name follows the selected type while the user
// has not changed it ("Gaggiuino" -> "GaggiMate"); a typed name stays. The
// default name is the type select's own option label.
import { describe, it, expect, beforeEach } from 'vitest';

// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (same bridge as machines-settings-theme-form.test.ts).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

// Same minimal fake DOM as machines-settings-theme-form.test.ts, plus the
// type select's options.
class FakeEl {
  value = '';
  innerHTML = '';
  textContent = '';
  style: Record<string, string> = {};
  options?: Array<{ value: string; textContent: string }>;
  querySelectorAll(): unknown[] { return []; }
}

const elements: Record<string, FakeEl> = {};
function fakeElement(id: string): FakeEl { return (elements[id] ??= new FakeEl()); }

g.document = { getElementById: fakeElement };

const { openMachineForm, onMachineTypeChange } = await import('../public-src/components/machines-settings.js');

// The fixtures below have no id (no release-channel fetch, no sheet actions),
// which MachineView's type does not allow, hence the cast.
type MachineFormArg = NonNullable<Parameters<typeof openMachineForm>[0]>;

function chooseType(type: string): void {
  fakeElement('machineFormType').value = type;
  onMachineTypeChange();
}

describe('machine form name follows type (#2280)', () => {
  beforeEach(() => {
    for (const key of Object.keys(elements)) delete elements[key];
    fakeElement('machineFormType').options = [
      { value: 'gaggiuino', textContent: 'Gaggiuino' },
      { value: 'gaggimate', textContent: 'GaggiMate' },
    ];
  });

  it('fills a new machine with the default name of the selected type', () => {
    openMachineForm(null);

    expect(fakeElement('machineFormName').value).toBe('Gaggiuino');
  });

  it('an untouched default name follows the type both ways', () => {
    openMachineForm({ name: 'Gaggiuino', type: 'gaggiuino', host: '' } as unknown as MachineFormArg);

    chooseType('gaggimate');
    expect(fakeElement('machineFormName').value).toBe('GaggiMate');

    chooseType('gaggiuino');
    expect(fakeElement('machineFormName').value).toBe('Gaggiuino');
  });

  it('keeps a name the user typed when the type changes', () => {
    openMachineForm({ name: 'Gaggiuino', type: 'gaggiuino', host: '' } as unknown as MachineFormArg);
    fakeElement('machineFormName').value = 'Kitchen';

    chooseType('gaggimate');

    expect(fakeElement('machineFormName').value).toBe('Kitchen');
  });

  it('an emptied name takes the new type default', () => {
    openMachineForm({ name: 'Kitchen', type: 'gaggiuino', host: '' } as unknown as MachineFormArg);
    fakeElement('machineFormName').value = '';

    chooseType('gaggimate');

    expect(fakeElement('machineFormName').value).toBe('GaggiMate');
  });
});
