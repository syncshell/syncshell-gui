// The same rules as core/files: letters in one piece beat letters with gaps,
// and the start of a word beats its middle.
function score(text, words) {
  let sum = 0;
  for (const word of words) {
    const at = text.indexOf(word);
    if (at === 0) sum += 400;
    else if (at > 0) sum += ' -_./'.includes(text[at - 1]) ? 300 : 200;
    else {
      let position = -1, start = -1;
      for (const letter of word) {
        position = text.indexOf(letter, position + 1);
        if (position < 0) return 0;
        if (start < 0) start = position;
      }
      if (position - start > 4 * word.length) return 0; // chance, not a match
      sum += Math.max(1, 60 - (position - start));
    }
  }
  return sum;
}

// Filters and sorts by how well they match. No query: all, as they are.
export function search(items, query, textOf) {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return items;
  return items
    .map((item) => ({ item, points: score(textOf(item).toLowerCase(), words) }))
    .filter(({ points }) => points > 0)
    .sort((a, b) => b.points - a.points)
    .map(({ item }) => item);
}
