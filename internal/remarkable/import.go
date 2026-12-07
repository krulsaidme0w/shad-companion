package remarkable

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const usbInterface = "http://10.11.99.1"
const maxPDF = 32 << 20
const companionFolder = "SHAD Companion"

var ErrCompanionFolderMissing = errors.New("create a SHAD Companion folder in My Files")

// Listing a folder selects the native USB upload destination.
var usbLibraryMu sync.Mutex

func ImportQueue(directory string) error {
	if directory == "" {
		return errors.New("the import folder is not configured")
	}
	usbLibraryMu.Lock()
	defer usbLibraryMu.Unlock()
	return importQueue(directory, usbInterface, usbClient())
}

func usbClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: time.Second}).DialContext},
		Timeout:   15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func importQueue(directory, origin string, client *http.Client) error {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	total := 0
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".pdf" {
			continue
		}
		file := filepath.Join(directory, entry.Name())
		if err := importPDF(client, origin, file); err != nil {
			message := "PDF saved locally. Enable USB web interface in Storage settings and retry the import."
			if errors.Is(err, ErrCompanionFolderMissing) {
				message = "Create a SHAD Companion folder in My Files and retry."
			}
			_ = os.WriteFile(filepath.Join(directory, "status"), []byte(message), 0600)
			return err
		}
		if err := os.Remove(file); err != nil {
			return err
		}
		total++
	}
	if total > 0 {
		return os.WriteFile(filepath.Join(directory, "status"), []byte("PDF available in SHAD Companion in My Files."), 0600)
	}
	return nil
}

func importPDF(client *http.Client, origin, path string) error {
	name := filepath.Base(path)
	ctx := context.Background()
	root, err := documentsIn(ctx, client, origin, "")
	if err != nil {
		return err
	}
	if containsPDF(root, name) {
		return nil
	}
	folder := companionFolderID(root)
	if folder == "" {
		return ErrCompanionFolderMissing
	}
	documents, err := documentsIn(ctx, client, origin, folder)
	if err != nil || containsPDF(documents, name) {
		return err
	}
	if err := uploadPDF(client, origin, path); err != nil {
		return err
	}
	for attempts := 0; attempts < 5; attempts++ {
		documents, err = documentsIn(ctx, client, origin, folder)
		if err == nil && containsPDF(documents, name) {
			return nil
		}
		if attempts < 4 {
			time.Sleep(350 * time.Millisecond)
		}
	}
	return errors.New("reMarkable did not confirm the PDF import")
}

var worksheetSuffix = regexp.MustCompile(` \[[0-9a-f]{24}\]$`)

func containsPDF(documents []nativeDocument, name string) bool {
	title := strings.TrimSuffix(name, ".pdf")
	suffix := worksheetSuffix.FindString(title)
	for _, doc := range documents {
		if doc.Type == "CollectionType" {
			continue
		}
		existing := strings.TrimSuffix(doc.name(), ".pdf")
		if existing == title || (suffix != "" && strings.HasSuffix(existing, suffix)) {
			return true
		}
	}
	return false
}

func uploadPDF(client *http.Client, origin, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 5 || info.Size() > maxPDF {
		return errors.New("неподдерживаемый размер PDF")
	}
	var signature [5]byte
	if _, err := io.ReadFull(file, signature[:]); err != nil || string(signature[:]) != "%PDF-" {
		return errors.New("неподдерживаемый документ")
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	headers := make(textproto.MIMEHeader)
	headers.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filepath.Base(path)))
	headers.Set("Content-Type", "application/pdf")
	part, err := form.CreatePart(headers)
	if err != nil {
		return err
	}
	if _, err := part.Write(signature[:]); err != nil {
		return err
	}
	if _, err := io.CopyN(part, file, info.Size()-5); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}
	request, err := http.NewRequest(http.MethodPost, origin+"/upload", &body)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Origin", origin)
	request.Header.Set("Referer", origin+"/")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("USB-импорт: HTTP %d", response.StatusCode)
	}
	return nil
}
