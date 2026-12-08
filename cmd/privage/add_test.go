package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/revelaction/privage/config"
)

func setupAddTest(t *testing.T) *TestHelper {
	t.Helper()
	th := NewTestHelper(t)

	// When key and repository are resolved (as in NewTestHelper),
	// C can be an empty struct. This prevents nil pointer dereference
	// in credential.New while avoiding redundant path definitions.
	th.C = &config.Config{}

	return th
}

func TestAddCommand_CredentialSuccess(t *testing.T) {
	th := setupAddTest(t)

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "credential", "my-cred", ui)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify it was created
	exists, err := labelExists(th.Repository, "my-cred", th.Id)
	if err != nil {
		t.Fatalf("labelExists failed: %v", err)
	}
	if !exists {
		t.Error("expected label 'my-cred' to exist")
	}

	// Verify showCommand was called (it should output the new credential)
	if !strings.Contains(outBuf.String(), "Password:🔑") {
		t.Errorf("expected credential output, got: %s", outBuf.String())
	}
}

func TestAddCommand_InstructionOutput(t *testing.T) {
	th := setupAddTest(t)

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "credential", "my-cred", ui)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify instructions in Err
	expectedInstructions := []string{
		"You can edit the credentials file",
		"privage decrypt my-cred",
		"vim my-cred",
		"privage reencrypt",
	}

	for _, s := range expectedInstructions {
		if !strings.Contains(errBuf.String(), s) {
			t.Errorf("expected instruction %q in errBuf, got: %s", s, errBuf.String())
		}
	}
}

func TestAddCommand_CustomCategorySuccess(t *testing.T) {
	th := setupAddTest(t)

	// Create a file to add
	fileName := "my-file.txt"
	content := "secret content"
	filePath := filepath.Join(th.Repository, fileName)
	writeErr := os.WriteFile(filePath, []byte(content), 0644)
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "my-cat", filePath, ui)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify it was created
	exists, err := labelExists(th.Repository, fileName, th.Id)
	if err != nil {
		t.Fatalf("labelExists failed: %v", err)
	}
	if !exists {
		t.Error("expected label to exist")
	}

	if !strings.Contains(errBuf.String(), "Added file 'my-file.txt' to category 'my-cat'") {
		t.Errorf("expected success message, got: %s", errBuf.String())
	}
}

func TestAddCommand_LabelAlreadyExists(t *testing.T) {
	th := setupAddTest(t)

	th.AddEncryptedFile("existing", "credential", "content")

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "credential", "existing", ui)
	if err == nil {
		t.Fatal("expected error when adding existing label")
	}

	if !strings.Contains(err.Error(), "already exist") {
		t.Errorf("expected 'already exist' error, got: %v", err)
	}
}

func TestAddCommand_CustomCategoryFileNotFound(t *testing.T) {
	th := setupAddTest(t)

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "my-cat", "non-existent", ui)
	if err == nil {
		t.Fatal("expected error for non-existent file")
	}

	if !os.IsNotExist(err) {
		t.Errorf("expected not exist error, got: %v", err)
	}
}

func TestAddCommand_CredentialFileValid(t *testing.T) {
	th := setupAddTest(t)

	label := "my-cred"
	content := "login = \"user\"\npassword = \"secret\"\n"
	filePath := filepath.Join(th.Repository, label)
	writeErr := os.WriteFile(filePath, []byte(content), 0644)
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "credential", filePath, ui)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	exists, err := labelExists(th.Repository, label, th.Id)
	if err != nil {
		t.Fatalf("labelExists failed: %v", err)
	}
	if !exists {
		t.Error("expected label 'my-cred' to exist")
	}

	if !strings.Contains(errBuf.String(), "Added file 'my-cred' to category 'credential'") {
		t.Errorf("expected added file message, got: %s", errBuf.String())
	}
}

func TestAddCommand_CredentialFileInvalid(t *testing.T) {
	th := setupAddTest(t)

	label := "my-cred"
	content := "invalid toml\n"
	filePath := filepath.Join(th.Repository, label)
	writeErr := os.WriteFile(filePath, []byte(content), 0644)
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "credential", filePath, ui)
	if err == nil {
		t.Fatal("expected error for invalid credential file")
	}
	if !strings.Contains(err.Error(), "could not validate credential") {
		t.Errorf("expected validate error, got: %v", err)
	}

	exists, err := labelExists(th.Repository, label, th.Id)
	if err != nil {
		t.Fatalf("labelExists failed: %v", err)
	}
	if exists {
		t.Error("expected label 'my-cred' to not exist")
	}
}

func TestAddCommand_PathUsesBaseLabel(t *testing.T) {
	th := setupAddTest(t)

	fileName := "my-file.txt"
	filePath := filepath.Join(th.Repository, "sub", fileName)
	mkdirErr := os.MkdirAll(filepath.Dir(filePath), 0755)
	if mkdirErr != nil {
		t.Fatal(mkdirErr)
	}
	writeErr := os.WriteFile(filePath, []byte("secret content"), 0644)
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "my-cat", filePath, ui)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	exists, err := labelExists(th.Repository, fileName, th.Id)
	if err != nil {
		t.Fatalf("labelExists failed: %v", err)
	}
	if !exists {
		t.Error("expected base label 'my-file.txt' to exist")
	}

	if !strings.Contains(errBuf.String(), "Added file 'my-file.txt' to category 'my-cat'") {
		t.Errorf("expected added file message with base label, got: %s", errBuf.String())
	}
}

func TestAddCommand_FileCheckError(t *testing.T) {
	th := setupAddTest(t)

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	// Go's syscall string conversion rejects a NUL byte with EINVAL on
	// every platform, so fs.FileExists returns an error, not false.
	err := addCommand(th.Setup, "my-cat", "bad\x00path", ui)
	if err == nil {
		t.Fatal("expected error for invalid file path")
	}
	if !strings.Contains(err.Error(), "error checking file") {
		t.Errorf("expected file check error, got: %v", err)
	}
}

func TestAddCommand_LabelCheckError(t *testing.T) {
	th := setupAddTest(t)

	th.Repository = filepath.Join(th.Root, "missing")

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "credential", "my-cred", ui)
	if err == nil {
		t.Fatal("expected error for invalid repository")
	}
	if !strings.Contains(err.Error(), "failed to check if label exists") {
		t.Errorf("expected label check error, got: %v", err)
	}
}

func TestAddCommand_PathLabelAlreadyExists(t *testing.T) {
	th := setupAddTest(t)

	fileName := "my-file.txt"
	th.AddEncryptedFile(fileName, "my-cat", "content")

	filePath := filepath.Join(th.Repository, "sub", fileName)
	mkdirErr := os.MkdirAll(filepath.Dir(filePath), 0755)
	if mkdirErr != nil {
		t.Fatal(mkdirErr)
	}
	writeErr := os.WriteFile(filePath, []byte("secret content"), 0644)
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "my-cat", filePath, ui)
	if err == nil {
		t.Fatal("expected error when base label already exists")
	}
	if !strings.Contains(err.Error(), "already exist") {
		t.Errorf("expected 'already exist' error, got: %v", err)
	}
}

func TestAddCommand_InvalidLabel(t *testing.T) {
	th := setupAddTest(t)

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := addCommand(th.Setup, "my-cat", "bad/name", ui)
	if err == nil {
		t.Fatal("expected error for label with a path separator")
	}
}
