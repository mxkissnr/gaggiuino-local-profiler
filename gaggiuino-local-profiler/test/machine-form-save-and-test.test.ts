// #729: "Test connection" saves the machine form first (create via POST if
// no id yet, update via PUT if editing, same as the existing plain
// "Speichern" button) and, only on success, immediately tests the connection
// against the now-known id, showing the result inline. The previous
// standalone "Speichern und testen" button/action is gone (merged into this
// one), see machines-settings.ts.
//
// #731/#1727: testMachineForm()'s POST/PUT go to the same plain URLs as
// saveMachineForm() -- the dead `?sync=0` param is gone (a machine save never
// starts a shot import, the backend never read it).
//
// #733: #729 originally auto-closed the form after a 1200ms dwell, matching
// Save's behavior -- live testing found that confusing for a *test* action
// (the user wants to see the result and stay in place, e.g. to fix a bad
// host and test again), so the auto-close was removed. Only the explicit
// Save button closes the form now; the id-rewrite/button-disable guards from
// the #730 review still apply since the form (and its Test button) stays
// open and clickable.
import { describe, it, expect, beforeEach } from 'vitest';

// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (the same bridge test/machine-accent-theme.test.ts uses)
// so the minimal fakes below need not satisfy the full Storage/Navigator/Window
// shapes.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

// Same minimal fake DOM shape as machines-settings-theme-form.test.ts.
class FakeEl {
  value: string | number = '';
  innerHTML = '';
  textContent = '';
  style: Record<string, string> = {};
  disabled = false;
  id = '';
  hidden = true;
  // #2279: markFieldInvalid() marks, focuses and later clears a field.
  attrs: Record<string, string> = {};
  constructor() { this.value = ''; this.innerHTML = ''; this.textContent = ''; this.style = {}; }
  querySelectorAll(): unknown[] { return []; }
  addEventListener(): void {}
  removeEventListener(): void {}
  setAttribute(name: string, value: string): void { this.attrs[name] = value; }
  removeAttribute(name: string): void { delete this.attrs[name]; }
  focus(): void {}
}

const elements: Record<string, FakeEl> = {};
function fakeElement(id: string): FakeEl { return (elements[id] ??= Object.assign(new FakeEl(), { id })); }

type FetchCall = { url: string; method: string | undefined };
// The app awaits fetch(), so a resolved plain object stands in for a Response
// here; `json: async () => ...` would additionally trip require-await.
const okJson = (body: unknown) => Promise.resolve({ ok: true, json: () => Promise.resolve(body) });
const errorJson = (status: number, body: unknown) =>
  Promise.resolve({ ok: false, status, json: () => Promise.resolve(body) });

g.document = { getElementById: fakeElement };

const { S } = await import('../public-src/state/index.js');
// Node's own built-in `navigator` global (present since Node 21) reflects the
// host OS locale rather than a fixed 'en-US' -- S.currentLang's own
// navigator.language-based default (state/index.ts) is therefore host-locale-
// dependent unless forced here, which would make this file's t()-derived
// assertions non-portable across machines.
S.currentLang = 'en';

// #748's machineExplicitSave flag is written through setState()'s untyped key
// cast in machines-settings.ts, so it is deliberately absent from AppState.
const machineState = S as unknown as { machineExplicitSave: number | null };

const { saveMachineForm, testMachineForm } =
  await import('../public-src/components/machines-settings.js');

function setFormFields({ id = '', name = 'Test Machine', host = '192.168.1.50' } = {}) {
  fakeElement('machineFormId').value = id;
  fakeElement('machineFormName').value = name;
  fakeElement('machineFormType').value = 'gaggiuino';
  fakeElement('machineFormHost').value = host;
  fakeElement('machineFormSwitch').value = '';
  fakeElement('machineFormCard').style.display = ''; // as openMachineForm() would leave it
  fakeElement('machineFormTestResult').textContent = '';
}

describe('testMachineForm (#729/#733)', () => {
  beforeEach(() => {
    for (const key of Object.keys(elements)) delete elements[key];
  });

  it('on save success, tests the newly-created machine id, shows the result inline, and leaves the form open', async () => {
    setFormFields({ id: '' }); // brand-new machine — no id yet, POST path
    const calls: FetchCall[] = [];
    g.fetch = (url: string, opts?: RequestInit) => {
      calls.push({ url: String(url), method: opts?.method });
      if (String(url) === 'api/machines' && opts?.method === 'POST') {
        return okJson({ id: 42, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines/42/test' && opts?.method === 'POST') {
        return okJson({ ok: true, reachable: true });
      }
      // loadMachines() GET after the test call
      if (String(url) === 'api/machines') return okJson([]);
      throw new Error(`unexpected fetch: ${opts?.method || 'GET'} ${url}`);
    };

    await testMachineForm();

    expect(calls).toEqual([
      { url: 'api/machines', method: 'POST' },
      { url: 'api/machines/42/test', method: 'POST' },
      { url: 'api/machines', method: undefined }, // loadMachines() refresh
    ]);
    expect(fakeElement('machineFormTestResult').innerHTML).toContain('Reachable');
    expect(fakeElement('machineFormTestResult').innerHTML).toContain('<svg');
    expect(fakeElement('machineFormCard').style.display).toBe('');
  });

  it('on save success while editing an existing machine, tests against the existing id and leaves the form open', async () => {
    setFormFields({ id: '9' }); // editing — PUT path
    const calls: FetchCall[] = [];
    g.fetch = (url: string, opts?: RequestInit) => {
      calls.push({ url: String(url), method: opts?.method });
      if (String(url) === 'api/machines/9' && opts?.method === 'PUT') {
        return okJson({ id: 9, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines/9/test' && opts?.method === 'POST') {
        return okJson({ ok: true, reachable: false });
      }
      if (String(url) === 'api/machines') return okJson([]);
      throw new Error(`unexpected fetch: ${opts?.method || 'GET'} ${url}`);
    };

    await testMachineForm();

    expect(calls).toEqual([
      { url: 'api/machines/9', method: 'PUT' },
      { url: 'api/machines/9/test', method: 'POST' },
      { url: 'api/machines', method: undefined },
    ]);
    expect(fakeElement('machineFormTestResult').innerHTML).toContain('Not reachable');
    expect(fakeElement('machineFormTestResult').innerHTML).toContain('<svg');
    expect(fakeElement('machineFormCard').style.display).toBe('');
  });

  // #2521: the result line after a failed test with this server answer.
  const failedTestResult = async (answer: Record<string, unknown>): Promise<string> => {
    setFormFields({ id: '9' });
    g.fetch = (url: string) => {
      if (String(url) === 'api/machines/9') return okJson({ id: 9 });
      if (String(url) === 'api/machines/9/test') return okJson({ ok: true, reachable: false, ...answer });
      return okJson([]);
    };
    await testMachineForm();
    return fakeElement('machineFormTestResult').innerHTML;
  };

  it('names the reason of a failed test in all seven languages (#2521)', async () => {
    const HINTS: Record<string, [string, string, string, string, string]> = {
      en: ['Not reachable', 'No answer from this address.', 'GLP cannot find a device with this name.', 'refused the connection.', 'not as GLP expects.'],
      de: ['Nicht erreichbar', 'Keine Antwort von dieser Adresse.', 'GLP findet kein Gerät mit diesem Namen.', 'hat die Verbindung abgelehnt.', 'nicht so, wie GLP es erwartet.'],
      es: ['No accesible', 'Esta dirección no responde.', 'GLP no encuentra ningún dispositivo con este nombre.', 'rechazó la conexión.', 'no como GLP espera.'],
      fr: ['Inaccessible', 'Aucune réponse à cette adresse.', 'GLP ne trouve aucun appareil portant ce nom.', 'a refusé la connexion.', "pas comme GLP l'attend."],
      it: ['Non raggiungibile', 'Nessuna risposta da questo indirizzo.', 'GLP non trova nessun dispositivo con questo nome.', 'ha rifiutato la connessione.', 'non come GLP si aspetta.'],
      nl: ['Niet bereikbaar', 'Geen antwoord van dit adres.', 'GLP vindt geen apparaat met deze naam.', 'weigerde de verbinding.', 'niet zoals GLP verwacht.'],
      pt: ['Inacessível', 'Nenhuma resposta deste endereço.', 'O GLP não encontra nenhum dispositivo com este nome.', 'recusou a conexão.', 'não como o GLP espera.'],
    };
    const CODES = ['no_answer', 'dns', 'refused', 'bad_response'];
    try {
      for (const [lang, [fail, ...hints]] of Object.entries(HINTS)) {
        S.currentLang = lang;
        for (const [i, code] of CODES.entries()) {
          const shown = await failedTestResult({ code, error: 'dial tcp: technical text' });
          expect(shown, `${lang} ${code}`).toContain(`${fail}<br>`);
          expect(shown, `${lang} ${code}`).toContain(hints[i]);
          expect(shown, `${lang} ${code}`).not.toContain('technical text');
        }
      }
    } finally {
      S.currentLang = 'en';
    }
  });

  it('keeps the plain text for an unknown or missing code and never inserts the error text (#2521)', async () => {
    const error = '<img src=x onerror=alert(1)>';
    const plain = await failedTestResult({});
    expect(plain).toMatch(/<\/svg> Not reachable$/);
    expect(await failedTestResult({ error })).toBe(plain);
    expect(await failedTestResult({ error, code: 'something_new' })).toBe(plain);
  });

  it('on save failure (server-rejected), shows the save error and never calls the test endpoint', async () => {
    setFormFields({ id: '' });
    const calls: FetchCall[] = [];
    g.fetch = (url: string, opts?: RequestInit) => {
      calls.push({ url: String(url), method: opts?.method });
      return errorJson(400, { error: 'host not allowed' });
    };

    await testMachineForm();

    expect(calls).toEqual([{ url: 'api/machines', method: 'POST' }]);
    expect(fakeElement('machineFormTestResult').textContent).toBe('Error: host not allowed');
    expect(fakeElement('machineFormCard').style.display).toBe(''); // still open
  });

  // #2448: an empty host is refused by Go (#2279), so the form marks the host
  // field at once and sends nothing.
  it('marks an empty host at the field without a request (#2448)', async () => {
    setFormFields({ id: '', host: '' });
    const calls: FetchCall[] = [];
    g.fetch = (url: string, opts?: RequestInit) => {
      calls.push({ url: String(url), method: opts?.method });
      return errorJson(400, { error: 'host is required', code: 'host_required' });
    };

    await testMachineForm();

    expect(calls).toEqual([]);
    expect(fakeElement('machineFormHost').attrs['aria-invalid']).toBe('true');
    expect(fakeElement('machineFormHostError').textContent).toBe('Enter the host name or IP address of the machine.');
    expect(fakeElement('machineFormCard').style.display).toBe(''); // still open
  });

  // #2279: Go stays the binding check; its host_required answer is shown at
  // the host field.
  it('shows the server host_required answer at the host field', async () => {
    setFormFields({ id: '', host: '192.0.2.1' });
    const calls: FetchCall[] = [];
    g.fetch = (url: string, opts?: RequestInit) => {
      calls.push({ url: String(url), method: opts?.method });
      return errorJson(400, { error: 'host is required', code: 'host_required' });
    };

    await testMachineForm();

    expect(calls).toEqual([{ url: 'api/machines', method: 'POST' }]);
    expect(fakeElement('machineFormHost').attrs['aria-invalid']).toBe('true');
    expect(fakeElement('machineFormHostError').textContent).toBe('Enter the host name or IP address of the machine.');
    expect(fakeElement('machineFormHostError').hidden).toBe(false);
    expect(fakeElement('machineFormTestResult').textContent).toBe('');
    expect(fakeElement('machineFormCard').style.display).toBe(''); // still open
  });

  // #730 review: #machineFormId used to stay empty after a successful save,
  // even though the machine now has a real id -- a second call before the
  // form closed re-entered _saveMachine() with that still-empty id and
  // POSTed a duplicate machine instead of PUTing the one just created. The
  // form staying open by default (#733) makes a second click even easier to
  // trigger, so this guard matters more now, not less.
  it('#730 regression guard: writes the new id back into the form on success, so a second call would PUT instead of POST again', async () => {
    setFormFields({ id: '' });
    let calls: FetchCall[] = [];
    g.fetch = (url: string, opts?: RequestInit) => {
      calls.push({ url: String(url), method: opts?.method });
      if (String(url) === 'api/machines' && opts?.method === 'POST') {
        return okJson({ id: 42, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines/42' && opts?.method === 'PUT') {
        return okJson({ id: 42, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines/42/test' && opts?.method === 'POST') {
        return okJson({ ok: true, reachable: true });
      }
      if (String(url) === 'api/machines') return okJson([]);
      throw new Error(`unexpected fetch: ${opts?.method || 'GET'} ${url}`);
    };

    await testMachineForm();
    expect(fakeElement('machineFormId').value).toBe(42);

    // Simulate a second invocation while the form is still open (what a
    // double-click, or simply testing again, triggers).
    calls = [];
    await testMachineForm();
    expect(calls[0]).toEqual({ url: 'api/machines/42', method: 'PUT' });
  });

  // #730 review: the button itself is also disabled for the whole
  // save+test window, so a real double-click can't even start a second call
  // in the browser (a disabled <button> doesn't fire click events) --
  // belt-and-suspenders alongside the id-rewrite above.
  it('#730 regression guard: disables the test button for the whole in-flight window, re-enabling once it settles', async () => {
    setFormFields({ id: '' });
    g.fetch = (url: string, opts?: RequestInit) => {
      if (String(url) === 'api/machines' && opts?.method === 'POST') {
        return okJson({ id: 42, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines/42/test' && opts?.method === 'POST') {
        return okJson({ ok: true, reachable: true });
      }
      if (String(url) === 'api/machines') return okJson([]);
      throw new Error(`unexpected fetch: ${opts?.method || 'GET'} ${url}`);
    };
    const btn = fakeElement('machineFormTestBtn');
    expect(btn.disabled).toBeFalsy();

    const pending = testMachineForm(); // runs synchronously up to its first `await`
    expect(btn.disabled).toBe(true);

    await pending;
    expect(btn.disabled).toBe(false);
  });

  // #734 review: #733 removed the auto-close, so the form (and the
  // still-clickable machines list behind it) can now stay open long enough
  // for the user to switch to editing a *different* machine while a test is
  // still in flight -- without a staleness guard, machine A's test result
  // would land in #machineFormTestResult after the user has already moved
  // on to viewing/editing machine B's data.
  it('#734 regression guard: discards a test result if #machineFormId no longer matches the machine being tested', async () => {
    setFormFields({ id: '9' });
    let resolveTest!: (value: unknown) => void;
    const pendingTest = new Promise(res => { resolveTest = res; });
    g.fetch = (url: string, opts?: RequestInit) => {
      if (String(url) === 'api/machines/9' && opts?.method === 'PUT') {
        return okJson({ id: 9, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines/9/test' && opts?.method === 'POST') return pendingTest;
      if (String(url) === 'api/machines') return okJson([]);
      throw new Error(`unexpected fetch: ${opts?.method || 'GET'} ${url}`);
    };

    const pending = testMachineForm();
    // Let the save round-trip (and testMachineForm()'s own id write-back)
    // fully settle before simulating the machine switch below -- a
    // macrotask tick guarantees every already-queued microtask (the mocked
    // PUT's await chain) has drained, landing us inside _testMachine()'s
    // still-pending `await apiFetch(.../test)` call.
    await new Promise(res => setTimeout(res, 0));
    // Simulate openMachineForm(otherMachine) landing while the test above is
    // still in flight -- it overwrites the id and clears the result field.
    fakeElement('machineFormId').value = 17;
    fakeElement('machineFormTestResult').textContent = '';

    resolveTest({ ok: true, json: () => Promise.resolve({ ok: true, reachable: true }) });
    await pending;

    expect(fakeElement('machineFormTestResult').textContent).toBe('');
  });

  // #748: this is the crux of the original bug report — Test connection's
  // implicit save-before-test must NOT be mistaken for an explicit save by
  // anything downstream, or the setup wizard closes/advances prematurely.
  it('#748: does NOT set S.machineExplicitSave (implicit save-before-test stays distinct from an explicit save)', async () => {
    setFormFields({ id: '' });
    g.fetch = (url: string, opts?: RequestInit) => {
      if (String(url) === 'api/machines' && opts?.method === 'POST') {
        return okJson({ id: 42, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines/42/test' && opts?.method === 'POST') {
        return okJson({ ok: true, reachable: true });
      }
      if (String(url) === 'api/machines') return okJson([]);
      throw new Error(`unexpected fetch: ${opts?.method || 'GET'} ${url}`);
    };

    machineState.machineExplicitSave = null;
    await testMachineForm();

    expect(machineState.machineExplicitSave).toBe(null);
  });
});

describe('saveMachineForm (unchanged behavior)', () => {
  beforeEach(() => {
    for (const key of Object.keys(elements)) delete elements[key];
  });

  it('on success still closes the form and reloads the machines list', async () => {
    setFormFields({ id: '' });
    g.fetch = (url: string, opts?: RequestInit) => {
      if (String(url) === 'api/machines' && opts?.method === 'POST') {
        return okJson({ id: 5, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines') return okJson([]); // loadMachines() GET
      return okJson({});
    };

    await saveMachineForm();

    expect(fakeElement('machineFormCard').style.display).toBe('none');
  });

  // #748: the setup wizard's connect->done auto-advance must only fire on an
  // explicit Save, never on Test-connection's implicit save-before-test —
  // saveMachineForm() sets this dedicated signal so the two are
  // distinguishable; testMachineForm() (above) deliberately never touches it.
  it('on success sets S.machineExplicitSave to the saved id (#748)', async () => {
    setFormFields({ id: '' });
    g.fetch = (url: string, opts?: RequestInit) => {
      if (String(url) === 'api/machines' && opts?.method === 'POST') {
        return okJson({ id: 5, name: 'Test Machine' });
      }
      if (String(url) === 'api/machines') return okJson([]);
      return okJson({});
    };

    machineState.machineExplicitSave = null;
    await saveMachineForm();

    expect(machineState.machineExplicitSave).toBe(5);
  });

  it('shows a name_required answer at the name field and keeps the form open (#2279)', async () => {
    setFormFields({ id: '', name: '' });
    g.fetch = () => errorJson(400, { error: 'name is required', code: 'name_required' });
    machineState.machineExplicitSave = null;

    await saveMachineForm();

    expect(fakeElement('machineFormName').attrs['aria-invalid']).toBe('true');
    expect(fakeElement('machineFormNameError').textContent).toBe('Enter a name for the machine.');
    expect(fakeElement('machineFormTestResult').textContent).toBe('');
    expect(fakeElement('machineFormCard').style.display).toBe('');
    expect(machineState.machineExplicitSave).toBeNull();
  });

  it('on failure shows the save error and does not close the form', async () => {
    setFormFields({ id: '' });
    g.fetch = () => errorJson(400, { error: 'bad host' });

    await saveMachineForm();

    expect(fakeElement('machineFormTestResult').textContent).toBe('Error: bad host');
    expect(fakeElement('machineFormCard').style.display).toBe('');
  });
});
