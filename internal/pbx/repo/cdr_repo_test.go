package repo

import (
	"reflect"
	"testing"
	"time"
)

func boolPtr(b bool) *bool { return &b }

func TestBuildCdrWhereEmpty(t *testing.T) {
	cond, args := buildCdrWhere(CdrQuery{})
	if cond != "" || args != nil {
		t.Fatalf("空条件应返回空串与 nil，got cond=%q args=%v", cond, args)
	}
}

func TestBuildCdrWhereFilters(t *testing.T) {
	start := time.Date(2026, 12, 12, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 12, 13, 0, 0, 0, 0, time.Local)

	cond, args := buildCdrWhere(CdrQuery{
		StartTime:   &start,
		EndTime:     &end,
		Caller:      "1001",
		Destination: "8000",
		Context:     "default",
		HangupCause: "NORMAL_CLEARING",
		Answered:    boolPtr(true),
		MinBillsec:  30,
	})

	wantCond := " WHERE end_stamp >= ? AND end_stamp < ?" +
		" AND caller_id_number LIKE ? ESCAPE '!'" +
		" AND destination_number LIKE ? ESCAPE '!'" +
		" AND context = ? AND hangup_cause = ?" +
		" AND answer_stamp IS NOT NULL AND billsec >= ?"
	if cond != wantCond {
		t.Fatalf("条件不匹配\n want=%s\n  got=%s", wantCond, cond)
	}

	wantArgs := []interface{}{start, end, "%1001%", "%8000%", "default", "NORMAL_CLEARING", int64(30)}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("参数不匹配\n want=%v\n  got=%v", wantArgs, args)
	}
}

func TestBuildCdrWhereNotAnswered(t *testing.T) {
	cond, args := buildCdrWhere(CdrQuery{Answered: boolPtr(false)})
	if cond != " WHERE answer_stamp IS NULL" || len(args) != 0 {
		t.Fatalf("未接通条件不正确，got cond=%q args=%v", cond, args)
	}
}

func TestLikePatternEscapesWildcards(t *testing.T) {
	cases := map[string]string{
		"1001":   "%1001%",
		"100%":   "%100!%%",
		"a_b":    "%a!_b%",
		"!a":     "%!!a%",
		"a%b_c!": "%a!%b!_c!!%",
	}
	for in, want := range cases {
		if got := likePattern(in); got != want {
			t.Fatalf("likePattern(%q)=%q, want %q", in, got, want)
		}
	}
}
