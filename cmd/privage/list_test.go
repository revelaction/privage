package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestList_All(t *testing.T) {
	tests := []struct {
		name      string
		setupData func(th *TestHelper)
		contains  []string
		countMsg  string
	}{
		{
			name:      "Empty Repository",
			setupData: func(th *TestHelper) {},
			contains:  []string{},
			countMsg:  "Found 0 total encrypted tracked files",
		},
		{
			name: "Multiple Files",
			setupData: func(th *TestHelper) {
				th.AddEncryptedFile("report.pdf", "work", "content")
				th.AddEncryptedFile("photo.jpg", "personal", "content")
			},
			contains: []string{
				"report.pdf",
				"photo.jpg",
				"work",
				"personal",
			},
			countMsg: "Found 2 total encrypted tracked files",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := NewTestHelper(t)
			tt.setupData(th)

			var outBuf bytes.Buffer
			ui := UI{Out: &outBuf, Err: &bytes.Buffer{}}

			err := listCommand(th.Setup, "", false, ui)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			output := outBuf.String()
			if !strings.Contains(output, tt.countMsg) {
				t.Errorf("expected output to contain %q, got:\n%s", tt.countMsg, output)
			}

			for _, s := range tt.contains {
				if !strings.Contains(output, s) {
					t.Errorf("expected output to contain %q, got:\n%s", s, output)
				}
			}
		})
	}
}

func TestList_Filter(t *testing.T) {
	// Standard setup for filter tests
	setupData := func(th *TestHelper) {
		th.AddEncryptedFile("invoice.pdf", "finance", "content")
		th.AddEncryptedFile("salary.xls", "finance", "content")
		th.AddEncryptedFile("todo.txt", "personal", "content")
	}

	tests := []struct {
		name        string
		filter      string
		contains    []string
		errContains []string
		excludes    []string
	}{
		{
			name:     "Match Category",
			filter:   "finance",
			contains: []string{"invoice.pdf", "salary.xls", "Found 2 files with category matching 'finance'"},
			excludes: []string{"todo.txt"},
		},
		{
			name:     "Match Label",
			filter:   "todo",
			contains: []string{"todo.txt", "Found 1 files with name matching 'todo'"},
			excludes: []string{"invoice.pdf", "salary.xls"},
		},
		{
			name:     "Match Both (Partial)",
			filter:   "inv",
			contains: []string{"invoice.pdf"}, // Matches label 'invoice'
			excludes: []string{"salary.xls", "todo.txt"},
		},
		{
			name:        "No Match",
			filter:      "missing",
			errContains: []string{"Found no encrypted tracked files matching 'missing'"},
			excludes:    []string{"invoice.pdf", "salary.xls", "todo.txt"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := NewTestHelper(t)
			setupData(th)

			var outBuf, errBuf bytes.Buffer
			ui := UI{Out: &outBuf, Err: &errBuf}

			err := listCommand(th.Setup, tt.filter, false, ui)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			output := outBuf.String()

			for _, s := range tt.contains {
				if !strings.Contains(output, s) {
					t.Errorf("expected output to contain %q, got:\n%s", s, output)
				}
			}

			for _, s := range tt.excludes {
				if strings.Contains(output, s) {
					t.Errorf("expected output NOT to contain %q, got:\n%s", s, output)
				}
			}

			for _, s := range tt.errContains {
				if !strings.Contains(errBuf.String(), s) {
					t.Errorf("expected error output to contain %q, got:\n%s", s, errBuf.String())
				}
			}
		})
	}
}

func TestList_Error(t *testing.T) {
	th := NewTestHelper(t)
	// Corrupt identity
	th.Id.Id = nil
	th.Id.Err = errors.New("simulated error")

	ui := UI{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}}

	err := listCommand(th.Setup, "", false, ui)

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ErrNoIdentity) {
		t.Errorf("expected ErrNoIdentity, got %v", err)
	}
}

func TestList_Ordering(t *testing.T) {
	th := NewTestHelper(t)

	// 'archive' comes before 'credential' alphabetically
	th.AddEncryptedFile("report", "archive", "content")
	// 'work' comes after 'credential' alphabetically
	th.AddEncryptedFile("project", "work", "content")

	// Multiple credentials to check internal ordering
	th.AddEncryptedFile("z-cred", "credential", "content")
	th.AddEncryptedFile("a-cred", "credential", "content")

	var outBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &bytes.Buffer{}}

	err := listCommand(th.Setup, "", false, ui)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := outBuf.String()
	lines := strings.Split(strings.TrimSpace(output), "\n")

	// Filter for lines containing the category marker
	var resultLines []string
	for _, line := range lines {
		if strings.Contains(line, "🔖") {
			resultLines = append(resultLines, strings.TrimSpace(line))
		}
	}

	// EXPECTED ORDER:
	// 1. credential / a-cred (Priority + Label Sort)
	// 2. credential / z-cred (Priority + Label Sort)
	// 3. archive / report    (Alphabetical Category Sort)
	// 4. work / project      (Alphabetical Category Sort)

	expected := []string{
		"📝 a-cred  🔖credential",
		"📝 z-cred  🔖credential",
		"💼 report  🔖archive",
		"💼 project  🔖work",
	}

	if len(resultLines) != len(expected) {
		t.Fatalf("expected %d entries, got %d. Output:\n%s", len(expected), len(resultLines), output)
	}

	for i, exp := range expected {
		if resultLines[i] != exp {
			t.Errorf("at index %d:\n  expected: %q\n  got:      %q", i, exp, resultLines[i])
		}
	}
}

func TestList_JSON(t *testing.T) {
	th := NewTestHelper(t)
	th.AddEncryptedFile("report.pdf", "work", "content")
	th.AddEncryptedFile("photo.jpg", "personal", "content")

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := listCommand(th.Setup, "", true, ui)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var got []listEntry
	unmarshalErr := json.Unmarshal(outBuf.Bytes(), &got)
	if unmarshalErr != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", unmarshalErr, outBuf.String())
	}

	want := []listEntry{
		{Label: "photo.jpg", Category: "personal"},
		{Label: "report.pdf", Category: "work"},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}

	for i, entry := range want {
		if got[i] != entry {
			t.Errorf("at index %d: got %+v, want %+v", i, got[i], entry)
		}
	}
}

func TestList_JSONFilter(t *testing.T) {
	th := NewTestHelper(t)
	th.AddEncryptedFile("invoice.pdf", "finance", "content")
	th.AddEncryptedFile("todo.txt", "personal", "content")

	tests := []struct {
		name   string
		filter string
		want   []listEntry
	}{
		{
			name:   "Category",
			filter: "finance",
			want:   []listEntry{{Label: "invoice.pdf", Category: "finance"}},
		},
		{
			name:   "Label",
			filter: "todo",
			want:   []listEntry{{Label: "todo.txt", Category: "personal"}},
		},
		{
			name:   "LabelAndCategory",
			filter: "in",
			want:   []listEntry{{Label: "invoice.pdf", Category: "finance"}},
		},
		{
			name:   "NoMatch",
			filter: "missing",
			want:   []listEntry{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var outBuf, errBuf bytes.Buffer
			ui := UI{Out: &outBuf, Err: &errBuf}

			err := listCommand(th.Setup, tt.filter, true, ui)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// An empty result prints nothing on stdout.
			if len(tt.want) == 0 {
				if outBuf.Len() != 0 {
					t.Errorf("expected no output on stdout, got %q", outBuf.String())
				}
				return
			}

			var got []listEntry
			unmarshalErr := json.Unmarshal(outBuf.Bytes(), &got)
			if unmarshalErr != nil {
				t.Fatalf("output is not valid JSON: %v\n%s", unmarshalErr, outBuf.String())
			}

			if len(got) != len(tt.want) {
				t.Fatalf("got %d entries, want %d", len(got), len(tt.want))
			}

			for i, entry := range tt.want {
				if got[i] != entry {
					t.Errorf("at index %d: got %+v, want %+v", i, got[i], entry)
				}
			}
		})
	}
}

func TestList_JSONErrors(t *testing.T) {
	th := NewTestHelper(t)
	th.AddEncryptedFile("report.pdf", "work", "content")
	th.AddFile(strings.Repeat("a", 64) + ".privage")

	var outBuf, errBuf bytes.Buffer
	ui := UI{Out: &outBuf, Err: &errBuf}

	err := listCommand(th.Setup, "", true, ui)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var got []listEntry
	unmarshalErr := json.Unmarshal(outBuf.Bytes(), &got)
	if unmarshalErr != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", unmarshalErr, outBuf.String())
	}
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1", len(got))
	}

	if !strings.Contains(errBuf.String(), "Found 1 files with errors") {
		t.Errorf("expected failure report on stderr, got %q", errBuf.String())
	}
	if strings.Contains(outBuf.String(), "files with errors") {
		t.Error("expected no failure report on stdout")
	}
}
