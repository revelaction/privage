package header

import (
	"bytes"
	"strings"
	"testing"
)

func TestHeader_Marshal(t *testing.T) {
	h := &Header{Category: "credential", Label: "my_password.toml"}

	want := "privage/v2\ncredential\nmy_password.toml\n"
	got := string(h.Marshal())

	if got != want {
		t.Errorf("Marshal() = %q, want %q", got, want)
	}
}

func TestParse(t *testing.T) {
	h := &Header{Category: "credential", Label: "my_password.toml"}

	parsed, err := Parse(h.Marshal())
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if parsed.Category != h.Category {
		t.Errorf("Category = %q, want %q", parsed.Category, h.Category)
	}
	if parsed.Label != h.Label {
		t.Errorf("Label = %q, want %q", parsed.Label, h.Label)
	}
}

func TestParse_UTF8(t *testing.T) {
	h := &Header{Category: "旅行✈️", Label: "Passport 🛂 & Ticket 🎫"}

	parsed, err := Parse(h.Marshal())
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	if parsed.Category != h.Category || parsed.Label != h.Label {
		t.Errorf("round trip mismatch: got %+v, want %+v", parsed, h)
	}
}

func TestParse_Invalid(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"Empty", ""},
		{"WrongMarker", "privage/v1\ncredential\nlabel\n"},
		{"MissingLabel", "privage/v2\ncredential\n"},
		{"ExtraLine", "privage/v2\ncredential\nlabel\nextra\n"},
		{"MissingFinalNewline", "privage/v2\ncredential\nlabel"},
		{"EmptyCategory", "privage/v2\n\nlabel\n"},
		{"EmptyLabel", "privage/v2\ncredential\n\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.data))
			if err == nil {
				t.Errorf("Parse(%q) expected error", tt.data)
			}
		})
	}
}

func TestPad(t *testing.T) {
	input := []byte("short payload")

	output, err := Pad(input)
	if err != nil {
		t.Fatalf("Pad() failed: %v", err)
	}

	if len(output) != BlockSize {
		t.Errorf("len(Pad()) = %d, want %d", len(output), BlockSize)
	}

	expectedPaddingLen := BlockSize - len(input)
	if !bytes.Equal(output[:expectedPaddingLen], bytes.Repeat([]byte{paddingChar}, expectedPaddingLen)) {
		t.Error("padding did not consist of spaces")
	}
	if !bytes.Equal(output[expectedPaddingLen:], input) {
		t.Error("payload was not preserved at the end of the block")
	}
}

func TestPad_Overflow(t *testing.T) {
	input := bytes.Repeat([]byte{'x'}, BlockSize+1)

	_, err := Pad(input)
	if err == nil {
		t.Error("Pad() expected error for oversized input")
	}
}

func TestHeader_Hash(t *testing.T) {
	h := &Header{Category: "credential", Label: "my_password.toml"}
	secret := []byte("test-secret")

	hash1 := h.Hash(secret)
	hash2 := h.Hash(secret)
	if hash1 != hash2 {
		t.Errorf("Hash() is not deterministic: %s != %s", hash1, hash2)
	}

	other := &Header{Category: "credential", Label: "other.toml"}
	if hash1 == other.Hash(secret) {
		t.Error("different labels produced the same hash")
	}

	if hash1 == h.Hash([]byte("other-secret")) {
		t.Error("different secrets produced the same hash")
	}
}

func TestUnpad_Logic(t *testing.T) {
	// Scenario 1: Success
	t.Run("Success", func(t *testing.T) {
		// 1. Setup Data
		payload := []byte("age-encryption.org/header-data")
		// Simulate padding: spaces + payload
		input := append(bytes.Repeat([]byte{0x20}, 10), payload...)

		// 2. Action
		output, err := Unpad(input)

		// 3. Assert
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !bytes.Equal(output, payload) {
			t.Errorf("expected '%s', got '%s'", payload, output)
		}
	})

	// Scenario 2: Error (Prefix missing)
	t.Run("Error_PrefixMissing", func(t *testing.T) {
		input := []byte("       invalid-header-data")
		_, err := Unpad(input)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	// Scenario 3: Error (Corruption - Non-padding bytes before prefix)
	t.Run("Error_Corruption", func(t *testing.T) {
		payload := []byte("age-encryption.org/header-data")
		// Simulate corruption: padding + garbage + payload
		// Using paddingChar (space) then 'x' (garbage)
		input := append([]byte("   x   "), payload...)

		_, err := Unpad(input)
		if err == nil {
			t.Fatal("expected error for corrupted padding, got nil")
		}
		if !strings.Contains(err.Error(), "header corruption") {
			t.Errorf("unexpected error message: %v", err)
		}
	})
}

func TestHeader_String(t *testing.T) {
	// 1. Setup Data
	credHeader := &Header{Category: CategoryCredential, Label: "MyCred"}
	fileHeader := &Header{Category: "file", Label: "MyFile"}

	// 2. Assert
	if !strings.Contains(credHeader.String(), "📝") {
		t.Errorf("expected credential icon, got %s", credHeader.String())
	}
	if !strings.Contains(fileHeader.String(), "💼") {
		t.Errorf("expected file icon, got %s", fileHeader.String())
	}
}
