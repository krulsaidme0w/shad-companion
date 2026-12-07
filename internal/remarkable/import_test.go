package remarkable

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (send testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return send(req)
}

func TestImportQueueConfirmsNativeDocument(t *testing.T) {
	directory := t.TempDir()
	name := "ШАД Задания [1234567890].pdf"
	path := filepath.Join(directory, name)
	const pdf = "%PDF-1.7\nfixture"
	if err := os.WriteFile(path, []byte(pdf), 0600); err != nil {
		t.Fatal(err)
	}
	var visible []map[string]string
	const folderID = "9cfa501b-ab34-41ae-8ab8-244632829ac7"
	selected := ""
	uploads := 0
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		switch req.URL.Path {
		case "/documents/":
			selected = ""
			_ = json.NewEncoder(recorder).Encode([]nativeDocument{{ID: folderID, Type: "CollectionType", VissibleName: companionFolder}})
		case "/documents/" + folderID:
			selected = folderID
			_ = json.NewEncoder(recorder).Encode(visible)
		case "/upload":
			uploads++
			if selected != folderID {
				t.Fatal("worksheet uploaded without selecting the Companion folder")
			}
			if req.Method != http.MethodPost || req.Header.Get("Origin") != usbInterface {
				t.Fatalf("unexpected upload request: %s %s", req.Method, req.URL)
			}
			part, err := req.MultipartReader()
			if err != nil {
				t.Fatal(err)
			}
			file, err := part.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(file)
			if err != nil || string(data) != pdf || file.FileName() != name ||
				file.FormName() != "file" || file.Header.Get("Content-Type") != "application/pdf" {
				t.Fatalf("wrong PDF part: %v %s %q (%v)", file.Header, file.FileName(), data, err)
			}
			visible = append(visible, map[string]string{"VissibleName": strings.TrimSuffix(name, ".pdf")})
		default:
			t.Fatalf("unexpected URL %s", req.URL)
		}
		return recorder.Result(), nil
	})}
	for range 2 {
		if err := importQueue(directory, usbInterface, client); err != nil {
			t.Fatal(err)
		}
		// Queueing the same exact file again must not duplicate it in the library.
		if err := os.WriteFile(path, []byte(pdf), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if uploads != 1 {
		t.Fatalf("wanted one upload, got %d", uploads)
	}
}

func TestImportQueueKeepsPendingPDFWhenCompanionFolderIsMissing(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "Practice.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7\nfixture"), 0600); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.URL.Path != "/documents/" {
			t.Fatalf("unexpected request without a destination folder: %s %s", req.Method, req.URL)
		}
		recorder := httptest.NewRecorder()
		_, _ = recorder.WriteString("[]")
		return recorder.Result(), nil
	})}
	if err := importQueue(directory, usbInterface, client); !errors.Is(err, ErrCompanionFolderMissing) {
		t.Fatalf("missing folder: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("queued PDF was lost: %v", err)
	}
}
