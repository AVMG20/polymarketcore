/** A failed `apiFetch`: `data` is the hub's error body (`{ statusCode, statusMessage, … }`). */
export class ApiError extends Error {
    constructor(public statusCode: number, public data: { statusMessage?: string, message?: string } | null) {
        super(data?.statusMessage || data?.message || `Request failed with ${statusCode}`)
    }

    get status() {
        return this.statusCode
    }

    get statusMessage() {
        return this.data?.statusMessage
    }
}

export interface ApiOptions {
    method?: string
    body?: unknown
    query?: Record<string, string | number | boolean | null | undefined>
    responseType?: 'json' | 'text'
}

/**
 * The hub's session API (`/api/**`) with the signed-in player's cookie. JSON in
 * and out; throws an `ApiError` carrying the error body. Pass the response type
 * from `#shared/types/api`.
 */
export async function apiFetch<T>(url: string, opts: ApiOptions = {}): Promise<T> {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries(opts.query ?? {})) {
        if (value !== undefined && value !== null) params.set(key, String(value))
    }
    const target = params.size ? `${url}${url.includes('?') ? '&' : '?'}${params}` : url
    const res = await fetch(target, {
        method: opts.method ?? 'GET',
        headers: {
            Accept: opts.responseType === 'text' ? 'text/plain, */*' : 'application/json',
            ...(opts.body !== undefined ? { 'Content-Type': 'application/json' } : {})
        },
        body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
        credentials: 'same-origin'
    })
    if (!res.ok) {
        const data = await res.json().catch(() => null)
        throw new ApiError(res.status, data)
    }
    if (opts.responseType === 'text') return await res.text() as T
    const text = await res.text()
    return (text ? JSON.parse(text) : null) as T
}

/** HTTP status of a failed `apiFetch`, or undefined. */
export function apiErrorStatus(e: unknown): number | undefined {
    const err = e as { statusCode?: number, status?: number, response?: { status?: number } }
    return err?.statusCode ?? err?.status ?? err?.response?.status
}

/** A readable message for a failed `apiFetch` or auth call. */
export function apiErrorMessage(e: unknown, fallback = 'Something went wrong'): string {
    const err = e as {
        data?: { statusMessage?: string, message?: string } | null
        statusMessage?: string
        error?: { message?: string }
    }
    return err?.data?.statusMessage
        || err?.data?.message
        || err?.error?.message
        || err?.statusMessage
        || fallback
}
