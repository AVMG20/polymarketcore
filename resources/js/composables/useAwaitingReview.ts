/** How many apps wait for an admin (0 for players): the server sends it to admins with every page. */
export function useAwaitingReview() {
    const page = usePage()
    return computed(() => (page.props.awaitingReview as number | undefined) ?? 0)
}
