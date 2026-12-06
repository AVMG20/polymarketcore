/** `path?redirect=<target>`, encoded the way the Nuxt router wrote it (slashes stay readable). */
export function withRedirect(path: string, target: string): string {
    return `${path}?redirect=${encodeURIComponent(target).replace(/%2F/g, '/')}`
}
