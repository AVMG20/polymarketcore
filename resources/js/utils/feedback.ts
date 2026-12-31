import { Bug, CircleCheck, CircleDashed, CircleSlash, Lightbulb, MessageSquare } from 'lucide-vue-next'
import type { Component } from 'vue'
import type { AppNotification, FeedbackKind, FeedbackOutcome } from '#shared/types/api'

/** What feedback can be about, in the order the form offers it. */
export const FEEDBACK_KINDS: { value: FeedbackKind, label: string, icon: Component, tone: string, placeholder: string }[] = [
    { value: 'bug', label: 'Bug', icon: Bug, tone: 'bg-destructive/12 text-destructive', placeholder: 'What went wrong, and what were you doing?' },
    { value: 'idea', label: 'Idea', icon: Lightbulb, tone: 'bg-star/20 text-star', placeholder: 'What would make the game better?' },
    { value: 'other', label: 'Other', icon: MessageSquare, tone: 'bg-primary/12 text-primary', placeholder: 'Tell the maker more' }
]

export const feedbackKind = (kind: FeedbackKind) => FEEDBACK_KINDS.find(k => k.value === kind) ?? FEEDBACK_KINDS[2]!

/** What an outcome is called: a bug gets fixed, an idea gets added. */
export const FEEDBACK_OUTCOMES: Record<FeedbackKind, Record<FeedbackOutcome, string>> = {
    bug: { resolved: 'Fixed', declined: "Won't fix" },
    idea: { resolved: 'Added', declined: 'Not planned' },
    other: { resolved: 'Resolved', declined: 'Not resolved' }
}

/** Where a thread stands, as a pill or a line shows it. */
export function feedbackStatus(thread: { kind: FeedbackKind, open: boolean, outcome: FeedbackOutcome | null }): { label: string, icon: Component, tone: string } {
    if (thread.open) return { label: 'Open', icon: CircleDashed, tone: 'bg-primary/12 text-primary' }
    if (thread.outcome === 'resolved') return { label: FEEDBACK_OUTCOMES[thread.kind].resolved, icon: CircleCheck, tone: 'bg-success/12 text-success' }
    return { label: thread.outcome ? FEEDBACK_OUTCOMES[thread.kind].declined : 'Closed', icon: CircleSlash, tone: 'bg-muted text-muted-foreground' }
}

const ENDINGS: Record<FeedbackKind, Record<FeedbackOutcome, string>> = {
    bug: { resolved: 'fixed your bug', declined: "won't fix your bug" },
    idea: { resolved: 'added your idea', declined: 'passed on your idea' },
    other: { resolved: 'resolved your feedback', declined: "closed your feedback, it won't be resolved" }
}

/** What a notification says after the name of who did it. */
export function notificationText(n: Pick<AppNotification, 'kind' | 'feedbackKind' | 'mine'>): string {
    switch (n.kind) {
        case 'feedback': return 'gave feedback'
        case 'reply': return 'replied'
        case 'broken': return 'says this is still broken'
        case 'reopened': return n.mine ? 'reopened your feedback' : 'reopened this'
        case 'closed': return n.mine ? 'closed your feedback' : 'closed a bug you have too'
        // Whoever isn't the author said "me too", which is for bugs only.
        default: return n.mine ? ENDINGS[n.feedbackKind][n.kind] : ENDINGS.bug[n.kind].replace('your bug', 'a bug you have too')
    }
}
