import { describe, expect, it } from 'vite-plus/test'
import { groupGameSections } from '#shared/game-sections'
import type { GameSummary } from '#shared/types/api'

function game(overrides: Partial<GameSummary> & { slug: string, ownerId?: string | null, verified?: boolean }): GameSummary {
    const { ownerId = 'owner-1', verified = true, ...rest } = overrides
    return {
        name: rest.slug,
        tagline: null,
        description: null,
        playPath: '/',
        icon: null,
        cover: null,
        video: null,
        accent: null,
        position: 0,
        visibility: 'public',
        counts: verified && (rest.visibility ?? 'public') === 'public',
        offline: false,
        app: {
            id: `app-${rest.slug}`,
            name: rest.slug,
            origin: 'https://example.test',
            verified,
            repoUrl: null,
            owner: ownerId ? { id: ownerId, name: ownerId, image: null, emblem: null, prestige: 0 } : null
        },
        stars: [],
        maxStars: 0,
        me: null,
        createdAt: '2026-01-01T00:00:00.000Z',
        players: 0,
        playSeconds: 0,
        weekPlayers: 0,
        hot: false,
        playedAt: null,
        ...rest
    }
}

describe('groupGameSections', () => {
    const slugs = (games: GameSummary[], viewer: string | null) => groupGameSections(games, viewer).map(s => ({ key: s.key, slugs: s.games.map(g => g.slug) }))

    it("shows the viewer's drafts and unverified games apart from the listed ones", () => {
        expect(slugs([
            game({ slug: 'casino', ownerId: 'cylosix' }),
            game({ slug: 'my-new', ownerId: 'avmg', verified: false }),
            game({ slug: 'my-draft', ownerId: 'avmg', visibility: 'draft' })
        ], 'avmg')).toEqual([
            { key: 'games', slugs: ['casino'] },
            { key: 'yours', slugs: ['my-new', 'my-draft'] }
        ])
    })

    it("leaves out other makers' unlisted games, which only admins receive", () => {
        expect(slugs([
            game({ slug: 'casino' }),
            game({ slug: 'their-draft', ownerId: 'cylosix', visibility: 'draft' }),
            game({ slug: 'their-new', ownerId: 'cylosix', verified: false }),
            game({ slug: 'unowned-draft', ownerId: null, visibility: 'draft' })
        ], 'avmg')).toEqual([{ key: 'games', slugs: ['casino'] }])
    })

    it('has no own games when signed out', () => {
        expect(slugs([game({ slug: 'unowned', ownerId: null, visibility: 'draft' })], null)).toEqual([])
    })

    it('keeps the incoming order', () => {
        expect(slugs([game({ slug: 'b' }), game({ slug: 'a' })], null)).toEqual([{ key: 'games', slugs: ['b', 'a'] }])
    })
})
