// Command migratev1-to-v2 migrates a privage repository from the v1
// X25519 format to the v2 hybrid format.
//
// Run it from the repository directory:
//
//	go run ./scripts/migratev1-to-v2.go -k v1-key.txt
//
// The v1 key must be a plain age key file. Keys wrapped with a PIV
// device are not supported; rotate them to a plain key before migrating.
// The real privage configuration is never changed: the script only
// prints that it must be updated, and that the v2 key must be moved.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"filippo.io/age"
)

const (
	v1Tag               = "v0.36.0"
	pqKeyFile           = "pqkey.txt"
	githubAPI           = "https://api.github.com"
	githubRepo          = "revelaction/privage"
	userAgent           = "privage-migrate"
	releaseFileTemplate = "release-%s.tar.gz"
)

var httpClient = &http.Client{Timeout: 5 * time.Minute}

// listEntry is one label and category read from a privage list.
type listEntry struct {
	Label    string `json:"label"`
	Category string `json:"category"`
}

func main() {
	var runErr error

	// Deferred first, so this runs last, after the temp dir cleanup below.
	defer func() {
		if runErr != nil {
			_, _ = fmt.Fprintf(os.Stderr, "migrate: %v\n", runErr)
			os.Exit(1)
		}
	}()

	v1Key := flag.String("k", "", "path to the v1 key file")
	flag.Parse()

	if *v1Key == "" {
		runErr = errors.New("usage: migratev1-to-v2 -k <v1-key-file>")
		return
	}

	if flag.NArg() != 0 {
		runErr = errors.New("usage: migratev1-to-v2 -k <v1-key-file>")
		return
	}

	validateErr := validateV1Key(*v1Key)
	if validateErr != nil {
		runErr = validateErr
		return
	}

	tmpDir, binDir, mkErr := createTmpDirs()
	if mkErr != nil {
		runErr = mkErr
		return
	}
	defer func() {
		removeErr := os.RemoveAll(tmpDir)
		runErr = errors.Join(runErr, removeErr)
	}()

	v1Binary := filepath.Join(binDir, "privage-"+v1Tag)

	_, _ = fmt.Fprintf(os.Stderr, "downloading v1 binary %s...\n", v1Tag)
	v1ReleasePath, fetchErr := fetchRelease(v1Tag, tmpDir)
	if fetchErr != nil {
		runErr = fmt.Errorf("fetch v1 binary %s: %w", v1Tag, fetchErr)
		return
	}

	extractErr := extractBinary(v1ReleasePath, v1Tag, binDir)
	if extractErr != nil {
		runErr = fmt.Errorf("extract v1 binary %s: %w", v1Tag, extractErr)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "extracted v1 binary %s\n", v1Tag)

	v2Tag, tagErr := latestTag()
	if tagErr != nil {
		runErr = fmt.Errorf("fetch latest tag: %w", tagErr)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "latest release is %s\n", v2Tag)

	v2Binary := filepath.Join(binDir, "privage-"+v2Tag)

	_, _ = fmt.Fprintf(os.Stderr, "downloading v2 binary %s...\n", v2Tag)
	v2ReleasePath, fetchErr := fetchRelease(v2Tag, tmpDir)
	if fetchErr != nil {
		runErr = fmt.Errorf("fetch v2 binary %s: %w", v2Tag, fetchErr)
		return
	}

	extractErr = extractBinary(v2ReleasePath, v2Tag, binDir)
	if extractErr != nil {
		runErr = fmt.Errorf("extract v2 binary %s: %w", v2Tag, extractErr)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "extracted v2 binary %s\n", v2Tag)

	v1Entries, listErr := listEntries(v1Binary, *v1Key)
	if listErr != nil {
		runErr = fmt.Errorf("list v1 repository: %w", listErr)
		return
	}

	if len(v1Entries) == 0 {
		_, _ = fmt.Fprintf(os.Stderr, "v1 repository has no v1 files; nothing to migrate\n")

		runErr = deleteUnencrypted(v2Binary)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "found %d v1 files\n", len(v1Entries))

	pqExists, pqErr := PqKeyExists(pqKeyFile)
	if pqErr != nil {
		runErr = pqErr
		return
	}

	if pqExists {
		_, _ = fmt.Fprintf(os.Stderr, "using existing pq key %s\n", pqKeyFile)
	} else {
		_, _ = fmt.Fprintf(os.Stderr, "creating pq key %s...\n", pqKeyFile)

		createErr := createPqKey(pqKeyFile)
		if createErr != nil {
			runErr = fmt.Errorf("create pq key: %w", createErr)
			return
		}
		_, _ = fmt.Fprintf(os.Stderr, "created pq key %s\n", pqKeyFile)
	}

	_, _ = fmt.Fprintf(os.Stderr, "migrating %d entries...\n", len(v1Entries))
	migrateErr := migrate(v1Binary, v2Binary, *v1Key, v1Entries)
	if migrateErr != nil {
		runErr = migrateErr
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "migrated and verified %d entries\n", len(v1Entries))

	v2Entries, listErr := listEntries(v2Binary, pqKeyFile)
	if listErr != nil {
		runErr = fmt.Errorf("list v2 repository: %w", listErr)
		return
	}

	// Every v1 entry that is still present must already be in the v2
	// store before anything is deleted.
	if !entriesContained(v1Entries, v2Entries) {
		runErr = errors.New("not all v1 entries are in the v2 repository")
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "v2 store contains the v1 entries\n")

	_, _ = fmt.Fprintf(os.Stderr, "deleting v1 files...\n")
	deleteErr := deleteV1(v1Binary, *v1Key, v1Entries)
	if deleteErr != nil {
		runErr = deleteErr
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "deleted v1 files\n")

	remaining, listErr := listEntries(v1Binary, *v1Key)
	if listErr != nil {
		runErr = fmt.Errorf("check v1 repository: %w", listErr)
		return
	}

	if len(remaining) > 0 {
		runErr = fmt.Errorf("%d v1 files remain after deletion; run the script again", len(remaining))
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "v1 repository is empty\n")

	_, _ = fmt.Fprintf(os.Stderr, "cleaning plaintext files...\n")
	cleanErr := deleteUnencrypted(v2Binary)
	if cleanErr != nil {
		runErr = fmt.Errorf("clean plaintext files: %w", cleanErr)
		return
	}

	_, _ = fmt.Fprintf(os.Stderr, "✅ Migration complete: %d v1 files migrated from %s to %s and verified; v1 files deleted.\n", len(v1Entries), v1Tag, v2Tag)
	_, _ = fmt.Fprintf(os.Stderr, "Next steps:\n")
	_, _ = fmt.Fprintf(os.Stderr, "1. 🔑 Move the pq key %s to its final location.\n", pqKeyFile)
	_, _ = fmt.Fprintf(os.Stderr, "2. 📑 Update the conf file ~/.privage.conf to point to the pq key.\n")
}

// validateV1Key checks that path is a file holding a plain v1 age key.
func validateV1Key(path string) error {
	info, statErr := os.Stat(path)
	if statErr != nil {
		return fmt.Errorf("v1 key %q: %w", path, statErr)
	}

	if info.IsDir() {
		return fmt.Errorf("v1 key %q is a directory", path)
	}

	content, readErr := os.ReadFile(path)
	if readErr != nil {
		return fmt.Errorf("v1 key %q: %w", path, readErr)
	}

	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if !strings.HasPrefix(line, "AGE-SECRET-KEY-1") {
			return fmt.Errorf("v1 key %q is not a plain v1 age key", path)
		}

		return nil
	}

	return fmt.Errorf("v1 key %q has no key", path)
}

// PqKeyExists reports whether path exists and holds a pq (hybrid) key.
func PqKeyExists(path string) (exists bool, err error) {
	file, openErr := os.Open(path)
	if openErr != nil {
		if errors.Is(openErr, os.ErrNotExist) {
			return false, nil
		}
		return false, openErr
	}
	defer func() {
		closeErr := file.Close()
		err = errors.Join(err, closeErr)
	}()

	identities, parseErr := age.ParseIdentities(file)
	if parseErr != nil {
		return false, nil
	}

	if len(identities) == 0 {
		return false, nil
	}

	_, isHybrid := identities[0].(*age.HybridIdentity)
	return isHybrid, nil
}

// createTmpDirs creates the temp directory for the run, with a bin
// subdirectory. The caller removes tmpDir when the run is over.
func createTmpDirs() (tmpDir string, binDir string, err error) {
	tmpDir, mkErr := os.MkdirTemp("", "privage-migrate-")
	if mkErr != nil {
		return "", "", mkErr
	}

	binDir = filepath.Join(tmpDir, "bin")

	mkErr = os.MkdirAll(binDir, 0o755)
	if mkErr != nil {
		removeErr := os.RemoveAll(tmpDir)
		return "", "", errors.Join(mkErr, removeErr)
	}

	return tmpDir, binDir, nil
}

// latestTag returns the latest release tag from GitHub, and nothing else.
func latestTag() (tag string, err error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", githubAPI, githubRepo)

	req, reqErr := http.NewRequest(http.MethodGet, url, nil)
	if reqErr != nil {
		return "", reqErr
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)

	resp, doErr := httpClient.Do(req)
	if doErr != nil {
		return "", doErr
	}
	defer func() {
		closeErr := resp.Body.Close()
		err = errors.Join(err, closeErr)
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API returned %s", resp.Status)
	}

	var reply struct {
		Tag string `json:"tag_name"`
	}

	decodeErr := json.NewDecoder(resp.Body).Decode(&reply)
	if decodeErr != nil {
		return "", decodeErr
	}

	if reply.Tag == "" {
		return "", errors.New("release has no tag")
	}

	tag = reply.Tag
	return tag, nil
}

// fetchRelease downloads the tar.gz release for tag on the current
// platform into the root of tmpDir and returns the path of the saved
// file.
func fetchRelease(tag string, tmpDir string) (releasePath string, err error) {
	url := fmt.Sprintf("https://github.com/%s/releases/download/%s/privage-%s-noyubikey-%s-%s.tar.gz", githubRepo, tag, tag, runtime.GOOS, runtime.GOARCH)

	releasePath = filepath.Join(tmpDir, fmt.Sprintf(releaseFileTemplate, tag))

	req, reqErr := http.NewRequest(http.MethodGet, url, nil)
	if reqErr != nil {
		return "", reqErr
	}
	req.Header.Set("User-Agent", userAgent)

	resp, doErr := httpClient.Do(req)
	if doErr != nil {
		return "", doErr
	}
	defer func() {
		closeErr := resp.Body.Close()
		err = errors.Join(err, closeErr)
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", url, resp.Status)
	}

	file, createErr := os.Create(releasePath)
	if createErr != nil {
		return "", createErr
	}
	defer func() {
		closeErr := file.Close()
		err = errors.Join(err, closeErr)
	}()

	_, copyErr := io.Copy(file, resp.Body)
	if copyErr != nil {
		return "", fmt.Errorf("download %s: %w", url, copyErr)
	}

	return releasePath, nil
}

// extractBinary extracts the privage binary for tag from the release
// file at releasePath into binDir as privage-<tag>.
func extractBinary(releasePath string, tag string, binDir string) (err error) {
	file, openErr := os.Open(releasePath)
	if openErr != nil {
		return openErr
	}
	defer func() {
		closeErr := file.Close()
		err = errors.Join(err, closeErr)
	}()

	gzipReader, gzipErr := gzip.NewReader(file)
	if gzipErr != nil {
		return gzipErr
	}
	defer func() {
		closeErr := gzipReader.Close()
		err = errors.Join(err, closeErr)
	}()

	tarReader := tar.NewReader(gzipReader)
	for {
		header, nextErr := tarReader.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return nextErr
		}

		if header.Typeflag != tar.TypeReg {
			continue
		}

		if filepath.Base(header.Name) != "privage" {
			continue
		}

		binaryPath := filepath.Join(binDir, "privage-"+tag)

		out, createErr := os.OpenFile(binaryPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
		if createErr != nil {
			return createErr
		}

		_, copyErr := io.Copy(out, tarReader)
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil {
			return errors.Join(copyErr, closeErr)
		}

		return
	}

	return errors.New("release file does not contain a privage binary")
}

// createPqKey creates a pq key at path.
func createPqKey(path string) (err error) {
	file, createErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if createErr != nil {
		return createErr
	}
	defer func() {
		closeErr := file.Close()
		err = errors.Join(err, closeErr)
	}()

	key, generateErr := age.GenerateHybridIdentity()
	if generateErr != nil {
		return generateErr
	}

	_, writeErr := fmt.Fprintf(file, "# created: %s\n", time.Now().Format(time.RFC3339))
	if writeErr != nil {
		return writeErr
	}

	_, writeErr = fmt.Fprintf(file, "# public key: %s\n", key.Recipient())
	if writeErr != nil {
		return writeErr
	}

	_, writeErr = fmt.Fprintf(file, "%s\n", key)
	if writeErr != nil {
		return writeErr
	}

	return nil
}

// listEntries returns the labels and categories read with the given
// binary and key. An empty list prints nothing and returns no entries.
func listEntries(binary string, key string) ([]listEntry, error) {
	var output bytes.Buffer

	runErr := runBinary(&output, binary, "-r", ".", "-k", key, "list", "-j")
	if runErr != nil {
		return nil, runErr
	}

	if len(bytes.TrimSpace(output.Bytes())) == 0 {
		return nil, nil
	}

	var entries []listEntry

	decodeErr := json.Unmarshal(output.Bytes(), &entries)
	if decodeErr != nil {
		return nil, fmt.Errorf("parse list output: %w", decodeErr)
	}

	return entries, nil
}

// migrate is the main loop: it re-encrypts every v1 entry with the v2
// binary and verifies the plaintext hash before and after. Nothing is
// deleted here.
func migrate(v1Binary string, v2Binary string, v1Key string, v1Entries []listEntry) error {
	v2Entries, listErr := listEntries(v2Binary, pqKeyFile)
	if listErr != nil {
		return listErr
	}

	for i, entry := range v1Entries {
		_, printErr := fmt.Fprintf(os.Stderr, "migrating %d/%d: %s\n", i+1, len(v1Entries), entry.Label)
		if printErr != nil {
			return printErr
		}

		// privage-v1 -r . -k <v1Key> decrypt <label>
		decryptErr := runBinary(os.Stdout, v1Binary, "-r", ".", "-k", v1Key, "decrypt", entry.Label)
		if decryptErr != nil {
			return fmt.Errorf("decrypt %q with v1 binary: %w", entry.Label, decryptErr)
		}

		// sha256 of the contents of the decrypted file <label>
		v1Sum, hashErr := sha256File(entry.Label)
		if hashErr != nil {
			return fmt.Errorf("hash v1 plaintext %q: %w", entry.Label, hashErr)
		}

		// privage-v2 -r . -k pqkey.txt add <category> <label>
		addErr := runBinary(os.Stdout, v2Binary, "-r", ".", "-k", pqKeyFile, "add", entry.Category, entry.Label)
		if addErr != nil {
			// The label is already in the v2 store.
			if containsLabel(v2Entries, entry.Label) {
				// remove the decrypted file <label> left by the v1 binary
				removeErr := os.Remove(entry.Label)
				if removeErr != nil {
					return fmt.Errorf("remove plaintext %q: %w", entry.Label, removeErr)
				}

				_, writeErr := fmt.Fprintf(os.Stderr, "already migrated: %s\n", entry.Label)
				if writeErr != nil {
					return writeErr
				}

				continue
			}

			return fmt.Errorf("add %q with v2 binary: %w", entry.Label, addErr)
		}

		// remove the decrypted file <label> before verifying it with the v2 binary
		removeErr := os.Remove(entry.Label)
		if removeErr != nil {
			return fmt.Errorf("remove plaintext %q: %w", entry.Label, removeErr)
		}

		// privage-v2 -r . -k pqkey.txt decrypt <label>
		v2DecryptErr := runBinary(os.Stdout, v2Binary, "-r", ".", "-k", pqKeyFile, "decrypt", entry.Label)
		if v2DecryptErr != nil {
			return fmt.Errorf("decrypt %q with v2 binary: %w", entry.Label, v2DecryptErr)
		}

		// sha256 of the contents of the decrypted file <label>
		v2Sum, hashErr := sha256File(entry.Label)
		if hashErr != nil {
			return fmt.Errorf("hash v2 plaintext %q: %w", entry.Label, hashErr)
		}

		if v1Sum != v2Sum {
			return fmt.Errorf("content mismatch for %q", entry.Label)
		}
	}

	return nil
}

// containsLabel reports whether entries holds an entry with the given
// label.
func containsLabel(entries []listEntry, label string) bool {
	for _, entry := range entries {
		if entry.Label == label {
			return true
		}
	}

	return false
}

// entriesContained reports whether every entry in a is also in b, with
// the same label and category. The order of the lists does not matter.
func entriesContained(a []listEntry, b []listEntry) bool {
	entriesB := make(map[listEntry]struct{}, len(b))
	for _, entry := range b {
		entriesB[entry] = struct{}{}
	}

	for _, entry := range a {
		_, found := entriesB[entry]
		if !found {
			return false
		}
	}

	return true
}

// deleteV1 removes the migrated v1 files with the v1 binary.
func deleteV1(v1Binary string, v1Key string, v1Entries []listEntry) error {
	for _, entry := range v1Entries {
		// privage-v1 -r . -k <v1Key> delete <label>
		deleteErr := runBinary(os.Stdout, v1Binary, "-r", ".", "-k", v1Key, "delete", entry.Label)
		if deleteErr != nil {
			return fmt.Errorf("delete %q with v1 binary: %w", entry.Label, deleteErr)
		}
	}

	return nil
}

// deleteUnencrypted reencrypts the plaintext files and removes them.
func deleteUnencrypted(v2Binary string) error {
	return runBinary(os.Stdout, v2Binary, "-r", ".", "-k", pqKeyFile, "reencrypt", "--clean")
}

// runBinary runs a privage command, sending standard output to out.
func runBinary(out io.Writer, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = out
	cmd.Stderr = os.Stderr

	runErr := cmd.Run()
	if runErr != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), runErr)
	}

	return nil
}

// sha256File returns the SHA-256 of the file at path, streamed from disk.
func sha256File(path string) (sum [sha256.Size]byte, err error) {
	file, openErr := os.Open(path)
	if openErr != nil {
		return sum, openErr
	}
	defer func() {
		closeErr := file.Close()
		err = errors.Join(err, closeErr)
	}()

	hasher := sha256.New()

	_, copyErr := io.Copy(hasher, file)
	if copyErr != nil {
		return sum, copyErr
	}

	copy(sum[:], hasher.Sum(nil))
	return sum, nil
}
