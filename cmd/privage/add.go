package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/revelaction/privage/credential"
	"github.com/revelaction/privage/fs"
	"github.com/revelaction/privage/header"
	id "github.com/revelaction/privage/identity"
	"github.com/revelaction/privage/setup"
)

// addCommand is a pure logic worker for adding encrypted files.
// It assumes that category has been validated by the driver in main.go.
// labelOrPath is a label when no file exists at it, or the path of the file to encrypt when one does.
// The final label is validated here because a path is reduced to its base name.
func addCommand(s *setup.Setup, cat string, labelOrPath string, ui UI) error {
	isFile, err := fs.FileExists(labelOrPath)
	if err != nil {
		return fmt.Errorf("error checking file %q: %w", labelOrPath, err)
	}

	label := labelOrPath
	if isFile {
		label = filepath.Base(labelOrPath)
	}

	err = validateLabel(label)
	if err != nil {
		return err
	}

	exists, err := labelExists(s.Repository, label, s.Id)
	if err != nil {
		return fmt.Errorf("failed to check if label exists: %w", err)
	}
	if exists {
		return fmt.Errorf("second argument (label) %q already exist", label)
	}

	h := &header.Header{Label: label, Category: cat}

	if cat == header.CategoryCredential {
		if !isFile {
			return addCredential(h, s, ui)
		}

		validateErr := credential.ValidateFile(labelOrPath)
		if validateErr != nil {
			return fmt.Errorf("could not validate credential %q: %w", label, validateErr)
		}
	}

	return addFile(h, labelOrPath, s, ui)
}

// addCredential creates a encrypted credential file in the repository directory.
func addCredential(h *header.Header, s *setup.Setup, ui UI) error {

	cred, err := credential.New(s.C)
	if err != nil {
		return fmt.Errorf("could not create credential: %w", err)
	}

	var buf bytes.Buffer
	if err := cred.Encode(&buf); err != nil {
		return fmt.Errorf("could not encode credential: %w", err)
	}

	err = encryptSave(h, "", &buf, s)
	if err != nil {
		return err
	}

	// Data output goes to ui.Out (handled by showCommand)
	if err := showCommand(s, h.Label, "", ui); err != nil {
		return err
	}

	// Diagnostic/Instruction output goes to ui.Err
	_, _ = fmt.Fprintln(ui.Err, "You can edit the credentials file by running these commands:")
	_, _ = fmt.Fprintln(ui.Err)
	_, _ = fmt.Fprintf(ui.Err, "   privage decrypt %s\n", h.Label)
	_, _ = fmt.Fprintf(ui.Err, "   vim %s # or your favorite editor\n", h.Label)
	_, _ = fmt.Fprintf(ui.Err, "   privage reencrypt\n")
	_, _ = fmt.Fprintln(ui.Err)

	return nil
}

// addFile creates an encrypted file of the contents of the file at path
func addFile(h *header.Header, path string, s *setup.Setup, ui UI) (err error) {

	content, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := content.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	err = encryptSave(h, "", content, s)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(ui.Err, "Added file '%s' to category '%s' ✔️\n", h.Label, h.Category)

	return nil
}

func labelExists(repoPath string, label string, identity id.Identity) (bool, error) {
	labels := map[string]struct{}{}

	ch, err := headerGenerator(repoPath, identity)
	if err != nil {
		return false, err
	}
	for h := range ch {
		if _, ok := labels[h.Label]; !ok {
			labels[h.Label] = struct{}{}
		}
	}

	for k := range labels {
		if k == label {
			return true, nil
		}
	}

	return false, nil
}
