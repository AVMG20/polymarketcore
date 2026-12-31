package mcp

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/feedback"
	"app/readmodel"
	"app/requests"
	"app/support/apierr"
	"app/support/jsjson"
)

type game struct {
	Slug    string  `json:"slug"`
	Name    string  `json:"name"`
	Tagline *string `json:"tagline"`
	Mine    bool    `json:"mine"`
	URL     string  `json:"url"`
}

type thread struct {
	ID     string `json:"id"`
	Game   string `json:"game"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Status string `json:"status"`
	Author string `json:"author"`
	// MeToos counts the other players with the same bug.
	MeToos    int         `json:"me_toos"`
	Replies   int         `json:"replies"`
	CreatedAt jsjson.Time `json:"created_at"`
	URL       string      `json:"url"`
}

type reply struct {
	Author    string      `json:"author"`
	Maker     bool        `json:"by_the_maker"`
	Text      string      `json:"text"`
	CreatedAt jsjson.Time `json:"created_at"`
}

type threadDetail struct {
	thread
	Note    string  `json:"closing_note,omitempty"`
	Replies []reply `json:"replies"`
}

type listGamesInput struct {
	Search string `json:"search,omitempty" jsonschema:"part of the game's name or slug"`
	Mine   bool   `json:"mine,omitempty" jsonschema:"only games the player made"`
}

type listFeedbackInput struct {
	Game   string `json:"game,omitempty" jsonschema:"a game's slug: the feedback on that game, whoever made it"`
	ByMe   bool   `json:"by_me,omitempty" jsonschema:"only what the player reported themselves"`
	Status string `json:"status,omitempty" jsonschema:"open (default), closed or all"`
	Kind   string `json:"kind,omitempty" jsonschema:"bug, idea or other"`
	Before string `json:"before,omitempty" jsonschema:"the id of the last thread you have, for the next page"`
}

type threadInput struct {
	ID string `json:"id" jsonschema:"the thread's id"`
}

type giveFeedbackInput struct {
	Game  string `json:"game" jsonschema:"the game's slug"`
	Kind  string `json:"kind" jsonschema:"bug, idea or other"`
	Title string `json:"title" jsonschema:"in one line, at most 120 characters"`
	Text  string `json:"text,omitempty" jsonschema:"the details in Markdown, at most 5000 characters. For a bug: what went wrong, what the player was doing and how to repeat it"`
}

type replyInput struct {
	ID   string `json:"id" jsonschema:"the thread's id"`
	Text string `json:"text" jsonschema:"the reply in Markdown, at most 5000 characters"`
}

type closeInput struct {
	ID      string `json:"id" jsonschema:"the thread's id"`
	Outcome string `json:"outcome,omitempty" jsonschema:"resolved (the bug is fixed, the idea is in the game) or declined (it won't be). Required for the maker; leave it out when the player closes their own report on someone else's game"`
	Note    string `json:"note,omitempty" jsonschema:"one or two plain sentences for whoever reported it, such as what changed or why not. At most 1000 characters"`
}

type meTooInput struct {
	ID   string `json:"id" jsonschema:"the thread's id"`
	Undo bool   `json:"undo,omitempty" jsonschema:"take it back"`
}

func reads(name, description string) *mcp.Tool {
	return &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}
}

func writes(name, description string) *mcp.Tool {
	return &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}}
}

func (c *caller) addTools(server *mcp.Server) {
	tool(server, c, reads("list_games", "The games on Polynux, most popular first, with the slug the other tools take."), c.listGames)
	tool(server, c, reads("list_feedback", "Feedback threads, newest first, 30 at a time. Without game or by_me: everything on the games the player made. Long texts are cut and replies left out; get_feedback has both."), c.listFeedback)
	tool(server, c, reads("get_feedback", "One feedback thread with its full text and every reply."), c.getFeedback)
	tool(server, c, writes("give_feedback", "Report a bug, an idea or something else on a game. The maker is notified. Check list_feedback for the same report first."), c.giveFeedback)
	tool(server, c, writes("reply_to_feedback", "Reply to a thread, for example to ask how to repeat a bug. Everyone in the thread is notified."), c.reply)
	tool(server, c, writes("close_feedback", "Close a thread with how it ended. Whoever reported it, or has the same bug, is notified with the note, so a separate reply isn't needed. Only close a bug as resolved when the fix is live."), c.close)
	tool(server, c, writes("reopen_feedback", "Open a closed thread again, for example when a fix didn't work. For its author and the maker."), c.reopen)
	tool(server, c, writes("me_too", "Say the player has the same bug as an open thread. They are notified when it is fixed."), c.meToo)
}

func (c *caller) listGames(in listGamesInput) (any, error) {
	found, err := readmodel.Games(c.ctx, c.player, readmodel.GameFilter{OwnerID: map[bool]string{true: c.player.ID}[in.Mine]})
	if err != nil {
		return nil, err
	}
	search := strings.ToLower(strings.TrimSpace(in.Search))
	games := []game{}
	for _, g := range found {
		if !strings.Contains(strings.ToLower(g.Name+" "+g.Slug), search) {
			continue
		}
		games = append(games, game{Slug: g.Slug, Name: g.Name, Tagline: g.Tagline, Mine: g.App.Owner != nil && g.App.Owner.ID == c.player.ID, URL: c.hub + "/games/" + url.PathEscape(g.Slug)})
	}

	return map[string]any{"games": games}, nil
}

func (c *caller) listFeedback(in listFeedbackInput) (any, error) {
	status := cmp.Or(in.Status, "open")
	if !slices.Contains([]string{"open", "closed", "all"}, status) {
		return nil, apierr.BadRequest("status must be 'open', 'closed' or 'all'")
	}
	if in.Kind != "" && !slices.Contains(feedback.Kinds, in.Kind) {
		return nil, apierr.BadRequest("kind must be 'bug', 'idea' or 'other'")
	}
	filter := feedback.Filter{Game: in.Game, Kind: in.Kind, Before: in.Before, OnOwnGames: in.Game == "" && !in.ByMe}
	if status != "all" {
		filter.Status = status
	}
	if in.ByMe {
		filter.Author = c.player.ID
	}
	if in.Game != "" {
		if _, err := readmodel.VisibleGame(c.ctx, c.player, in.Game); err != nil {
			return nil, err
		}
	}
	page, err := feedback.Search(c.ctx, c.player, filter)
	if err != nil {
		return nil, err
	}
	threads := make([]thread, len(page.Threads))
	for i, t := range page.Threads {
		threads[i] = thread{ID: t.ID, Game: t.Game.Slug, Kind: t.Kind, Title: t.Title, Text: t.Excerpt, Status: statusOf(t.Open, t.Outcome), Author: t.Author.Name,
			MeToos: t.MeToos, Replies: t.Replies, CreatedAt: t.CreatedAt, URL: c.threadURL(t.Game.Slug, t.ID)}
	}

	return map[string]any{"threads": threads, "more": page.More}, nil
}

func (c *caller) getFeedback(in threadInput) (any, error) {
	return c.onThread(in.ID, func(slug string) (feedback.Detail, error) { return feedback.Find(c.ctx, c.player, slug, in.ID) })
}

func (c *caller) giveFeedback(in giveFeedbackInput) (any, error) {
	parsed, err := requests.ParseNewFeedback(map[string]any{"kind": in.Kind, "title": in.Title, "body": in.Text})
	if err != nil {
		return nil, err
	}
	detail, err := feedback.Give(c.ctx, c.player, in.Game, parsed)
	if err != nil {
		return nil, err
	}

	return c.detail(detail), nil
}

func (c *caller) reply(in replyInput) (any, error) {
	body, err := requests.ParseFeedbackReply(map[string]any{"body": in.Text})
	if err != nil {
		return nil, err
	}

	return c.onThread(in.ID, func(slug string) (feedback.Detail, error) { return feedback.Answer(c.ctx, c.player, slug, in.ID, body) })
}

func (c *caller) close(in closeInput) (any, error) {
	body := map[string]any{"open": false, "note": in.Note}
	if in.Outcome != "" {
		body["outcome"] = in.Outcome
	}
	change, err := requests.ParseFeedbackChange(body)
	if err != nil {
		return nil, err
	}

	return c.onThread(in.ID, func(slug string) (feedback.Detail, error) {
		current, err := feedback.Find(c.ctx, c.player, slug, in.ID)
		if err != nil {
			return current, err
		}
		if current.CanResolve && change.Outcome == "" {
			return current, apierr.BadRequest("Say how it ended: outcome must be 'resolved' or 'declined'")
		}
		if !current.Open {
			return current, apierr.BadRequest("This feedback is already closed")
		}

		return feedback.Update(c.ctx, c.player, slug, in.ID, change)
	})
}

func (c *caller) reopen(in threadInput) (any, error) {
	return c.onThread(in.ID, func(slug string) (feedback.Detail, error) {
		return feedback.Update(c.ctx, c.player, slug, in.ID, feedback.Change{Open: true})
	})
}

func (c *caller) meToo(in meTooInput) (any, error) {
	return c.onThread(in.ID, func(slug string) (feedback.Detail, error) {
		return feedback.MeToo(c.ctx, c.player, slug, in.ID, !in.Undo)
	})
}

func (c *caller) onThread(id string, run func(slug string) (feedback.Detail, error)) (any, error) {
	slug, err := feedback.Locate(c.ctx, id)
	if err != nil {
		return nil, err
	}
	detail, err := run(slug)
	if err != nil {
		return nil, err
	}

	return c.detail(detail), nil
}

func (c *caller) detail(d feedback.Detail) threadDetail {
	out := threadDetail{Replies: make([]reply, len(d.Replies))}
	out.thread = thread{ID: d.Post.ID, Game: d.Game.Slug, Kind: d.Kind, Title: d.Title, Text: d.Post.Body, Status: statusOf(d.Open, nil), Author: d.Post.Author.Name,
		MeToos: d.MeToos, CreatedAt: d.Post.CreatedAt, URL: c.threadURL(d.Game.Slug, d.Post.ID)}
	if d.Closing != nil {
		out.Status, out.Note = statusOf(false, d.Closing.Outcome), d.Closing.Note
	}
	for i, r := range d.Replies {
		out.Replies[i] = reply{Author: r.Author.Name, Maker: r.Maker, Text: r.Body, CreatedAt: r.CreatedAt}
	}

	return out
}

func statusOf(open bool, outcome *string) string {
	switch {
	case open:
		return "open"
	case outcome != nil:
		return *outcome
	}

	return "closed"
}

func (c *caller) threadURL(slug, id string) string {
	return c.hub + "/games/" + url.PathEscape(slug) + "/feedback/" + url.PathEscape(id)
}

func (c *caller) addPrompts(server *mcp.Server) {
	server.AddPrompt(&mcp.Prompt{
		Name: "fix_feedback", Title: "Fix the feedback on my games", Description: "Go through the open feedback on your games, fix it and close it.",
		Arguments: []*mcp.PromptArgument{{Name: "game", Description: "a game's slug, for just that game"}},
	}, func(_ context.Context, r *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		which := "my Polynux games (list_feedback without arguments)"
		if slug := r.Params.Arguments["game"]; slug != "" {
			which = "my Polynux game " + slug
		}
		text := `Go through the open feedback on ` + which + ` that belongs to the code in this project.

1. List it all and read each thread. Bugs first, those with the most me_toos before the rest.
2. Check each bug in the code. Fix what is really broken, and build ideas only when they are small and clearly fit the game.
3. Ask me before anything bigger, and tell me which ones you would decline and why.
4. Show me what you changed. Once I say the fixes are live, close each thread with close_feedback and a short note for the player who reported it.`

		return &mcp.GetPromptResult{Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}}}, nil
	})
}
