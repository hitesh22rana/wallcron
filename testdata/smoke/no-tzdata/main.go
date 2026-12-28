// Command no-tzdata is a standalone consumer smoke test: without
// embedded timezone data and with runtime zoneinfo hidden, UTC works
// and a catalog zone reports ErrTimezoneUnavailable.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/hitesh22rana/wallcron"
)

func main() {
	if _, err := wallcron.Parse("0 9 * * *", "UTC"); err != nil {
		fmt.Fprintln(os.Stderr, "UTC parse:", err)
		os.Exit(1)
	}
	_, err := wallcron.Parse("0 9 * * *", "America/New_York")
	if !errors.Is(err, wallcron.ErrTimezoneUnavailable) {
		fmt.Fprintln(os.Stderr, "New York parse error =", err, "want ErrTimezoneUnavailable")
		os.Exit(1)
	}
	fmt.Println("no-tzdata smoke ok")
}
