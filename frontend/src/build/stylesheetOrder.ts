/*
 * The styles of the libraries in a page that was built. A library that is
 * imported later must come later in the page, where its rules stand on those
 * of the one before it: the calendar on the reset of a button that Mantine
 * core makes. The pieces of a bundle are not listed in the order of the
 * imports, so the build reads its own page and stops when they stand the
 * other way round.
 */

/** The pieces of the libraries, in the order in which `main.tsx` imports their styles. */
const LIBRARIES = ['react', 'mantine', 'schedule'];

/** The stylesheets of a page in its order, each as the name of the piece it comes from (`mantine-Ab12Cd34.css` is `mantine`). */
export function stylesheetPieces(html: string): string[] {
  const pieces: string[] = [];
  for (const [, attributes] of html.matchAll(/<link\b([^>]*)>/g)) {
    if (!/\brel="stylesheet"/.test(attributes)) continue;
    const name = /\bhref="[^"]*\/([^/]+?)-[A-Za-z0-9_-]{8}\.css"/.exec(attributes)?.[1];
    if (name) pieces.push(name);
  }
  return pieces;
}

/** What is wrong with the order of the stylesheets of a page, or null when it is right. */
export function stylesheetOrderProblem(html: string): string | null {
  const pieces = stylesheetPieces(html);
  if (!pieces.includes('mantine')) {
    return 'The page does not load a stylesheet called mantine-*.css: it does not say in this build which styles it loads.';
  }

  const libraries = pieces.filter((piece) => LIBRARIES.includes(piece));
  const imported = LIBRARIES.filter((piece) => libraries.includes(piece));
  if (libraries.join() !== imported.join()) {
    return `The styles of the libraries stand in the page as ${libraries.join(', ')}, and are imported as ${imported.join(', ')}. A library that is imported later must come later, where its rules stand on those of the one before it: what must come later belongs in one piece with what it stands on.`;
  }

  const firstOfApp = pieces.findIndex((piece) => !LIBRARIES.includes(piece));
  const lastLibrary = pieces.findLastIndex((piece) => LIBRARIES.includes(piece));
  if (firstOfApp !== -1 && lastLibrary > firstOfApp) {
    return `The styles of the app stand in the page before those of a library (${pieces.join(', ')}): the rules of the app would lose wherever both set the same property.`;
  }
  return null;
}
