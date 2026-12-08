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
