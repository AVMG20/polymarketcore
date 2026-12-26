/** Where a game stands, as its maker and admins see it. */
export type GameStatus = 'live' | 'review' | 'draft' | 'off' | 'retired'

export interface GameStatusInfo {
    label: string
    /** Who sees the game now, and why. */
    help: string
}

export const GAME_STATUS: Record<GameStatus, GameStatusInfo> = {
    live: { label: 'Live', help: 'Everyone can play it' },
    review: { label: 'In review', help: 'Visible to everyone once an admin verifies the app' },
    draft: { label: 'Draft', help: 'Hidden: only you and admins see it' },
    off: { label: 'Off', help: 'The app is disabled, so nobody can play it' },
    retired: { label: 'Retired', help: "No longer in the app's manifest" }
}

export function gameStatus(
    game: { visibility: 'draft' | 'public', retired?: boolean },
    app: { verified: boolean, status?: 'active' | 'disabled' }
): GameStatus {
    if (game.retired) return 'retired'
    if (app.status === 'disabled') return 'off'
    if (game.visibility === 'draft') return 'draft'
    return app.verified ? 'live' : 'review'
}

/** An app waits for an admin when it is on, unverified and has a public game. */
export function awaitsReview(app: { verified: boolean, status: 'active' | 'disabled', gameList: { visibility: 'draft' | 'public', retired: boolean }[] }): boolean {
    return app.gameList.some(g => gameStatus(g, app) === 'review')
}
