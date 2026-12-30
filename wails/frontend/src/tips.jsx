// Shows every title in our own look, because the system's has no colors and no
// columns. The attribute stays the source, so screen readers know it, too.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Lines } from './parts.jsx';

export function Tips() {
  const [tip, setTip] = useState(null); // { text, x, y }
  const box = useRef();

  useEffect(() => {
    // What the mouse is on, and all around it that has a title. While it is
    // there, they lose their titles, or the system would show the outer one.
    let over = [], timer;
    const hush = () => { clearTimeout(timer); setTip(null); };
    const leave = () => {
      hush();
      changed.disconnect();
      for (const one of over) {
        if (one.dataset.tip) one.title ||= one.dataset.tip;
        delete one.dataset.tip;
      }
      over = [];
    };
    const take = (one) => { one.dataset.tip = one.title; one.removeAttribute('title'); };
    // The page has given one of them another title, or none: the old one is over.
    const changed = new MutationObserver((all) => {
      for (const { target } of all) take(target);
      changed.takeRecords(); // those were ours
      hush();
    });
    const enter = (event, delay = 500) => {
      const all = [];
      for (let one = event.target; one instanceof Element; one = one.parentElement) {
        if (one.title || one.dataset?.tip) all.push(one);
      }
      const [next] = all;
      if (next === over[0]) return;
      leave();
      if (!next) return;
      over = all;
      for (const one of over) {
        if (one.title) take(one);
        changed.observe(one, { attributeFilter: ['title'] });
      }
      const text = next.dataset.tip;
      const at = { x: event.clientX, y: event.clientY };
      const move = ({ clientX, clientY }) => Object.assign(at, { x: clientX, y: clientY });
      next.addEventListener('pointermove', move);
      timer = setTimeout(() => { next.removeEventListener('pointermove', move); setTip({ text, ...at }); }, delay);
    };
    // A click on a state says at once what it means.
    const click = (event) => { if (event.target.closest?.('.status')) { leave(); enter(event, 0); } };
    // The titles stay away as long as the mouse is there, or the system shows them.
    const hide = ['pointerdown', 'keydown', 'wheel', 'blur'];
    addEventListener('pointerover', enter);
    addEventListener('click', click);
    document.documentElement.addEventListener('pointerleave', leave);
    hide.forEach((name) => addEventListener(name, hush, true));
    return () => {
      removeEventListener('pointerover', enter);
      removeEventListener('click', click);
      document.documentElement.removeEventListener('pointerleave', leave);
      hide.forEach((name) => removeEventListener(name, hush, true));
    };
  }, []);

  useLayoutEffect(() => {
    if (!tip) return;
    box.current.showPopover(); // also above an open dialog
    // The lines are about equally long, but the box is still as wide as before.
    const text = document.createRange();
    text.selectNodeContents(box.current);
    const lines = [...text.getClientRects()];
    const widest = Math.max(...lines.map(({ right }) => right)) - Math.min(...lines.map(({ left }) => left));
    box.current.style.width = `${Math.ceil(widest) + 27}px`; // padding, border and a little air
    const { width, height } = box.current.getBoundingClientRect();
    const below = tip.y + 18 + height < innerHeight;
    box.current.style.left = `${Math.max(6, Math.min(tip.x + 10, innerWidth - width - 6))}px`;
    box.current.style.top = `${below ? tip.y + 18 : Math.max(6, tip.y - height - 8)}px`;
  }, [tip]);

  if (!tip) return null;
  // A name and then "Keys: what they do" become a heading and two columns.
  const [head, ...rest] = tip.text.split('\n');
  const keys = head.endsWith(':\t');
  return (
    <div class="tip" popover="manual" ref={box} aria-hidden="true">
      {!keys ? <Lines text={tip.text} /> : (
        <>
          <strong>{head}</strong>
          {rest.map((line) => {
            const at = line.search(/[:：]/) + 1;
            return <p key={line}><span>{line.slice(0, at)}</span><span>{line.slice(at).trim()}</span></p>;
          })}
        </>
      )}
    </div>
  );
}
