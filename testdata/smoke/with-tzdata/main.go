// Command with-tzdata is a standalone consumer smoke test: importing
// time/tzdata makes catalog zones load with runtime zoneinfo hidden.
package main

import (
	"fmt"
	"os"
	"time"

	_ "time/tzdata"

	"github.com/hitesh22rana/wallcron"
)

func main() {
	schedule, err := wallcron.Parse("30 1 * * *", "America/New_York")
	if err != nil {
		fmt.Fprintln(os.Stderr, "New York parse:", err)
		os.Exit(1)
	}
	next := schedule.Next(time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC))
	if want := time.Date(2026, time.November, 1, 5, 30, 0, 0, time.UTC); !next.Equal(want) {
		fmt.Fprintln(os.Stderr, "next =", next, "want", want)
		os.Exit(1)
	}
	fmt.Println("with-tzdata smoke ok")
}
