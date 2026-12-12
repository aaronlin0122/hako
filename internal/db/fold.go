package db

import (
	"database/sql/driver"
	"strings"

	"modernc.org/sqlite" // pure-Go SQLite driver, registered as "sqlite"
)

// fold(text) is text in upper case for every script, for comparing names
// the way Windows does: SQLite's own lower() and upper() change ASCII only,
// so Ä.txt and ä.txt would count as two names.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("fold", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		switch v := args[0].(type) {
		case string:
			return strings.ToUpper(v), nil
		case []byte:
			return strings.ToUpper(string(v)), nil
		default:
			return v, nil
		}
	})
}
