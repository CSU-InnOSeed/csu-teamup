package application

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	campus "csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func advancedSearch(p Browse) bool {
	return p.Keyword != "" || p.Time != "" || p.Location != "" || p.HideConflicts || p.Evening || p.Sort != ""
}

// A single candidate row supplies the venue, date and conflict result.
// Do not flatten a series into unrelated lists of dates and places.
const searchSlots = `(
 SELECT id,version,start_at,end_at,location_type,location FROM occurrences
 WHERE recruitment_id=recruitments.id AND status='SCHEDULED' AND start_at>?
 UNION ALL
 SELECT NULL::bigint,NULL::bigint,NULL::timestamptz,NULL::timestamptz,recruitments.location_type,recruitments.location
 WHERE recruitments.time_type IN ('FLEXIBLE','RECURRING')
) slot`

const searchConflict = `EXISTS(
 SELECT 1 FROM memberships m JOIN recruitments r ON r.id=m.recruitment_id AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'
 JOIN occurrences o ON o.recruitment_id=r.id AND o.status='SCHEDULED' AND o.start_at<slot.end_at AND slot.start_at<o.end_at
 WHERE m.user_id=? AND m.left_at IS NULL AND m.recruitment_id<>recruitments.id
 AND NOT EXISTS (SELECT 1 FROM attendances a JOIN memberships joined ON joined.id=a.membership_id
  WHERE joined.user_id=m.user_id AND joined.left_at IS NULL AND a.occurrence_id=slot.id AND a.schedule_version=slot.version AND a.status='LEAVE')
 AND NOT EXISTS (SELECT 1 FROM attendances a WHERE a.membership_id=m.id AND a.occurrence_id=o.id AND a.schedule_version=o.version AND a.status='LEAVE')
)`

func searchWindow(value string, now time.Time) (time.Time, time.Time, error) {
	y, m, d := now.In(shared.Shanghai()).Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, shared.Shanghai())
	length := 1
	switch value {
	case "today":
	case "tomorrow":
		start = start.AddDate(0, 0, 1)
	case "week":
		length = 7
	case "weekend":
		if start.Weekday() != time.Sunday {
			start = start.AddDate(0, 0, 6-int(start.Weekday()))
			length = 2
		}
	default:
		var err error
		start, err = time.ParseInLocation(time.DateOnly, value, shared.Shanghai())
		if err != nil {
			return start, start, shared.ErrInvalid
		}
	}
	return start, start.AddDate(0, 0, length), nil
}

func filterSessions(q *gorm.DB, p Browse, now time.Time) (*gorm.DB, error) {
	if !domain.ValidStartFilter(p.Time, p.StartAfter, p.Evening, p.Seeking) || !shared.OneOf(p.Fee, "", "FREE", "AA", "OTHER") ||
		!shared.OneOf(p.Sort, "", "start") || !shared.ValidLength(strings.TrimSpace(p.Keyword), 0, 50) || p.HideConflicts && p.User == 0 {
		return nil, shared.ErrInvalid
	}
	if p.Fee != "" {
		q = q.Where("recruitments.fee_type=?", p.Fee)
	}
	if !advancedSearch(p) {
		return q, nil
	}
	filters := []string{"true"}
	args := []any{}
	where := func(sql string, values ...any) { filters = append(filters, sql); args = append(args, values...) }
	switch p.Time {
	case "recurring":
		where("recruitments.time_type IN ('WEEKLY','FLEXIBLE','RECURRING')")
	case "undated":
		where("slot.id IS NULL")
	case "":
	default:
		from, to, err := searchWindow(p.Time, now)
		if err != nil {
			return nil, err
		}
		if p.StartAfter != "" {
			from, err = time.ParseInLocation("2006-01-02T15:04", p.Time+"T"+p.StartAfter, shared.Shanghai())
			if err != nil {
				return nil, shared.ErrInvalid
			}
		}
		where("slot.start_at>=? AND slot.start_at<?", from, to)
	}
	if p.Evening {
		where("EXTRACT(hour FROM slot.start_at AT TIME ZONE 'Asia/Shanghai')>=18")
	}
	if p.Location != "" {
		where("slot.location_type=?", p.Location)
	}
	// Use a field separator that a whitespace-delimited term cannot span.
	// A nonempty plan replaces the free-text role and skills in TeamFacts.
	const fields = `lower(concat_ws(chr(31),recruitments.title,recruitments.description,recruitments.requirements,slot.location,
 (SELECT string_agg(val,chr(31)) FROM jsonb_each_text(NULLIF(recruitments.extra,'null'::jsonb)) f(k,val)
  WHERE k NOT IN ('role','skills') OR COALESCE(jsonb_array_length(NULLIF(recruitments.role_plan,'null'::jsonb)),0)=0),
 (SELECT string_agg(concat_ws(chr(31),planned.name,planned.skills),chr(31))
  FROM jsonb_to_recordset(NULLIF(recruitments.role_plan,'null'::jsonb)) AS planned(name text,skills text)),
 (SELECT string_agg(val,chr(31)) FROM jsonb_array_elements_text(NULLIF(to_jsonb(recruitments.tags),'null'::jsonb)) tag(val))))`
	terms := domain.SearchTerms(p.Keyword)
	for _, word := range terms {
		where("strpos("+fields+",?)>0", word)
	}
	phrase := "0"
	bind := []any{}
	if len(terms) > 1 {
		phrase = "CASE WHEN strpos(" + fields + ",?)>0 THEN 1 ELSE 0 END"
		bind = append(bind, strings.ToLower(strings.Join(strings.Fields(p.Keyword), " ")))
	}
	conflicts := "false"
	if p.HideConflicts {
		conflicts = searchConflict
		bind = append(bind, p.User)
	}
	bind = append(bind, now)
	bind = append(bind, args...)
	sql := `JOIN LATERAL (
 SELECT (array_agg(candidate.id ORDER BY candidate.start_at,candidate.id) FILTER(WHERE NOT busy))[1] matched_id,
 min(candidate.start_at) FILTER(WHERE NOT busy) first_match,
 max(phrase) FILTER(WHERE NOT busy) phrase_match,
 count(*) FILTER(WHERE busy) conflict_total
 FROM (SELECT slot.id,slot.start_at,` + phrase + ` AS phrase,` + conflicts + ` AS busy
 FROM ` + searchSlots + " WHERE " + strings.Join(filters, " AND ") + `) candidate
 HAVING count(*) FILTER(WHERE NOT busy)>0
 ) hit ON true`
	return q.Joins(sql, bind...), nil
}

type searchCursor struct {
	Rank    int64
	City    int
	Created time.Time
	ID      shared.ID
}

// The cursor carries the complete ordering tuple. Removing the last team of
// the previous page therefore cannot cause an empty next page.
func (s *Service) searchPage(db, q *gorm.DB, p Browse, i campus.Identity, t time.Time) (Feed, error) {
	var out Feed
	if p.Cursor != 0 {
		return out, shared.ErrInvalid
	}
	rank := "hit.phrase_match::bigint"
	city := "CASE WHEN recruitments.city_id=? THEN 1 ELSE 0 END"
	args := []any{p.PreferredCity}
	if p.Sort == "start" {
		rank = "COALESCE(-(EXTRACT(epoch FROM hit.first_match)*1000000)::bigint,-9223372036854775807)"
		city = "0"
		args = nil
	}
	order := rank + " AS search_rank," + city + " AS city_rank"
	inner := q.Select("recruitments.*,hit.matched_id,hit.conflict_total,"+order, args...)
	page := db.Table("(?) AS matched", inner)
	if p.PageToken != "" {
		var c searchCursor
		raw, err := base64.RawURLEncoding.DecodeString(p.PageToken)
		if err != nil || len(raw) > 300 || json.Unmarshal(raw, &c) != nil || c.ID <= 0 || c.Created.IsZero() {
			return out, shared.ErrInvalid
		}
		page = page.Where("(search_rank,city_rank,created_at,id)<(?,?,?,?)", c.Rank, c.City, c.Created, c.ID)
	}
	limit := min(p.Limit, 50)
	if limit < 1 {
		limit = 20
	}
	var rows []struct {
		domain.Recruitment
		SearchRank    int64
		CityRank      int
		MatchedID     shared.ID
		ConflictTotal int
	}
	if err := page.Order("search_rank DESC,city_rank DESC,created_at DESC,id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return out, err
	}
	if len(rows) > limit {
		tail := rows[limit-1]
		raw, err := json.Marshal(searchCursor{tail.SearchRank, tail.CityRank, tail.CreatedAt, tail.ID})
		if err != nil {
			return out, err
		}
		out.NextCursor = "s2." + base64.RawURLEncoding.EncodeToString(raw)
		rows = rows[:limit]
	}
	out.Items = []RecruitmentView{}
	terms := domain.SearchTerms(p.Keyword)
	for _, row := range rows {
		v, err := s.recruitmentView(db, row.Recruitment, p.User, i, domain.Membership{})
		if err != nil {
			return Feed{}, err
		}
		location := v.Location
		for k := range v.Sessions {
			if v.Sessions[k].ID == row.MatchedID {
				v.Matched = &v.Sessions[k]
				location = v.Matched.Location
				break
			}
		}
		v.Conflicting = row.ConflictTotal
		v.MatchReasons = searchReasons(v.RecruitmentFields, location, terms)
		out.Items = append(out.Items, v)
	}
	return out, nil
}

func searchReasons(f domain.RecruitmentFields, location string, terms []string) []string {
	if len(terms) == 0 {
		return nil
	}
	var reasons []string
	match := func(label, value string) {
		if len(reasons) == 2 || value == "" {
			return
		}
		lower := strings.ToLower(value)
		for _, term := range terms {
			if index := strings.Index(lower, term); index >= 0 {
				text := []rune(value)
				before := len([]rune(lower[:index]))
				first := max(0, before-12)
				last := min(len(text), before+len([]rune(term))+16)
				reason := label + " · " + string(text[first:last])
				if !slices.Contains(reasons, reason) {
					reasons = append(reasons, reason)
				}
				return
			}
		}
	}
	match("参与要求", f.Requirements)
	match("地点", location)
	match("标题", f.Title)
	match("说明", f.Description)
	if len(f.RolePlan) == 0 {
		match("角色", f.Extra["role"])
		match("技能", f.Extra["skills"])
	}
	for _, role := range f.RolePlan {
		match("角色", role.Name)
		match("技能", role.Skills)
	}
	for _, key := range slices.Sorted(maps.Keys(f.Extra)) {
		if key != "role" && key != "skills" {
			match("分类补充", f.Extra[key])
		}
	}
	for _, tag := range f.Tags {
		match("标签", tag)
	}
	return reasons
}
