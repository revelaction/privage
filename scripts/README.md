## create-sample-repo.sh

Creates a sample privage repository in the given directory with a few
encrypted files.

Usage:

    scripts/create-sample-repo.sh <directory-name>

The directory is created under the current working directory. The binary
defaults to `privage` on `PATH`; override it with `PRIVAGE_BIN`:

    PRIVAGE_BIN=./privage scripts/create-sample-repo.sh sample-repo

It uses a throwaway `HOME`, so your real `~/.privage.conf` is not touched.
The generated key is saved as `sample-key.txt`.

## migratev1-to-v2.go

Migrates a privage repository from the v1 X25519 format to the v2 hybrid post-quantum format.

Usage:

    go run scripts/migratev1-to-v2.go -k <v1-key-file>

Run it from the repository directory. The v1 key must be a plain age key file; keys wrapped with a PIV device are not supported, so rotate them to a plain key before migrating.

The script downloads the v0.36.0 v1 binary and the latest v2 binary for the current platform. Override the downloaded binaries with `PRIVAGE_BIN_V1` and `PRIVAGE_BIN_V2`:

    PRIVAGE_BIN_V1=<v1-binary> PRIVAGE_BIN_V2=<v2-binary> go run scripts/migratev1-to-v2.go -k <v1-key-file>

It creates or reuses the hybrid key `pqkey.txt`, reencrypts every v1 file, and checks that the decrypted contents are the same before and after. Only then does it delete the v1 files and remove the decrypted plaintext files. If the script stops midway, run it again: files already in the v2 store are skipped.

Your `~/.privage.conf` is not changed. The script prints the next steps, which are moving the key `pqkey.txt` to its final location and updating the config file to point to it.
