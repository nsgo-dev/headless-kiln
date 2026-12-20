package match3art

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/match3"
)

// Policies are the move choices a play-test can make, by -policy name: goal (match3.PolicyGoalFirst, the move that advances the goals most), best (match3.PolicyBestScore, the highest-scoring move, as Board.Hint picks) and random (match3.PolicyRandom).
var Policies = map[string]match3.Policy{
	"goal":   match3.PolicyGoalFirst,
	"best":   match3.PolicyBestScore,
	"random": match3.PolicyRandom,
}

// PolicyNames are the policies' names, sorted.
func PolicyNames() []string {
	out := make([]string, 0, len(Policies))
	for k := range Policies {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// PlayOptions configure a play-test.
type PlayOptions struct {
	Trials int
	Seed   uint64
	Policy string
}

// PlayReport is what a play-test measured, every mean rounded to 0.0001.
type PlayReport struct {
	Trials  int     `json:"trials"`
	Seed    uint64  `json:"seed"`
	Policy  string  `json:"policy"`
	Wins    int     `json:"wins"`
	WinRate float64 `json:"winRate"`
	// Moves is the level's move limit, 0 on a timed level.
	Moves int `json:"moves"`
	// MeanMovesLeft is the moves the won trials had left on average, on a level with a move limit.
	MeanMovesLeft float64 `json:"meanMovesLeft"`
	// MeanMovesUsed and MedianMoves are the swaps every trial made.
	MeanMovesUsed float64 `json:"meanMovesUsed"`
	MedianMoves   float64 `json:"medianMoves"`
	// MeanGoalProgress is match3's Board.GoalProgress at the end of a trial, averaged: 1 when every goal is met.
	MeanGoalProgress float64 `json:"meanGoalProgress"`
	MeanScore        float64 `json:"meanScore"`
	MeanReshuffles   float64 `json:"meanReshuffles"`
	MeanMaxCombo     float64 `json:"meanMaxCombo"`
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// Playtest plays level trials times with match3.Simulate, each trial seeded from seed as Simulate derives it, so the same level, options and seed give the same report.
func Playtest(level match3.Level, o PlayOptions) (*PlayReport, error) {
	policy, ok := Policies[o.Policy]
	if !ok {
		return nil, fmt.Errorf("policy must be one of %s, got %q", strings.Join(PolicyNames(), ", "), o.Policy)
	}
	if o.Trials < 1 {
		return nil, fmt.Errorf("trials must be at least 1, got %d", o.Trials)
	}
	rep, err := match3.Simulate(level, match3.SimOptions{Trials: o.Trials, Seed: o.Seed, Policy: policy})
	if err != nil {
		return nil, err
	}
	r := &PlayReport{
		Trials: rep.Trials, Seed: o.Seed, Policy: o.Policy, Wins: rep.Wins, WinRate: round4(rep.WinRate), Moves: level.Moves,
		MeanMovesUsed: round4(rep.AvgMoves), MedianMoves: rep.MedianMoves, MeanScore: round4(rep.AvgScore),
		MeanReshuffles: round4(rep.AvgReshuffles), MeanMaxCombo: round4(rep.AvgMaxCombo),
	}
	var progress, left float64
	for _, run := range rep.Runs {
		progress += run.GoalProgress
		if run.Won && level.Moves > 0 {
			left += float64(level.Moves - run.Moves)
		}
	}
	r.MeanGoalProgress = round4(progress / float64(len(rep.Runs)))
	if rep.Wins > 0 {
		r.MeanMovesLeft = round4(left / float64(rep.Wins))
	}
	return r, nil
}
