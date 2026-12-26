import { S } from '../state/index.js';

// #2602: a machine of type "other" sends its finished shots to GLP itself.
// GLP has no connection to it, so what needs one (Live, profiles) is hidden
// while it is the shown machine ('all' or none means the default one).
export function isPushMachine(machine: { type?: unknown; [key: string]: unknown } | null | undefined): boolean {
  return machine?.type === 'other';
}

export function activeMachineIsPush(): boolean {
  const machines = S.machines || [];
  return isPushMachine(machines.find(m => m.id === S.activeMachineId) ?? machines.find(m => m.isDefault));
}
