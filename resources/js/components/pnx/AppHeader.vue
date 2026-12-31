<script setup lang="ts">
import { Gamepad2, Gem, LogOut, MessageSquare, Moon, Settings, Shield, Sun, User, Users } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'

const { me, isAdmin } = useMe()
const review = useAwaitingReview()
const { signOut } = useAuthActions()
const colorMode = useColorMode()
const path = usePath()
const isDark = computed(() => colorMode.value === 'dark')
const toggleTheme = () => {
    colorMode.preference = isDark.value ? 'light' : 'dark'
}

const links = [
    { to: '/games', label: 'Games' },
    { to: '/leaderboard', label: 'Leaderboard' },
    { to: '/feed', label: 'Feed' }
]
const active = (to: string) => path.value === to || path.value.startsWith(`${to}/`)
</script>

<template>
    <header class="sticky top-0 z-40 border-b bg-background/85 pt-[env(safe-area-inset-top)] backdrop-blur">
        <div class="mx-auto flex h-14 max-w-6xl items-center gap-2 px-4 sm:gap-4">
            <Link href="/" class="flex items-center gap-1.5 font-display text-xl font-extrabold tracking-tight">
                <PnxLogo class="size-7" /><span :class="me ? 'max-sm:sr-only' : ''">Polynux</span>
            </Link>
            <nav v-if="me" class="ml-2 hidden items-center gap-1 text-sm md:flex" aria-label="Main">
                <Button
                    v-for="l in links"
                    :key="l.to"
                    :variant="active(l.to) ? 'secondary' : 'ghost'"
                    size="sm"
                    as-child
                >
                    <Link :href="l.to" :aria-current="active(l.to) ? 'page' : undefined">{{ l.label }}</Link>
                </Button>
            </nav>
            <div class="ml-auto flex min-w-0 items-center gap-1.5 sm:gap-2">
                <PnxSearch v-if="me" />
                <Button variant="ghost" size="icon" :class="me ? 'hidden md:inline-flex' : ''" aria-label="Toggle theme" @click="toggleTheme">
                    <ClientOnly>
                        <Sun v-if="isDark" class="size-4" />
                        <Moon v-else class="size-4" />
                        <template #fallback><Sun class="size-4" /></template>
                    </ClientOnly>
                </Button>
                <template v-if="me">
                    <Link href="/gems" data-pnx-wallet class="rounded-full" aria-label="Gem history"><PnxGemChip :amount="me.gems" /></Link>
                    <Link :href="`/players/${me.id}`" class="rounded-full" aria-label="Your profile"><PnxStarChip :count="me.stars" /></Link>
                    <PnxNotifications />
                    <DropdownMenu :modal="false">
                        <DropdownMenuTrigger as-child>
                            <button class="relative rounded-full outline-none focus-visible:ring-3 focus-visible:ring-ring/50" :aria-label="review ? `Account, ${review} to review` : 'Account'">
                                <PnxPlayerAvatar :name="me.name" :image="me.image" :emblem="me.emblem" :prestige="me.prestige" class="size-8" />
                                <span v-if="review" class="absolute -right-0.5 -top-0.5 size-3 rounded-full border-2 border-background bg-star" aria-hidden="true" />
                            </button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" class="w-56">
                            <DropdownMenuLabel>
                                <p class="flex min-w-0 items-center gap-1.5"><span class="truncate">{{ me.name }}</span><PnxPrestigeBadge :prestige="me.prestige" /></p>
                                <p class="text-xs font-normal text-muted-foreground">{{ me.title }}</p>
                            </DropdownMenuLabel>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem as-child>
                                <Link :href="`/players/${me.id}`"><User class="size-4" /> Profile</Link>
                            </DropdownMenuItem>
                            <DropdownMenuItem as-child>
                                <Link href="/gems"><Gem class="size-4" /> Gem history</Link>
                            </DropdownMenuItem>
                            <DropdownMenuItem as-child>
                                <Link href="/feedback"><MessageSquare class="size-4" /> My feedback</Link>
                            </DropdownMenuItem>
                            <DropdownMenuItem as-child>
                                <Link href="/settings"><Settings class="size-4" /> Settings</Link>
                            </DropdownMenuItem>
                            <DropdownMenuItem as-child>
                                <Link href="/settings/developer"><Gamepad2 class="size-4" /> My games</Link>
                            </DropdownMenuItem>
                            <template v-if="isAdmin">
                                <DropdownMenuSeparator />
                                <DropdownMenuLabel class="text-xs font-medium text-muted-foreground">Admin</DropdownMenuLabel>
                                <DropdownMenuItem as-child>
                                    <Link href="/admin/apps"><Shield class="size-4" /> Games <Badge v-if="review" class="tabular ml-auto">{{ review }}</Badge></Link>
                                </DropdownMenuItem>
                                <DropdownMenuItem as-child>
                                    <Link href="/admin/players"><Users class="size-4" /> Players</Link>
                                </DropdownMenuItem>
                            </template>
                            <DropdownMenuItem class="md:hidden" @select="toggleTheme">
                                <Sun v-if="isDark" class="size-4" /><Moon v-else class="size-4" /> {{ isDark ? 'Light mode' : 'Dark mode' }}
                            </DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem @select="signOut">
                                <LogOut class="size-4" /> Sign out
                            </DropdownMenuItem>
                        </DropdownMenuContent>
                    </DropdownMenu>
                </template>
                <template v-else>
                    <Button variant="ghost" size="sm" as-child><Link href="/login">Sign in</Link></Button>
                    <Button variant="chunky" size="sm" as-child><Link href="/register">Play free</Link></Button>
                </template>
            </div>
        </div>
    </header>
</template>
