/**
 * Light or dark, dark by default, remembered per browser under the key the
 * Nuxt hub's color-mode module used, so players keep their choice.
 */
const KEY = 'nuxt-color-mode'
const preference = ref<'light' | 'dark' | 'system'>(read())

function read(): 'light' | 'dark' | 'system' {
    try {
        const stored = localStorage.getItem(KEY)
        if (stored === 'light' || stored === 'dark' || stored === 'system') return stored
    } catch {
        // storage blocked
    }
    return 'dark'
}

function resolved(): 'light' | 'dark' {
    if (preference.value !== 'system') return preference.value
    return matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

const value = ref<'light' | 'dark'>(resolved())

watch(preference, (next) => {
    try {
        localStorage.setItem(KEY, next)
    } catch {
        // storage blocked: the choice lasts until the tab closes
    }
    value.value = resolved()
    document.documentElement.classList.toggle('dark', value.value === 'dark')
    document.documentElement.classList.toggle('light', value.value === 'light')
})

export function useColorMode() {
    return reactive({
        value: computed(() => value.value),
        preference: computed({ get: () => preference.value, set: v => (preference.value = v) })
    })
}
