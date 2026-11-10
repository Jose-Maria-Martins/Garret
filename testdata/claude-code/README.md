# Claude Code fixtures

One JSON payload per file, one file per kind of hook event or tool.

These fixtures are built by hand from the examples and field lists in the Claude Code hooks reference (https://code.claude.com/docs/en/hooks, checked on 10 Nov 2026). They are not captures from a real session. They get replaced by real captures once the hooks are installed on this machine.

`minimal_empty.json` and `unknown_event.json` are there to check that missing or unknown fields never cause a panic. The expected result for every file is in `internal/adapter/claudecode/normalize_test.go`; the test fails if a fixture has no expected row.
