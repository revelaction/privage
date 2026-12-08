package header

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	BlockSize          = 2048 // bytes
	MaxLenghtCategory  = 40
	MaxLenghtLabel     = 255
	CategoryCredential = "credential"

	version = "privage/v2"
	// ageHeaderPrefix is the magic string that marks the start of an age binary file header.
	//
	// Per the Age specification (https://age-encryption.org/v1):
	// "The textual file header wraps the file key for one or more recipients...
	// It starts with a version line...
	// The version line always starts with "age-encryption.org/", is followed by an arbitrary version string...
	// version-line = %s"age-encryption.org/" version LF"
	ageHeaderPrefix = "age-encryption.org/"
	paddingChar     = ' '
)

// IsCredential returns true if the header belongs to the credential category.
func (h *Header) IsCredential() bool {
	return h.Category == CategoryCredential
}

// Hash returns the file name hash of the header.
//
// The secret is the age identity secret. HMAC keeps the name deterministic
// so nobody can test label guesses without the secret.
func (h *Header) Hash(secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(h.Marshal())
	return hex.EncodeToString(mac.Sum(nil))
}

// Header represents the metadata of an encrypted file.
//
// This metadata is serialized and encrypted at the start of a privage file.
type Header struct {
	Category string
	Label    string

	// Path of the privage file containing the header
	Path string

	// Error when reading, decrypting, or parsing the header of the file.
	Err error
}

func (h *Header) String() string {

	if h.Category == CategoryCredential {
		return fmt.Sprintf("📝 %s  🔖%s", h.Label, h.Category)
	}

	return fmt.Sprintf("💼 %s  🔖%s", h.Label, h.Category)
}

// Marshal returns the serialized header as three newline-terminated
// lines: the format marker, the category, and the label.
func (h *Header) Marshal() []byte {
	return []byte(version + "\n" + h.Category + "\n" + h.Label + "\n")
}

// Parse parses the decrypted header bytes.
//
// The header is exactly three newline-terminated lines. A wrong marker,
// a missing or extra line, an empty category or label, or a missing final
// newline is reported as corruption.
func Parse(h []byte) (*Header, error) {
	const headerParts = 4 // marker, category, label, and the empty tail after the final newline

	parts := strings.Split(string(h), "\n")
	if len(parts) != headerParts || parts[headerParts-1] != "" {
		return nil, errors.New("header must contain exactly three newline-terminated lines")
	}
	if parts[0] != version {
		return nil, fmt.Errorf("unexpected header marker %q", parts[0])
	}
	if parts[1] == "" {
		return nil, errors.New("header category is empty")
	}
	if parts[2] == "" {
		return nil, errors.New("header label is empty")
	}

	return &Header{Category: parts[1], Label: parts[2]}, nil
}

// Pad left-pads the encrypted header stream with spaces up to BlockSize.
func Pad(encrypted []byte) ([]byte, error) {
	if len(encrypted) > BlockSize {
		return nil, fmt.Errorf("encrypted header is %d bytes, exceeding BlockSize %d", len(encrypted), BlockSize)
	}

	pad := bytes.Repeat([]byte{paddingChar}, BlockSize-len(encrypted))
	return append(pad, encrypted...), nil
}

// Unpad removes the filled characters of a encrypted header.
// It strictly verifies that all bytes preceding the age header prefix are valid padding characters.
func Unpad(header []byte) ([]byte, error) {

	idx := bytes.Index(header, []byte(ageHeaderPrefix))
	if idx == -1 {
		return nil, errors.New("could not unpad header, age prefix not found")
	}

	// Integrity check: Ensure skipped bytes are valid padding
	padding := header[:idx]
	if len(bytes.Trim(padding, string(paddingChar))) > 0 {
		return nil, errors.New("header corruption: non-padding bytes found before age prefix")
	}

	return header[idx:], nil
}
