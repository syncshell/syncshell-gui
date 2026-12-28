// The logo in the colors of the theme. A light runs through it while Down or
// Up is above zero. Both drawings have the same outline, so nothing jumps.
import scanner from './logo/scanner.svg?raw';
import still from './logo/still.svg?raw';
import word from './logo/word.svg?raw';

const pictures = {
  scanner: { __html: scanner }, still: { __html: still },
  word: { __html: word.replaceAll('#f2eded', 'var(--text)').replaceAll('#0891d1', 'var(--accent)') },
};

const calm = matchMedia('(prefers-reduced-motion: reduce)');

export const Logo = ({ moving }) => (
  <h1 class="logo" aria-label="Syncshell">
    <span aria-hidden="true" dangerouslySetInnerHTML={moving && !calm.matches ? pictures.scanner : pictures.still} />
    <span aria-hidden="true" class="word" dangerouslySetInnerHTML={pictures.word} />
  </h1>
);
