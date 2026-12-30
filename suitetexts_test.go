package httpfield_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// This file reads the texts of the hub's suite for a test that tallies what the host's mime package
// answers of them. It judges no case: hubsuite/ asks the library every case of the suite.

// mediaTypeReasons is each reason of a media type, by the name the suite gives it.
var mediaTypeReasons = []string{"NO_SLASH", "MEDIA_RANGE", "TYPE_LENGTH", "TYPE_CHARACTER", "SUBTYPE_LENGTH",
	"SUBTYPE_CHARACTER", "TRAILING_WHITESPACE", "SEPARATOR", "PARAMETER", "PARAMETER_NAME", "UNCLOSED_QUOTE", "QUOTED_PAIR",
	"QUOTED_CHARACTER", "NO_VALUE", "DUPLICATE_PARAMETER"}

// hubDirectory is the hub's checkout that LTR8_HUB_HTTP names, or the one that
// scripts/fetch-references.sh fetches. A suite that is not fetched fails the test, and is never
// a skip.
func hubDirectory(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("LTR8_HUB_HTTP"); dir != "" {
		return dir
	}
	dir := filepath.Join(".references", "hubs", "ltr8-http")
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the hub's suite is not here; ./scripts/fetch-references.sh fetches it: %v", err)
	}
	return dir
}

// mediaTypeTexts is the input of each case of the format media-type that sets no option: a string,
// and neither octets nor an array of code points, which holds a lone surrogate.
func mediaTypeTexts(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(hubDirectory(t), "conformance", "cases", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no file of cases: %v", err)
	}
	var texts []string
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var file struct {
			Cases []map[string]json.RawMessage `json:"cases"`
		}
		if err := json.Unmarshal(data, &file); err != nil {
			t.Fatal(fmt.Errorf("%s: %w", path, err))
		}
		for _, c := range file.Cases {
			var format string
			_ = json.Unmarshal(c["format"], &format)
			_, options := c["options"]
			var text string
			if format != "media-type" || options || json.Unmarshal(c["input"], &text) != nil {
				continue
			}
			texts = append(texts, text)
		}
	}
	return texts
}
