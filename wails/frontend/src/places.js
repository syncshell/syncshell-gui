// Back and forward, with the history of the web view. An entry is a page and
// what is chosen; choosing something else on the same page is no new entry.
import { useEffect, useRef, useState } from 'preact/hooks';

export function usePlaces(first, onStep) {
  const [place, setPlace] = useState({ page: first, selected: {}, at: 0 });
  const [end, setEnd] = useState(0); // the entry furthest forward
  const step = useRef();
  step.current = onStep;

  useEffect(() => {
    const onPop = ({ state }) => { if (state) { setPlace(state); step.current(); } };
    addEventListener('popstate', onPop);
    return () => removeEventListener('popstate', onPop);
  }, []);
  useEffect(() => history.replaceState(place, ''), [place]);

  const visit = (page, selected) => {
    const same = page === place.page && selected[page]?.last === place.selected[page]?.last;
    const next = { page, selected, at: same ? place.at : place.at + 1 };
    // The page that is left keeps what was chosen last.
    if (page !== place.page) {
      history.replaceState({ ...place, selected: { ...place.selected, [place.page]: selected[place.page] } }, '');
    }
    if (!same) { history.pushState(next, ''); setEnd(next.at); }
    setPlace(next);
  };
  return {
    page: place.page, selected: place.selected, visit,
    setSelected: (selected) => setPlace((old) => ({ ...old, selected })),
    back: place.at > 0 ? () => history.back() : undefined,
    forward: place.at < end ? () => history.forward() : undefined,
  };
}
