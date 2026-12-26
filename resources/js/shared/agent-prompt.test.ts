import { expect, it } from 'vite-plus/test'
import { agentPrompt } from '#shared/agent-prompt'

it('points the agent at the guide with the token, and asks for a public game', () => {
    const prompt = agentPrompt('https://hub.test', 'pnxd_abc')
    expect(prompt).toContain('https://hub.test/developers.md')
    expect(prompt).toContain('pnxd_abc')
    expect(prompt).toContain('Leave the game public')
})
