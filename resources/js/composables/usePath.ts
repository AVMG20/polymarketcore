/** The current page's path (without its query), for active links. */
export function usePath() {
    const page = usePage()
    return computed(() => page.url.split('?')[0]!.split('#')[0]!)
}
