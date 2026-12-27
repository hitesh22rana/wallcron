// Command basic shows the smallest wallcron program: parse a stored
// schedule, validate it at an anchor, and print the next occurrence.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/hitesh22rana/wallcron"
)

func main() {
	schedule, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	now := time.Now()
	if err := schedule.ValidateAt(now); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("%s\nnext: %s\ncanonical: %s\ncatalog: %s\n",
		schedule, schedule.Next(now).Format(time.RFC3339),
		schedule.Canonical(), wallcron.TimezoneCatalogVersion())
}
