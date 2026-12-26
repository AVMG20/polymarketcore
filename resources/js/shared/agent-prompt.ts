/** What a player pastes into their coding agent to get a game on Polynux: short, the guide has the details. */
export function agentPrompt(hub: string, token: string): string {
    return `Add the game in this project to Polynux, the game hub at ${hub}.

1. Read ${hub}/developers.md and follow it from start to finish.
2. My developer token: ${token}
   Keep it out of the code and out of git.
3. Give the game a name, a one-line tagline, an icon and a cover image that make people want to play it.
4. Leave the game public. Only make it a draft if I ask for that.

When you're done, send me the game's page on Polynux and tell me what is left for me to do.`
}
