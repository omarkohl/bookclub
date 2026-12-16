import type { Book } from "./types";

export const BACKLOG_PAGE_SIZE = 20;

// Books the member added in this visit come first, so they can see them;
// the rest keep the server's shuffled order. A search shows title matches,
// then author matches, then description matches.
export function orderBacklog(
  backlog: Book[],
  search: string,
  addedIds: number[],
): Book[] {
  const q = search.trim().toLowerCase();
  if (!q) {
    const added = addedIds
      .map((id) => backlog.find((b) => b.id === id))
      .filter((b): b is Book => b !== undefined);
    return [...added, ...backlog.filter((b) => !addedIds.includes(b.id))];
  }
  const rank = (b: Book) => {
    if (b.title.toLowerCase().includes(q)) return 0;
    if (b.authors.toLowerCase().includes(q)) return 1;
    if (b.description?.toLowerCase().includes(q)) return 2;
    return -1;
  };
  return backlog
    .map((b) => ({ b, r: rank(b) }))
    .filter(({ r }) => r >= 0)
    .sort((x, y) => x.r - y.r)
    .map(({ b }) => b);
}
