import { describe, expect, it } from 'vite-plus/test'
import { checkImageUrl, checkRepoUrl, isGithubUrl, normalizeAppUrls, normalizeBaseUrl } from '#shared/app-urls'

const dev = { production: false }
const prod = { production: true }

describe('app URLs', () => {
    it('normalises base URLs', () => {
        expect(normalizeBaseUrl('https://Game.Example.com/play/', prod)).toEqual({ ok: true, url: 'https://game.example.com/play' })
        expect(normalizeBaseUrl('http://localhost:3300/', prod)).toEqual({ ok: true, url: 'http://localhost:3300' })
    })

    it('requires https in production except on localhost', () => {
        expect(normalizeBaseUrl('http://game.example.com', prod)).toMatchObject({ ok: false, error: expect.stringContaining('https') })
        expect(normalizeBaseUrl('http://game.example.com', dev)).toMatchObject({ ok: true })
        expect(normalizeBaseUrl('http://127.0.0.1:4000', prod)).toMatchObject({ ok: true })
    })

    it('rejects other schemes, credentials, queries and junk with a field name', () => {
        expect(normalizeBaseUrl('ftp://x.com', dev)).toMatchObject({ ok: false, error: expect.stringContaining('baseUrl') })
        expect(normalizeBaseUrl('https://u:p@x.com', dev)).toMatchObject({ ok: false })
        expect(normalizeBaseUrl('https://x.com/?a=1', dev)).toMatchObject({ ok: false })
        expect(normalizeBaseUrl('not a url', dev)).toMatchObject({ ok: false })
        expect(normalizeBaseUrl('', dev)).toMatchObject({ ok: false, error: 'baseUrl is required' })
    })

    it('defaults return prefixes to the base URL and keeps them on its origin', () => {
        expect(normalizeAppUrls('https://x.com/game', undefined, prod)).toEqual({ ok: true, baseUrl: 'https://x.com/game', returnUrlPrefixes: ['https://x.com/game/'] })
        expect(normalizeAppUrls('https://x.com', ['https://evil.com/'], prod))
            .toEqual({ ok: false, error: "returnUrlPrefixes[0] must share the app's baseUrl origin (https://x.com)" })
        expect(normalizeAppUrls('https://x.com', ['https://x.com', 'https://x.com/'], prod)).toMatchObject({ ok: true, returnUrlPrefixes: ['https://x.com/'] })
    })

    it('accepts https images (http only on localhost)', () => {
        expect(checkImageUrl('https://cdn.x.com/i.png?v=2', 'cover')).toMatchObject({ ok: true })
        expect(checkImageUrl('http://cdn.x.com/i.png', 'cover')).toMatchObject({ ok: false, error: expect.stringContaining('https') })
        expect(checkImageUrl('http://localhost:3300/i.png', 'icon')).toMatchObject({ ok: true })
        expect(checkImageUrl('javascript:alert(1)', 'icon')).toMatchObject({ ok: false })
    })

    it('accepts https repo URLs only, in any environment', () => {
        expect(checkRepoUrl('https://github.com/me/my-game')).toEqual({ ok: true, url: 'https://github.com/me/my-game' })
        expect(checkRepoUrl(' https://GitLab.com/me/game/-/tree/main?ref=x ')).toEqual({ ok: true, url: 'https://gitlab.com/me/game/-/tree/main?ref=x' })
        expect(checkRepoUrl('http://github.com/me/my-game')).toEqual({ ok: false, error: 'repoUrl must be an https URL like https://github.com/me/my-game' })
        expect(checkRepoUrl('http://localhost:3000/repo')).toMatchObject({ ok: false })
        expect(checkRepoUrl('javascript:alert(1)')).toMatchObject({ ok: false, error: expect.stringContaining('repoUrl') })
        expect(checkRepoUrl('git@github.com:me/my-game.git')).toMatchObject({ ok: false })
        expect(checkRepoUrl('https://u:p@github.com/me/x')).toMatchObject({ ok: false })
        expect(checkRepoUrl('https://github.com/me/x#readme')).toMatchObject({ ok: false })
        expect(checkRepoUrl('github.com/me/x')).toEqual({ ok: false, error: 'repoUrl must be an absolute URL like https://github.com/me/my-game' })
        expect(checkRepoUrl(`https://github.com/${'a'.repeat(500)}`)).toMatchObject({ ok: false, error: expect.stringContaining('500') })
    })

    it('tells GitHub repos apart', () => {
        expect(isGithubUrl('https://github.com/me/x')).toBe(true)
        expect(isGithubUrl('https://www.github.com/me/x')).toBe(true)
        expect(isGithubUrl('https://gitlab.com/me/x')).toBe(false)
        expect(isGithubUrl('https://github.com.evil.com/me/x')).toBe(false)
        expect(isGithubUrl('not a url')).toBe(false)
    })
})
