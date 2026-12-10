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
