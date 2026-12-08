- bug: complete with privage show domain.com@myemail@mail.com: does not complete at first @ if many
- clipboard does not belong in credential -> move
- document credential custom fields Others in readme
- consider removing email and login from config struct
- privage like git current dir or not for add. maybe not
- MODERN HEADER => later
    what about 4. PROBLEM that would be future!!!!
    in header we could define privage/v2
        add code
- audit read.go audit resource leak
- audit write.go audit resource leak thead external
- doc yubikey in readme and doc file
- claude tesetscript consistency and detailed commented tests
- document yubikey
- fs.go os.HOmeDIR as var and as type fucnt in types. two different approaches for mocking unify
    -unify
-fs brittle for open 
	fs needed?
    also var consquences for parallel tests
    at leaset document better in relation to parallel tests
- unit tests rotate init etc
- if s.Id.Id == nil { check unify in main?
	setup hasId other methods?
- status code review of the output 
- pin Auth PIN
    - considerations with autocompletion
    - enforce no AUth, per slot??
- clipboard second argument like show 
- fields command?

# cmd/privage parse: move cli to option structs in parse instead of current

- `cmd/privage/parse.go` — all `parse*Args` functions return bare values or tuples.
- `cmd/privage/main.go` — `runCommand` passes those values as separate command parameters.

# cmd/privage add: open the credential source once

The credential path is currently stat'ed via `fs.FileExists`, opened via `credential.ValidateFile`, then opened again in `addFile`; open it once and reuse the descriptor.

- `cmd/privage/add.go` — `addCommand`: `os.Open` once, `credential.Validate(f)`, `f.Seek(0, io.SeekStart)`, pass the open reader to `addFile`.
- `cmd/privage/add.go` — `addFile`: take the already-open reader instead of calling `os.Open`.
- `credential/credential.go` — `Validate(io.Reader)` already exists; `ValidateFile` is not needed here.
- `cmd/privage/write.go` — `encryptSave` stays unchanged; it already takes `io.Reader`.
- Do not use `fs.OpenFile`; it returns `io.ReadCloser` and drops `Seek`.

# cmd/privage rotate: put the bug of rotate in todo with the pointer to the fix

First `privage rotate` fails with `could not open key file .../privage-key-rotate.txt: no such file or directory`, before any re-encryption; reproduced in the manual sandbox of `impl-header-v2.md` (Verification Phase) on both the v2 header code and clean HEAD, so it is pre-existing and unrelated to the header format.

- `cmd/privage/rotate.go` — `rotate`, non-PIV branch (lines 82-93): `fs.OpenFile(idRotatePath)` errors when `privage-key-rotate.txt` does not exist yet and the function returns immediately.
- `cmd/privage/rotate.go` — `rotate`, PIV branch (lines 60-81): same unconditional open-and-return pattern before loading the rotate key.
- `cmd/privage/rotate.go` — `rotate`, create branch (lines 122-202): guarded by `idRotate.Err != nil`, but unreachable for a missing rotate key file because the open error returns earlier; fix pointer: treat a missing rotate key file as `idRotate.Err` set (skip the load instead of returning) so the create branch runs on first rotate.
- `fs/fs.go` — `OpenFile` (lines 119-121): plain `os.Open`, so a missing file surfaces as an error to the caller above.
- Regression: commit `e3ca671` (2026-01-03, “refactor: use fs.OpenFile for identity loading”) replaced `id.Load(idRotatePath)` — which recorded the failure in `idRotate.Err` and let the create branch run — with `fs.OpenFile` plus an immediate return on error; commit `dc86d0a` (same day) did the same for the PIV branch.
