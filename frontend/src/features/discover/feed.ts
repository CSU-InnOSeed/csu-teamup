import type { Recruitment } from '../../shared/model'

export type Feed = { items: Recruitment[]; next_cursor?: string }
export type Results = Feed & { pages: number }

// Refresh from the head. Old cursors can skip rows after a team fills up or is published.
export async function readFeed(
  fetchPage: (cursor?: string) => Promise<Feed>,
  depth: number,
  previous?: Results,
): Promise<Results> {
  const teams = new Map(previous?.items.map((item) => [item.id, item]))
  let cursor = previous?.next_cursor
  let pages = previous?.pages ?? 0
  do {
    const page = await fetchPage(cursor)
    for (const team of page.items) teams.set(team.id, team)
    cursor = page.next_cursor
    pages++
  } while (cursor && pages < depth)
  return { items: Array.from(teams.values()), next_cursor: cursor, pages }
}
