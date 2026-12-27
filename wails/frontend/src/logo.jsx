// The logo in the colors of the theme. A light runs through it while data moves.
import { useEffect, useState } from 'preact/hooks';

import scanner from './logo/scanner.svg?raw';
import still from './logo/still.svg?raw';
import word from './logo/word.svg?raw';

const themed = (svg) => ({ __html: svg.replaceAll('#f2eded', 'var(--text)').replaceAll('#0891d1', 'var(--accent)') });
const pictures = { scanner: themed(scanner), still: themed(still), word: themed(word) };

const calm = matchMedia('(prefers-reduced-motion: reduce)');

export function Logo({ moving }) {
  const [running, setRunning] = useState(false);
  useEffect(() => { if (moving && !calm.matches) setRunning(true); }, [moving]);
  return (
    <h1 class="logo" aria-label="Syncshell" onAnimationIteration={() => { if (!moving) setRunning(false); /* a lap is done */ }}>
      <span aria-hidden="true" dangerouslySetInnerHTML={running ? pictures.scanner : pictures.still} />
      <span aria-hidden="true" class="word" dangerouslySetInnerHTML={pictures.word} />
    </h1>
  );
}
