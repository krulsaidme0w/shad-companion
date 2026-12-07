package remarkable

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorksheetTitleUsesRenamedDocument(t *testing.T) {
	key := "abcdef0123456789abcdef01"
	title := "Renamed worksheet [" + key + "]"
	docs := []nativeDocument{{ID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", VissibleName: title + ".pdf"}}
	if _, got, err := resolveNativeWorksheet(docs, key); got != title || err != nil {
		t.Fatalf("got %q, %v", got, err)
	}
	docs = append(docs, nativeDocument{ID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", VisibleName: title})
	if _, _, err := resolveNativeWorksheet(docs, key); !errors.Is(err, ErrWorksheetAmbiguous) {
		t.Fatalf("expected ambiguous worksheet, got %v", err)
	}
}

func TestExportWorksheetSelectsSavedInkByDocumentID(t *testing.T) {
	const id = "fd2c4b2c-3849-46c3-bf2d-9c80994cc985"
	const other = "eae87900-8a23-32ce-b2d2-533b109519a7"
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		switch req.URL.Path {
		case "/documents/":
			recorder.WriteString(`[{"ID":"` + other + `","VisibleName":"My notes"}, {"ID":"` + id + `","VissibleName":"Algebra [work].pdf"}]`)
		case "/download/" + id + "/pdf":
			recorder.WriteString("%PDF-1.7\nexport with ink")
		default:
			t.Fatalf("unexpected native request: %s", req.URL.Path)
		}
		return recorder.Result(), nil
	})}
	var result bytes.Buffer
	if err := exportWorksheet(context.Background(), client, usbInterface, "work", &result); err != nil ||
		!strings.HasSuffix(result.String(), "export with ink") {
		t.Fatalf("worksheet export = %q, %v", result.String(), err)
	}
	if err := exportWorksheet(context.Background(), client, usbInterface, "absent", &result); !errors.Is(err, ErrWorksheetMissing) {
		t.Fatalf("unknown worksheet: %v", err)
	}
}
