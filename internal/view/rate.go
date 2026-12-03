package view

import (
	"fmt"
	"strconv"

	"github.com/henry40408/pingward/internal/models"
)

// RunWindow is how many of a check's newest finished runs its success rate covers.
const RunWindow = 1000

// Rate is a check's success rate ready for display.
type Rate struct {
	Percent string // "94.1%"; "—" before any run has finished
	// The rest are empty before any run has finished.
	Fraction string // "32/34"
	Runs     string // "32 of 34 runs"
	Failed   string // "2 failed"
}

// SuccessRate formats a tally of at most RunWindow finished runs.
func SuccessRate(tally models.RunTally) Rate {
	if tally.Finished == 0 {
		return Rate{Percent: "—"}
	}
	succeeded, finished := FmtCount(tally.Succeeded), FmtCount(tally.Finished)
	return Rate{
		Percent:  percent(tally),
		Fraction: succeeded + "/" + finished,
		Runs:     succeeded + " of " + runsPhrase(tally.Finished),
		Failed:   FmtCount(tally.Finished-tally.Succeeded) + " failed",
	}
}

// percent rounds down to one decimal, so only an unbroken record reads "100%".
func percent(tally models.RunTally) string {
	if tally.Succeeded == tally.Finished {
		return "100%"
	}
	permille := tally.Succeeded * 1000 / tally.Finished
	return fmt.Sprintf("%d.%d%%", permille/10, permille%10)
}

// runsPhrase says "the last" once the window is full and older runs fall outside it.
func runsPhrase(finished int64) string {
	switch {
	case finished >= RunWindow:
		return "the last " + FmtCount(finished) + " runs"
	case finished == 1:
		return "1 run"
	}
	return FmtCount(finished) + " runs"
}

// FmtCount renders a non-negative count with thousands separators: "1,000".
func FmtCount(n int64) string {
	if n < 1000 {
		return strconv.FormatInt(n, 10)
	}
	return fmt.Sprintf("%s,%03d", FmtCount(n/1000), n%1000)
}
