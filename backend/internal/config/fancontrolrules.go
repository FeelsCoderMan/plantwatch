package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/env"
)

// FanControlRule is one Fan control rule's wiring as configured: its id and
// one Channel it drives. A rule driving several Channels is several entries
// with the same id (ADR 0014).
type FanControlRule struct {
	ID      string
	Channel int // 1-based
}

// readFanControlRules reads Fan control's rules, reporting each problem
// separately so the operator sees every one at once.
func readFanControlRules(r *env.Reader) []FanControlRule {
	value := r.String(fanControlRulesVariable)
	if value == "" {
		return nil // already reported as required
	}
	rules, problems := parseFanControlRules(value)
	for _, p := range problems {
		r.Reject(fanControlRulesVariable, p)
	}
	return rules
}

// parseFanControlRules reads comma-separated id:channel entries, each
// trimmed, in order; it returns the rules and every problem found.
func parseFanControlRules(s string) ([]FanControlRule, []string) {
	var rules []FanControlRule
	var problems []string
	for _, raw := range strings.Split(s, ",") {
		entry := strings.TrimSpace(raw)
		rule, entryProblems := parseRuleEntry(entry)
		switch {
		case !isClean(entryProblems):
			problems = append(problems, entryProblems...)
		case slices.Contains(rules, rule):
			problems = append(problems, fmt.Sprintf("entry %q is listed twice", entry))
		default:
			rules = append(rules, rule)
		}
	}
	ids := distinctRuleIDs(rules)
	for _, id := range ids {
		if reason, tooMany := tooManyChannels(id, channelCount(rules, id)); tooMany {
			problems = append(problems, reason)
		}
	}
	if reason, tooMany := tooManyRules(ids); tooMany {
		problems = append(problems, reason)
	}
	return rules, problems
}

// parseRuleEntry reads one id:channel entry and its problems.
func parseRuleEntry(entry string) (FanControlRule, []string) {
	id, channel, ok := strings.Cut(entry, ":")
	if !ok {
		return FanControlRule{}, []string{fmt.Sprintf("entry %q must be id:channel", entry)}
	}
	var problems []string
	if !isRuleID(id) {
		problems = append(problems, fmt.Sprintf("rule id %q must be 1-%d lowercase letters, digits and -", id, maxRuleIDLength))
	}
	n, err := parseChannel(channel)
	if err != nil {
		problems = append(problems, fmt.Sprintf("rule %q: Channel %s isn't on the relay card (1 to %d)", id, channel, device.RelayChannels))
	}
	return FanControlRule{ID: id, Channel: n}, problems
}

// distinctRuleIDs returns each rule's id once, in order of first appearance.
func distinctRuleIDs(rules []FanControlRule) []string {
	var ids []string
	for _, r := range rules {
		if !slices.Contains(ids, r.ID) {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// tooManyRules reports, with its reason, whether ids are more rules than
// Fan control supports.
func tooManyRules(ids []string) (string, bool) {
	if len(ids) <= maxFanControlRules {
		return "", false
	}
	return fmt.Sprintf("too many rules: at most %d, found %d (%s)", maxFanControlRules, len(ids), strings.Join(ids, ", ")), true
}

// tooManyChannels reports, with its reason, whether n Channels for rule id
// are more than one rule may drive.
func tooManyChannels(id string, n int) (string, bool) {
	if n <= maxChannelsPerRule {
		return "", false
	}
	return fmt.Sprintf("rule %q drives too many Channels: at most %d, found %d", id, maxChannelsPerRule, n), true
}

// channelCount counts the Channels rules give rule id.
func channelCount(rules []FanControlRule, id string) int {
	n := 0
	for _, r := range rules {
		if r.ID == id {
			n++
		}
	}
	return n
}

// isRuleID reports whether id is 1 to maxRuleIDLength lowercase letters,
// digits and hyphens (it goes into URLs and the rule_id column).
func isRuleID(id string) bool {
	return id != "" && len(id) <= maxRuleIDLength && !strings.ContainsFunc(id, isNotRuleIDRune)
}

func isNotRuleIDRune(r rune) bool {
	return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
}

// isClean reports whether no problems were found.
func isClean(problems []string) bool {
	return len(problems) == 0
}
