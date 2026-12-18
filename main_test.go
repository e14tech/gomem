package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

func TestRememberAndRecallHappyPath(t *testing.T) {
	dir := t.TempDir()
	mustRemember(t, dir, "7", "Josh", "likes coffee")
	mustRemember(t, dir, "7", "Josh", "plays Trade Wars")

	got := mustRecall(t, dir, "7", "Josh", 20)
	want := []string{"likes coffee", "plays Trade Wars"}
	if !equalStrings(got, want) {
		t.Fatalf("facts = %#v, want %#v", got, want)
	}

	body, err := os.ReadFile(filepath.Join(dir, "7.txt"))
	if err != nil {
		t.Fatal(err)
	}
	wantFile := "Josh\nlikes coffee\nplays Trade Wars\n"
	if string(body) != wantFile {
		t.Fatalf("file = %q, want %q", body, wantFile)
	}
}

func TestRecallMissingDirAndFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-dir")
	got := mustRecall(t, missing, "1", "Josh", 20)
	if got == nil || len(got) != 0 {
		t.Fatalf("missing dir facts = %#v, want empty slice", got)
	}

	dir := t.TempDir()
	got = mustRecall(t, dir, "1", "Josh", 20)
	if got == nil || len(got) != 0 {
		t.Fatalf("missing file facts = %#v, want empty slice", got)
	}

	out, code := runCLI(t, "-dir", dir, "recall", "-usernum", "1", "-user", "Josh")
	if code != 0 {
		t.Fatalf("exit %d, stdout %s", code, out)
	}
	if strings.TrimSpace(out) != `{"facts":[]}` {
		t.Fatalf("stdout = %q, want {\"facts\":[]}", out)
	}
}

func TestRecallLastNChronological(t *testing.T) {
	dir := t.TempDir()
	for i := 1; i <= 5; i++ {
		mustRemember(t, dir, "3", "Ada", fmt.Sprintf("fact %d", i))
	}

	got := mustRecall(t, dir, "3", "Ada", 3)
	want := []string{"fact 3", "fact 4", "fact 5"}
	if !equalStrings(got, want) {
		t.Fatalf("facts = %#v, want %#v", got, want)
	}

	got = mustRecall(t, dir, "3", "Ada", 20)
	want = []string{"fact 1", "fact 2", "fact 3", "fact 4", "fact 5"}
	if !equalStrings(got, want) {
		t.Fatalf("all facts = %#v, want %#v", got, want)
	}
}

func TestInvalidUsernum(t *testing.T) {
	dir := t.TempDir()
	cases := []string{"0", "-1", "../1", "abc", "", "1/2", " 1", "01", "1.txt"}
	for _, usernum := range cases {
		args := []string{"-dir", dir, "remember", "-user", "Josh", "hello"}
		if usernum != "" {
			args = []string{"-dir", dir, "remember", "-usernum", usernum, "-user", "Josh", "hello"}
		}
		out, code := runCLI(t, args...)
		if code == 0 {
			t.Fatalf("usernum %q: expected non-zero exit, stdout %s", usernum, out)
		}
		assertErrorJSON(t, out)

		out, code = runCLI(t, "-dir", dir, "recall", "-usernum", usernum, "-user", "Josh")
		if usernum == "" {
			out, code = runCLI(t, "-dir", dir, "recall", "-user", "Josh")
		}
		if code == 0 {
			t.Fatalf("recall usernum %q: expected non-zero exit, stdout %s", usernum, out)
		}
		assertErrorJSON(t, out)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("invalid usernum wrote files: %v", entries)
	}
}

func TestHandleMismatchRecallDoesNotLeak(t *testing.T) {
	dir := t.TempDir()
	mustRemember(t, dir, "9", "OldCaller", "secret note")

	got := mustRecall(t, dir, "9", "NewCaller", 20)
	if len(got) != 0 {
		t.Fatalf("leaked facts %#v", got)
	}

	out, code := runCLI(t, "-dir", dir, "recall", "-usernum", "9", "-user", "NewCaller")
	if code != 0 {
		t.Fatalf("exit %d, stdout %s", code, out)
	}
	if strings.Contains(out, "secret") {
		t.Fatalf("stdout leaked old notes: %s", out)
	}
}

func TestHandleMismatchRememberStartsFresh(t *testing.T) {
	dir := t.TempDir()
	mustRemember(t, dir, "9", "OldCaller", "secret note")
	mustRemember(t, dir, "9", "NewCaller", "fresh fact")

	got := mustRecall(t, dir, "9", "NewCaller", 20)
	want := []string{"fresh fact"}
	if !equalStrings(got, want) {
		t.Fatalf("facts = %#v, want %#v", got, want)
	}

	body, err := os.ReadFile(filepath.Join(dir, "9.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "secret") || strings.Contains(string(body), "OldCaller") {
		t.Fatalf("old caller data still in file: %q", body)
	}
	if string(body) != "NewCaller\nfresh fact\n" {
		t.Fatalf("file = %q", body)
	}

	got = mustRecall(t, dir, "9", "OldCaller", 20)
	if len(got) != 0 {
		t.Fatalf("old handle still recalled %#v", got)
	}
}

func TestHandleMatchIsCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	mustRemember(t, dir, "2", "Josh", "likes tea")
	got := mustRecall(t, dir, "2", "josh", 20)
	want := []string{"likes tea"}
	if !equalStrings(got, want) {
		t.Fatalf("facts = %#v, want %#v", got, want)
	}
}

func TestDuplicateSkipping(t *testing.T) {
	dir := t.TempDir()
	mustRemember(t, dir, "4", "Josh", "likes coffee")
	mustRemember(t, dir, "4", "Josh", "likes coffee")
	mustRemember(t, dir, "4", "Josh", "  likes coffee  ")

	got := mustRecall(t, dir, "4", "Josh", 20)
	want := []string{"likes coffee"}
	if !equalStrings(got, want) {
		t.Fatalf("facts = %#v, want %#v", got, want)
	}
}

func TestFactSanitizationAndLengthCap(t *testing.T) {
	dir := t.TempDir()
	mustRemember(t, dir, "5", "Josh", "  hello\r\nworld\x00\tthere  ")
	got := mustRecall(t, dir, "5", "Josh", 20)
	want := []string{"hello world there"}
	if !equalStrings(got, want) {
		t.Fatalf("facts = %#v, want %#v", got, want)
	}

	long := strings.Repeat("a", MaxFactRunes+40)
	mustRemember(t, dir, "5", "Josh", long)
	got = mustRecall(t, dir, "5", "Josh", 20)
	if len(got) != 2 {
		t.Fatalf("facts = %#v", got)
	}
	if utf8.RuneCountInString(got[1]) != MaxFactRunes {
		t.Fatalf("capped fact length = %d, want %d", utf8.RuneCountInString(got[1]), MaxFactRunes)
	}

	out, code := runCLI(t, "-dir", dir, "remember", "-usernum", "5", "-user", "Josh", "   \n\t  ")
	if code == 0 {
		t.Fatalf("empty fact succeeded: %s", out)
	}
	assertErrorJSON(t, out)
}

func TestFactStartingWithDash(t *testing.T) {
	dir := t.TempDir()
	out, code := runCLI(t, "-dir", dir, "remember", "-usernum", "6", "-user", "Josh", "--", "-likes coffee")
	if code != 0 {
		t.Fatalf("exit %d, stdout %s", code, out)
	}
	if strings.TrimSpace(out) != `{"ok":true}` {
		t.Fatalf("stdout = %q", out)
	}
	got := mustRecall(t, dir, "6", "Josh", 20)
	want := []string{"-likes coffee"}
	if !equalStrings(got, want) {
		t.Fatalf("facts = %#v, want %#v", got, want)
	}
}

func TestLineCountCapPruning(t *testing.T) {
	dir := t.TempDir()
	for i := 1; i <= MaxFacts+5; i++ {
		mustRemember(t, dir, "8", "Josh", fmt.Sprintf("fact %d", i))
	}

	got := mustRecall(t, dir, "8", "Josh", MaxFacts)
	if len(got) != MaxFacts {
		t.Fatalf("stored %d facts, want %d", len(got), MaxFacts)
	}
	if got[0] != "fact 6" {
		t.Fatalf("oldest kept fact = %q, want fact 6", got[0])
	}
	if got[len(got)-1] != fmt.Sprintf("fact %d", MaxFacts+5) {
		t.Fatalf("newest fact = %q", got[len(got)-1])
	}

	body, err := os.ReadFile(filepath.Join(dir, "8.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
	if len(lines) != MaxFacts+1 {
		t.Fatalf("file has %d lines, want %d", len(lines), MaxFacts+1)
	}
	if lines[0] != "Josh" {
		t.Fatalf("handle line = %q", lines[0])
	}
}

func TestConcurrentAppends(t *testing.T) {
	dir := t.TempDir()
	const n = 40
	var wg sync.WaitGroup
	errCh := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var buf bytes.Buffer
			code := run([]string{"-dir", dir, "remember", "-usernum", "11", "-user", "Josh", fmt.Sprintf("concurrent %d", i)}, &buf)
			if code != 0 {
				errCh <- fmt.Sprintf("exit %d: %s", code, buf.String())
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Error(msg)
	}

	got := mustRecall(t, dir, "11", "Josh", MaxFacts)
	if len(got) != n {
		t.Fatalf("got %d facts, want %d: %#v", len(got), n, got)
	}
	seen := make(map[string]bool, n)
	for _, fact := range got {
		seen[fact] = true
	}
	for i := 0; i < n; i++ {
		fact := fmt.Sprintf("concurrent %d", i)
		if !seen[fact] {
			t.Errorf("missing %q", fact)
		}
	}
}

func TestRememberCreatesDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "memory")
	mustRemember(t, dir, "1", "Josh", "hello")
	got := mustRecall(t, dir, "1", "Josh", 20)
	want := []string{"hello"}
	if !equalStrings(got, want) {
		t.Fatalf("facts = %#v, want %#v", got, want)
	}
}

func TestMissingFlagsAndEmptyHandle(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"remember", "-usernum", "1", "-user", "Josh", "hello"},
		{"-dir", dir, "remember", "-usernum", "1", "hello"},
		{"-dir", dir, "remember", "-usernum", "1", "-user", "   ", "hello"},
		{"-dir", dir, "remember", "-usernum", "1", "-user", "Josh"},
		{"-dir", dir},
		{"-dir", dir, "forget"},
	}
	for _, args := range cases {
		out, code := runCLI(t, args...)
		if code == 0 {
			t.Fatalf("args %v: expected error, stdout %s", args, out)
		}
		assertErrorJSON(t, out)
	}
}

func TestStdoutIsAlwaysJSON(t *testing.T) {
	dir := t.TempDir()
	out, code := runCLI(t, "-dir", dir, "remember", "-usernum", "1", "-user", "Josh", "hello")
	if code != 0 {
		t.Fatalf("exit %d, stdout %s", code, out)
	}
	var ok struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal([]byte(out), &ok); err != nil || !ok.OK {
		t.Fatalf("remember stdout %q: %v", out, err)
	}

	out, code = runCLI(t, "-dir", dir, "recall", "-usernum", "1", "-user", "Josh", "-n", "20")
	if code != 0 {
		t.Fatalf("exit %d, stdout %s", code, out)
	}
	var rec struct {
		Facts []string `json:"facts"`
	}
	if err := json.Unmarshal([]byte(out), &rec); err != nil {
		t.Fatalf("recall stdout %q: %v", out, err)
	}
	if rec.Facts == nil {
		t.Fatal("facts was null")
	}
}

func mustRemember(t *testing.T, dir, usernum, user, fact string) {
	t.Helper()
	out, code := runCLI(t, "-dir", dir, "remember", "-usernum", usernum, "-user", user, fact)
	if code != 0 {
		t.Fatalf("remember exit %d: %s", code, out)
	}
	if strings.TrimSpace(out) != `{"ok":true}` {
		t.Fatalf("remember stdout = %q", out)
	}
}

func mustRecall(t *testing.T, dir, usernum, user string, n int) []string {
	t.Helper()
	out, code := runCLI(t, "-dir", dir, "recall", "-usernum", usernum, "-user", user, "-n", fmt.Sprintf("%d", n))
	if code != 0 {
		t.Fatalf("recall exit %d: %s", code, out)
	}
	var rec struct {
		Facts []string `json:"facts"`
	}
	if err := json.Unmarshal([]byte(out), &rec); err != nil {
		t.Fatalf("recall stdout %q: %v", out, err)
	}
	if rec.Facts == nil {
		t.Fatal("facts was null")
	}
	return rec.Facts
}

func runCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	var buf bytes.Buffer
	code := run(args, &buf)
	return buf.String(), code
}

func assertErrorJSON(t *testing.T, out string) {
	t.Helper()
	var payload map[string]string
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("stdout is not JSON: %q (%v)", out, err)
	}
	if payload["error"] == "" {
		t.Fatalf("missing error field: %q", out)
	}
	if len(payload) != 1 {
		t.Fatalf("unexpected JSON keys: %q", out)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
