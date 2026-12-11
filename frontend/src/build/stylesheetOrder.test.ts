import { describe, expect, it } from 'vitest';

import { stylesheetOrderProblem, stylesheetPieces } from './stylesheetOrder';

/** A page that loads the stylesheets of these pieces, in this order. */
function page(...pieces: string[]) {
  const links = pieces.map((piece) => `<link rel="stylesheet" crossorigin href="/assets/${piece}-Ab12Cd34.css">`);
  return `<!doctype html><html lang="ru"><head><script type="module" src="/assets/index-Ab12Cd34.js"></script>${links.join('')}</head><body></body></html>`;
}

describe('the order of the stylesheets of a built page', () => {
  it('is read from the links of the page, as the names of the pieces', () => {
    expect(stylesheetPieces(page('mantine', 'UserSelect', 'my-piece', 'index'))).toEqual(['mantine', 'UserSelect', 'my-piece', 'index']);
    expect(stylesheetPieces('<link rel="icon" href="/icons/favicon.svg"><link rel="stylesheet" href="/assets/mantine-CiZ2E27h.css">')).toEqual(['mantine']);
  });

  it('is right with the libraries in one piece and the app after them', () => {
    expect(stylesheetOrderProblem(page('react', 'mantine', 'UserSelect', 'index'))).toBeNull();
  });

  it('is wrong when a library imported later comes before the one it stands on', () => {
    expect(stylesheetOrderProblem(page('schedule', 'mantine', 'index'))).toMatch(
      /stand in the page as schedule, mantine, and are imported as mantine, schedule/,
    );
  });

  it('is wrong when the styles of the app come before those of a library', () => {
    expect(stylesheetOrderProblem(page('index', 'mantine'))).toMatch(/styles of the app stand in the page before those of a library/);
  });

  it('cannot be told of a page that says nothing about Mantine', () => {
    expect(stylesheetOrderProblem(page('index'))).toMatch(/does not say in this build which styles it loads/);
    expect(stylesheetOrderProblem('<!doctype html><html><head></head></html>')).toMatch(/does not say in this build which styles it loads/);
  });
});
