package control

import "slices"

// Rule is one Fan control rule's wiring, from configuration (ADR 0014): its
// id and the fan Channels it drives. Its Mode and Band are its Settings.
type Rule struct {
	ID   string
	Fans []Fan
}

// Applied is a rule with the Settings it currently has.
type Applied struct {
	Rule     Rule
	Settings Settings
}

// RuleBand is one rule's Band, as a Conflict names it.
type RuleBand struct {
	Rule string
	Band Band
}

// Conflict is two rules sharing a fan Channel whose Bands conflict: some
// temperature makes one say on and the other off.
type Conflict struct {
	Fan     Fan
	Between [2]RuleBand
}

// Decision is what Fan control wants done to one fan Channel, the rule that
// asked for it (the first in configured order), and the threshold crossed.
type Decision struct {
	Action    Action
	Rule      string
	Threshold float64
}

// Conflicts returns every pair of rules that share a fan Channel with
// conflicting Bands, one per shared Channel, whatever their Modes (so
// switching a rule to Auto can never start a conflict).
func Conflicts(rules []Applied) []Conflict {
	var found []Conflict
	for i, a := range rules {
		for _, b := range rules[i+1:] {
			if !a.Settings.Band.conflictsWith(b.Settings.Band) {
				continue
			}
			for _, fan := range sharedFans(a.Rule, b.Rule) {
				found = append(found, Conflict{Fan: fan, Between: [2]RuleBand{a.ruleBand(), b.ruleBand()}})
			}
		}
	}
	return found
}

// HasConflicts reports whether any conflict was found.
func HasConflicts(conflicts []Conflict) bool {
	return len(conflicts) > 0
}

// DecideFan decides for one fan Channel from every rule driving it: each Auto
// rule decides with its Band; any on → on, any off → off. Rules saying on and
// off at once (only conflicting ones can) leave the fan as it is.
func DecideFan(rules []Applied, r Reading) Decision {
	on, wantsOn := firstAsking(rules, r, TurnOn)
	off, wantsOff := firstAsking(rules, r, TurnOff)
	switch {
	case wantsOn && wantsOff:
		return Decision{Action: Leave}
	case wantsOn:
		return Decision{Action: TurnOn, Rule: on.Rule.ID, Threshold: on.Settings.Band.Crossed(true)}
	case wantsOff:
		return Decision{Action: TurnOff, Rule: off.Rule.ID, Threshold: off.Settings.Band.Crossed(false)}
	default:
		return Decision{Action: Leave}
	}
}

// firstAsking returns the first Auto rule whose Band calls for action at r.
func firstAsking(rules []Applied, r Reading, action Action) (Applied, bool) {
	for _, a := range rules {
		if a.asks(r, action) {
			return a, true
		}
	}
	return Applied{}, false
}

// asks reports whether a, in Auto, calls for action at r.
func (a Applied) asks(r Reading, action Action) bool {
	return a.Settings.Mode == ModeAuto && Decide(a.Settings.Band, r) == action
}

// sharedFans returns a's fans that b drives too, in a's order.
func sharedFans(a, b Rule) []Fan {
	var shared []Fan
	for _, fan := range a.Fans {
		if slices.ContainsFunc(b.Fans, fan.sameChannel) {
			shared = append(shared, fan)
		}
	}
	return shared
}

func (a Applied) ruleBand() RuleBand {
	return RuleBand{Rule: a.Rule.ID, Band: a.Settings.Band}
}

// conflictsWith reports whether some temperature is above one Band and below
// the other: one's upper threshold is below the other's lower.
func (b Band) conflictsWith(o Band) bool {
	return b.Upper < o.Lower || o.Upper < b.Lower
}

func (f Fan) sameChannel(o Fan) bool {
	return f.Channel == o.Channel
}
