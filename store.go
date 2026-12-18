package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxFactRunes is the longest fact gomem will store, counted in Unicode code points.
	MaxFactRunes = 256
	// MaxFacts is the most facts kept for one caller. Older facts are dropped first.
	MaxFacts = 100
	// DefaultRecallN is how many facts recall prints when -n is omitted.
	DefaultRecallN = 20
	// MaxHandleRunes is the longest caller handle gomem will accept.
	MaxHandleRunes = 64
	// MaxUsernumDigits is the longest Synchronet user number gomem will accept.
	MaxUsernumDigits = 18
)

type callerFile struct {
	handle         string
	facts          []string
	missingNewline bool
}

func callerPath(dir, usernum string) string {
	return filepath.Join(dir, usernum+".txt")
}

func validUsernum(s string) bool {
	if s == "" || len(s) > MaxUsernumDigits {
		return false
	}
	if s[0] < '1' || s[0] > '9' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func sanitizeHandle(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\x00' || unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func sanitizeFact(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\r' || r == '\n' || r == '\t' || r == '\x00' || unicode.IsSpace(r):
			b.WriteByte(' ')
		case unicode.IsControl(r):
			// Drop remaining control characters so each fact stays one line.
		default:
			b.WriteRune(r)
		}
	}
	s = strings.Join(strings.Fields(b.String()), " ")
	if utf8.RuneCountInString(s) > MaxFactRunes {
		runes := []rune(s)
		s = strings.TrimSpace(string(runes[:MaxFactRunes]))
	}
	return s
}

func readCallerFile(path string) (callerFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return callerFile{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return callerFile{}, err
	}
	if info.IsDir() {
		return callerFile{}, fmt.Errorf("%s is a directory", path)
	}

	var rec callerFile
	scanner := bufio.NewScanner(f)
	// Facts are capped, but a hand-edited line could be longer.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	first := true
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if first {
			rec.handle = strings.TrimSpace(line)
			first = false
			continue
		}
		if line == "" {
			continue
		}
		rec.facts = append(rec.facts, line)
	}
	if err := scanner.Err(); err != nil {
		return callerFile{}, err
	}

	if info.Size() > 0 {
		var last [1]byte
		if _, err := f.ReadAt(last[:], info.Size()-1); err != nil {
			return callerFile{}, err
		}
		if last[0] != '\n' {
			rec.missingNewline = true
		}
	}
	return rec, nil
}

func rememberFact(dir, usernum, handle, fact string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cannot create memory directory: %w", err)
	}
	path := callerPath(dir, usernum)

	const attempts = 64
	for i := 0; i < attempts; i++ {
		rec, err := readCallerFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("cannot read caller file: %w", err)
			}
			if err := createCallerFile(dir, path, handle, fact); err != nil {
				if os.IsExist(err) {
					continue
				}
				return fmt.Errorf("cannot create caller file: %w", err)
			}
			return nil
		}

		// An empty handle usually means another node is still creating the file.
		if rec.handle == "" {
			if i+1 < attempts {
				continue
			}
			if err := writeCallerFile(dir, path, handle, []string{fact}); err != nil {
				return fmt.Errorf("cannot reset caller file: %w", err)
			}
			return nil
		}

		if !strings.EqualFold(rec.handle, handle) {
			if err := writeCallerFile(dir, path, handle, []string{fact}); err != nil {
				return fmt.Errorf("cannot reset caller file: %w", err)
			}
			return nil
		}

		if containsFact(rec.facts, fact) {
			return nil
		}

		if rec.missingNewline || len(rec.facts) >= MaxFacts {
			facts := append(append([]string{}, rec.facts...), fact)
			if len(facts) > MaxFacts {
				facts = facts[len(facts)-MaxFacts:]
			}
			if err := writeCallerFile(dir, path, rec.handle, facts); err != nil {
				return fmt.Errorf("cannot rewrite caller file: %w", err)
			}
			if stored, err := factStored(path, handle, fact); err != nil {
				return err
			} else if stored {
				return nil
			}
			continue
		}

		if err := appendFact(path, fact); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("cannot append fact: %w", err)
		}
		if stored, err := factStored(path, handle, fact); err != nil {
			return err
		} else if stored {
			return nil
		}
	}
	return fmt.Errorf("cannot update caller file after concurrent writes")
}

func factStored(path, handle, fact string) (bool, error) {
	rec, err := readCallerFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("cannot read caller file: %w", err)
	}
	if rec.handle == "" || !strings.EqualFold(rec.handle, handle) {
		return false, nil
	}
	return containsFact(rec.facts, fact), nil
}

func recallFacts(dir, usernum, handle string, n int) ([]string, error) {
	path := callerPath(dir, usernum)
	rec, err := readCallerFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("cannot read caller file: %w", err)
	}
	if rec.handle == "" || !strings.EqualFold(rec.handle, handle) {
		return []string{}, nil
	}
	facts := rec.facts
	if n < len(facts) {
		facts = facts[len(facts)-n:]
	}
	out := make([]string, len(facts))
	copy(out, facts)
	return out, nil
}

func containsFact(facts []string, fact string) bool {
	for _, existing := range facts {
		if existing == fact {
			return true
		}
	}
	return false
}

func createCallerFile(dir, path, handle, fact string) error {
	tmp, err := os.CreateTemp(dir, "gomem-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()

	if err := tmp.Chmod(0o644); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(tmp, "%s\n%s\n", handle, fact); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Link installs a complete file only if path does not already exist.
	if err := os.Link(tmpName, path); err != nil {
		if _, statErr := os.Lstat(path); statErr == nil {
			return os.ErrExist
		}
		return err
	}
	return nil
}

func appendFact(path, fact string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := fmt.Fprintf(f, "%s\n", fact)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func writeCallerFile(dir, path, handle string, facts []string) error {
	tmp, err := os.CreateTemp(dir, "gomem-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()

	if err := tmp.Chmod(0o644); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(tmp, "%s\n", handle); err != nil {
		return err
	}
	for _, fact := range facts {
		if _, err := fmt.Fprintf(tmp, "%s\n", fact); err != nil {
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}
