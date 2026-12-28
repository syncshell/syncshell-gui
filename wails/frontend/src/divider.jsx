import { leftward } from './i18n.js';

// The lines between the parts of the window can be moved. A double click puts
// one back. The widths are CSS variables, and stay for the next start.
const least = { sidebar: 170, list: 220, about: 300, rest: 280 };
const variable = (name) => `--${name}-width`;
const root = document.documentElement.style;

for (const name of ['sidebar', 'list', 'about']) {
  const width = localStorage.getItem(name);
  if (width) root.setProperty(variable(name), `${Math.max(least[name], width)}px`);
}

// name is the part that gets wider or narrower. It is on the left of the line,
// or on the right with "right"; the rest of the window gives or takes the space.
// In a language that is written to the left, it is the other way round.
export function Divider({ name, right = false }) {
  const onPointerDown = (event) => {
    if (event.button !== 0) return;
    event.preventDefault();
    const line = event.currentTarget;
    const widthOf = (selector) => document.querySelector(selector).getBoundingClientRect().width;
    const start = event.clientX;
    const before = widthOf(`.${name}`);
    const most = before + widthOf('main') - least.rest;
    let width = before;
    line.setPointerCapture(event.pointerId);
    line.onpointermove = ({ clientX }) => {
      const wanted = before + (right !== leftward() ? start - clientX : clientX - start);
      width = Math.round(Math.max(least[name], Math.min(most, wanted)));
      root.setProperty(variable(name), `${width}px`);
    };
    line.onlostpointercapture = () => {
      line.onpointermove = line.onlostpointercapture = null;
      if (width !== before) localStorage.setItem(name, width);
    };
  };
  const reset = () => {
    root.removeProperty(variable(name));
    localStorage.removeItem(name);
  };
  return <div class="divider" role="separator" aria-orientation="vertical" onPointerDown={onPointerDown} onDblClick={reset} />;
}
