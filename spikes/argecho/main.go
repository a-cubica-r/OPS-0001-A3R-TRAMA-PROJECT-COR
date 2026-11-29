// Command argecho prints its command-line arguments as a one-line JSON array.
//
// Temporary spike (S1) used to check how each shell treats the ":" marker.
// Removed when M0 closes.
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	args := os.Args[1:]

	out, err := json.Marshal(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println(string(out))
}
