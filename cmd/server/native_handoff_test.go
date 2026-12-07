package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWorksheetHandoffIsLocalAndReadOnce(t *testing.T) {
	var planner coursePlanner
	expected := worksheetOpen{
		Document: "802c4bd8-970c-4950-962c-16030fa09254",
		Key:      "111122223333444455556666",
		Window:   17,
		Percent:  42,
		Quiz:     true,
	}
	planner.native.worksheetOpen.request = expected
	planner.native.worksheetOpen.until = time.Now().Add(time.Minute)

	get := func(address string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/api/native/open-worksheet", nil)
		request.RemoteAddr = address
		response := httptest.NewRecorder()
		planner.takeNativeWorksheet(response, request)
		return response
	}
	if status := get("192.0.2.1:1234").Code; status != http.StatusForbidden {
		t.Fatalf("remote request returned %d", status)
	}
	response := get("127.0.0.1:1234")
	var actual worksheetOpen
	if err := json.Unmarshal(response.Body.Bytes(), &actual); response.Code != http.StatusOK || err != nil || actual != expected {
		t.Fatalf("local request returned %d: %s (%v)", response.Code, response.Body, err)
	}
	if status := get("127.0.0.1:1234").Code; status != http.StatusNoContent {
		t.Fatalf("duplicate request returned %d", status)
	}
	planner.native.worksheetOpen.request = expected
	planner.native.worksheetOpen.until = time.Now().Add(-time.Second)
	if status := get("127.0.0.1:1234").Code; status != http.StatusNoContent {
		t.Fatalf("expired request returned %d", status)
	}
}
