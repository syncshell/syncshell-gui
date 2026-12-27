// Small pieces that several pages use.
import { Check, Copy, Info, Search, X } from 'lucide-preact';
import { useEffect, useRef, useState } from 'preact/hooks';

import { copy } from './core.js';
import { enter } from './keys.js';

// The autofocus attribute works only once per page.
export const focus = (element) => element?.focus();

// Selects as the mouse button goes down, like native lists. The click event
// is for the keyboard.
export const onPress = (action) => ({ onMouseDown: (event) => event.button === 0 && action(event), onClick: (event) => event.detail === 0 && action(event) });

// WebKit hides a bare span from screen readers.
export const State = ({ status, help }) => (
  <span role="paragraph" class={`state ${status.role}`} aria-label={status.text} title={help || status.text}>{status.text}</span>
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

// One line, shortened in the middle. The whole ID shows on hover.
export function ID({ id }) {
  const [copied, setCopied] = useState(false);
  const onCopy = async () => {
    await copy(id);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };
  return (
    <span class="id">
      <span class="short" tabIndex={0} aria-label={id}>
        {id.slice(0, 7)}…{id.slice(-7)}
        <span class="whole" aria-hidden="true">{id}</span>
      </span>
      <IconButton icon={copied ? Check : Copy} label={copied ? 'Copied' : 'Copy the ID'} onClick={onCopy} />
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
export function Dialog({ title, close, wide, field, children, actions }) {
  const dialog = useRef();
  useEffect(() => dialog.current.showModal(), []);
  return (
    <dialog ref={dialog} class={wide ? 'wide' : ''} aria-label={title} onClose={close}
      onMouseDown={(event) => event.target === dialog.current && close()}>
      <header><h2>{title}</h2><IconButton icon={X} label="Close" onClick={close} /></header>
      <div class="body" tabIndex={-1} autofocus={!field}>{children}</div>
      {actions && <footer class="actions">{actions}</footer>}
    </dialog>
  );
}

export const problems = (state) => state.folders.filter((folder) => folder.status.role === 'error');

// An explanation from the core. Its numbers, like "Out of sync: 1 item, 2.1 KiB",
// are the heading of what follows.
export const Lines = ({ text = '' }) => text.split('\n').map((line, at) => (
  <div key={at} class={/^[A-Z][a-z ]+: [\d,]+ items?(,|$)/.test(line) ? 'counted' : ''}>{line || '\u00a0'}</div>
));
