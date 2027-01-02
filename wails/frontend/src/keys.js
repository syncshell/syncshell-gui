// Drives everything from the keyboard, with arrows or with the keys of nvim.
import { useEffect, useRef } from 'preact/hooks';
import { zoom } from './core.js';

// For the window that lists them.
export const help = [
  ['j k h l, arrows', 'Move in lists and between all parts of the window'],
  ['gg, G', 'First and last'],
  ['Ctrl+D, Ctrl+U', 'Further down and up'],
  ['Return', 'Open, a folder with its files'],
  ['Ctrl+Return', 'Open in the file browser'],
  ['l, h', 'Unfold and fold in the file tree'],
  ['/', 'Search on this page. Return goes to the matches, Escape leaves'],
  ['Ctrl+K', 'Search files, folders and devices'],
  ['Ctrl+N, Ctrl+P', 'Next and previous match while typing'],
  ['gt, gT, Ctrl+1 to 6', 'Next page, previous page, a page'],
  ['Ctrl+O, Ctrl+I, Alt+Left, Alt+Right', 'Back and forward'],
  ['Shift with j k or arrows', 'Take several folders or devices'],
  ['Ctrl+B', 'Hide or show the sidebar'],
  ['Ctrl with +, - or 0', 'Everything larger, smaller or as usual'],
  ['Escape', 'Close'],
  ['?', 'This list'],
];

const zooms = { '+': 1, '=': 1, '-': -1, 0: 0 };
const plain = { j: 'ArrowDown', J: 'ArrowDown', k: 'ArrowUp', K: 'ArrowUp', h: 'ArrowLeft', l: 'ArrowRight', G: 'End' };
const control = { d: 'PageDown', u: 'PageUp' };
const whileTyping = { n: 'ArrowDown', p: 'ArrowUp' };

const isText = (element) => element.matches?.('input:not([type=checkbox]), select, textarea');

// What the keyboard can reach now: all of the window, or the open dialog.
const stops = () => {
  const root = document.querySelector('dialog[open]') ?? document;
  return [...root.querySelectorAll('button, input, select, [tabindex="0"]')]
    .filter((one) => one.tabIndex >= 0 && !one.disabled && one.getClientRects().length > 0 && !one.matches('.body, .short, .search input'));
};

// For an arrow that nobody else used: scrolls a text, or moves the focus to what
// is next in this direction.
export function arrow(event) {
  const { key, target } = event;
  if (event.defaultPrevented || !key.startsWith('Arrow') || isText(target)) return;
  if (event.ctrlKey || event.altKey || event.metaKey) return;
  event.preventDefault();
  const down = { ArrowDown: 60, ArrowUp: -60 }[key];
  if (target.matches?.('.log, .body')) return down && target.scrollBy(0, down);
  const from = document.activeElement;
  if (!from || from === document.body) {
    if (!enter()) down && document.querySelector('main')?.scrollBy(0, down);
    else if (document.activeElement.matches('.tree')) press(document.activeElement, key);
    return;
  }
  const a = from.getBoundingClientRect();
  const across = key === 'ArrowLeft' || key === 'ArrowRight';
  const sign = key === 'ArrowRight' || key === 'ArrowDown' ? 1 : -1;
  let best, least = Infinity;
  for (const one of stops()) {
    if (one === from || one.contains(from)) continue;
    const b = one.getBoundingClientRect();
    const ahead = across ? (sign > 0 ? b.left - a.right : a.left - b.right) : (sign > 0 ? b.top - a.bottom : a.top - b.bottom);
    if (ahead < -2) continue;
    const beside = across
      ? Math.max(0, b.top - a.bottom, a.top - b.bottom)
      : Math.max(0, b.left - a.right, a.left - b.right);
    const cost = ahead + beside * 4;
    if (cost < least) [best, least] = [one, cost];
  }
  // Another part of the window is entered at what is chosen there.
  const part = best?.closest('.list, .sidebar');
  if (part && !part.contains(from)) best = part.querySelector('[aria-selected=true], [aria-current=true]') ?? best;
  if (best) {
    best.focus();
    best.scrollIntoView({ block: 'nearest' });
  } else if (down) from.closest('main, .body')?.scrollBy(0, down);
}

// Around the page is nothing. Tab would leave it there, and no key comes back.
export function around(event) {
  if (event.key !== 'Tab' || event.defaultPrevented) return;
  const all = stops();
  const [from, to] = event.shiftKey ? [all[0], all.at(-1)] : [all.at(-1), all[0]];
  if (event.target !== from) return;
  event.preventDefault();
  to.focus();
}

// Goes to what the page is about, if there is something to go to.
export function enter() {
  const to = document.querySelector('.rows [aria-selected=true], .rows .row, .tree')
    ?? stops().find((one) => one.closest('main') && !isText(one));
  to?.focus();
  return !!to;
}

const press = (target, key, shiftKey) =>
  target.dispatchEvent(new KeyboardEvent('keydown', { key, shiftKey, bubbles: true, cancelable: true }));

export function useKeys(actions) {
  const now = useRef();
  now.current = actions;
  useEffect(() => {
    let before = ''; // the g of gg
    // A key of nvim becomes the one that every part knows.
    const translate = (event) => {
      const { key, ctrlKey, altKey, metaKey, shiftKey, target } = event;
      if (!event.isTrusted || altKey || metaKey || key === 'Shift') return; // Shift comes before the T of gT
      const { step, back, forward, search, showHelp } = now.current;
      const [was] = [before, before = ''];
      let does;
      if (ctrlKey && key in zooms) does = () => zoom(zooms[key]);
      else if (isText(target)) {
        if (ctrlKey && whileTyping[key]) does = () => press(target, whileTyping[key]);
      } else if (ctrlKey) {
        if (control[key]) does = () => press(target, control[key]);
        else if (key === 'o' || key === 'i') does = key === 'o' ? back ?? (() => {}) : forward ?? (() => {});
      } else if (key === 'g' && was !== 'g') before = 'g';
      else if (was === 'g' && key === 'g') does = () => press(target, 'Home');
      else if (was === 'g' && (key === 't' || key === 'T')) does = () => step(key === 't' ? 1 : -1);
      else if (key === '/') does = search;
      else if (key === '?') does = showHelp;
      else if (plain[key]) does = () => press(target, plain[key], shiftKey && key !== 'G');
      if (!does) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      does();
    };
    addEventListener('keydown', translate, true);
    return () => removeEventListener('keydown', translate, true);
  }, []);
}
