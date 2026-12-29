package httpfield_test

import (
	"fmt"
	"testing"

	httpfield "ltr8.io/http"
)

// rangeEntry is a read of a range, asked of text[from:to].
type rangeEntry struct {
	name string
	read func(text []byte, from, to int)
}

// mediaTypeRangeEntries are the media type's reads of a range of octets.
func mediaTypeRangeEntries() []rangeEntry {
	f := httpfield.StandardMediaType
	value := func(string, int, int, int, int) int { return 1 }
	return []rangeEntry{
		{"ParseBytes", func(b []byte, from, to int) { _, _ = f.ParseBytes(b, from, to) }},
		{"TryParseBytes", func(b []byte, from, to int) { _, _ = f.TryParseBytes(b, from, to) }},
		{"ValidBytes", func(b []byte, from, to int) { _ = f.ValidBytes(b, from, to) }},
		{"ParseStringBytes", func(b []byte, from, to int) { _, _ = f.ParseStringBytes(b, from, to) }},
		{"TryParseStringBytes", func(b []byte, from, to int) { _, _ = f.TryParseStringBytes(b, from, to) }},
		{"ParseMediaTypeValueBytes", func(b []byte, from, to int) { _, _ = httpfield.ParseMediaTypeValueBytes(f, b, from, to, value) }},
		{"TryParseMediaTypeValueBytes", func(b []byte, from, to int) {
			_, _ = httpfield.TryParseMediaTypeValueBytes(f, b, from, to, value)
		}},
		{"ParseRange", func(b []byte, from, to int) { _, _ = f.ParseRange(string(b), from, to) }},
		{"ValidRange", func(b []byte, from, to int) { _ = f.ValidRange(string(b), from, to) }},
		{"AppendParts", func(b []byte, from, to int) { _, _ = f.AppendParts(nil, string(b), from, to, 4, to) }},
		{"WritableParts", func(b []byte, from, to int) { _ = f.WritableParts(string(b), from, to, 4, to) }},
	}
}

// A []byte slice expression checks its end against the capacity and not the length, so a read of
// text[from:to] alone would read octets past len(text) that the caller never passed, and answer
// them. Every read of a range checks it against the length first: a range past len(text), though
// within cap(text), panics with the library's message, and so does one out of order or below 0.
// The text past the length is a media type that each read would admit, so a read that answers
// read it. A range of a string is held to the same message.
func TestARangePastTheLengthPanics(t *testing.T) {
	assertRangesPanic(t, mediaTypeRangeEntries())
}

func assertRangesPanic(t *testing.T, entries []rangeEntry) {
	t.Helper()
	whole := []byte("text/html;charset=utf-8")
	for _, e := range entries {
		for _, tc := range []struct {
			text     []byte
			from, to int
		}{
			{whole[:9], 0, len(whole)},
			{whole[:9], 0, 10},
			{whole[:9], -1, 9},
			{whole[:9], 5, 4},
		} {
			if tc.to > len(tc.text) && cap(tc.text) < tc.to {
				t.Fatalf("the test's text has no capacity to %d", tc.to)
			}
			want := fmt.Sprintf("httpfield: the range [%d:%d] is out of a text of %d bytes", tc.from, tc.to, len(tc.text))
			func() {
				defer func() {
					if r := recover(); r != want {
						t.Errorf("%s [%d:%d] of %d bytes: %v, want the panic %q", e.name, tc.from, tc.to, len(tc.text), r, want)
					}
				}()
				e.read(tc.text, tc.from, tc.to)
			}()
		}
	}
}
