import type { GameSummary } from '#shared/types/api'

export type GameSectionKey = 'games' | 'yours'

export interface GameSection {
    key: GameSectionKey
    title: string
    note: string
    games: GameSummary[]
}

/**
 * Split the games returned by `/api/games` into what everyone sees and the
 * viewer's own games that aren't listed yet, keeping the incoming order within
 * each. Other makers' unlisted games arrive for admins only and are left out:
 * they have their own page, `/admin/apps`.
 */
export function groupGameSections(games: readonly GameSummary[], viewerId: string | null): GameSection[] {
    const listed: GameSummary[] = []
    const yours: GameSummary[] = []

    for (const g of games) {
        if (g.visibility === 'public' && g.app.verified) listed.push(g)
        else if (viewerId !== null && g.app.owner?.id === viewerId) yours.push(g)
    }

    return ([
        { key: 'games', title: 'Games', note: '', games: listed },
        { key: 'yours', title: 'Not listed yet', note: 'Only you and admins see these', games: yours }
    ] satisfies GameSection[]).filter(s => s.games.length > 0)
}
