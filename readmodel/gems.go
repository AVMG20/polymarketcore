package readmodel

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/economy"
	"app/ledger"
	"app/support/jsjson"
)

// GemRanges are the periods of the gem stats.
var GemRanges = []string{"7d", "30d", "90d", "all"}

// GemHistoryKinds are the kinds of gem moves.
var GemHistoryKinds = []string{"welcome", "daily", "admin", "spend", "refund", "bounty"}

// GemStatsMaxDays: an all-time range longer than this is bucketed by week.
const GemStatsMaxDays = 120

// rangeDays is how many days a fixed range covers (today included), 0 for all time.
func rangeDays(r string) int {
	switch r {
	case "7d":
		return 7
	case "30d":
		return 30
	case "90d":
		return 90
	}

	return 0
}

func rangeFrom(r, today string) string {
	days := rangeDays(r)
	if days == 0 {
		return ""
	}

	return economy.AddDays(today, -(days - 1))
}

// kindSQL is the kind of a ledger row in SQL, so filters and groups agree with HistoryKind.
const kindSQL = `(case
	when t.category in ('welcome', 'daily', 'admin') then t.category
	when t.refund then 'refund'
	when t.amount < 0 then 'spend'
	when t.app_id is not null then 'bounty'
	else 'admin'
end)`

// HistoryKind is what a ledger row is, for labels.
func HistoryKind(category string, amount int, refund bool, appID *string) string {
	switch {
	case category == "welcome" || category == "daily" || category == "admin":
		return category
	case refund:
		return "refund"
	case amount < 0:
		return "spend"
	case appID != nil:
		return "bounty"
	}

	return "admin"
}

const tz = `'Europe/Amsterdam'`

// dayStart is Amsterdam midnight at the start of a YYYY-MM-DD day.
const dayStart = `(?::date::timestamp at time zone ` + tz + `)`

// GemHistoryItem is one ledger row.
type GemHistoryItem struct {
	ID           string      `json:"id"`
	Kind         string      `json:"kind"`
	Game         *string     `json:"game"`
	GameName     *string     `json:"gameName"`
	Amount       int         `json:"amount"`
	BalanceAfter int         `json:"balanceAfter"`
	Category     string      `json:"category"`
	Refund       bool        `json:"refund"`
	AppID        *string     `json:"appId"`
	Meta         jsjson.Raw  `json:"meta"`
	CreatedAt    jsjson.Time `json:"createdAt"`
}

// GemHistory is GET /api/gems/history.
type GemHistory struct {
	Items    []GemHistoryItem `json:"items"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Total    int              `json:"total"`
}

// HistoryFilter narrows the ledger.
type HistoryFilter struct {
	Range    string
	Dir      string
	Kind     string
	Game     string
	Before   string
	Page     int
	PageSize int
	Today    string
}

// History is the player's ledger, newest first, filtered; Total counts the matching rows.
func History(ctx context.Context, userID string, f HistoryFilter) (GemHistory, error) {
	page := f.Page
	if f.Before != "" || page == 0 {
		page = 1
	}
	size := f.PageSize
	if size == 0 {
		size = 25
	}
	today := f.Today
	if today == "" {
		today = economy.Day(time.Now())
	}
	where, args := []string{"t.user_id = ?"}, []any{userID}
	if from := rangeFrom(f.Range, today); f.Range != "" && from != "" {
		where, args = append(where, "t.created_at >= "+dayStart), append(args, from)
	}
	switch f.Dir {
	case "in":
		where = append(where, "t.amount > 0")
	case "out":
		where = append(where, "t.amount < 0")
	}
	if f.Kind != "" {
		where, args = append(where, kindSQL+" = ?"), append(args, f.Kind)
	}
	if f.Game != "" {
		where, args = append(where, "t.category = ?"), append(args, f.Game)
	}
	filter := strings.Join(where, " and ")
	listArgs := append([]any{}, args...)
	cursor := ""
	if f.Before != "" {
		// The cursor compares inside Postgres, so microsecond timestamps never lose precision.
		cursor = " and (t.created_at, t.id) < (select c.created_at, c.id from gem_transactions c where c.id = ? and c.user_id = ?)"
		listArgs = append(listArgs, f.Before, userID)
	}
	type row struct {
		ID           string
		Amount       int
		BalanceAfter int
		Category     string
		Refund       bool
		AppID        *string
		Meta         jsjson.Raw
		CreatedAt    time.Time
		GameName     *string
	}
	rows, err := db.Select[row](ctx, `select t.id, t.amount, t.balance_after, t.category, t.refund, t.app_id, t.meta::text as meta, t.created_at, g.name as game_name
		from gem_transactions t left join games g on g.slug = t.category
		where `+filter+cursor+` order by t.created_at desc, t.id desc limit ? offset ?`, append(listArgs, size, (page-1)*size)...)
	if err != nil {
		return GemHistory{}, err
	}
	total, err := db.SelectOne[int](ctx, `select count(*)::int from gem_transactions t where `+filter, args...)
	if err != nil {
		return GemHistory{}, err
	}
	items := make([]GemHistoryItem, len(rows))
	for i, r := range rows {
		var game *string
		if r.GameName != nil {
			game = &r.Category
		}
		items[i] = GemHistoryItem{ID: r.ID, Kind: HistoryKind(r.Category, r.Amount, r.Refund, r.AppID), Game: game, GameName: r.GameName,
			Amount: r.Amount, BalanceAfter: r.BalanceAfter, Category: r.Category, Refund: r.Refund, AppID: r.AppID, Meta: r.Meta,
			CreatedAt: jsjson.Time{Time: r.CreatedAt}}
	}

	return GemHistory{Items: items, Page: page, PageSize: size, Total: total}, nil
}

// GemTotals are a range's totals.
type GemTotals struct {
	In    int `json:"in"`
	Out   int `json:"out"`
	Net   int `json:"net"`
	Moves int `json:"moves"`
}

// GemBucket is one day (or week, from its Monday) of gem moves.
type GemBucket struct {
	Day     string `json:"day"`
	In      int    `json:"in"`
	Out     int    `json:"out"`
	Net     int    `json:"net"`
	Moves   int    `json:"moves"`
	Balance int    `json:"balance"`
}

// GemSource is gems in or out of one source in the range.
type GemSource struct {
	Kind      string  `json:"kind"`
	Direction string  `json:"direction"`
	Game      *string `json:"game"`
	GameName  *string `json:"gameName"`
	Amount    int     `json:"amount"`
	Moves     int     `json:"moves"`
}

// GemStats is GET /api/gems/stats.
type GemStats struct {
	Range        string      `json:"range"`
	From         string      `json:"from"`
	To           string      `json:"to"`
	Bucket       string      `json:"bucket"`
	Balance      int         `json:"balance"`
	StartBalance int         `json:"startBalance"`
	Totals       GemTotals   `json:"totals"`
	Buckets      []GemBucket `json:"buckets"`
	Sources      []GemSource `json:"sources"`
}

// Stats is the gem flow of a range: totals, one bucket per Amsterdam day (per
// week when an all-time range spans more than GemStatsMaxDays) with the
// closing balance, and where gems came from and went to.
func Stats(ctx context.Context, userID, rng, today string) (GemStats, error) {
	fixedFrom := rangeFrom(rng, today)
	start, startArgs := `'-infinity'::timestamptz`, []any{}
	if fixedFrom != "" {
		start, startArgs = dayStart, []any{fixedFrom}
	}
	inRange := "t.created_at >= " + start
	type summary struct {
		Balance      *int
		FirstDay     *string
		StartBalance int
		GemsIn       int
		GemsOut      int
		Moves        int
	}
	args := []any{userID}
	for range 4 {
		args = append(args, startArgs...)
	}
	s, err := db.SelectOne[summary](ctx, `select
			(select gems from "user" where id = ?) as balance,
			to_char(min((t.created_at at time zone `+tz+`)::date), 'YYYY-MM-DD') as first_day,
			coalesce(sum(t.amount) filter (where not (`+inRange+`)), 0)::int as start_balance,
			coalesce(sum(t.amount) filter (where `+inRange+` and t.amount > 0), 0)::int as gems_in,
			coalesce(-sum(t.amount) filter (where `+inRange+` and t.amount < 0), 0)::int as gems_out,
			(count(*) filter (where `+inRange+`))::int as moves
		from gem_transactions t where t.user_id = ?`, append(args, userID)...)
	if err != nil {
		return GemStats{}, err
	}
	if s.Balance == nil {
		return GemStats{}, ledger.ErrPlayerNotFound
	}

	from := fixedFrom
	if from == "" {
		from = today
		if s.FirstDay != nil && *s.FirstDay < today {
			from = *s.FirstDay
		}
	}
	bucket := "day"
	if economy.DaysBetween(from, today)+1 > GemStatsMaxDays {
		bucket = "week"
	}

	type bucketRow struct {
		Day     string
		GemsIn  int
		GemsOut int
		Moves   int
		Balance int
	}
	bucketArgs := append([]any{userID}, startArgs...)
	bucketArgs = append(bucketArgs, s.StartBalance, from, today)
	buckets, err := db.Select[bucketRow](ctx, `with moves as (
			select date_trunc('`+bucket+`', t.created_at at time zone `+tz+`)::date as bucket,
				coalesce(sum(t.amount) filter (where t.amount > 0), 0)::int as gems_in,
				coalesce(-sum(t.amount) filter (where t.amount < 0), 0)::int as gems_out,
				count(*)::int as moves
			from gem_transactions t
			where t.user_id = ? and `+inRange+`
			group by 1
		)
		select to_char(b.bucket, 'YYYY-MM-DD') as day,
			coalesce(m.gems_in, 0) as gems_in,
			coalesce(m.gems_out, 0) as gems_out,
			coalesce(m.moves, 0) as moves,
			(?::int + sum(coalesce(m.gems_in, 0) - coalesce(m.gems_out, 0)) over (order by b.bucket))::int as balance
		from generate_series(date_trunc('`+bucket+`', ?::date::timestamp), ?::date::timestamp, '1 `+bucket+`'::interval) as b(bucket)
		left join moves m on m.bucket = b.bucket::date
		order by b.bucket`, bucketArgs...)
	if err != nil {
		return GemStats{}, err
	}
	sourceArgs := append([]any{userID}, startArgs...)
	sources, err := db.Select[GemSource](ctx, `select src.kind, src.direction, src.game, g.name as game_name,
			sum(src.amount)::int as amount, count(*)::int as moves
		from (
			select `+kindSQL+` as kind,
				case when t.amount > 0 then 'in' else 'out' end as direction,
				case when `+kindSQL+` = 'spend' then t.category end as game,
				abs(t.amount) as amount
			from gem_transactions t
			where t.user_id = ? and `+inRange+`
		) src
		left join games g on g.slug = src.game
		group by src.kind, src.direction, src.game, g.name
		order by amount desc, src.kind, src.game`, sourceArgs...)
	if err != nil {
		return GemStats{}, err
	}

	stats := GemStats{Range: rng, From: from, To: today, Bucket: bucket, Balance: *s.Balance, StartBalance: s.StartBalance,
		Totals: GemTotals{In: s.GemsIn, Out: s.GemsOut, Net: s.GemsIn - s.GemsOut, Moves: s.Moves}, Buckets: make([]GemBucket, len(buckets)), Sources: sources}
	for i, b := range buckets {
		stats.Buckets[i] = GemBucket{Day: b.Day, In: b.GemsIn, Out: b.GemsOut, Net: b.GemsIn - b.GemsOut, Moves: b.Moves, Balance: b.Balance}
	}
	if stats.Sources == nil {
		stats.Sources = []GemSource{}
	}

	return stats, nil
}
