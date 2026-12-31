package storygraph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxBatchBytes = 12 << 20
const MaxSourceLinks = 16

// DraftSource 只代表本次调用的有序版次。旧版次可以用本服务先前返回的
// 投影替代全文。服务不会查询或写入任何正式图，也不信任它们是确认事实。
type DraftSource struct {
	SceneExits      []SceneCue    `json:"scene_exits,omitempty"`
	SceneVisitors   []SceneCue    `json:"scene_visitors,omitempty"`
	SceneClipped    bool          `json:"scene_clipped,omitempty"`
	Presence        []Presence    `json:"presence,omitempty"`
	PresenceClipped bool          `json:"presence_clipped,omitempty"`
	Expenses        []Expense     `json:"expenses,omitempty"`
	ExpensesClipped bool          `json:"expenses_clipped,omitempty"`
	Denials         []RoleDenial  `json:"denials,omitempty"`
	DenialsClipped  bool          `json:"denials_clipped,omitempty"`
	StyleUses       []StyleUse    `json:"style_uses,omitempty"`
	PledgeEvents    []PledgeEvent `json:"pledge_events,omitempty"`
	PledgesClipped  bool          `json:"pledges_clipped,omitempty"`
	Traces          []Trace       `json:"traces,omitempty"`
	TracesClipped   bool          `json:"traces_clipped,omitempty"`
	Payments        []Payment     `json:"payments,omitempty"`
	PaymentsClipped bool          `json:"payments_clipped,omitempty"`
	Items           []ItemUse     `json:"items,omitempty"`
	ItemsClipped    bool          `json:"items_clipped,omitempty"`
	Forms           []Form        `json:"forms,omitempty"`
	Version         string        `json:"version"`
	Number          int           `json:"number"`
	Hash            string        `json:"hash"`
	Text            string        `json:"text,omitempty"`
	Links           []Evidence    `json:"links"`
	Truncated       bool          `json:"truncated,omitempty"`
}
type Evidence struct {
	Link
	Scene bool   `json:"scene,omitempty"`
	Quote string `json:"quote"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}
type DraftRequest struct {
	Premise     string        `json:"premise,omitempty"`
	ChapterTask string        `json:"chapter_task,omitempty"`
	Published   []Link        `json:"published,omitempty"`
	Cast        string        `json:"cast,omitempty"`
	Query       string        `json:"query"`
	Characters  []Name        `json:"characters,omitempty"`
	Sources     []DraftSource `json:"sources"`
	CheckLast   bool          `json:"check_last,omitempty"`
}
type DraftRef struct {
	Published bool   `json:"published,omitempty"`
	Version   string `json:"version"`
	Index     int    `json:"index"`
	Hop       int    `json:"hop,omitempty"`
}
type Conflict struct {
	Previous DraftRef `json:"previous"`
	Current  DraftRef `json:"current"`
}
type DraftResult struct {
	SceneWarnings     []Conflict        `json:"scene_warnings,omitempty"`
	OrderChecks       []OrderCheck      `json:"order_checks,omitempty"`
	PresenceConflicts []Conflict        `json:"presence_conflicts,omitempty"`
	AssignedActions   []AssignedAction  `json:"assigned_actions,omitempty"`
	ObjectChecks      []ObjectCheck     `json:"object_checks,omitempty"`
	ExpenseRefs       []DraftRef        `json:"expense_refs,omitempty"`
	ExpenseChecks     []Conflict        `json:"expense_checks,omitempty"`
	DenialRefs        []DraftRef        `json:"denial_refs,omitempty"`
	RoleChecks        []RoleCheck       `json:"role_checks,omitempty"`
	StyleRepeats      []StyleRepeat     `json:"style_repeats,omitempty"`
	Continuity        bool              `json:"continuity,omitempty"`
	Pledges           []Pledge          `json:"pledges,omitempty"`
	AuthorTraces      []Trace           `json:"author_traces,omitempty"`
	TraceRefs         []DraftRef        `json:"trace_refs,omitempty"`
	TraceChanges      []Conflict        `json:"trace_changes,omitempty"`
	RoleAnswers       []RoleAnswer      `json:"role_answers,omitempty"`
	ReceiptEcho       *Receipt          `json:"receipt_echo,omitempty"`
	PaymentRefs       []DraftRef        `json:"payment_refs,omitempty"`
	PaymentRepeats    []Conflict        `json:"payment_repeats,omitempty"`
	Closing           *ClosingActor     `json:"closing_actor,omitempty"`
	ItemRefs          []DraftRef        `json:"item_refs,omitempty"`
	ItemChanges       []Conflict        `json:"item_changes,omitempty"`
	DirectionCues     []Evidence        `json:"direction_cues,omitempty"`
	Premise           []PremiseEvidence `json:"premise,omitempty"`
	Preferred         []DraftRef        `json:"preferred,omitempty"`
	Shifts            []Conflict        `json:"shifts,omitempty"`
	Aliases           map[string]string `json:"aliases,omitempty"`
	Agreements        []Conflict        `json:"agreements,omitempty"`
	Namespace         string            `json:"namespace"`
	Updates           []DraftSource     `json:"updates"`
	Selected          []DraftRef        `json:"selected"`
	Conflicts         []Conflict        `json:"conflicts"`
	Truncated         bool              `json:"truncated"`
}

func validEvidence(e Evidence) bool {
	predicate := strings.Replace(e.Type, "…", e.To, 1)
	return e.Start >= 0 && e.End > e.Start && e.End <= 100000 && e.End-e.Start == utf8.RuneCountInString(e.Quote) && e.End-e.Start <= 160 &&
		e.From != "" && e.To != "" && e.Type != "" && e.From != e.To && strings.Contains(e.Quote, e.From) && strings.Contains(e.Quote, e.To) && (e.Type == Mention || strings.Contains(e.Quote, predicate))
}
func Draft(ctx context.Context, namespace string, req DraftRequest) (DraftResult, error) {
	invalid := errors.New("invalid story draft request")
	out := DraftResult{Namespace: namespace, Updates: []DraftSource{}, Selected: []DraftRef{}, Conflicts: []Conflict{}}
	if namespace == "" || len(namespace) > 255 || !validPremise(req) || len(req.Sources) == 0 && (req.CheckLast || req.Premise == "" && strings.TrimSpace(req.ChapterTask) == "") || len(req.Sources) > 1000 || len(req.Characters) > 500 || utf8.RuneCountInString(req.Query) > 4000 {
		return out, invalid
	}
	g := graph{names: names{}}
	for _, c := range req.Characters {
		if !validName(c) {
			return out, invalid
		}
		g.names.register(c)
	}
	if utf8.RuneCountInString(req.Cast) > 512 {
		return out, invalid
	}
	includeCast(req.Cast, g.names)
	out.Premise, out.Truncated = authorEvidence(req, g.names)
	if len(req.Published) > 12 || len(req.Published) > 0 && !req.CheckLast {
		return out, invalid
	}
	out.Aliases = map[string]string{}
	out.Continuity = true
	var orderSource DraftSource
	if req.CheckLast {
		orderSource = req.Sources[len(req.Sources)-1]
	}
	out.OrderChecks = orderChecks(req.ChapterTask, orderSource, g.names)
	out.AssignedActions = actionAssignments(req, g.names)
	questions, moreQuestions := objectChecks(req.ChapterTask)
	out.ObjectChecks = questions
	out.Truncated = out.Truncated || moreQuestions
	if !req.CheckLast {
		// Surface the two separate questions before drafting. There is no
		// current text yet, so these requirements cannot carry any answers.
		out.RoleChecks = roleChecks(req.ChapterTask, nil, g.names, true)
	}
	observations := traceHistory{}
	denials := denialHistory{}
	bills := expenseHistory{}
	var authorCut bool
	out.AuthorTraces, authorCut = traces(req.Premise, g.names, req.Premise, true)
	out.Truncated = out.Truncated || authorCut
	if !observations.add(DraftSource{Traces: out.AuthorTraces}, g.names, "", false, &out) {
		return out, invalid
	}
	seen := map[string]bool{}
	refs := []DraftRef{}
	// 不同师友、同门等关系可并存。只对明确的单一身份提示变化。
	type slot struct{ subject, kind string }
	type active struct {
		object string
		ref    DraftRef
		index  int
	}
	states := map[slot]active{}
	styles := styleSamples{}
	trail := itemTrail{}
	pledges := pledgeHistory{}
	var recentStyle styleWindow
	money := paymentTrail{}
	through := 0
	var previousPresence DraftSource
	// 只比较调用方从当前授权快照选出的资料。已发布来源优先于草稿，
	// 正式资料自身不一致时不擅自择一，也不加入草稿的遍历结果。
	confirmed := map[slot]active{}
	for i, link := range req.Published {
		if link.From == "" || link.To == "" || link.Type == "" || utf8.RuneCountInString(link.From+link.Type+link.To) > 1200 {
			return out, invalid
		}
		from, to, kind := g.names.resolve(link.From), g.names.resolve(link.To), exclusiveKind(link.Type)
		if from == "" || to == "" || from == to || kind == "" {
			continue
		}
		k := slot{from, kind}
		if prior, ok := confirmed[k]; ok && prior.object != to {
			confirmed[k] = active{}
			out.Truncated = true
			continue
		}
		confirmed[k] = active{object: to, ref: DraftRef{Published: true, Index: i}}
	}
	revoked := map[Link]int{}
	previous := 0
	size := 0
	for i, s := range req.Sources {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if s.Version == "" || len(s.Version) > 128 || seen[s.Version] || s.Number <= previous || s.Number > 1000 || len(s.Hash) != 64 || len(s.Links) > MaxSourceLinks || len(s.Forms) > MaxSourceForms {
			return out, invalid
		}
		if _, err := hex.DecodeString(s.Hash); err != nil {
			return out, invalid
		}
		seen[s.Version] = true
		previous = s.Number
		if s.Text != "" {
			size += len(s.Text)
			sum := sha256.Sum256([]byte(s.Text))
			if size > 2<<20 || utf8.RuneCountInString(s.Text) > 100000 || s.Links != nil || s.Forms != nil || s.Hash != hex.EncodeToString(sum[:]) {
				return out, invalid
			}
			s.Links, s.Truncated = extract(s.Text, g.names)
			if !s.Truncated {
				s.Links, s.Truncated = sceneInteractions(s.Text, g.names, s.Links)
			}
			if req.CheckLast && i == len(req.Sources)-1 {
				out.Closing = locateClosing(req.ChapterTask, req.Premise, s.Text, g.names)
				checkPremiseDirections(&out, s.Links, g.names)
				if len(out.DirectionCues) < 2 {
					more := rescueCues(s.Text, g.names)
					out.DirectionCues = append(out.DirectionCues, more[:min(len(more), 2-len(out.DirectionCues))]...)
				}
				if len(out.DirectionCues) < 2 {
					more := dialogueCues(s.Text, out.Premise)
					out.DirectionCues = append(out.DirectionCues, more[:min(len(more), 2-len(out.DirectionCues))]...)
				}
			}
			if !s.Truncated {
				s.Links, s.Truncated = mentions(s.Text, g.names, s.Links)
			}
			var clipped bool
			s.Forms, clipped = forms(s.Text, g.names)
			s.Truncated = s.Truncated || clipped
			if s.SceneExits != nil || s.SceneVisitors != nil || s.SceneClipped {
				return out, invalid
			}
			s.SceneExits, s.SceneVisitors, s.SceneClipped = sceneCues(s.Text)
			s.Truncated = s.Truncated || s.SceneClipped
			if s.Presence != nil || s.PresenceClipped {
				return out, invalid
			}
			s.Presence, s.PresenceClipped = presenceUses(s.Text, g.names)
			s.Truncated = s.Truncated || s.PresenceClipped
			if s.Items != nil || s.ItemsClipped || s.Payments != nil || s.PaymentsClipped || s.Traces != nil || s.TracesClipped || s.PledgeEvents != nil || s.PledgesClipped || s.StyleUses != nil || s.Denials != nil || s.DenialsClipped || s.Expenses != nil || s.ExpensesClipped {
				return out, invalid
			}
			itemNames := objectNames(s.Text, req.Premise, g.names)
			s.Items, s.ItemsClipped = itemUses(s.Text, itemNames)
			if req.CheckLast && i == len(req.Sources)-1 {
				observeActions(out.AssignedActions, s, g.names)
				checkObjects(out.ObjectChecks, s, itemNames)
			}
			s.Payments, s.PaymentsClipped = paymentUses(s.Text, g.names, req.Premise)
			s.Traces, s.TracesClipped = traces(s.Text, g.names, req.Premise, false)
			s.PledgeEvents, s.PledgesClipped = pledgeEvents(s.Text, g.names, req.Premise)
			s.StyleUses = styleUses(s.Text)
			s.Denials, s.DenialsClipped = readDenials(s.Text)
			s.Expenses, s.ExpensesClipped = expenses(s.Text, req.Premise, g.names)
			s.Truncated = s.Truncated || s.ItemsClipped || s.PaymentsClipped || s.TracesClipped || s.PledgesClipped || s.DenialsClipped || s.ExpensesClipped
			s.Text = ""
			out.Updates = append(out.Updates, s)
		} else if s.Links == nil {
			return out, invalid
		}
		out.Truncated = out.Truncated || s.Truncated
		candidate := req.CheckLast && i == len(req.Sources)-1
		if !validSceneCues(s) {
			return out, invalid
		}
		if candidate && previousPresence.Number+1 == s.Number {
			out.SceneWarnings = compareSceneCues(previousPresence, s)
		}
		if !validPresenceSource(s, g.names) {
			return out, invalid
		}
		if candidate && previousPresence.Number+1 == s.Number {
			out.PresenceConflicts = presenceConflicts(previousPresence, s, g.names)
			for _, pair := range out.PresenceConflicts {
				for _, actor := range []string{previousPresence.Presence[pair.Previous.Index].Actor, s.Presence[pair.Current.Index].Actor} {
					if canonical := g.names.resolve(actor); canonical != "" && canonical != actor {
						out.Aliases[actor] = canonical
					}
				}
			}
		}
		previousPresence = s
		if !validStyleUses(s.StyleUses) || !denials.add(s, candidate, g.names) || !bills.add(s, g.names, req.Premise, candidate, &out) {
			return out, invalid
		}
		if !candidate && i >= len(req.Sources)-5 {
			recentStyle.push(s)
		}
		// A cached quote cannot show whether its surrounding line was a
		// document, a rumour or a corrected entry. Only rebind citations
		// after reading the actual candidate, never from a projection.
		task := ""
		if candidate && req.Sources[i].Text != "" {
			task = req.ChapterTask
		}
		if !observations.add(s, g.names, task, candidate, &out) || !pledges.add(s, g.names, req.Premise, candidate, &out) {
			return out, invalid
		}
		if candidate && task != "" {
			noteDenials(task, s, &out)
		}
		if len(s.Items) > MaxItems || !trail.add(s, g.names, candidate, &out) {
			return out, invalid
		}
		if !money.add(s, req.Sources[i].Text, g.names, req.Premise, candidate, &out) {
			return out, invalid
		}
		if !candidate {
			through = s.Number
		}
		for j, f := range s.Forms {
			if !validForm(f, g.names) {
				return out, invalid
			}
			id := g.names.resolve(f.Name)
			if id != f.Name {
				out.Aliases[f.Name] = id
			}
			styles.add(f, id, DraftRef{Version: s.Version, Index: j}, s.Number, req.CheckLast && i == len(req.Sources)-1, &out)
		}
		for j, e := range s.Links {
			if !validEvidence(e) {
				return out, invalid
			}
			ref := DraftRef{Version: s.Version, Index: j}
			from, to := g.names.resolve(e.From), g.names.resolve(e.To)
			if from == "" || to == "" || from == to {
				continue
			}
			if from != e.From {
				out.Aliases[e.From] = from
			}
			if to != e.To {
				out.Aliases[e.To] = to
			}
			kind := exclusiveKind(e.Type)
			if e.Scene {
				kind = ""
			}
			if kind != "" {
				k := slot{from, kind}
				if req.CheckLast && i == len(req.Sources)-1 {
					prior, ok := confirmed[k]
					if !ok {
						prior, ok = states[k]
					}
					if ok && prior.object != "" {
						comparison := Conflict{Previous: prior.ref, Current: ref}
						switch {
						case prior.object == to:
							out.Agreements = append(out.Agreements, comparison)
						case len(out.Conflicts) < 4:
							out.Conflicts = append(out.Conflicts, comparison)
						default:
							out.Truncated = true
						}
					}
				} else {
					if old, exists := states[k]; exists {
						g.arcs[old.index].Link = Link{}
					}
					states[k] = active{to, ref, len(g.arcs)}
				}
			}
			if req.CheckLast && i == len(req.Sources)-1 {
				continue
			}
			a := arc{Link: Link{from, e.Type, to}, number: s.Number, scene: e.Scene}
			if e.Type == Mention && a.From > a.To {
				a.From, a.To = a.To, a.From
			}
			if family := pairs[e.Type]; family != "" && !e.Scene {
				if from > to {
					from, to = to, from
				}
				k := Link{from, family, to}
				if old, ok := revoked[k]; ok {
					g.arcs[old].Link = Link{}
				}
				revoked[k] = len(g.arcs)
			}
			refs = append(refs, ref)
			g.arcs = append(g.arcs, a)
		}
	}
	picks, cut, err := g.selectLinks(ctx, req.Query, nil, 2, 12, true)
	if err != nil {
		return out, err
	}
	for _, p := range picks {
		r := refs[p.index]
		r.Hop = p.hop
		out.Selected = append(out.Selected, r)
	}
	out.Truncated = out.Truncated || cut
	out.Preferred = styles.selectRefs(req.Query)
	out.ItemRefs = trail.selectRefs(req.Query, through)
	out.PaymentRefs, cut = money.selectRefs(req.Query, req.ChapterTask, g.names, through)
	out.Truncated = out.Truncated || cut
	out.TraceRefs, cut = observations.selectRefs(req.Query, req.ChapterTask, g.names, through)
	out.Truncated = out.Truncated || cut
	out.Pledges, cut = pledges.selectRefs(req.Query, req.ChapterTask, g.names, through)
	out.StyleRepeats = recentStyle.repeats()
	out.Truncated = out.Truncated || cut
	out.ExpenseRefs, cut = bills.refs(req.Query, req.ChapterTask, through)
	out.Truncated = out.Truncated || cut
	out.DenialRefs, cut = denials.refs(req.Query, req.ChapterTask, through)
	out.Truncated = out.Truncated || cut
	return out, nil
}
func exclusiveKind(t string) string {
	switch t {
	case "父亲", "生父", "父亲是", "生父是":
		return "father"
	case "母亲", "生母", "母亲是", "生母是":
		return "mother"
	case "唯一师父", "唯一师父是":
		return "master"
	}
	return ""
}
