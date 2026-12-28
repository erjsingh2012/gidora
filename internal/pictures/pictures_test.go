package pictures

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

// Every drawing is well-formed SVG with nothing in it but a tile and a path.
func TestDrawings(t *testing.T) {
	for kind, count := range map[string]int64{"project": 13, "issuetype": 13, "user": 13, "priority": 6} {
		for id := int64(1); id <= count; id++ {
			data, ok := SVG(kind, id, 32)
			if !ok {
				t.Fatalf("no drawing %d for %s", id, kind)
			}
			decoder := xml.NewDecoder(bytes.NewReader(data))
			var names []string
			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("%s %d: %v", kind, id, err)
				}
				if start, ok := token.(xml.StartElement); ok {
					names = append(names, start.Name.Local)
				}
			}
			if got := strings.Join(names, " "); got != "svg rect path" {
				t.Errorf("%s %d has %s", kind, id, got)
			}
			if !bytes.Contains(data, []byte(`width="32" height="32"`)) {
				t.Errorf("%s %d: %s", kind, id, data)
			}
		}
		for _, id := range []int64{0, count + 1, FirstUpload} {
			if _, ok := SVG(kind, id, 32); ok {
				t.Errorf("%s has drawing %d", kind, id)
			}
		}
	}
}

func TestURLs(t *testing.T) {
	got := URLs("https://gidora.example", "project", 10002)
	want := map[string]string{
		"16x16": "https://gidora.example/rest/api/3/universal_avatar/view/type/project/avatar/10002?size=xsmall",
		"24x24": "https://gidora.example/rest/api/3/universal_avatar/view/type/project/avatar/10002?size=small",
		"32x32": "https://gidora.example/rest/api/3/universal_avatar/view/type/project/avatar/10002?size=medium",
		"48x48": "https://gidora.example/rest/api/3/universal_avatar/view/type/project/avatar/10002?size=large",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for size, url := range want {
		if got[size] != url {
			t.Errorf("%s = %s, want %s", size, got[size], url)
		}
	}
}
