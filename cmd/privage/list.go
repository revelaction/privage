package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/revelaction/privage/header"
	"github.com/revelaction/privage/setup"
)

// listEntry is the JSON representation of an encrypted file in the list output.
type listEntry struct {
	Label    string `json:"label"`
	Category string `json:"category"`
}

// listCommand list encripted files
func listCommand(s *setup.Setup, filter string, jsonOutput bool, ui UI) error {
	headers := []*header.Header{}
	errHeaders := []*header.Header{}

	if s.Id.Id == nil {
		return fmt.Errorf("%w: %v", ErrNoIdentity, s.Id.Err)
	}

	ch, err := headerGenerator(s.Repository, s.Id)
	if err != nil {
		return err
	}

	for h := range ch {
		if h.Err != nil {
			errHeaders = append(errHeaders, h)
		} else {
			headers = append(headers, h)
		}
	}

	var toList, toListForCat, toListForLabel []*header.Header
	if filter == "" {
		if jsonOutput {
			printListErrors(errHeaders, ui)
			return printListJSON(sortList(headers), ui)
		}

		toList = headers
		_, _ = fmt.Fprintf(ui.Out, "Found %d total encrypted tracked files.\n", len(toList))
		sorted := sortList(toList)
		for _, h := range sorted {
			_, _ = fmt.Fprintf(ui.Out, "%8s%s\n", "", h)
		}

		printListErrors(errHeaders, ui)
		return nil
	}

	toListForCat = headersForFilterCat(filter, headers)
	toListForLabel = headersForFilterLabel(filter, headers)

	if len(toListForCat) == 0 && len(toListForLabel) == 0 {
		_, _ = fmt.Fprintf(ui.Err, "Found no encrypted tracked files matching '%s'\n", filter)
	}

	if jsonOutput {
		toList := mergeUniqueHeaders(toListForCat, toListForLabel)
		printListErrors(errHeaders, ui)
		return printListJSON(toList, ui)
	}

	if len(toListForCat) > 0 {
		_, _ = fmt.Fprintf(ui.Out, "Found %d files with category matching '%s':\n", len(toListForCat), filter)
		_, _ = fmt.Fprintln(ui.Out)
		sorted := sortList(toListForCat)
		for _, h := range sorted {
			_, _ = fmt.Fprintf(ui.Out, "%8s%s\n", "", h)
		}

		_, _ = fmt.Fprintln(ui.Out)
	}

	if len(toListForLabel) > 0 {
		_, _ = fmt.Fprintf(ui.Out, "Found %d files with name matching '%s':\n", len(toListForLabel), filter)
		_, _ = fmt.Fprintln(ui.Out)
		sorted := sortList(toListForLabel)
		for _, h := range sorted {
			_, _ = fmt.Fprintf(ui.Out, "%8s%s\n", "", h)
		}

		_, _ = fmt.Fprintln(ui.Out)
	}

	printListErrors(errHeaders, ui)

	return nil
}

func printListErrors(errHeaders []*header.Header, ui UI) {
	if len(errHeaders) == 0 {
		return
	}

	_, _ = fmt.Fprintf(ui.Err, "\nFound %d files with errors:\n", len(errHeaders))
	for _, f := range errHeaders {
		name := filepath.Base(f.Path)
		_, _ = fmt.Fprintf(ui.Err, "💥 %s Error: %v\n", name, f.Err)
	}
}

// mergeUniqueHeaders merges a and b, sorts them and removes duplicates.
func mergeUniqueHeaders(a, b []*header.Header) []*header.Header {
	merged := slices.Concat(a, b)
	merged = sortList(merged)
	return slices.Compact(merged)
}

// printListJSON prints the headers as a JSON array to ui.Out.
func printListJSON(headers []*header.Header, ui UI) error {
	// An empty list prints nothing.
	if len(headers) == 0 {
		return nil
	}

	entries := make([]listEntry, 0, len(headers))
	for _, h := range headers {
		entries = append(entries, listEntry{Label: h.Label, Category: h.Category})
	}

	enc := json.NewEncoder(ui.Out)
	encodeErr := enc.Encode(entries)
	if encodeErr != nil {
		return fmt.Errorf("failed to encode list as JSON: %w", encodeErr)
	}

	return nil
}

func sortList(s []*header.Header) []*header.Header {
	sort.Slice(s, func(i, j int) bool {
		// 1. Priority to credentials
		isICred := s[i].Category == header.CategoryCredential
		isJCred := s[j].Category == header.CategoryCredential

		if isICred && !isJCred {
			return true
		}
		if !isICred && isJCred {
			return false
		}

		// 2. Sort by category
		if s[i].Category < s[j].Category {
			return true
		}
		if s[i].Category > s[j].Category {
			return false
		}

		// 3. Sort by label
		return s[i].Label < s[j].Label
	})

	return s
}

func headersForFilterLabel(substring string, headers []*header.Header) []*header.Header {
	toList := []*header.Header{}
	for _, h := range headers {
		if strings.Contains(h.Label, substring) {
			toList = append(toList, h)
		}
	}

	return toList
}

func headersForFilterCat(substring string, headers []*header.Header) []*header.Header {
	toList := []*header.Header{}
	for _, h := range headers {
		if strings.Contains(h.Category, substring) {
			toList = append(toList, h)
		}
	}

	return toList
}
