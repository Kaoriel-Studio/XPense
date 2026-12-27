package ai

import (
	"encoding/json"
	"strings"

	"xpense/internal/db"
)

const maxFailedRounds = 4

const (
	repeatedHint  = "This exact call already failed and was not executed again. Do not repeat it: use another tool, change the arguments, or explain the problem to the user."
	duplicateHint = "An identical call already succeeded, either earlier in this request or in the previous request that was cut off by an error. Nothing was added again. Tell the user it is already recorded. Only if the user explicitly asked for several identical records, tell them apart by title or note."
	brokenHint    = "The arguments were cut off or were not valid JSON. Send the call again with complete JSON; split a long list into several calls."
)

var additive = map[string]bool{
	"create_income": true, "spend_from_envelope": true, "add_allocations": true, "move_money": true, "apply_template": true,
	"create_goal": true, "goal_transaction": true, "transfer_between_goals": true,
	"goal_to_envelope": true, "spend_from_goal": true, "expense_to_goal": true,
}

type guard struct {
	failed map[string]string
	done   map[string]bool
	fresh  []string
	rounds int
	last   string
}

func callKey(c toolCall) string {
	args := c.Function.Arguments
	if b, err := normalizeArgs(c.Function.Name, args); err == nil {
		args = string(b)
	}
	return c.Function.Name + "\x00" + args
}

func newGuard(stored []db.AIMessage) *guard {
	g := &guard{done: map[string]bool{}}
	for _, c := range interruptedCalls(stored) {
		g.done[callKey(c)] = true
	}
	return g
}

func interruptedCalls(stored []db.AIMessage) []toolCall {
	results := map[string]string{}
	for _, m := range stored {
		if m.Role == "tool" {
			results[m.ToolCallID] = m.Content
		}
	}
	var out []toolCall
	end := len(stored) - 1
	for end > 0 {
		start := end - 1
		for start > 0 && stored[start].Role != "user" {
			start--
		}
		last := stored[end-1]
		if last.Role == "assistant" && last.ToolCalls == "" && !strings.HasPrefix(last.Content, errorPrefix) {
			break
		}
		for _, m := range stored[start:end] {
			var calls []toolCall
			if m.ToolCalls == "" || json.Unmarshal([]byte(m.ToolCalls), &calls) != nil {
				continue
			}
			for _, c := range calls {
				if r, ok := results[c.ID]; ok && additive[c.Function.Name] && !isFailure(r) {
					out = append(out, c)
				}
			}
		}
		end = start
	}
	return out
}

func (g *guard) blocked(c toolCall) (toolResult, bool) {
	key := callKey(c)
	if g.done[key] {
		return failure("такая запись уже сделана, второй раз не добавляю", map[string]any{"hint": duplicateHint}), true
	}
	if reason, ok := g.failed[key]; ok {
		return failure(reason, map[string]any{"hint": repeatedHint}), true
	}
	return toolResult{}, false
}

func (g *guard) record(c toolCall, r toolResult) {
	switch {
	case r.err != "":
		if g.failed == nil {
			g.failed = map[string]string{}
		}
		g.failed[callKey(c)] = r.err
		g.last = r.err
	case r.changed:
		g.failed = nil
		if additive[c.Function.Name] {
			g.fresh = append(g.fresh, callKey(c))
		}
	}
}

func (g *guard) endRound(results []toolResult) (stuck bool) {
	for _, key := range g.fresh {
		g.done[key] = true
	}
	g.fresh = nil
	failed := false
	for _, r := range results {
		if r.changed {
			g.rounds = 0
			return false
		}
		failed = failed || r.err != ""
	}
	if failed {
		g.rounds++
	}
	return g.rounds >= maxFailedRounds
}
