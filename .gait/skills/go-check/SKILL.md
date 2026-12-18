---
name: go-check
description: Build, vet, and test this Go project after changing Go code. Use before reporting that a code change is done.
---

# Go check

Run from the repository root:

1. `gofmt -l .` — any file listed needs `gofmt -w <file>`.
2. `go vet ./...`
3. `go test ./...`

If a step fails, fix the cause and rerun from step 1. Report any failure you could not fix, with its output.
