import { describe, expect, it } from 'vite-plus/test'
import { parseGameVideo, youtubeEmbedUrl } from '#shared/game-video'

describe('game trailers', () => {
    it('reads every YouTube link form', () => {
        const id = 'cuH7JPnvHY0'
        for (const url of [`https://youtu.be/${id}`, `https://www.youtube.com/watch?v=${id}`, `https://m.youtube.com/shorts/${id}`, `https://www.youtube-nocookie.com/embed/${id}`]) {
            expect(parseGameVideo(url)).toEqual({ kind: 'youtube', id, start: 0 })
        }
    })

    it('reads start times', () => {
        expect(parseGameVideo('https://youtu.be/cuH7JPnvHY0?t=7')).toMatchObject({ start: 7 })
        expect(parseGameVideo('https://www.youtube.com/watch?v=cuH7JPnvHY0&t=1m30s')).toMatchObject({ start: 90 })
        expect(parseGameVideo('https://youtu.be/cuH7JPnvHY0?t=soon')).toMatchObject({ start: 0 })
    })

    it('reads video files and refuses the rest', () => {
        expect(parseGameVideo('https://cdn.x.com/trailer.mp4?v=2')).toEqual({ kind: 'file', src: 'https://cdn.x.com/trailer.mp4?v=2' })
        for (const url of [null, '', 'nope', 'javascript:alert(1)//.mp4', 'https://www.youtube.com/@avmg5388', 'https://youtube.com.evil.com/embed/cuH7JPnvHY0']) {
            expect(parseGameVideo(url)).toBeNull()
        }
    })

    it('starts only the card preview at the start time', () => {
        const video = { id: 'cuH7JPnvHY0', start: 7 }
        expect(youtubeEmbedUrl(video, { autoplay: true, preview: true })).toContain('start=7')
        expect(youtubeEmbedUrl(video, { autoplay: true })).not.toContain('start=')
    })
})
