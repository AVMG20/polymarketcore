/** A game's trailer. `start` is where the preview on its card begins, in seconds. */
export type GameVideo = { kind: 'youtube', id: string, start: number } | { kind: 'file', src: string }

/** Reads the forms the hub accepts (`appurls.VideoURL`), null for anything else. */
export function parseGameVideo(video: string | null | undefined): GameVideo | null {
    let url: URL
    try {
        url = new URL(video ?? '')
    } catch {
        return null
    }
    if (url.protocol !== 'https:' && url.protocol !== 'http:') return null
    const host = url.hostname.replace(/^(www\.|m\.)/, '')
    let id: string | null | undefined
    if (host === 'youtu.be') id = url.pathname.replace(/^\/|\/$/g, '')
    else if (host === 'youtube.com' || host === 'youtube-nocookie.com') {
        id = url.pathname === '/watch' ? url.searchParams.get('v') : url.pathname.match(/^\/(?:embed|shorts|live)\/([^/]+)\/?$/)?.[1]
    } else return /\.(mp4|webm)$/i.test(url.pathname) ? { kind: 'file', src: url.href } : null
    if (!id || !/^[\w-]{11}$/.test(id)) return null
    return { kind: 'youtube', id, start: seconds(url.searchParams.get('t') ?? url.searchParams.get('start')) }
}

/** `90`, `90s` and `1m30s` are all 90. */
function seconds(t: string | null): number {
    const m = t?.match(/^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s?)?$/)
    return m ? Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Number(m[3] ?? 0) : 0
}

/**
 * The embed address, muted or browsers refuse to autoplay. A preview starts at `start` and has no controls; it doesn't loop,
 * as the playlist that needs adds previous and next buttons.
 */
export function youtubeEmbedUrl(video: { id: string, start: number }, options: { autoplay: boolean, preview?: boolean }): string {
    const params = new URLSearchParams({
        autoplay: options.autoplay ? '1' : '0',
        mute: '1',
        playsinline: '1',
        rel: '0',
        ...(options.preview ? { controls: '0', disablekb: '1', fs: '0', iv_load_policy: '3', start: String(video.start) } : { loop: '1', playlist: video.id })
    })
    return `https://www.youtube-nocookie.com/embed/${video.id}?${params}`
}
