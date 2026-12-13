package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"reflect"
	"testing"

	"github.com/XipHubHQ/xipdrive-go"
	"github.com/XipHubHQ/xipdrive-go/internal/contract"
	"github.com/XipHubHQ/xipdrive-go/internal/credentials"
	"github.com/XipHubHQ/xipdrive-go/internal/standin"
)

// TestMain strips every variable shaped like a credential from the environment before a test runs.
func TestMain(m *testing.M) {
	credentials.Strip()
	os.Exit(m.Run())
}

const folderID = "01JCB6R4M5N6P7Q8R9S0T1V2W3"

// pages answers the document's example page of a folder, which names a next one, and that next one,
// the last, holding the same item under another name.
func pages(t *testing.T) (first, last string, cursor string) {
	t.Helper()
	document, err := contract.Load("../../openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range document.Operations {
		if operation.ID == "listFolderItems" {
			first = operation.Example
		}
	}
	var page map[string]any
	if err := json.Unmarshal([]byte(first), &page); err != nil {
		t.Fatal(err)
	}
	cursor, _ = page["next_cursor"].(string)
	page["has_more"], page["next_cursor"] = false, nil
	page["data"].([]any)[0].(map[string]any)["name"] = "Notes.txt"
	data, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	return first, string(data), cursor
}

func clientOf(t *testing.T, transport *standin.Transport) *xipdrive.APIClient {
	t.Helper()
	client, err := xipdrive.New("xipdrive_key_live_example", xipdrive.WithHTTPClient(transport.Client()))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestTheQuickstartSaysEveryItemOfEveryPageAndOnlyReads(t *testing.T) {
	first, last, cursor := pages(t)
	transport := &standin.Transport{Answer: func(request *http.Request, _ []byte) (int, string) {
		if request.URL.Query().Get("starting_after") == "" {
			return http.StatusOK, first
		}
		return http.StatusOK, last
	}}
	var lines []string

	said, err := quickstart(context.Background(), clientOf(t, transport), folderID, func(line string) { lines = append(lines, line) })

	if err != nil || said != 2 {
		t.Fatalf("said %d items: %v", said, err)
	}
	want := []string{
		"file\t01JCB6S8E9F0G1H2J3K4M5N6P7\tQ3 board pack.pdf",
		"file\t01JCB6S8E9F0G1H2J3K4M5N6P7\tNotes.txt",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("said %q, not %q", lines, want)
	}
	requests := transport.Requests()
	if len(requests) != 2 {
		t.Fatalf("sent %d requests", len(requests))
	}
	if got := requests[1].URL.Query().Get("starting_after"); got != cursor {
		t.Errorf("the second page was asked after %q, not %q", got, cursor)
	}
	for _, request := range requests {
		if request.Method != http.MethodGet {
			t.Errorf("the quickstart sent a %s", request.Method)
		}
	}
}

func TestTheAPIsRefusalStopsTheQuickstart(t *testing.T) {
	refusal := `{"error":{"code":"forbidden","details":[],"request_id":"01JCB5K2M3N4P5Q6R7S8T9V0W1","doc_url":"https://developer.xipdrive.com/docs/api/"}}`
	transport := &standin.Transport{Answer: standin.Same(http.StatusForbidden, refusal)}

	said, err := quickstart(context.Background(), clientOf(t, transport), folderID, func(string) {})

	var refused *xipdrive.GenericOpenAPIError
	if said != 0 || !errors.As(err, &refused) {
		t.Errorf("said %d items, and answered %v", said, err)
	}
}
