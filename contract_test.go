package xipdrive_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/XipHubHQ/xipdrive-go"
	"github.com/XipHubHQ/xipdrive-go/internal/contract"
	"github.com/XipHubHQ/xipdrive-go/internal/standin"
)

// Each of the SDK's methods sends the request the API's document asks for: its method and path on
// the document's server, the key as a bearer token, the version, and every parameter and body as
// the document's schemas take them. The calls are typed by the SDK, so they compile only as the
// generated code allows, and each request they send is read against the document itself. The
// stand-in answers each with the document's own example, which the SDK reads.

const (
	exampleID = "01JCB5K2M3N4P5Q6R7S8T9V0W1"
	exampleAt = "2026-11-02T14:05:09.100Z"
	key       = "xd_key_live_example"
	location  = "https://storage.example.com/content?signature=example"
)

// documentOf reads the API's document, as the repository holds it.
func documentOf(t *testing.T) *contract.Document {
	t.Helper()
	document, err := contract.Load("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// offered answers the operations the SDK offers: each that takes a team's API key, but those of the
// pinning standard at /pins, which its own clients speak.
func offered(document *contract.Document) []contract.Operation {
	var operations []contract.Operation
	for _, operation := range document.Operations {
		if operation.TakesKey && operation.Path != "/pins" && !strings.HasPrefix(operation.Path, "/pins/") {
			operations = append(operations, operation)
		}
	}
	return operations
}

// bodyOf reads the document's example of a request's body into the SDK's type of it.
func bodyOf[T any](t *testing.T, example string) T {
	t.Helper()
	var body T
	if err := json.Unmarshal([]byte(example), &body); err != nil {
		t.Fatalf("the SDK doesn't read the document's example %q: %v", example, err)
	}
	return body
}

// A call makes one request of an operation, with arguments the document takes and, where it takes a
// body, the document's example of it.
type call func(t *testing.T, client *xipdrive.APIClient, example string) error

var calls = map[string]call{
	"getSpace": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.FilesAPI.GetSpace(context.Background(), exampleID).Execute()
		return err
	},
	"listSpaceItems": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.FilesAPI.ListSpaceItems(context.Background(), exampleID).Limit(20).StartingAfter("cursor").Execute()
		return err
	},
	"listFolderItems": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.FilesAPI.ListFolderItems(context.Background(), exampleID).Limit(20).EndingBefore("cursor").Execute()
		return err
	},
	"getItem": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.FilesAPI.GetItem(context.Background(), exampleID).Execute()
		return err
	},
	"getFileContent": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, err := client.FilesAPI.GetFileContent(context.Background(), exampleID).AcknowledgeUnscannable("true").Execute()
		return err
	},
	"listAuditEvents": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.AuditAPI.ListAuditEvents(context.Background()).After(41).Limit(500).Execute()
		return err
	},
	"getAuditPublicKey": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.AuditAPI.GetAuditPublicKey(context.Background()).Execute()
		return err
	},
	"listEvents": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.EventsAPI.ListEvents(context.Background()).
			Limit(20).Type_("space.changed").CreatedAtGte(exampleAt).CreatedAtLt(exampleAt).
			Execute()
		return err
	},
	"getEvent": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.EventsAPI.GetEvent(context.Background(), exampleID).Execute()
		return err
	},
	"redeliverEvent": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.EventsAPI.RedeliverEvent(context.Background(), exampleID).
			IdempotencyKey("redeliver-1").
			RedeliverEvent(bodyOf[xipdrive.RedeliverEvent](t, example)).
			Execute()
		return err
	},
	"createUpload": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.PinningAPI.CreateUpload(context.Background()).
			IdempotencyKey("create-1").
			CreateUpload(bodyOf[xipdrive.CreateUpload](t, example)).
			Execute()
		return err
	},
	"signUploadParts": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.PinningAPI.SignUploadParts(context.Background(), exampleID).
			IdempotencyKey("sign-1").
			SignUploadParts(bodyOf[xipdrive.SignUploadParts](t, example)).
			Execute()
		return err
	},
	"completeUpload": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.PinningAPI.CompleteUpload(context.Background(), exampleID).
			IdempotencyKey("complete-1").
			CompleteUpload(bodyOf[xipdrive.CompleteUpload](t, example)).
			Execute()
		return err
	},
	"getPublication": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.PinningAPI.GetPublication(context.Background(), exampleID).Execute()
		return err
	},
	"getFileKeywords": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.FilesAPI.GetFileKeywords(context.Background(), exampleID).Execute()
		return err
	},
	"listKeywords": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.FilesAPI.ListKeywords(context.Background()).Limit(20).StartingAfter("cursor").Execute()
		return err
	},
	"listDocTypes": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.FilesAPI.ListDocTypes(context.Background()).Limit(20).EndingBefore("cursor").Execute()
		return err
	},
	"setFileKeywords": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.FilesAPI.SetFileKeywords(context.Background(), exampleID).
			IdempotencyKey("keywords-1").
			SetKeywords(bodyOf[xipdrive.SetKeywords](t, example)).
			Execute()
		return err
	},
	"setFileType": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.FilesAPI.SetFileType(context.Background(), exampleID).
			IdempotencyKey("type-1").
			SetType(bodyOf[xipdrive.SetType](t, example)).
			Execute()
		return err
	},
	"createFileUpload": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.FilesAPI.CreateFileUpload(context.Background()).
			IdempotencyKey("open-1").
			CreateUpload(bodyOf[xipdrive.CreateUpload](t, example)).
			Execute()
		return err
	},
	"signFileUploadParts": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.FilesAPI.SignFileUploadParts(context.Background(), exampleID).
			IdempotencyKey("sign-2").
			SignUploadParts(bodyOf[xipdrive.SignUploadParts](t, example)).
			Execute()
		return err
	},
	"completeFileUpload": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.FilesAPI.CompleteFileUpload(context.Background(), exampleID).
			IdempotencyKey("complete-2").
			CompleteFileUpload(bodyOf[xipdrive.CompleteFileUpload](t, example)).
			Execute()
		return err
	},
	"listAutofillSets": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.AutofillAPI.ListAutofillSets(context.Background()).Limit(20).Execute()
		return err
	},
	"importAutofillSet": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.AutofillAPI.ImportAutofillSet(context.Background(), exampleID).
			IdempotencyKey("import-1").
			ImportAutofill(bodyOf[xipdrive.ImportAutofill](t, example)).
			Execute()
		return err
	},
	"getAutofillImport": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.AutofillAPI.GetAutofillImport(context.Background(), exampleID, exampleID).Execute()
		return err
	},
	"importZip": func(t *testing.T, client *xipdrive.APIClient, example string) error {
		_, _, err := client.FilesAPI.ImportZip(context.Background()).
			IdempotencyKey("zip-1").
			ImportZip(bodyOf[xipdrive.ImportZip](t, example)).
			Execute()
		return err
	},
	"getImport": func(_ *testing.T, client *xipdrive.APIClient, _ string) error {
		_, _, err := client.FilesAPI.GetImport(context.Background(), exampleID).Execute()
		return err
	},
}

func TestTheSDKHasACallForEveryOperationItOffersAndNoOther(t *testing.T) {
	var ids []string
	for _, operation := range offered(documentOf(t)) {
		ids = append(ids, operation.ID)
	}
	var named []string
	for id := range calls {
		named = append(named, id)
	}
	sort.Strings(ids)
	sort.Strings(named)
	if !reflect.DeepEqual(named, ids) {
		t.Errorf("the calls are %v, and the operations offered %v", named, ids)
	}
}

func TestTheSDKNamesTheVersionTheDocumentIsTheOneXipVersionTakes(t *testing.T) {
	document := documentOf(t)
	if xipdrive.APIVersion != document.Version {
		t.Errorf("APIVersion is %s, and the document %s", xipdrive.APIVersion, document.Version)
	}
	for _, operation := range offered(document) {
		if refused := document.VersionRefused(operation, xipdrive.APIVersion); len(refused) > 0 {
			t.Errorf("%s: %v", operation.ID, refused)
		}
	}
}

func TestEachCallSendsItsRequestAsTheDocumentAsksAndReadsItsExample(t *testing.T) {
	document := documentOf(t)
	for _, operation := range offered(document) {
		t.Run(operation.ID, func(t *testing.T) {
			made := calls[operation.ID]
			if made == nil {
				t.Fatalf("no call of %s", operation.ID)
			}
			transport := &standin.Transport{Answer: standin.Same(operation.Success, operation.Example)}
			if operation.Success == http.StatusFound {
				transport.Header = http.Header{"Location": {location}}
			}
			if operation.ID == "listAuditEvents" {
				transport.Header = http.Header{"Content-Type": {"application/x-ndjson"}}
			}

			if err := made(t, clientOf(t, key, transport), operation.RequestExample); err != nil {
				t.Fatalf("%s answered %v", operation.ID, err)
			}

			requests := transport.Requests()
			if len(requests) != 1 {
				t.Fatalf("%s sent %d requests", operation.ID, len(requests))
			}
			request := requests[0]
			if got := request.Header.Values("Authorization"); !reflect.DeepEqual(got, []string{"Bearer " + key}) {
				t.Errorf("Authorization is %q", got)
			}
			id, refused := document.ReadRequest(request.Request, request.Body, xipdrive.APIVersion)
			if id != operation.ID || len(refused) > 0 {
				t.Errorf("%s %s reads as %q, refused: %v", request.Method, request.URL, id, refused)
			}
			if refused := document.ReadAnswer(request.Request, operation.Success, []byte(operation.Example)); len(refused) > 0 {
				t.Errorf("the document's example is refused: %v", refused)
			}
		})
	}
}

func TestEachBodyTheWebhooksPostIsTypedByTheSDK(t *testing.T) {
	document := documentOf(t)
	typed := map[string]func() any{
		"space.changed": func() any { return new(xipdrive.SpaceChangedEvent) },
		"webhook.test":  func() any { return new(xipdrive.WebhookTestEvent) },
	}
	if len(document.Webhooks) != len(typed) {
		t.Fatalf("the document posts %d events, and the test types %d", len(document.Webhooks), len(typed))
	}
	for name, schema := range document.Webhooks {
		example := document.WebhookExamples[name]
		if typed[name] == nil || example == "" {
			t.Fatalf("%s: no type or no example", name)
		}
		body := typed[name]()
		if err := json.Unmarshal([]byte(example), body); err != nil {
			t.Fatalf("%s: the SDK doesn't read its example: %v", name, err)
		}
		written, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		var value, sample any
		if err := json.Unmarshal(written, &value); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(example), &sample); err != nil {
			t.Fatal(err)
		}
		if refused := document.Check(schema, asInstants(t, name, value, sample), name); len(refused) > 0 {
			t.Errorf("%s as the SDK writes it is refused: %v", name, refused)
		}
		var event xipdrive.Event
		if err := json.Unmarshal([]byte(example), &event); err != nil || event.Type != name {
			t.Errorf("%s: Event reads its type as %q: %v", name, event.Type, err)
		}
	}
}

// Go writes a time with no trailing zero decimals, so each time written is held to the example's at
// its path as an instant, and the example's own string takes its place.
func asInstants(t *testing.T, path string, written, example any) any {
	t.Helper()
	switch value := written.(type) {
	case map[string]any:
		members, _ := example.(map[string]any)
		for name, member := range value {
			value[name] = asInstants(t, path+"."+name, member, members[name])
		}
	case []any:
		items, _ := example.([]any)
		for i, item := range value {
			var beside any
			if i < len(items) {
				beside = items[i]
			}
			value[i] = asInstants(t, fmt.Sprintf("%s[%d]", path, i), item, beside)
		}
	case string:
		at, err := time.Parse(time.RFC3339, value)
		if err != nil {
			break
		}
		text, _ := example.(string)
		if was, err := time.Parse(time.RFC3339, text); err != nil || !was.Equal(at) {
			t.Errorf("%s: the SDK writes %q where the example has %v", path, value, example)
			break
		}
		return text
	}
	return written
}

// The reader is held to failing too: each thing the document refuses in a request or an answer is
// refused, by name, so that a test reading the SDK's requests as fitting can fail.

// requestOf answers a request of method to address, with headers and body as they are given.
func requestOf(t *testing.T, method, address string, headers http.Header, body string) (*http.Request, []byte) {
	t.Helper()
	request, err := http.NewRequest(method, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header = headers
	return request, []byte(body)
}

func TestTheReaderRefusesEachThingARequestGetsWrong(t *testing.T) {
	document := documentOf(t)
	signed := func(more http.Header) http.Header {
		headers := http.Header{"Authorization": {"Bearer " + key}, "Xip-Version": {xipdrive.APIVersion}}
		for name, values := range more {
			headers[name] = values
		}
		return headers
	}
	folder := "https://api.xipdrive.com/folders/" + exampleID + "/items"
	item := "https://api.xipdrive.com/items/" + exampleID
	for _, c := range []struct {
		name, method, address string
		headers               http.Header
		body                  string
		id                    string
		refused               []string
	}{
		{
			name: "a request it takes", method: "GET", address: folder + "?limit=100",
			headers: signed(nil), id: "listFolderItems",
		},
		{
			name:   "no key, the version twice, a limit past the most and a parameter it doesn't take",
			method: "GET", address: folder + "?limit=101&color=red",
			headers: http.Header{"Xip-Version": {"2026-09-26", "2026-09-26"}}, id: "listFolderItems",
			refused: []string{
				"Authorization is [], not one bearer key",
				`Xip-Version is ["2026-09-26" "2026-09-26"], not 2026-09-26`,
				"query limit is 101, past its maximum of 100",
				"header Xip-Version is sent 2 times",
				"query color is no parameter of listFolderItems",
			},
		},
		{
			name:   "no idempotency key, a body with a member it doesn't take and without its size",
			method: "POST", address: "https://api.xipdrive.com/uploads",
			headers: signed(http.Header{"Content-Type": {"application/json"}}),
			body:    `{"colour":"red"}`, id: "createUpload",
			refused: []string{
				"header Idempotency-Key is missing",
				"body.colour is no member it takes",
				"body.size_bytes is missing",
			},
		},
		{
			name: "a body where the operation takes none", method: "GET", address: item,
			headers: signed(nil), body: "{}", id: "getItem",
			refused: []string{"a body the operation takes none of"},
		},
		{
			name: "another server", method: "GET", address: "https://api.example.com/items/" + exampleID, headers: signed(nil),
			refused: []string{"GET https://api.example.com/items/" + exampleID + " is no operation of the document"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			request, body := requestOf(t, c.method, c.address, c.headers, c.body)
			id, refused := document.ReadRequest(request, body, xipdrive.APIVersion)
			if id != c.id || !reflect.DeepEqual(refused, c.refused) {
				t.Errorf("read as %q, refused %q; not %q, refused %q", id, refused, c.id, c.refused)
			}
		})
	}
}

func TestTheReaderRefusesEachThingAnAnswerGetsWrong(t *testing.T) {
	document := documentOf(t)
	item := "https://api.xipdrive.com/items/" + exampleID
	named := with(t, exampleOf(t, document, "getItem"), func(members map[string]any) { members["name"] = 5 })
	for _, c := range []struct {
		name, address string
		status        int
		answer        string
		refused       []string
	}{
		{
			name: "a name that is a number", address: item, status: http.StatusOK, answer: named,
			refused: []string{"answer.name is integer, not string"},
		},
		{
			name: "a status the operation doesn't give", address: item, status: http.StatusTeapot,
			refused: []string{"getItem gives no 418"},
		},
		{
			name: "a body where the answer carries none", address: "https://api.xipdrive.com/files/" + exampleID + "/content",
			status: http.StatusFound, answer: "{}", refused: []string{"getFileContent's 302 carries no body"},
		},
		{
			name: "a line of the audit trail that is neither of its kinds", address: "https://api.xipdrive.com/audit/events",
			status: http.StatusOK, answer: "{}\n", refused: []string{"line 1 fits 0 of its oneOf, not one"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			request, _ := requestOf(t, "GET", c.address, http.Header{}, "")
			if refused := document.ReadAnswer(request, c.status, []byte(c.answer)); !reflect.DeepEqual(refused, c.refused) {
				t.Errorf("refused %q, not %q", refused, c.refused)
			}
		})
	}
}

func TestTheReaderRefusesASchemaKeywordItDoesntRead(t *testing.T) {
	schema := map[string]any{"allOf": []any{map[string]any{"type": "string"}}}
	want := []string{"value: the contract reads no allOf, which its schema gives"}
	if refused := documentOf(t).Check(schema, "text", "value"); !reflect.DeepEqual(refused, want) {
		t.Errorf("refused %q, not %q", refused, want)
	}
}
