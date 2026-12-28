// The logo in the colors of the theme. A light runs through it while Down or
// Up is above zero. Both drawings have the same outline, so nothing jumps.
import scanner from './logo/scanner.svg?raw';
import still from './logo/still.svg?raw';
import word from './logo/word.svg?raw';

const pictures = {
  scanner: { __html: scanner }, still: { __html: still },
  word: { __html: word.replaceAll('fill="#f2eded"', 'class="sync"').replaceAll('fill="#0891d1"', 'class="shell"') },
};

const calm = matchMedia('(prefers-reduced-motion: reduce)');

export const Logo = ({ moving }) => (
  <h1 class="logo" aria-label="Syncshell, backend: Syncthing">
    <span aria-hidden="true" dangerouslySetInnerHTML={moving && !calm.matches ? pictures.scanner : pictures.still} />
    <span aria-hidden="true" class="words">
      <span class="word" dangerouslySetInnerHTML={pictures.word} />
      {/* As wide as the word, whatever font the system has. */}
      <svg class="backend" viewBox="0 0 104 8"><text x="0.5" y="6.6" textLength="103" lengthAdjust="spacingAndGlyphs">(BACKEND: SYNCTHING)</text></svg>
    </span>
  </h1>
);
