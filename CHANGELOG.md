# Changelog

## v1.0.0 (2026-12-18)

First release of gomem, a standard-library CLI that stores per-caller BBS memory as one plain text file per Synchronet user number.

- `remember` appends one sanitized fact. `recall` prints the last N facts as JSON. Stdout is always one JSON object.
- `-dir` is required. `-usernum` must be a positive ASCII integer. `-user` is required.
- Line 1 of `<usernum>.txt` is the caller handle. A handle mismatch hides the old notes on `recall` and starts a fresh file on `remember`.
- Facts are capped at 256 characters. Each caller keeps at most 100 facts, newest first when pruning. Exact duplicates are skipped.
- Normal appends use `O_APPEND`. Handle resets and cap pruning write a temp file and rename it into place.
