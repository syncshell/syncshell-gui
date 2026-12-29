// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// What must hold after every step of random use in a browser. The names of the
// rules G2 to G11 are in verification/code_test.go.
import { always, eventually } from '@antithesishq/bombadil';
import { actions, extract, getFingerprint } from '@antithesishq/bombadil/browser';
import { weighted } from '@antithesishq/bombadil/actions';
import { clicks, inputs, scroll, viewports, waitOnce } from '@antithesishq/bombadil/browser/defaults/actions';

export { noUncaughtExceptions, noUnhandledPromiseRejections } from '@antithesishq/bombadil/browser/defaults/properties';

const page = extract((s) => {
  const text = (selector: string, from: ParentNode = s.document) => (from.querySelector(selector)?.textContent ?? '').replace(/\s+/g, ' ').trim();
  const rows = Array.from(s.document.querySelectorAll('.rows .row'));
  const name = (row: Element) => text('.name', row);
  const dialogs = Array.from(s.document.querySelectorAll('dialog[open]'));
  const main = s.document.querySelector('main') as HTMLElement | null;
  return {
    all: (s.document.body as HTMLElement).innerText.slice(0, 60000),
    searching: !!(s.document.querySelector('.list .search input') as HTMLInputElement | null)?.value,
    folders: text('.list h2') === 'Folders'
      ? rows.map((row) => name(row) + (text('.state', row) === 'Paused' ? ' Paused' : '')).sort() : null,
    chosen: rows.filter((row) => row.getAttribute('aria-selected') === 'true').map(name),
    details: s.document.querySelector('.details form') ? null : Array.from(s.document.querySelectorAll('.details .one h2')).map((one) => (one.textContent ?? '').replace(/\s+/g, ' ').trim()),
    offline: !!s.document.querySelector('.app.stale'),
    lists: !!main?.matches('.activity') || !!s.document.querySelector('.list'), // where Loading can be
    dialogs: dialogs.length,
    focusOutside: dialogs.length > 0 && !dialogs[0].contains(s.document.activeElement),
    wide: Math.max(s.document.documentElement.scrollWidth - s.window.innerWidth, main && s.window.getComputedStyle(main).overflowX !== 'visible' ? main.scrollWidth - main.clientWidth : 0),
    long: rows.some((row) => /\S{30,}/.test(name(row))),
  };
});

const plainText = (one: string) => one.replace(/\s+/g, ' ').trim();
const same = (a: string[], b: string[]) => JSON.stringify(a.map(plainText).sort()) === JSON.stringify(b.map(plainText).sort());

// What Syncthing had in the last 8 seconds, past the core. A request cannot be
// waited for while the page is read, so this asks in the background and uses the
// last answer.
const truth = extract((s) => {
  const w = s.window as any;
  if (!w.asking) {
    w.asking = true;
    w.fetch('/truth').then((r: any) => r.json()).then((all: any) => { w.truth = (all ?? []).map((one: any) => one.Names); }).catch(() => { w.truth = null; })
      .finally(() => { w.asking = false; });
  }
  return { lists: (w.truth ?? []) as string[][], now: Date.now() };
});
// The window has to show one of them. It says nothing about the time when the
// list is not there, so that leaving the page is no way out. While something is
// typed into the search, it may have less, but no more.
const listed = () => {
  const { folders, searching } = page.current;
  if (!folders || page.current.offline || truth.current.lists.length === 0) return null;
  const shown = folders.map(plainText), lists = truth.current.lists.map((one) => one.map(plainText));
  // "Resume All" goes through states that are gone before the next look. So
  // between two looks, each folder may already be new or still be old.
  const times = (one: string, all: string[]) => all.filter((other) => other === one).length;
  const between = (old: string[], next: string[]) => shown.every((one) => times(one, shown) <= Math.max(times(one, old), times(one, next)))
    && (searching || old.every((one) => !next.includes(one) || shown.includes(one)));
  return lists.some((there, at) => between(lists[at - 1] ?? there, there) && (searching || at > 0 || same(there, shown)));
};
// Breaks when something was wrong for so long. A verdict of null means that it
// could not be seen just then. That does not end the time: otherwise every rule
// about one page would be content as soon as the page is left.
const never = (seconds: number, verdict: () => boolean | null) => {
  let since = 0;
  return always(() => {
    const now = truth.current.now, seen = verdict();
    if (seen === true) since = 0;
    if (seen === false) since ||= now;
    return seen !== false || now - since < seconds * 1000;
  });
};

// A rule that cannot see Syncthing would always be content.
export const rulesCanSee = eventually(() => listed() === true).within(60, 'seconds');
export const nothingRawOnTheScreen = always(() => !/\bundefined\b|\bNaN\b|\[object |Invalid Date|\bInfinity\b|TypeError|Cannot read prop|is not (a function|defined|iterable)/.test(page.current.all));
export const G7_theListShowsWhatSyncthingHas = never(1.5, listed);
export const G7_loadingEnds = never(25, () => (/^Loading$/m.test(page.current.all) ? false : page.current.lists ? true : null));
export const G8_theConnectionComesBack = never(20, () => !page.current.offline);
export const G5_theDetailsAreOfWhatIsChosen = never(1.5, () => (page.current.details?.length && page.current.chosen.length ? same(page.current.details, page.current.chosen) : null));
export const oneDialogAtATime = always(() => page.current.dialogs <= 1);
export const G11_theFocusIsInTheDialog = never(0.3, () => (page.current.dialogs ? !page.current.focusOutside : null));
export const nothingSticksOut = always(() => page.current.long || page.current.wide <= 1);

// Most of what can be clicked is in the file tree and beside it, and only moves.
// Without this, a run spends its time there and hardly ever saves a form.
const step = extract((s) => ((s.window as any).steps = ((s.window as any).steps ?? 0) + 1) as number);
const dull = extract((s) => Array.from(s.document.querySelectorAll('.tree .file, .change, .connection button:not(.attention), .card a, button.link'))
  .map((one) => one.getBoundingClientRect()).filter((one) => one.width > 0).map(({ x, y, width, height }) => ({ x, y, width, height })));
const middle = (value: unknown) => (Array.isArray(value) ? (value[0] + value[1]) / 2 : value as number);
const lively = clicks.filter((one: any) => {
  const at = one?.Click?.point;
  return !at || step.current % 6 === 0 || !dull.current.some((box) => middle(at.x) >= box.x && middle(at.x) <= box.x + box.width
    && middle(at.y) >= box.y && middle(at.y) <= box.y + box.height);
});
// An open form or question is finished more often than chance would.
const finish = extract((s) => Array.from(s.document.querySelectorAll('.holder > button, .menu button:not(:disabled), dialog input, dialog select, form button[type=submit]:not(:disabled), dialog footer button:not(:disabled), .list header button:not(:disabled), .details .actions button:not(:disabled), .card .actions button:not(:disabled)'))
  .map((one) => ({ box: one.getBoundingClientRect(), fingerprint: getFingerprint(one) }))
  .filter(({ box }) => box.width > 0 && box.x >= 0 && box.y >= 0 && box.right <= s.window.innerWidth && box.bottom <= s.window.innerHeight)
  .map(({ box, fingerprint }) => ({ fingerprint, point: { x: box.x + box.width / 2, y: box.y + box.height / 2 } })));
const save = extract((s) => Array.from(s.document.querySelectorAll('button[type=submit]:not(:disabled)')).slice(0, 1)
  .map((one) => ({ box: one.getBoundingClientRect(), fingerprint: getFingerprint(one) })).filter(({ box }) => box.width > 0 && box.bottom <= s.window.innerHeight)
  .map(({ box, fingerprint }) => ({ fingerprint, point: { x: box.x + box.width / 2, y: box.y + box.height / 2 } })));
const decide = actions(() => [...finish.current, ...save.current, ...save.current].map((Click) => ({ Click } as any)));

// The keys that keys.js knows, by their code.
const plain = [13, 27, 32, 9, 37, 38, 39, 40, 33, 34, 35, 36, 71, 72, 74, 75, 76, 191];
const pressed = actions(() => [
  ...plain.map((code) => ({ PressKey: { code } })),
  ...[40, 38, 9, 71, 191].map((code) => ({ PressKey: { code, shift: true } })),
  ...[49, 50, 51, 52, 53, 54, 66, 75, 13, 73, 79].map((code) => ({ PressKey: { code, ctrl: true } })),
  ...[37, 39].map((code) => ({ PressKey: { code, alt: true } })),
]);

const look = actions(() => [{ PressKey: { code: 50, ctrl: true } }]); // the list of folders

export const behaviour = weighted<any>([[6, look], [25, lively], [25, decide], [15, inputs], [20, pressed], [3, scroll], [3, waitOnce], [1, viewports]]);
