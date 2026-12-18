// Command gomem stores short facts about one BBS caller and reads them back.
//
// Usage:
//
//	gomem -dir DIR remember -usernum N -user HANDLE "fact"
//	gomem -dir DIR recall -usernum N -user HANDLE [-n 20]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, stdout io.Writer) int {
	dir, rest, err := parseGlobal(args)
	if err != nil {
		return writeError(stdout, err.Error())
	}
	if len(rest) == 0 {
		return writeError(stdout, "missing subcommand: use remember or recall")
	}

	switch rest[0] {
	case "remember":
		return cmdRemember(dir, rest[1:], stdout)
	case "recall":
		return cmdRecall(dir, rest[1:], stdout)
	default:
		return writeError(stdout, fmt.Sprintf("unknown subcommand %q: use remember or recall", rest[0]))
	}
}

func parseGlobal(args []string) (string, []string, error) {
	dir := ""
	seenDir := false
	i := 0
	for i < len(args) {
		arg := args[i]
		switch {
		case arg == "-dir" || arg == "--dir":
			if seenDir {
				return "", nil, fmt.Errorf("-dir specified more than once")
			}
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("-dir requires a directory path")
			}
			dir = args[i+1]
			seenDir = true
			i += 2
		case strings.HasPrefix(arg, "-dir="):
			if seenDir {
				return "", nil, fmt.Errorf("-dir specified more than once")
			}
			dir = strings.TrimPrefix(arg, "-dir=")
			seenDir = true
			i++
		case strings.HasPrefix(arg, "--dir="):
			if seenDir {
				return "", nil, fmt.Errorf("-dir specified more than once")
			}
			dir = strings.TrimPrefix(arg, "--dir=")
			seenDir = true
			i++
		default:
			goto done
		}
	}
done:
	if !seenDir {
		return "", nil, fmt.Errorf("-dir is required")
	}
	if strings.TrimSpace(dir) == "" {
		return "", nil, fmt.Errorf("-dir must not be empty")
	}
	return dir, args[i:], nil
}

func cmdRemember(dir string, args []string, stdout io.Writer) int {
	fs := flag.NewFlagSet("remember", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	usernum := fs.String("usernum", "", "Synchronet user number")
	user := fs.String("user", "", "caller handle")
	if err := fs.Parse(args); err != nil {
		return writeError(stdout, "remember: "+friendlyFlagError(err))
	}

	handle, err := requireHandle(*user)
	if err != nil {
		return writeError(stdout, err.Error())
	}
	if err := requireUsernum(*usernum); err != nil {
		return writeError(stdout, err.Error())
	}

	factArgs := fs.Args()
	if len(factArgs) == 0 {
		return writeError(stdout, "remember: missing fact")
	}
	fact := sanitizeFact(strings.Join(factArgs, " "))
	if fact == "" {
		return writeError(stdout, "remember: fact is empty after removing whitespace and control characters")
	}

	if err := rememberFact(dir, *usernum, handle, fact); err != nil {
		return writeError(stdout, err.Error())
	}
	return writeJSON(stdout, map[string]bool{"ok": true})
}

func cmdRecall(dir string, args []string, stdout io.Writer) int {
	fs := flag.NewFlagSet("recall", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	usernum := fs.String("usernum", "", "Synchronet user number")
	user := fs.String("user", "", "caller handle")
	n := fs.Int("n", DefaultRecallN, "number of facts to print")
	if err := fs.Parse(args); err != nil {
		return writeError(stdout, "recall: "+friendlyFlagError(err))
	}
	if fs.NArg() != 0 {
		return writeError(stdout, "recall: unexpected argument "+fmt.Sprintf("%q", fs.Arg(0)))
	}

	handle, err := requireHandle(*user)
	if err != nil {
		return writeError(stdout, err.Error())
	}
	if err := requireUsernum(*usernum); err != nil {
		return writeError(stdout, err.Error())
	}
	if *n < 1 {
		return writeError(stdout, "recall: -n must be at least 1")
	}

	facts, err := recallFacts(dir, *usernum, handle, *n)
	if err != nil {
		return writeError(stdout, err.Error())
	}
	if facts == nil {
		facts = []string{}
	}
	return writeJSON(stdout, map[string][]string{"facts": facts})
}

func requireUsernum(s string) error {
	if s == "" {
		return fmt.Errorf("-usernum is required")
	}
	if !validUsernum(s) {
		return fmt.Errorf("-usernum must be a positive integer of ASCII digits (got %q)", s)
	}
	return nil
}

func requireHandle(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("-user is required")
	}
	handle := sanitizeHandle(s)
	if handle == "" {
		return "", fmt.Errorf("-user is empty after removing control characters")
	}
	if utf8.RuneCountInString(handle) > MaxHandleRunes {
		return "", fmt.Errorf("-user is longer than %d characters", MaxHandleRunes)
	}
	return handle, nil
}

func friendlyFlagError(err error) string {
	msg := err.Error()
	msg = strings.TrimPrefix(msg, "flag: ")
	return msg
}

func writeJSON(stdout io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}

func writeError(stdout io.Writer, msg string) int {
	_ = writeJSON(stdout, map[string]string{"error": msg})
	return 1
}
