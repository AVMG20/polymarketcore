import { describe, expect, it } from 'vite-plus/test'
import { awaitsReview, gameStatus } from '#shared/game-status'

describe('gameStatus', () => {
    const on = { verified: true, status: 'active' as const }
    const fresh = { verified: false, status: 'active' as const }

    it('is live only for a public game of a verified app that is on', () => {
        expect(gameStatus({ visibility: 'public' }, on)).toBe('live')
        expect(gameStatus({ visibility: 'public' }, fresh)).toBe('review')
        expect(gameStatus({ visibility: 'public' }, { ...on, status: 'disabled' })).toBe('off')
    })

    it('calls a draft a draft, verified or not', () => {
        expect(gameStatus({ visibility: 'draft' }, on)).toBe('draft')
        expect(gameStatus({ visibility: 'draft' }, fresh)).toBe('draft')
    })

    it('puts retired first', () => {
        expect(gameStatus({ visibility: 'public', retired: true }, on)).toBe('retired')
    })
})

describe('awaitsReview', () => {
    const app = (visibility: 'draft' | 'public', extra = {}) => ({ verified: false, status: 'active' as const, gameList: [{ visibility, retired: false }], ...extra })

    it('needs a public game nobody verified yet', () => {
        expect(awaitsReview(app('public'))).toBe(true)
        expect(awaitsReview(app('draft'))).toBe(false)
        expect(awaitsReview(app('public', { verified: true }))).toBe(false)
        expect(awaitsReview(app('public', { status: 'disabled' }))).toBe(false)
        expect(awaitsReview(app('public', { gameList: [] }))).toBe(false)
    })
})
