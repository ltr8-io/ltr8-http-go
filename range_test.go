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
// The text past the length is a media type and an Accept that each of their reads would admit, so a
// read that answers read it. A range of a string is held to the same message, and so is each
// function of a range of the field grammar.
func TestARangePastTheLengthPanics(t *testing.T) {
	assertRangesPanic(t, mediaTypeRangeEntries())
	assertRangesPanic(t, acceptRangeEntries())
	assertRangesPanic(t, fieldRangeEntries())
}

// acceptRangeEntries are Accept's reads of a range.
func acceptRangeEntries() []rangeEntry {
	f := httpfield.StandardAccept
	return []rangeEntry{
		{"Accept ParseRange", func(b []byte, from, to int) { _, _ = f.ParseRange(string(b), from, to) }},
		{"Accept ParseBytes", func(b []byte, from, to int) { _, _ = f.ParseBytes(b, from, to) }},
		{"Accept TryParseRange", func(b []byte, from, to int) { _, _ = f.TryParseRange(string(b), from, to) }},
		{"Accept TryParseBytes", func(b []byte, from, to int) { _, _ = f.TryParseBytes(b, from, to) }},
		{"Accept ParseMediaRangeRange", func(b []byte, from, to int) { _, _ = f.ParseMediaRangeRange(string(b), from, to) }},
		{"Accept ParseMediaRangeBytes", func(b []byte, from, to int) { _, _ = f.ParseMediaRangeBytes(b, from, to) }},
		{"Accept TryParseMediaRangeRange", func(b []byte, from, to int) { _, _ = f.TryParseMediaRangeRange(string(b), from, to) }},
		{"Accept TryParseMediaRangeBytes", func(b []byte, from, to int) { _, _ = f.TryParseMediaRangeBytes(b, from, to) }},
		{"Accept ParseStringRange", func(b []byte, from, to int) { _, _ = f.ParseStringRange(string(b), from, to) }},
		{"Accept ParseStringBytes", func(b []byte, from, to int) { _, _ = f.ParseStringBytes(b, from, to) }},
		{"Accept TryParseStringRange", func(b []byte, from, to int) { _, _ = f.TryParseStringRange(string(b), from, to) }},
		{"Accept TryParseStringBytes", func(b []byte, from, to int) { _, _ = f.TryParseStringBytes(b, from, to) }},
		{"Accept ValidRange", func(b []byte, from, to int) { _ = f.ValidRange(string(b), from, to) }},
		{"Accept ValidBytes", func(b []byte, from, to int) { _ = f.ValidBytes(b, from, to) }},
		{"Accept ValidMediaRangeRange", func(b []byte, from, to int) { _ = f.ValidMediaRangeRange(string(b), from, to) }},
		{"Accept ValidMediaRangeBytes", func(b []byte, from, to int) { _ = f.ValidMediaRangeBytes(b, from, to) }},
	}
}

// fieldRangeEntries are the field grammar's functions of a range.
func fieldRangeEntries() []rangeEntry {
	return []rangeEntry{
		{"ValidTokenRange", func(b []byte, from, to int) { _ = httpfield.ValidTokenRange(string(b), from, to) }},
		{"ValidTokenBytes", func(b []byte, from, to int) { _ = httpfield.ValidTokenBytes(b, from, to) }},
		{"ValidFieldNameRange", func(b []byte, from, to int) { _ = httpfield.ValidFieldNameRange(string(b), from, to) }},
		{"ValidFieldNameBytes", func(b []byte, from, to int) { _ = httpfield.ValidFieldNameBytes(b, from, to) }},
		{"TokenEnd", func(b []byte, from, to int) { _ = httpfield.TokenEnd(string(b), from, to) }},
		{"TokenStart", func(b []byte, from, to int) { _ = httpfield.TokenStart(string(b), from, to) }},
		{"OWSEnd", func(b []byte, from, to int) { _ = httpfield.OWSEnd(string(b), from, to) }},
		{"OWSStart", func(b []byte, from, to int) { _ = httpfield.OWSStart(string(b), from, to) }},
		{"ListElementStart", func(b []byte, from, to int) { _ = httpfield.ListElementStart(string(b), from, to) }},
		{"ListElementEnd", func(b []byte, from, to int) { _ = httpfield.ListElementEnd(string(b), from, to) }},
		{"ParseQuotedStringRange", func(b []byte, from, to int) { _, _ = httpfield.ParseQuotedStringRange(string(b), from, to) }},
		{"ParseQuotedStringBytes", func(b []byte, from, to int) { _, _ = httpfield.ParseQuotedStringBytes(b, from, to) }},
		{"TryParseQuotedStringRange", func(b []byte, from, to int) { _, _ = httpfield.TryParseQuotedStringRange(string(b), from, to) }},
		{"TryParseQuotedStringBytes", func(b []byte, from, to int) { _, _ = httpfield.TryParseQuotedStringBytes(b, from, to) }},
		{"ValidQuotedStringRange", func(b []byte, from, to int) { _ = httpfield.ValidQuotedStringRange(string(b), from, to) }},
		{"ValidQuotedStringBytes", func(b []byte, from, to int) { _ = httpfield.ValidQuotedStringBytes(b, from, to) }},
		{"ParseFieldValueRange", func(b []byte, from, to int) { _, _ = httpfield.ParseFieldValueRange(string(b), from, to) }},
		{"ParseFieldValueBytes", func(b []byte, from, to int) { _, _ = httpfield.ParseFieldValueBytes(b, from, to) }},
		{"TryParseFieldValueRange", func(b []byte, from, to int) { _, _ = httpfield.TryParseFieldValueRange(string(b), from, to) }},
		{"TryParseFieldValueBytes", func(b []byte, from, to int) { _, _ = httpfield.TryParseFieldValueBytes(b, from, to) }},
		{"ValidFieldValueRange", func(b []byte, from, to int) { _ = httpfield.ValidFieldValueRange(string(b), from, to) }},
		{"ValidFieldValueBytes", func(b []byte, from, to int) { _ = httpfield.ValidFieldValueBytes(b, from, to) }},
	}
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
