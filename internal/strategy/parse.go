package strategy

import (
	"embed"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

//go:embed bundled/*.strategy
var bundled embed.FS

const (
	maxBytes  = 8 * 1024
	newestTol = 0.011
)

// Program is a v1 bundled strategy (specs/027-strategies-for-aviator).
// Each Block ends at a bet or skip line. Conditions in a block are AND-ed.
type Program struct {
	Name   string
	Blocks []Block
	Loop   bool
}

// Block is the statements between bet/skip lines (or from the start of the file).
type Block struct {
	WaitRounds int
	Conds      []Cond
	Action     string
}

// Cond is one when-line.
type Cond struct {
	Kind string
	K    int
	X    float64
}

// ActivityState is the operator-visible activity label for a strategy-backed run (029).
type ActivityState string

const (
	StateWaiting ActivityState = "waiting"
	StateCareful ActivityState = "careful"
	StateBetting ActivityState = "betting"
)

// Cursor is the runner's place in a program. Rounds counts new multipliers
// observed while the current block is active.
type Cursor struct {
	Block  int
	Rounds int
}

// Load reads an embedded bundled strategy by lowercase name.
func Load(name string) (Program, error) {
	if name == "" || !nameOK(name) {
		return Program{}, fmt.Errorf("strategy:invalid")
	}
	raw, err := bundled.ReadFile("bundled/" + name + ".strategy")
	if err != nil {
		return Program{}, fmt.Errorf("strategy:unknown")
	}
	if len(raw) > maxBytes {
		return Program{}, fmt.Errorf("strategy:invalid")
	}
	prog, err := Parse(string(raw))
	if err != nil {
		return Program{}, err
	}
	prog.Name = name
	return prog, nil
}

func nameOK(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// Parse implements the v1 line grammar in contracts/strategy-dsl.md.
func Parse(src string) (Program, error) {
	var prog Program
	var cur Block
	var sawBet bool
	var sawLoop bool
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		if sawLoop {
			return Program{}, fmt.Errorf("strategy:invalid")
		}
		fields := strings.Fields(line)
		switch {
		case len(fields) == 3 && fields[0] == "wait" && fields[1] == "rounds":
			n, err := strconv.Atoi(fields[2])
			if err != nil || n < 1 || n > 100 {
				return Program{}, fmt.Errorf("strategy:invalid")
			}
			cur.WaitRounds = n
		case len(fields) == 5 && fields[0] == "when" && fields[1] == "last":
			k, err := strconv.Atoi(fields[2])
			if err != nil || k < 1 || k > 20 {
				return Program{}, fmt.Errorf("strategy:invalid")
			}
			kind, ok := lastKind(fields[3])
			if !ok {
				return Program{}, fmt.Errorf("strategy:invalid")
			}
			x, err := parseThreshold(fields[4])
			if err != nil {
				return Program{}, err
			}
			cur.Conds = append(cur.Conds, Cond{Kind: kind, K: k, X: x})
		case len(fields) == 4 && fields[0] == "when" && fields[1] == "newest":
			kind, ok := newestKind(fields[2])
			if !ok {
				return Program{}, fmt.Errorf("strategy:invalid")
			}
			x, err := parseThreshold(fields[3])
			if err != nil {
				return Program{}, err
			}
			cur.Conds = append(cur.Conds, Cond{Kind: kind, X: x})
		case len(fields) == 1 && (fields[0] == "bet" || fields[0] == "skip"):
			cur.Action = fields[0]
			prog.Blocks = append(prog.Blocks, cur)
			cur = Block{}
			if fields[0] == "bet" {
				sawBet = true
			}
		case len(fields) == 1 && fields[0] == "loop":
			if !sawBet || cur.WaitRounds != 0 || len(cur.Conds) != 0 {
				return Program{}, fmt.Errorf("strategy:invalid")
			}
			prog.Loop = true
			sawLoop = true
		default:
			return Program{}, fmt.Errorf("strategy:invalid")
		}
	}
	if !sawBet || cur.WaitRounds != 0 || len(cur.Conds) != 0 {
		return Program{}, fmt.Errorf("strategy:invalid")
	}
	return prog, nil
}

func lastKind(word string) (string, bool) {
	switch word {
	case "below":
		return "last_below", true
	case "above":
		return "last_above", true
	case "atleast":
		return "last_atleast", true
	case "atmost":
		return "last_atmost", true
	default:
		return "", false
	}
}

func newestKind(word string) (string, bool) {
	switch word {
	case "below":
		return "newest_below", true
	case "above":
		return "newest_above", true
	case "atleast":
		return "newest_atleast", true
	case "atmost":
		return "newest_atmost", true
	case "equals":
		return "newest_equals", true
	default:
		return "", false
	}
}

func parseThreshold(raw string) (float64, error) {
	x, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(x) || math.IsInf(x, 0) || x <= 0 {
		return 0, fmt.Errorf("strategy:invalid")
	}
	return x, nil
}

// Ready reports whether the first block would fire after roundsSeen new multipliers.
func (p Program) Ready(scores []float64, roundsSeen int) bool {
	c := Cursor{Rounds: roundsSeen}
	return p.Fire(&c, scores)
}

// Fire reports whether the active block's action should run. On success the cursor
// moves to the next block and its round count resets.
func (p Program) Fire(c *Cursor, scores []float64) bool {
	_, ok := p.FireAction(c, scores)
	return ok
}

// FireAction evaluates the active block and returns its action ("bet" or "skip")
// when it fires. On success the cursor moves to the next block and resets Rounds.
func (p Program) FireAction(c *Cursor, scores []float64) (string, bool) {
	if c == nil || c.Block >= len(p.Blocks) {
		return "", false
	}
	b := p.Blocks[c.Block]
	if b.WaitRounds > 0 && c.Rounds < b.WaitRounds {
		return "", false
	}
	if !b.match(scores, c.Rounds) {
		return "", false
	}
	action := b.Action
	if action == "" {
		action = "bet"
	}
	c.Block++
	if c.Block >= len(p.Blocks) && p.Loop {
		c.Block = 0
	}
	c.Rounds = 0
	return action, true
}

// ActivityState derives whether the active block is waiting or careful from cursor
// progress and observed round history (specs/029-states FR-003).
func (p Program) ActivityState(c Cursor, scores []float64) ActivityState {
	if c.Block < 0 || c.Block >= len(p.Blocks) {
		return StateWaiting
	}
	b := p.Blocks[c.Block]
	if b.Action == "skip" {
		return StateWaiting
	}
	remainingWait := max(0, b.WaitRounds-c.Rounds)

	var multiStreaks []Cond
	for _, cond := range b.Conds {
		if cond.isLast() && cond.K >= 2 {
			multiStreaks = append(multiStreaks, cond)
		}
	}
	if len(multiStreaks) > 0 {
		for _, cond := range multiStreaks {
			if trailingMatches(scores, cond) < 1 || remainingWait > cond.K-1 {
				continue
			}
			brokenLarger := false
			for _, other := range b.Conds {
				if other.isLast() && other.K >= cond.K && trailingMatches(scores, other) == 0 {
					brokenLarger = true
					break
				}
			}
			if !brokenLarger {
				return StateCareful
			}
		}
		return StateWaiting
	}
	if len(b.Conds) == 0 {
		if b.WaitRounds <= 1 || c.Rounds >= 1 {
			return StateCareful
		}
		return StateWaiting
	}
	return StateWaiting
}

func (c Cond) isLast() bool {
	switch c.Kind {
	case "last_below", "last_above", "last_atleast", "last_atmost":
		return true
	default:
		return false
	}
}

func (c Cond) matchValue(v float64) bool {
	switch c.Kind {
	case "last_below":
		return v < c.X
	case "last_above":
		return v > c.X
	case "last_atleast":
		return v >= c.X
	case "last_atmost":
		return v <= c.X
	default:
		return false
	}
}

func trailingMatches(scores []float64, cond Cond) int {
	n := 0
	for i := len(scores) - 1; i >= 0; i-- {
		if cond.matchValue(scores[i]) {
			n++
		} else {
			break
		}
	}
	return n
}

func (b Block) match(scores []float64, roundsSeen int) bool {
	if len(b.Conds) == 0 {
		return roundsSeen > 0 || len(scores) > 0
	}
	for _, c := range b.Conds {
		if !c.match(scores) {
			return false
		}
	}
	return true
}

func (c Cond) match(scores []float64) bool {
	if len(scores) == 0 {
		return false
	}
	newest := scores[len(scores)-1]
	switch c.Kind {
	case "last_below", "last_above", "last_atleast", "last_atmost":
		if c.K < 1 || len(scores) < c.K {
			return false
		}
		tail := scores[len(scores)-c.K:]
		for _, v := range tail {
			if !c.matchValue(v) {
				return false
			}
		}
		return true
	case "newest_below":
		return newest < c.X
	case "newest_above":
		return newest > c.X
	case "newest_atleast":
		return newest >= c.X
	case "newest_atmost":
		return newest <= c.X
	case "newest_equals":
		return math.Abs(newest-c.X) <= newestTol
	default:
		return false
	}
}

// HistoryMultipliers parses score labels and orders multipliers oldest→newest for DSL
// evaluation. Live Aviator usually inserts new pills on the left, so DOM collection
// order is newest-first; strategies and 023 semantics use oldest→newest.
func HistoryMultipliers(raw []string) []float64 {
	values := ParseMultipliers(raw)
	if len(values) > 1 {
		slices.Reverse(values)
	}
	return values
}

// ParseMultipliers converts history labels such as "1.63x" into numbers.
func ParseMultipliers(raw []string) []float64 {
	out := make([]float64, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(s), "x"))
		if !strings.Contains(s, ".") && strings.Count(s, ",") == 1 {
			s = strings.ReplaceAll(s, ",", ".")
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out = append(out, v)
	}
	return out
}
