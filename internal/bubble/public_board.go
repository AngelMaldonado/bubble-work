package bubble

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/AngelMaldonado/bubble-work/internal/fury"
	"github.com/AngelMaldonado/bubble-work/internal/heat"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Per-team Public Board.
//
// A shared team's lead may enable a read-only public board for that team: a
// live, derived snapshot of its active projects (`GET /api/public/board`,
// authenticated by a team-scoped `pb_` Bearer token) and, enabled by default,
// a standalone web view (`/public/<token>`).
//
// Nothing derived is stored, and neither configuring nor polling a public board
// writes to `events` or warms anything. Personal teams can never enable one.

const publicBoardPrefix = "pb_"

var (
	publicBoardBandOrder    = []string{string(heat.Hot), string(heat.Dormant), string(heat.Rip), string(heat.Closed)}
	defaultPublicBoardBands = []string{string(heat.Hot), string(heat.Dormant)}
)

// PublicBoardWorkspace is one project listed in the Settings exclusion picker.
type PublicBoardWorkspace struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// PublicBoardConfigView is a team's public board settings as a lead reads or
// saves them. `Token` and `PublicViewURL` carry the plain token ONLY when a
// token was just issued (first enable or rotate).
type PublicBoardConfigView struct {
	Team               string                 `json:"team"`
	Enabled            bool                   `json:"enabled"`
	PublicView         bool                   `json:"public_view"`
	HasToken           bool                   `json:"has_token"`
	TokenPrefix        string                 `json:"token_prefix,omitempty"`
	Token              string                 `json:"token,omitempty"`
	Bands              []string               `json:"bands"`
	ExcludedWorkspaces []string               `json:"excluded_workspaces"`
	IncludeEmpty       bool                   `json:"include_empty"`
	ShowOwners         bool                   `json:"show_owners"`
	ShowFury           bool                   `json:"show_fury"`
	LastUsedAt         string                 `json:"last_used_at,omitempty"`
	Endpoint           string                 `json:"endpoint"`
	PublicViewURL      string                 `json:"public_view_url,omitempty"`
	Workspaces         []PublicBoardWorkspace `json:"workspaces"`
	MatchingCount      int                    `json:"matching_count"`
}

// PublicBoardSnapshot is the live read-only JSON payload served at
// `GET /api/public/board`.
type PublicBoardSnapshot struct {
	Team       PublicBoardTeam      `json:"team"`
	At         string               `json:"at"`
	PublicView bool                 `json:"public_view"`
	Cycle      *flow.Period         `json:"cycle,omitempty"`
	Tuning     heat.Tuning          `json:"tuning"`
	Projects   []PublicBoardProject `json:"projects"`
}

// PublicBoardTeam identifies the team owning the board.
type PublicBoardTeam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PublicBoardProject is one active project tile derived from the team's board.
type PublicBoardProject struct {
	ID     string              `json:"id"`
	Slug   string              `json:"slug"`
	Name   string              `json:"name"`
	Band   heat.Lifecycle      `json:"band"`
	Score  float64             `json:"score"`
	WarmAt string              `json:"warm_at,omitempty"`
	At     string              `json:"at,omitempty"`
	Mascot *PublicBoardMascot  `json:"mascot,omitempty"`
	Counts PublicBoardCounts   `json:"counts"`
	Owners []PublicBoardPerson `json:"owners,omitempty"`
	Fury   *PublicBoardFury    `json:"fury,omitempty"`
}

// PublicBoardMascot carries full PNG URLs for a project's chosen mascot.
type PublicBoardMascot struct {
	Current  string            `json:"current"`
	Base     string            `json:"base"`
	Variants map[string]string `json:"variants"`
}

// PublicBoardCounts summarizes open work in a project.
type PublicBoardCounts struct {
	HotBubbles  int `json:"hot_bubbles"`
	OpenBubbles int `json:"open_bubbles"`
	OpenThreads int `json:"open_threads"`
}

// PublicBoardPerson is a person's display identity (never an email address).
type PublicBoardPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PublicBoardFury is the highest active fury level on a project.
type PublicBoardFury struct {
	Level int    `json:"level"`
	Mood  string `json:"mood"`
	Color string `json:"color"`
	Blink bool   `json:"blink"`
}

type publicBoardGetIn struct {
	Team string `json:"team"`
}

// PublicBoardSaveIn is the partial update accepted by `PUT /api/teams/{team}/public-board`.
type PublicBoardSaveIn struct {
	Team               string    `json:"team"`
	Enabled            *bool     `json:"enabled,omitempty"`
	PublicView         *bool     `json:"public_view,omitempty"`
	Bands              *[]string `json:"bands,omitempty"`
	ExcludedWorkspaces *[]string `json:"excluded_workspaces,omitempty"`
	IncludeEmpty       *bool     `json:"include_empty,omitempty"`
	ShowOwners         *bool     `json:"show_owners,omitempty"`
	ShowFury           *bool     `json:"show_fury,omitempty"`
}

func init() {
	Declare(Op[publicBoardGetIn, PublicBoardConfigView]{
		Routes: []string{"GET /api/teams/{team}/public-board"},
		Run: func(c Ctx, in publicBoardGetIn) (PublicBoardConfigView, error) {
			return GetPublicBoardConfig(c.App, c.Auth, in.Team, c.Base, c.Now)
		},
	})
	Declare(Op[PublicBoardSaveIn, PublicBoardConfigView]{
		Routes: []string{"PUT /api/teams/{team}/public-board"},
		Run: func(c Ctx, in PublicBoardSaveIn) (PublicBoardConfigView, error) {
			return SavePublicBoardConfig(c.App, c.Auth, in, c.Base, c.Now)
		},
	})
	Declare(Op[publicBoardGetIn, PublicBoardConfigView]{
		Routes: []string{"POST /api/teams/{team}/public-board/rotate"},
		Run: func(c Ctx, in publicBoardGetIn) (PublicBoardConfigView, error) {
			return RotatePublicBoardToken(c.App, c.Auth, in.Team, c.Base, c.Now)
		},
	})
}

func newPublicBoardToken() (plain, hash, prefix string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", "", err
	}
	plain = publicBoardPrefix + base64.RawURLEncoding.EncodeToString(b)
	return plain, hashToken(plain), tokenPrefixOf(plain), nil
}

func tokenPrefixOf(plain string) string {
	want := len(publicBoardPrefix) + 6
	if len(plain) <= want {
		return plain
	}
	return plain[:want]
}

func normalizePublicBoardBands(in []string) ([]string, error) {
	allowed := map[string]bool{}
	for _, b := range in {
		b = strings.TrimSpace(strings.ToLower(b))
		if b == "" {
			continue
		}
		if !slices.Contains(publicBoardBandOrder, b) {
			return nil, Invalid(i18n.Errorf("unknown band %q: use hot, dormant, rip or closed", b))
		}
		allowed[b] = true
	}
	out := make([]string, 0, len(allowed))
	for _, b := range publicBoardBandOrder {
		if allowed[b] {
			out = append(out, b)
		}
	}
	return out, nil
}

func publicBoardRow(app core.App, teamID string) *core.Record {
	r, err := app.FindFirstRecordByData("team_public_boards", "team", teamID)
	if err != nil {
		return nil
	}
	return r
}

func publicBoardBandsOf(r *core.Record) []string {
	if r == nil {
		return append([]string{}, defaultPublicBoardBands...)
	}
	var raw []string
	_ = r.UnmarshalJSONField("bands", &raw)
	if raw == nil {
		return append([]string{}, defaultPublicBoardBands...)
	}
	bands, err := normalizePublicBoardBands(raw)
	if err != nil {
		return append([]string{}, defaultPublicBoardBands...)
	}
	return bands
}

func publicBoardExcludedOf(r *core.Record) []string {
	if r == nil {
		return []string{}
	}
	var raw []string
	_ = r.UnmarshalJSONField("excluded_workspaces", &raw)
	if raw == nil {
		return []string{}
	}
	return raw
}

func guardPublicBoardTeam(app core.App, auth *core.Record, teamRef string) (*core.Record, error) {
	g := Act(app, auth).Team(teamRef).Lead(i18n.Errorf("only a lead of the team configures its public board"))
	if err := g.Err(); err != nil {
		return nil, err
	}
	team, err := app.FindRecordById("teams", g.TeamID())
	if err != nil {
		return nil, ErrDenied
	}
	if team.GetBool("personal") {
		return nil, Invalid(i18n.Errorf("a personal team cannot have a public board"))
	}
	return team, nil
}

func newPublicBoardRecord(app core.App, teamID string) (*core.Record, error) {
	col, err := app.FindCollectionByNameOrId("team_public_boards")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("team", teamID)
	r.Set("enabled", false)
	r.Set("public_view", true)
	r.Set("bands", defaultPublicBoardBands)
	r.Set("excluded_workspaces", []string{})
	r.Set("include_empty", false)
	r.Set("show_owners", true)
	r.Set("show_fury", true)
	return r, nil
}

func teamWorkspaceList(app core.App, teamID string) ([]PublicBoardWorkspace, map[string]bool) {
	rows, err := app.FindRecordsByFilter("workspaces", "team = {:t}", "name", 0, 0, dbx.Params{"t": teamID})
	if err != nil {
		return []PublicBoardWorkspace{}, map[string]bool{}
	}
	out := make([]PublicBoardWorkspace, 0, len(rows))
	ids := make(map[string]bool, len(rows))
	for _, ws := range rows {
		out = append(out, PublicBoardWorkspace{ID: ws.Id, Slug: ws.GetString("slug"), Name: ws.GetString("name")})
		ids[ws.Id] = true
	}
	return out, ids
}

func buildPublicBoardConfigView(app core.App, team *core.Record, r *core.Record, base, plainToken string, now time.Time) PublicBoardConfigView {
	workspaces, validIDs := teamWorkspaceList(app, team.Id)
	excluded := []string{}
	for _, id := range publicBoardExcludedOf(r) {
		if validIDs[id] {
			excluded = append(excluded, id)
		}
	}
	base = strings.TrimRight(base, "/")
	view := PublicBoardConfigView{
		Team:               team.Id,
		Enabled:            false,
		PublicView:         true,
		Bands:              append([]string{}, defaultPublicBoardBands...),
		ExcludedWorkspaces: excluded,
		IncludeEmpty:       false,
		ShowOwners:         true,
		ShowFury:           true,
		Endpoint:           base + "/api/public/board",
		Workspaces:         workspaces,
	}
	if r != nil {
		view.Enabled = r.GetBool("enabled")
		view.PublicView = r.GetBool("public_view")
		view.HasToken = r.GetString("token_hash") != ""
		view.TokenPrefix = r.GetString("token_prefix")
		view.Bands = publicBoardBandsOf(r)
		view.IncludeEmpty = r.GetBool("include_empty")
		view.ShowOwners = r.GetBool("show_owners")
		view.ShowFury = r.GetBool("show_fury")
		view.LastUsedAt = r.GetString("last_used_at")
	}
	if plainToken != "" {
		view.Token = plainToken
		view.PublicViewURL = base + "/public/" + plainToken
	}
	if snap, err := computePublicBoard(app, team, view.Bands, excluded, view.IncludeEmpty, false, false, view.PublicView, base, InstanceLang(app), now); err == nil {
		view.MatchingCount = len(snap.Projects)
	}
	return view
}

// GetPublicBoardConfig returns a shared team's public board configuration.
func GetPublicBoardConfig(app core.App, auth *core.Record, teamRef, base string, now time.Time) (PublicBoardConfigView, error) {
	team, err := guardPublicBoardTeam(app, auth, teamRef)
	if err != nil {
		return PublicBoardConfigView{}, err
	}
	return buildPublicBoardConfigView(app, team, publicBoardRow(app, team.Id), base, "", now), nil
}

// SavePublicBoardConfig updates a shared team's public board configuration.
// Enabling for the first time issues a token and returns it once.
func SavePublicBoardConfig(app core.App, auth *core.Record, in PublicBoardSaveIn, base string, now time.Time) (PublicBoardConfigView, error) {
	team, err := guardPublicBoardTeam(app, auth, in.Team)
	if err != nil {
		return PublicBoardConfigView{}, err
	}
	r := publicBoardRow(app, team.Id)
	if r == nil {
		r, err = newPublicBoardRecord(app, team.Id)
		if err != nil {
			return PublicBoardConfigView{}, err
		}
	}
	if in.Enabled != nil {
		r.Set("enabled", *in.Enabled)
	}
	if in.PublicView != nil {
		r.Set("public_view", *in.PublicView)
	}
	if in.Bands != nil {
		bands, err := normalizePublicBoardBands(*in.Bands)
		if err != nil {
			return PublicBoardConfigView{}, err
		}
		r.Set("bands", bands)
	}
	if in.ExcludedWorkspaces != nil {
		_, validIDs := teamWorkspaceList(app, team.Id)
		seen := map[string]bool{}
		clean := make([]string, 0, len(*in.ExcludedWorkspaces))
		for _, id := range *in.ExcludedWorkspaces {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			if !validIDs[id] {
				return PublicBoardConfigView{}, Invalid(i18n.Errorf("project %q does not belong to this team", id))
			}
			seen[id] = true
			clean = append(clean, id)
		}
		r.Set("excluded_workspaces", clean)
	}
	if in.IncludeEmpty != nil {
		r.Set("include_empty", *in.IncludeEmpty)
	}
	if in.ShowOwners != nil {
		r.Set("show_owners", *in.ShowOwners)
	}
	if in.ShowFury != nil {
		r.Set("show_fury", *in.ShowFury)
	}
	plain := ""
	if r.GetBool("enabled") && r.GetString("token_hash") == "" {
		var hash, prefix string
		plain, hash, prefix, err = newPublicBoardToken()
		if err != nil {
			return PublicBoardConfigView{}, err
		}
		r.Set("token_hash", hash)
		r.Set("token_prefix", prefix)
	}
	if err := app.Save(r); err != nil {
		return PublicBoardConfigView{}, err
	}
	return buildPublicBoardConfigView(app, team, r, base, plain, now), nil
}

// RotatePublicBoardToken issues a fresh `pb_` token for a shared team,
// immediately invalidating any previous token.
func RotatePublicBoardToken(app core.App, auth *core.Record, teamRef, base string, now time.Time) (PublicBoardConfigView, error) {
	team, err := guardPublicBoardTeam(app, auth, teamRef)
	if err != nil {
		return PublicBoardConfigView{}, err
	}
	r := publicBoardRow(app, team.Id)
	if r == nil {
		r, err = newPublicBoardRecord(app, team.Id)
		if err != nil {
			return PublicBoardConfigView{}, err
		}
	}
	plain, hash, prefix, err := newPublicBoardToken()
	if err != nil {
		return PublicBoardConfigView{}, err
	}
	r.Set("token_hash", hash)
	r.Set("token_prefix", prefix)
	if err := app.Save(r); err != nil {
		return PublicBoardConfigView{}, err
	}
	return buildPublicBoardConfigView(app, team, r, base, plain, now), nil
}

// EnsureDevPublicBoard wires a deterministic public board for the first shared
// team when running under `just dev` (BUBBLE_DEV_DEMO=1). If the team already
// has a configured board, it is left untouched.
func EnsureDevPublicBoard(app core.App, plainToken string) (teamName string, created bool, err error) {
	plainToken = strings.TrimSpace(plainToken)
	if !strings.HasPrefix(plainToken, publicBoardPrefix) {
		return "", false, nil
	}
	teams, err := app.FindRecordsByFilter("teams", "personal = false", "position,name", 1, 0)
	if err != nil || len(teams) == 0 {
		return "", false, err
	}
	team := teams[0]
	if existing := publicBoardRow(app, team.Id); existing != nil {
		return team.GetString("name"), false, nil
	}
	r, err := newPublicBoardRecord(app, team.Id)
	if err != nil {
		return "", false, err
	}
	r.Set("enabled", true)
	r.Set("public_view", true)
	r.Set("include_empty", true)
	r.Set("token_hash", hashToken(plainToken))
	r.Set("token_prefix", tokenPrefixOf(plainToken))
	if err := app.Save(r); err != nil {
		return "", false, err
	}
	return team.GetString("name"), true, nil
}

func resolvePublicBoardToken(app core.App, plain string, now time.Time) (*core.Record, *core.Record, error) {
	if !strings.HasPrefix(plain, publicBoardPrefix) {
		return nil, nil, ErrDenied
	}
	r, err := app.FindFirstRecordByData("team_public_boards", "token_hash", hashToken(plain))
	if err != nil || !r.GetBool("enabled") {
		return nil, nil, ErrDenied
	}
	team, err := app.FindRecordById("teams", r.GetString("team"))
	if err != nil || team.GetBool("personal") {
		return nil, nil, ErrDenied
	}
	// Throttled direct update: polling never triggers hooks or realtime noise.
	if last := r.GetDateTime("last_used_at"); last.IsZero() || now.Sub(last.Time()) > time.Minute {
		stamp, _ := types.ParseDateTime(now)
		_, _ = app.DB().NewQuery("UPDATE team_public_boards SET last_used_at = {:t} WHERE id = {:id}").
			Bind(dbx.Params{"t": stamp.String(), "id": r.Id}).Execute()
	}
	return team, r, nil
}

func publicBoardBandRank(b heat.Lifecycle) int {
	switch b {
	case heat.Hot:
		return 0
	case heat.Dormant:
		return 1
	case heat.Rip:
		return 2
	default:
		return 3
	}
}

func ownerDisplayName(u *core.Record) string {
	for _, k := range []string{"display_name", "name"} {
		if v := strings.TrimSpace(u.GetString(k)); v != "" {
			return v
		}
	}
	email := strings.TrimSpace(u.Email())
	if local, _, ok := strings.Cut(email, "@"); ok && local != "" {
		return local
	}
	return email
}

func computePublicBoard(
	app core.App,
	team *core.Record,
	bands []string,
	excluded []string,
	includeEmpty, showOwners, showFury, publicView bool,
	base, lang string,
	now time.Time,
) (PublicBoardSnapshot, error) {
	now = now.UTC()
	tun, err := tuningOf(app)
	if err != nil {
		return PublicBoardSnapshot{}, err
	}
	out := PublicBoardSnapshot{
		Team:       PublicBoardTeam{ID: team.Id, Name: team.GetString("name")},
		At:         now.Format(time.RFC3339),
		PublicView: publicView,
		Tuning:     tun,
		Projects:   []PublicBoardProject{},
	}
	if periods := flow.Cycles(team.GetDateTime("cycle_start").Time(), team.GetInt("cycle_weeks"), team.GetInt("cooldown_weeks"), now, 1); len(periods) > 0 {
		out.Cycle = &periods[0]
	}

	bandAllowed := map[heat.Lifecycle]bool{}
	for _, b := range bands {
		bandAllowed[heat.Lifecycle(b)] = true
	}
	excludedSet := map[string]bool{}
	for _, id := range excluded {
		excludedSet[id] = true
	}

	workspaces, err := app.FindRecordsByFilter("workspaces", "team = {:t}", "name", 0, 0, dbx.Params{"t": team.Id})
	if err != nil {
		return PublicBoardSnapshot{}, err
	}

	var rules *fury.Rules
	if showFury && FeatureOn(app, team.Id, "fury") {
		rules = activeFuryRules(app)
	}

	userCache := map[string]*PublicBoardPerson{}
	lookupOwner := func(id string) *PublicBoardPerson {
		if p, ok := userCache[id]; ok {
			return p
		}
		u, err := app.FindRecordById("users", id)
		if err != nil || !u.GetDateTime("deleted_at").IsZero() {
			userCache[id] = nil
			return nil
		}
		p := &PublicBoardPerson{ID: u.Id, Name: ownerDisplayName(u)}
		userCache[id] = p
		return p
	}

	base = strings.TrimRight(base, "/")
	absURL := func(path string) string {
		if path == "" || base == "" || strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
			return path
		}
		return base + path
	}

	for _, ws := range workspaces {
		if excludedSet[ws.Id] {
			continue
		}
		b, err := boardForAt(app, ws, rules, now)
		if err != nil {
			continue
		}
		if len(b.Bubbles) == 0 && !includeEmpty {
			continue
		}

		band := heat.Dormant
		score := 0.0
		var warmAt, latestAt time.Time
		if len(b.Bubbles) > 0 {
			band = heat.Closed
			for _, bub := range b.Bubbles {
				rBub := publicBoardBandRank(bub.Heat.Lifecycle)
				rCur := publicBoardBandRank(band)
				if rBub < rCur || (rBub == rCur && bub.Heat.Score > score) {
					band = bub.Heat.Lifecycle
					score = bub.Heat.Score
				}
				if w := parseTS(bub.WarmAt); !w.IsZero() && w.After(warmAt) {
					warmAt = w
				}
				if a := parseTS(bub.At); !a.IsZero() && a.After(latestAt) {
					latestAt = a
				}
			}
		} else {
			for _, th := range b.Threads {
				if a := parseTS(th.At); !a.IsZero() && a.After(latestAt) {
					latestAt = a
				}
			}
		}

		if !bandAllowed[band] {
			continue
		}

		counts := PublicBoardCounts{}
		ownerIDs := map[string]bool{}
		topFuryLevel := 0
		for _, bub := range b.Bubbles {
			if bub.Heat.Lifecycle == heat.Hot {
				counts.HotBubbles++
			}
			if !bub.Closed {
				counts.OpenBubbles++
				for _, uid := range bub.Owners {
					ownerIDs[uid] = true
				}
				if bub.Fury != nil && bub.Fury.Level.Level > topFuryLevel {
					topFuryLevel = bub.Fury.Level.Level
				}
			}
		}
		for _, th := range b.Threads {
			if th.StateGroup == "completed" || th.StateGroup == "cancelled" {
				continue
			}
			counts.OpenThreads++
			for _, uid := range th.Assignees {
				ownerIDs[uid] = true
			}
			if th.Fury != nil && th.Fury.Level.Level > topFuryLevel {
				topFuryLevel = th.Fury.Level.Level
			}
		}

		proj := PublicBoardProject{
			ID:     ws.Id,
			Slug:   ws.GetString("slug"),
			Name:   ws.GetString("name"),
			Band:   band,
			Score:  score,
			WarmAt: stamp(warmAt),
			At:     stamp(latestAt),
			Counts: counts,
		}

		if baseImg, variants := MascotMedia(app, ws); variants != nil {
			absVars := make(map[string]string, len(variants))
			for k, v := range variants {
				absVars[k] = absURL(v)
			}
			cur := absVars[string(band)]
			if cur == "" {
				cur = absURL(baseImg)
			}
			proj.Mascot = &PublicBoardMascot{
				Current:  cur,
				Base:     absURL(baseImg),
				Variants: absVars,
			}
		}

		if showOwners && len(ownerIDs) > 0 {
			owners := make([]PublicBoardPerson, 0, len(ownerIDs))
			for uid := range ownerIDs {
				if p := lookupOwner(uid); p != nil {
					owners = append(owners, *p)
				}
			}
			sort.Slice(owners, func(i, j int) bool {
				li, lj := strings.ToLower(owners[i].Name), strings.ToLower(owners[j].Name)
				if li != lj {
					return li < lj
				}
				return owners[i].ID < owners[j].ID
			})
			proj.Owners = owners
		}

		if showFury && topFuryLevel > 0 && topFuryLevel < len(fury.Levels) {
			lv := fury.Levels[topFuryLevel].In(lang)
			proj.Fury = &PublicBoardFury{
				Level: lv.Level,
				Mood:  lv.Name,
				Color: lv.Color,
				Blink: lv.Blink,
			}
		}

		out.Projects = append(out.Projects, proj)
	}

	sort.SliceStable(out.Projects, func(i, j int) bool {
		a, b := out.Projects[i], out.Projects[j]
		ra, rb := publicBoardBandRank(a.Band), publicBoardBandRank(b.Band)
		if ra != rb {
			return ra < rb
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.WarmAt != b.WarmAt {
			return a.WarmAt > b.WarmAt
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})

	return out, nil
}

func registerPublicBoard(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/public/board", func(e *core.RequestEvent) error {
			raw := strings.TrimSpace(e.Request.Header.Get("Authorization"))
			raw = strings.TrimSpace(strings.TrimPrefix(raw, "Bearer"))
			now := time.Now().UTC()
			team, cfg, err := resolvePublicBoardToken(e.App, raw, now)
			if err != nil {
				return e.UnauthorizedError(i18n.Errorf("invalid or disabled public board token").Error(), nil)
			}
			if e.Request.URL.Query().Get("view") == "1" && !cfg.GetBool("public_view") {
				msg := i18n.Errorf("the standalone public view is turned off for this team")
				return e.ForbiddenError(msg.Error(), msg)
			}
			snap, err := computePublicBoard(
				e.App, team,
				publicBoardBandsOf(cfg), publicBoardExcludedOf(cfg),
				cfg.GetBool("include_empty"), cfg.GetBool("show_owners"), cfg.GetBool("show_fury"), cfg.GetBool("public_view"),
				BaseURL(e.App, e.Request), RequestLang(e), now,
			)
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			e.Response.Header().Set("Cache-Control", "no-store")
			return e.JSON(http.StatusOK, snap)
		})
		return se.Next()
	})
}
