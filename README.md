# gomem

A small CLI that will give [ollama-door](https://github.com/e14tech/ollama-door) persistent memory for each BBS caller. Plain text files. Standard library only.

This tree is a scaffold. The commands below are the plan. Running `gomem` prints `{"error":"not implemented yet"}` and exits 1.

## Purpose

- Let the AI remember short facts about each caller across sessions.
- Store those facts as plain text files.
- Keep one caller's notes away from every other caller.

## Planned usage

`-dir DIR` is the directory that holds the caller files.

Append one line:

```sh
gomem -dir DIR remember -usernum N -user HANDLE "fact"
```

Print the last N facts. Default is 20:

```sh
gomem -dir DIR recall -usernum N -user HANDLE [-n 20]
```

Stdout is one JSON object:

- Remember succeeded: `{"ok":true}`
- Recall succeeded: `{"facts":[...]}`
- Failure: `{"error":"..."}` and a non-zero exit

## Storage

- One file per caller: `DIR/<usernum>.txt`.
- The file name is the Synchronet user number, digits only. That avoids handle collisions and path traversal.
- The first line stores the handle.
- If a later call's handle does not match, start a fresh file. Synchronet can reuse a deleted account's number, and the old notes must stay hidden.
- Cap fact length and line count.
- Skip an exact duplicate.
- Append with `O_APPEND` so two nodes can write small updates at the same time.

## Door integration

These changes are planned in ollama-door, not in this repo.

- The door fills `{usernum}` and `{user}` from the drop file. The model never supplies them, so it cannot read or write another caller's memory.
- Those `{...}` placeholders are door-filled. The door's config placeholder checks will need to support them.
- At login the door runs `recall` and appends the facts to the system prompt: `Things you know about this caller:`.
- The model writes a fact through a `remember` tool.

## Planned steps

- [ ] Flags and subcommands
- [ ] Validate usernum
- [ ] Open or create the caller file
- [ ] Handle check
- [ ] Append
- [ ] Read the last N facts
- [ ] JSON output
- [ ] Tests using `t.TempDir()`

## Build and test

```sh
make
go test ./...
```

`make` builds a static `gomem` (`CGO_ENABLED=0`). Also: `make fmt`, `make vet`, `make test`.

## License

BSD-3-Clause. See [LICENSE](LICENSE).
