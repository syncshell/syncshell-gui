// Small pieces that several pages use.
import { Check, Copy, Eye, EyeOff, Info, Search, X } from 'lucide-preact';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';

import { copy } from './core.js';
import { t } from './i18n.js';
import { enter } from './keys.js';

// The autofocus attribute works only once per page.
export const focus = (element) => element?.focus();

// Selects as the mouse button goes down, like native lists. The click event
// is for the keyboard.
export const onPress = (action) => ({ onMouseDown: (event) => event.button === 0 && action(event), onClick: (event) => event.detail === 0 && action(event) });

// WebKit hides a bare span from screen readers.
export const State = ({ status, help }) => (
  <span role="paragraph" class={`state ${status.role}`} aria-label={t(status.text)} title={told(help || status.text)}>{t(status.text)}</span>
);

export const busy = (one) => !one.paused && one.status.role === 'warning' && one.percent < 100;

export const Progress = ({ of }) => busy(of) && (
  <progress max="100" value={of.percent} aria-label={`${of.percent}%`} />
);

// The one button of the app: with a label, a glyph, or both. "kind" only names a
// variant of its look, all of which are in style.css. What is pressed in a list,
// a menu or a row of tabs is no button and has the look of its list.
export const Button = ({ kind, glyph: Glyph, children, ...rest }) => (
  <button type="button" class={kind} {...rest}>{Glyph && <Glyph size={16} />}{children}</button>
);

// Only a glyph, so its label shows on hover.
export const IconButton = ({ icon, label, kind = 'icon', ...rest }) => (
  <Button kind={kind} glyph={icon} aria-label={label} title={label} {...rest} />
);

// More about a field, on hover or with the keyboard.
export const InfoTip = ({ text }) => (
  <span class="more" tabIndex={0} role="img" aria-label={text} title={text}><Info size={14} /></span>
);

// One line, shortened in the middle until the eye is clicked.
export function ID({ id }) {
  const [whole, setWhole] = useState(false);
  const [copied, setCopied] = useState(false);
  const onCopy = async () => {
    await copy(id);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };
  return (
    <span class="id">
      <span class="short" aria-label={id}>{whole ? id : `${id.slice(0, 7)}…${id.slice(-7)}`}</span>
      <IconButton icon={whole ? EyeOff : Eye} label={t(whole ? 'Shorten the ID' : 'Show the whole ID')} onClick={() => setWhole(!whole)} />
      <IconButton icon={copied ? Check : Copy} label={t(copied ? 'Copied' : 'Copy the whole ID')} onClick={onCopy} />
    </span>
  );
}

export function SearchField({ label, value, set, onKeyDown, first }) {
  // On a page, Return goes to what was found and Escape leaves the search. In a
  // dialog, both are for the dialog.
  const leave = (event) => {
    if (event.key === 'Escape') set('');
    if (event.key !== 'Escape' && event.key !== 'Enter') return;
    event.preventDefault();
    event.target.blur();
    enter();
  };
  return (
    <label class="search">
      <Search size={14} />
      <input type="search" placeholder={label} aria-label={label} value={value} spellcheck={false}
        autofocus={first} onKeyDown={onKeyDown ?? leave} onInput={(event) => set(event.target.value)} />
    </label>
  );
}

// A window inside the window. Escape closes it.
// A click beside it does so only while keep is not set.
export function Dialog({ title, close, wide, field, keep, children, actions }) {
  const dialog = useRef();
  useEffect(() => dialog.current.showModal(), []);
  return (
    <dialog ref={dialog} class={wide ? 'wide' : ''} aria-label={title} onClose={close}
      onMouseDown={(event) => event.target === dialog.current && !keep?.current && close()}>
      <header><h2>{title}</h2><IconButton icon={X} label={t('Close')} onClick={close} /></header>
      <div class="body" tabIndex={-1} autofocus={!field}>{children}</div>
      {actions && <footer class="actions">{actions}</footer>}
    </dialog>
  );
}

// An open menu. Arrows go through what can be chosen, Escape, Tab and a
// click elsewhere close it. at is a place in the window, for one under the mouse.
export function Menu({ at, close, children }) {
  const box = useRef();
  useEffect(() => {
    const entries = [...box.current.querySelectorAll('button:not(:disabled)')];
    entries[0].focus();
    const onMouse = (event) => { if (!box.current.contains(event.target)) close(); };
    const onKeyDown = (event) => {
      const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
      if (step) entries.at((entries.indexOf(document.activeElement) + step) % entries.length).focus();
      else if (event.key === 'Escape' || event.key === 'Tab') close();
      else return;
      event.preventDefault();
      event.stopPropagation();
    };
    addEventListener('mousedown', onMouse);
    addEventListener('keydown', onKeyDown, true); // before the page gets it
    return () => {
      removeEventListener('mousedown', onMouse);
      removeEventListener('keydown', onKeyDown, true);
    };
  }, []);
  useLayoutEffect(() => { // near an edge it moves into the window
    const { right, bottom } = box.current.getBoundingClientRect();
    if (at) box.current.style.translate = `${Math.min(0, innerWidth - right - 8)}px ${Math.min(0, innerHeight - bottom - 8)}px`;
  }, []);
  return <div class={at ? 'menu at' : 'menu'} role="menu" ref={box} style={at && { left: at.x, right: 'auto', top: at.y }}>{children}</div>;
}

export const above = (path) => path.slice(0, Math.max(0, path.lastIndexOf('/')));
export const baseName = (path) => path.slice(path.lastIndexOf('/') + 1);
export const problems = (state) => state.folders.filter((folder) => folder.status.role === 'error');

// An explanation from the core. Its numbers, like "Out of sync: 1 item, 2.1 KiB",
// are the heading of what follows. A tab at the end tells so in every language.
export const told = (text = '') => text.split('\n').map((line) => (
  t(line) + (/^[A-Z][a-z ]+: [\d,]+ items?(,|$)/.test(line) ? '\t' : ''))).join('\n');
// What a click and the like do, below a name. The same mark says that it is this.
export const does = (name, ...lines) => [`${name}:\t`, ...lines.map((line) => t(line))].join('\n');
export const Lines = ({ text = '' }) => text.split('\n').map((line, at) => (
  <div key={at} class={line.endsWith('\t') ? 'counted' : ''}>{line || '\u00a0'}</div>
));

// A path in one line. Without enough room, names go from the front, because the
// end tells paths apart. On hover and when it is copied, it is all there.
const pen = document.createElement('canvas').getContext('2d');
const room = new ResizeObserver((all) => {
  for (const { target, contentRect } of all) {
    pen.font = getComputedStyle(target).font;
    let { path: text } = target;
    const names = text.split('/');
    for (let from = 1; from < names.length && pen.measureText(text).width > contentRect.width; from++) {
      text = `.../${names.slice(from).join('/')}`;
    }
    if (target.textContent !== text) target.textContent = text;
  }
});

// plain leaves the tooltip to what is around it.
export function Path({ path, plain }) {
  const box = useRef();
  useLayoutEffect(() => {
    const { current } = box;
    current.path = current.textContent = path;
    room.observe(current);
    return () => room.unobserve(current);
  }, [path]);
  const onCopy = (event) => { event.preventDefault(); event.clipboardData.setData('text/plain', path); };
  return <span class="name route" ref={box} title={plain ? undefined : path} onCopy={onCopy} />;
}
