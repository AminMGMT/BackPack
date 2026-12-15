package cli

import (
	"github.com/backpack/backpack/internal/manage"
	"github.com/backpack/backpack/internal/testhistory"
)

func runTestHistory(args []string) Result {
	asJSON, rest := takeJSONFlag(args)
	if len(rest) != 1 || (rest[0] != "history" && rest[0] != "compare") {
		return fail(CodeUsage, "usage: backpack test history|compare [--json]\n")
	}
	runs, err := manage.LoadConnTestHistory()
	var result Result
	switch {
	case !asJSON:
		result = ok(manage.ConnTestHistoryTable(runs, rest[0] == "compare"))
	case rest[0] == "compare":
		result = jsonResult(testhistory.Compare(runs))
	default:
		result = jsonResult(runs)
	}
	if err != nil {
		result.Err, result.Code = err.Error()+"\n", CodeFailed
	}
	return result
}
