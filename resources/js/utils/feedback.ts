import { Bug, Lightbulb, MessageSquare } from 'lucide-vue-next'
import type { Component } from 'vue'
import type { FeedbackKind } from '#shared/types/api'

/** What feedback can be about, in the order the form offers it. */
export const FEEDBACK_KINDS: { value: FeedbackKind, label: string, icon: Component, tone: string, placeholder: string }[] = [
    { value: 'bug', label: 'Bug', icon: Bug, tone: 'bg-destructive/12 text-destructive', placeholder: 'What went wrong, and what were you doing?' },
    { value: 'idea', label: 'Idea', icon: Lightbulb, tone: 'bg-star/20 text-star', placeholder: 'What would make the game better?' },
    { value: 'other', label: 'Other', icon: MessageSquare, tone: 'bg-primary/12 text-primary', placeholder: 'Tell the maker more' }
]

export const feedbackKind = (kind: FeedbackKind) => FEEDBACK_KINDS.find(k => k.value === kind) ?? FEEDBACK_KINDS[2]!
