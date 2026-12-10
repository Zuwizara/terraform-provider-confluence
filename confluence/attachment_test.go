package confluence

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetAttachmentUsesV2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/ex/confluence/cloud-123/wiki/api/v2/attachments/456" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"456","title":"document.pdf","mediaType":"application/pdf","downloadLink":"/download/attachments/123/document.pdf","version":{"number":4}}`))
	}))
	defer server.Close()

	attachment, err := testClient(t, server).GetAttachment("456")
	if err != nil {
		t.Fatal(err)
	}
	if attachment.Id != "456" || attachment.MediaType != "application/pdf" || attachment.Version.Number != 4 {
		t.Fatalf("unexpected attachment: %#v", attachment)
	}
}

func TestDeleteAttachmentUsesV2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/ex/confluence/cloud-123/wiki/api/v2/attachments/456" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	if err := testClient(t, server).DeleteAttachment("456"); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateAttachmentUploadsDataAsNewVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/ex/confluence/cloud-123/wiki/rest/api/content/123/child/attachment/att456/data" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			t.Errorf("unexpected content type %q", r.Header.Get("Content-Type"))
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		content, _ := io.ReadAll(file)
		if header.Filename != "file.txt" || string(content) != "new content" {
			t.Errorf("unexpected upload %q: %q", header.Filename, content)
		}
		_, _ = w.Write([]byte(`{"id":"att456","title":"file.txt","version":{"number":2}}`))
	}))
	defer server.Close()
	// A missing version must not panic; Confluence assigns the next one.
	attachment, err := testClient(t, server).UpdateAttachment(&Attachment{Id: "att456", Title: "file.txt"}, "new content", "123")
	if err != nil || attachment.Version == nil || attachment.Version.Number != 2 {
		t.Fatalf("unexpected update result: %#v, %v", attachment, err)
	}
}
