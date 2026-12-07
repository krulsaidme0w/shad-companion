package remarkable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	ErrWorksheetMissing   = errors.New("worksheet not found")
	ErrWorksheetAmbiguous = errors.New("more than one native worksheet matches")
	documentID            = regexp.MustCompile(`^[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
)

// ExportWorksheet uses the tablet's PDF renderer, which includes the saved pen strokes.
func ExportWorksheet(ctx context.Context, key string, dst io.Writer) error {
	return exportWorksheet(ctx, usbClient(), usbInterface, key, dst)
}

// WorksheetTitle checks the USB service and resolves the actual document name.
func WorksheetTitle(ctx context.Context, key string) (string, error) {
	_, title, err := WorksheetDocument(ctx, key)
	return title, err
}

// WorksheetDocument resolves an imported worksheet to its native UUID and title.
func WorksheetDocument(ctx context.Context, key string) (string, string, error) {
	usbLibraryMu.Lock()
	defer usbLibraryMu.Unlock()
	client := usbClient()
	client.Timeout = 2 * time.Second
	documents, err := listNativeDocuments(ctx, client, usbInterface)
	if err != nil || key == "" {
		return "", "", err
	}
	id, name, err := resolveNativeWorksheet(documents, key)
	if errors.Is(err, ErrWorksheetMissing) {
		return "", "", nil
	}
	return id, name, err
}

func exportWorksheet(ctx context.Context, client *http.Client, origin, key string, dst io.Writer) error {
	usbLibraryMu.Lock()
	defer usbLibraryMu.Unlock()
	documents, err := listNativeDocuments(ctx, client, origin)
	if err != nil {
		return err
	}
	id, _, err := resolveNativeWorksheet(documents, key)
	if err != nil {
		return err
	}
	resp, err := getNative(ctx, client, origin+"/download/"+id+"/pdf")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var signature [5]byte
	if _, err := io.ReadFull(resp.Body, signature[:]); err != nil || string(signature[:]) != "%PDF-" {
		return errors.New("reMarkable did not return a PDF")
	}
	if _, err := dst.Write(signature[:]); err != nil {
		return err
	}
	n, err := io.Copy(dst, io.LimitReader(resp.Body, maxPDF-4))
	if n > maxPDF-5 {
		return errors.New("reMarkable worksheet exceeds 32 MB")
	}
	return err
}

type nativeDocument struct {
	ID, Type, VisibleName, VissibleName string
}

func (d nativeDocument) name() string {
	if d.VisibleName != "" {
		return d.VisibleName
	}
	return d.VissibleName
}

func companionFolderID(documents []nativeDocument) string {
	for _, doc := range documents {
		if doc.Type == "CollectionType" && doc.name() == companionFolder && documentID.MatchString(doc.ID) {
			return doc.ID
		}
	}
	return ""
}

func listNativeDocuments(ctx context.Context, client *http.Client, origin string) ([]nativeDocument, error) {
	root, err := documentsIn(ctx, client, origin, "")
	if err != nil {
		return nil, err
	}
	folder := companionFolderID(root)
	if folder == "" {
		return root, nil
	}
	worksheets, err := documentsIn(ctx, client, origin, folder)
	return append(root, worksheets...), err
}

func documentsIn(ctx context.Context, client *http.Client, origin, folder string) ([]nativeDocument, error) {
	resp, err := getNative(ctx, client, origin+"/documents/"+folder)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var documents []nativeDocument
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&documents)
	return documents, err
}

func resolveNativeWorksheet(documents []nativeDocument, key string) (id, title string, err error) {
	suffix := " [" + key + "]"
	for _, doc := range documents {
		name := strings.TrimSuffix(doc.name(), ".pdf")
		if doc.Type == "CollectionType" || !documentID.MatchString(doc.ID) || !strings.HasSuffix(name, suffix) {
			continue
		}
		if id != "" && id != doc.ID {
			return "", "", ErrWorksheetAmbiguous
		}
		id, title = doc.ID, name
	}
	if id == "" {
		return "", "", ErrWorksheetMissing
	}
	return id, title, nil
}

func getNative(ctx context.Context, client *http.Client, endpoint string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("reMarkable USB interface returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}
