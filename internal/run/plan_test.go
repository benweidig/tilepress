package run

import "testing"

func TestDecide(t *testing.T) {
	tests := []struct {
		name        string
		status      Status
		policy      Policy
		interactive bool
		want        Action
	}{
		{"free target is written", Free, Ask, true, Write},
		{"free target is written under skip", Free, SkipAll, false, Write},
		{"taken target waits for the prompt", Taken, Ask, true, Pending},
		{"taken target without terminal is skipped", Taken, Ask, false, SkipTaken},
		{"taken target is replaced under force", Taken, Force, false, Replace},
		{"taken target is skipped under skip", Taken, SkipAll, true, SkipTaken},
		{"up-to-date target is skipped", UpToDate, Ask, true, SkipUpToDate},
		{"up-to-date target is skipped under skip", UpToDate, SkipAll, true, SkipUpToDate},
		{"up-to-date target is redone under force", UpToDate, Force, true, Replace},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ARRANGE
			items := []Item{{Job: Job{Source: "a.epub", Target: "out/a.epub"}, Status: tt.status}}

			// ACT
			got := Decide(items, tt.policy, tt.interactive)

			// ASSERT
			if got[0].Action != tt.want {
				t.Errorf("action = %v, want %v", got[0].Action, tt.want)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	// ARRANGE
	items := []Item{{Action: Write}, {Action: Pending}, {Action: SkipUpToDate}}

	tests := []struct {
		name   string
		answer Answer
		want   []Action
		wantOK bool
	}{
		{"replace", AnswerReplace, []Action{Write, Replace, SkipUpToDate}, true},
		{"skip", AnswerSkip, []Action{Write, SkipTaken, SkipUpToDate}, true},
		{"abort", AnswerAbort, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got, ok := Resolve(items, tt.answer)

			// ASSERT
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			for i, a := range tt.want {
				if got[i].Action != a {
					t.Errorf("item %d action = %v, want %v", i, got[i].Action, a)
				}
			}
			if items[1].Action != Pending {
				t.Error("Resolve changed its input")
			}
		})
	}
}
