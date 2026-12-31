package feature_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"app/registry"
	"app/tests"
)

type mcpThread struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Note    string `json:"closing_note"`
	MeToos  int    `json:"me_toos"`
	Replies any    `json:"replies"`
}

// agent is a player's coding agent, connected with their developer token.
type agent struct {
	t      *testing.T
	client *laraveltest.Client
}

func connect(t *testing.T, client *laraveltest.Client, ctx context.Context, userID string) agent {
	t.Helper()
	_, secret, err := registry.CreateToken(ctx, userID, "agent")
	tests.NoErr(t, err)

	return agent{t, client.WithToken(secret).WithHeader("Accept", "application/json, text/event-stream")}
}

func (a agent) rpc(method string, params any) json.RawMessage {
	a.t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	tests.NoErr(a.t, err)
	// PostBody, as PostJSON sends its own Accept.
	res := a.client.PostBody("/mcp", "application/json", body).AssertOK().JSON[struct {
		Result json.RawMessage `json:"result"`
		Error  any             `json:"error"`
	}]()
	if res.Error != nil {
		a.t.Fatalf("%s: %v", method, res.Error)
	}

	return res.Result
}

// call runs a tool; failed is the message of a tool error.
func (a agent) call[T any](name string, args map[string]any) (out T, failed string) {
	a.t.Helper()
	var result struct {
		IsError           bool `json:"isError"`
		StructuredContent T    `json:"structuredContent"`
		Content           []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	tests.NoErr(a.t, json.Unmarshal(a.rpc("tools/call", map[string]any{"name": name, "arguments": args}), &result))
	if result.IsError {
		return out, result.Content[0].Text
	}

	return result.StructuredContent, ""
}

type mcpThreads struct {
	Threads []mcpThread `json:"threads"`
}

func TestAnAgentReportsABugAndTheMakersAgentFixesIt(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	makerID, playerID := tests.CreatePlayer(t, ctx, 0), tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: makerID})
	maker, player, other := connect(t, client, ctx, makerID), connect(t, client, ctx, playerID), connect(t, client, ctx, tests.CreatePlayer(t, ctx, 0))

	made, failed := player.call[mcpThread]("give_feedback", map[string]any{"game": app.Game, "kind": "bug", "title": "It crashes", "text": strings.Repeat("a", 700)})
	tests.Equal(t, failed, "")
	_, failed = other.call[mcpThread]("me_too", map[string]any{"id": made.ID})
	tests.Equal(t, failed, "")

	list, _ := maker.call[mcpThreads]("list_feedback", nil)
	tests.Equal(t, len(list.Threads), 1, "on the maker's games")
	tests.Equal(t, list.Threads[0].MeToos, 1, "me toos")
	list, _ = player.call[mcpThreads]("list_feedback", nil)
	tests.Equal(t, len(list.Threads), 0, "the player makes no games")

	_, failed = other.call[mcpThread]("close_feedback", map[string]any{"id": made.ID, "outcome": "resolved"})
	tests.Equal(t, strings.HasPrefix(failed, "Only the author"), true, failed)
	_, failed = maker.call[mcpThread]("close_feedback", map[string]any{"id": made.ID})
	tests.Equal(t, strings.HasPrefix(failed, "Say how it ended"), true, failed)
	closed, failed := maker.call[mcpThread]("close_feedback", map[string]any{"id": made.ID, "outcome": "resolved", "note": "Update 2"})
	tests.Equal(t, failed+closed.Status+" "+closed.Note, "resolved Update 2")
	tests.Equal(t, inbox(t, client, ctx, playerID).Notifications[0].Kind, "resolved", "the player hears")

	list, _ = player.call[mcpThreads]("list_feedback", map[string]any{"by_me": true, "status": "all"})
	tests.Equal(t, list.Threads[0].Status, "resolved", "the player's own list")
}

func TestTheMCPServerFollowsTheSitesRules(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	hidden := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: owner, Visibility: "draft"})
	stranger := connect(t, client, ctx, tests.CreatePlayer(t, ctx, 0))

	made, failed := connect(t, client, ctx, owner).call[mcpThread]("give_feedback", map[string]any{"game": hidden.Game, "kind": "idea", "title": "x"})
	tests.Equal(t, failed, "")
	for tool, args := range map[string]map[string]any{
		"give_feedback":     {"game": hidden.Game, "kind": "idea", "title": "x"},
		"list_feedback":     {"game": hidden.Game},
		"get_feedback":      {"id": made.ID},
		"reply_to_feedback": {"id": made.ID, "text": "Hi"},
	} {
		_, failed := stranger.call[mcpThread](tool, args)
		tests.Equal(t, failed, "Game not found", tool)
	}
	client.PostJSON("/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}).AssertUnauthorized()
	tests.Equal(t, strings.Contains(string(stranger.rpc("tools/list", map[string]any{})), "close_feedback"), true, "tools")
}
