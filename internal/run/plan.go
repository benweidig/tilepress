package run

// Status is what exists at a job's target before the run.
type Status int

const (
	// Free means the target does not exist.
	Free Status = iota
	// Taken means the target exists and is not an up-to-date result of this run.
	Taken
	// UpToDate means the target was written by the same tool version and settings from the same
	// source. In place, it means the source is already optimized with them.
	UpToDate
)

// Policy is the conflict handling chosen on the command line.
type Policy int

const (
	// Ask lists the conflicts and asks once.
	Ask Policy = iota
	// Force replaces every conflict and redoes up-to-date books.
	Force
	// SkipAll skips every conflict.
	SkipAll
)

// Action is what happens to one job.
type Action int

const (
	Write Action = iota
	Replace
	SkipTaken
	SkipUpToDate
	// Pending waits for the answer to the conflict prompt.
	Pending
)

func (a Action) String() string {
	switch a {
	case Write:
		return "write"
	case Replace:
		return "replace"
	case SkipTaken:
		return "skip: exists"
	case SkipUpToDate:
		return "skip: up to date"
	default:
		return "pending"
	}
}

// Writes reports whether the action produces an output file.
func (a Action) Writes() bool { return a == Write || a == Replace }

// Item is one job with its status and decided action.
type Item struct {
	Job    Job
	Status Status
	Action Action
}

// Decide assigns an action to every job.
//
// A Free target is written. An UpToDate target is redone only under Force. A Taken target is
// replaced under Force and skipped under SkipAll. Under Ask it becomes Pending when a terminal can
// answer, and is skipped otherwise.
func Decide(items []Item, policy Policy, interactive bool) []Item {
	out := make([]Item, len(items))
	for i, it := range items {
		it.Action = decideOne(it.Status, policy, interactive)
		out[i] = it
	}
	return out
}

func decideOne(s Status, policy Policy, interactive bool) Action {
	switch s {
	case Free:
		return Write
	case UpToDate:
		if policy == Force {
			return Replace
		}
		return SkipUpToDate
	default:
		switch {
		case policy == Force:
			return Replace
		case policy == SkipAll:
			return SkipTaken
		case interactive:
			return Pending
		default:
			return SkipTaken
		}
	}
}

// Answer is the reply to the conflict prompt.
type Answer int

const (
	AnswerAbort Answer = iota
	AnswerReplace
	AnswerSkip
)

// Resolve applies the prompt answer to every pending item.
// It returns false when the answer is to abort.
func Resolve(items []Item, a Answer) ([]Item, bool) {
	if a == AnswerAbort {
		return nil, false
	}
	out := make([]Item, len(items))
	for i, it := range items {
		if it.Action == Pending {
			if a == AnswerReplace {
				it.Action = Replace
			} else {
				it.Action = SkipTaken
			}
		}
		out[i] = it
	}
	return out, true
}

// Filter returns the items for which keep is true.
func Filter(items []Item, keep func(Item) bool) []Item {
	var out []Item
	for _, it := range items {
		if keep(it) {
			out = append(out, it)
		}
	}
	return out
}
