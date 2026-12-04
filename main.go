// Command gomem stores short facts about one BBS caller and reads them back.
//
// Planned subcommands (not implemented):
//
//	remember   append one fact
//	recall     print the last N facts
//
// Planned usage:
//
//	gomem -dir DIR remember -usernum N -user HANDLE "fact"
//	gomem -dir DIR recall -usernum N -user HANDLE [-n 20]
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println(`{"error":"not implemented yet"}`)
	os.Exit(1)
}
