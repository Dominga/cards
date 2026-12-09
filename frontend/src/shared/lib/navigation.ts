/**
 * Leaves the single-page app for another address. Unlike a router navigation
 * it drops every in-memory state with the page. The state stored with the
 * address being left is dropped as well: browsers carry it over to the new entry.
 */
export function leaveFor(path: string): void {
  window.history.replaceState(null, '', window.location.href);
  window.location.replace(path);
}
