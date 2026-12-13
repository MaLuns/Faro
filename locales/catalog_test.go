package locales

import (
	"encoding/json"
	"strings"
	"testing"
)

// MyGo accepts incomplete catalogs. Every shipped language should cover the full UI.
func TestCatalogCoverage(t *testing.T) {
	data, err := files.ReadFile(Catalog.Source() + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var source map[string]json.RawMessage
	if err := json.Unmarshal(data, &source); err != nil {
		t.Fatal(err)
	}
	for _, tag := range Catalog.Languages() {
		for key := range source {
			if strings.HasPrefix(key, "@") {
				continue
			}
			if _, lang, ok := Catalog.Message(tag, key); !ok || lang != tag {
				t.Errorf("missing %s translation for %s", tag, key)
			}
		}
	}
}
