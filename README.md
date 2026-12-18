# gomem

A small CLI that gives [ollama-door](https://github.com/e14tech/ollama-door) persistent memory for each BBS caller. Plain text files. Standard library only.

## Purpose

- Let the AI remember short facts about each caller across sessions.
- Store those facts as plain text files.
- Keep one caller's notes away from every other caller.

## Usage

`-dir DIR` is required. It is the directory that holds the caller files.

Append one line:

```sh
gomem -dir DIR remember -usernum N -user HANDLE "fact"
```

If the fact starts with `-`, put `--` before it:

```sh
gomem -dir DIR remember -usernum N -user HANDLE -- "-likes coffee"
```

Print the last N facts. Default is 20:

```sh
gomem -dir DIR recall -usernum N -user HANDLE [-n 20]
```

Stdout is one JSON object. Stderr stays empty.

- Remember succeeded: `{"ok":true}` and exit 0
- Recall succeeded: `{"facts":[...]}` and exit 0. The array is always present. An empty memory prints `{"facts":[]}`.
- Failure: `{"error":"..."}` and a non-zero exit

## Flags

| Flag | Where | Meaning |
| --- | --- | --- |
| `-dir DIR` | before the subcommand | Directory of caller files. Required. |
| `-usernum N` | `remember` and `recall` | Synchronet user number. ASCII digits only, value 1 or greater, no leading zeros. |
| `-user HANDLE` | `remember` and `recall` | Caller handle. Required. Trimmed; `\r`, `\n`, and NUL are stripped. At most 64 characters. |
| `-n N` | `recall` | How many of the newest facts to print. Default 20. Must be at least 1. |

## Storage

- One file per caller: `DIR/<usernum>.txt`.
- The file name is the Synchronet user number, digits only. That avoids handle collisions and path traversal. Values such as `0`, `-1`, `../1`, `abc`, and an empty string are rejected.
- Line 1 stores the handle, so a sysop can `cat` the file and see whose notes they are.
- Each later line is one fact, oldest first.
- If a later call's handle does not match line 1 (compared without regard to case), `recall` returns `{"facts":[]}` and `remember` starts a fresh file. Synchronet can reuse a deleted account's number, and the old notes must stay hidden.
- A fact is trimmed, folded onto one line, and stripped of control characters. An empty fact is rejected. A fact longer than 256 characters is cut to 256.
- At most 100 facts are kept per caller. When a new fact would pass that cap, the oldest facts are dropped.
- An exact duplicate is skipped. `remember` still prints `{"ok":true}`.
- A normal append uses `O_APPEND` so two BBS nodes can write small updates at the same time. A handle reset or a prune over the cap writes a temp file in `DIR` and renames it into place.
- `remember` creates `DIR` if needed. On `recall`, a missing `DIR` or a missing `<usernum>.txt` is not an error: the result is `{"facts":[]}`.

Example file `DIR/7.txt`:

```
Josh
likes coffee
plays Trade Wars
```

## Door integration

These changes are planned in ollama-door, not in this repo.

- The door fills `{usernum}` and `{user}` from the drop file. The model never supplies them, so it cannot read or write another caller's memory.
- Those `{...}` placeholders are door-filled. The door's config placeholder checks will need to support them.
- At login the door runs `recall` and appends the facts to the system prompt: `Things you know about this caller:`.
- The model writes a fact through a `remember` tool.

A future ollama-door tools entry can look like this. `{fact}` is the model argument. `{usernum}` and `{user}` must be filled by the door, not by the model:

```json
{
  "name": "remember",
  "description": "Save a short fact about this caller for later sessions",
  "params": {"fact": "A short fact to remember"},
  "command": [
    "/usr/local/bin/gomem",
    "-dir", "/var/lib/gomem",
    "remember",
    "-usernum", "{usernum}",
    "-user", "{user}",
    "--",
    "{fact}"
  ],
  "timeout": "5s",
  "status": "Remembering..."
}
```

At login the door would run:

```sh
gomem -dir /var/lib/gomem recall -usernum N -user HANDLE -n 20
```

and, when `facts` is not empty, add those lines to the system prompt.

## Build and test

```sh
make
go test ./...
```

`make` builds a static `gomem` (`CGO_ENABLED=0`). Also: `make fmt`, `make vet`, `make test`.

```sh
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
GOOS=windows GOARCH=amd64 go build ./...
```

## License

BSD-3-Clause. See [LICENSE](LICENSE).
