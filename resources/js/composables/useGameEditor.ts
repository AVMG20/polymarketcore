import { isInlineSvg } from '#shared/game-icons'
import type { OwnedGame } from '#shared/types/api'
import type { UpdateOwnGamePayload } from '@/composables/useMyApps'

export type IconMode = 'lucide' | 'url' | 'svg'

const modeOf = (icon: string | null): IconMode => (!icon || icon.startsWith('lucide:') ? 'lucide' : isInlineSvg(icon) ? 'svg' : 'url')

/** The editable listing of a game: `form`, what changed against the saved game, and a preview of the result. */
export function useGameEditor(game: Ref<OwnedGame | null>) {
    const form = reactive({ name: '', tagline: '', description: '', playPath: '/', accent: '', cover: '', video: '' })
    const iconMode = ref<IconMode>('lucide')
    /** One value per mode, so switching back and forth loses nothing. */
    const icons = reactive<Record<IconMode, string>>({ lucide: '', url: '', svg: '' })
    const icon = computed(() => icons[iconMode.value].trim() || null)

    function reset() {
        const g = game.value
        if (!g) return
        Object.assign(form, { name: g.name, tagline: g.tagline ?? '', description: g.description ?? '', playPath: g.playPath, accent: g.accent ?? '', cover: g.cover ?? '', video: g.video ?? '' })
        iconMode.value = modeOf(g.icon)
        Object.assign(icons, { lucide: '', url: '', svg: '', [iconMode.value]: g.icon ?? '' })
    }

    /** Only the fields that differ from the saved game. */
    const changes = computed<UpdateOwnGamePayload>(() => {
        const g = game.value
        if (!g) return {}
        const next = {
            name: form.name.trim(),
            tagline: form.tagline.trim() || null,
            description: form.description.trim() ? form.description : null,
            playPath: form.playPath.trim(),
            accent: form.accent.trim() || null,
            cover: form.cover.trim() || null,
            video: form.video.trim() || null,
            icon: icon.value
        }
        return Object.fromEntries(Object.entries(next).filter(([key, value]) => value !== g[key as keyof typeof next]))
    })
    const dirty = computed(() => Object.keys(changes.value).length > 0)

    // Load another game, and take over saved values, but never throw away typing.
    watch(() => game.value?.slug, reset, { immediate: true })

    return { form, iconMode, icons, icon, changes, dirty, reset }
}
