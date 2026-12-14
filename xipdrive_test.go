package xipdrive_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/XipHubHQ/xipdrive-go"
	"github.com/XipHubHQ/xipdrive-go/internal/contract"
	"github.com/XipHubHQ/xipdrive-go/internal/standin"
)

// clientOf answers a client of apiKey whose every request goes to the stand-in.
func clientOf(t *testing.T, apiKey string, transport *standin.Transport, options ...xipdrive.Option) *xipdrive.APIClient {
	t.Helper()
	client, err := xipdrive.New(apiKey, append([]xipdrive.Option{xipdrive.WithHTTPClient(transport.Client())}, options...)...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// exampleOf answers the document's example of an operation's answer.
func exampleOf(t *testing.T, document *contract.Document, id string) string {
	t.Helper()
	for _, operation := range document.Operations {
		if operation.ID == id && operation.Example != "" {
			return operation.Example
		}
	}
	t.Fatalf("the document gives no example of %s", id)
	return ""
}

// with answers a JSON object with change made to its members.
func with(t *testing.T, object string, change func(members map[string]any)) string {
	t.Helper()
	var members map[string]any
	if err := json.Unmarshal([]byte(object), &members); err != nil {
		t.Fatal(err)
	}
	change(members)
	data, err := json.Marshal(members)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// read asks the API for the example item through client.
func read(t *testing.T, client *xipdrive.APIClient) (*xipdrive.Item, *http.Response, error) {
	t.Helper()
	return client.FilesAPI.GetItem(context.Background(), exampleID).Execute()
}

// answeringItem is a stand-in that answers every request with the document's example item.
func answeringItem(t *testing.T) *standin.Transport {
	t.Helper()
	return &standin.Transport{Answer: standin.Same(http.StatusOK, exampleOf(t, documentOf(t), "getItem"))}
}

func TestNewRefusesToStartWithoutAKey(t *testing.T) {
	for _, apiKey := range []string{"", "   "} {
		client, err := xipdrive.New(apiKey)
		if !errors.Is(err, xipdrive.ErrNoAPIKey) || client != nil {
			t.Errorf("New(%q) answered %v and %v, not ErrNoAPIKey", apiKey, client, err)
		}
	}
}

func TestNewRefusesABaseURLThatIsNotHTTPS(t *testing.T) {
	for _, address := range []string{"http://api.xipdrive.com", "ftp://api.xipdrive.com", "api.xipdrive.com"} {
		client, err := xipdrive.New(key, xipdrive.WithBaseURL(address))
		if !errors.Is(err, xipdrive.ErrNotHTTPS) || client != nil {
			t.Errorf("New with %s answered %v and %v, not ErrNotHTTPS", address, client, err)
		}
	}
}

func TestNewTakesAnHTTPSBaseURLAndOneOnLocalhost(t *testing.T) {
	for _, address := range []string{
		"https://api.xipdrive.com", "http://localhost:8080", "http://127.0.0.1:8080", "http://[::1]:8080",
	} {
		if _, err := xipdrive.New(key, xipdrive.WithBaseURL(address)); err != nil {
			t.Errorf("New with %s answered %v", address, err)
		}
	}
}

func TestNewSendsToTheAPIsOwnAddressUnlessGivenAnother(t *testing.T) {
	for _, c := range []struct {
		options []xipdrive.Option
		want    string
	}{
		{want: "https://api.xipdrive.com/items/" + exampleID},
		{
			options: []xipdrive.Option{xipdrive.WithBaseURL("https://api.example.com/")},
			want:    "https://api.example.com/items/" + exampleID,
		},
	} {
		transport := answeringItem(t)
		if _, _, err := read(t, clientOf(t, key, transport, c.options...)); err != nil {
			t.Fatal(err)
		}
		request := transport.Requests()[0]
		if got := request.URL.String(); got != c.want {
			t.Errorf("the request went to %s, not %s", got, c.want)
		}
		if got := request.Header.Get("Authorization"); got != "Bearer "+key {
			t.Errorf("Authorization to %s is %q", c.want, got)
		}
	}
}

func TestTheKeyGoesToTheAPIsAddressAlone(t *testing.T) {
	transport := answeringItem(t)
	client := clientOf(t, key, transport)

	for _, address := range []string{"https://storage.example.com/content", "http://api.xipdrive.com/items"} {
		response, err := client.GetConfig().HTTPClient.Get(address)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
	}

	for _, request := range transport.Requests() {
		if got := request.Header.Values("Authorization"); len(got) > 0 {
			t.Errorf("a request to %s carries Authorization", request.URL)
		}
	}
}

func TestNoResponseCarriesTheKey(t *testing.T) {
	content := &standin.Transport{
		Answer: standin.Same(http.StatusFound, ""),
		Header: http.Header{"Location": {location}},
	}
	_, item, err := read(t, clientOf(t, key, answeringItem(t)))
	if err != nil {
		t.Fatal(err)
	}
	redirect, err := clientOf(t, key, content).FilesAPI.GetFileContent(context.Background(), exampleID).Execute()
	if err != nil {
		t.Fatal(err)
	}

	for _, response := range []*http.Response{item, redirect} {
		if got := response.Request.Header.Values("Authorization"); len(got) > 0 {
			t.Errorf("the request on the response from %s carries Authorization", response.Request.URL)
		}
	}
}

func TestEachClientKeepsItsKeyToItself(t *testing.T) {
	a, b := answeringItem(t), answeringItem(t)
	first, second := clientOf(t, "key-a", a), clientOf(t, "key-b", b)

	for _, client := range []*xipdrive.APIClient{first, second} {
		if _, _, err := read(t, client); err != nil {
			t.Fatal(err)
		}
	}

	for transport, want := range map[*standin.Transport]string{a: "Bearer key-a", b: "Bearer key-b"} {
		requests := transport.Requests()
		if len(requests) != 1 {
			t.Fatalf("%d requests went where one should have", len(requests))
		}
		if got := requests[0].Header.Values("Authorization"); !reflect.DeepEqual(got, []string{want}) {
			t.Errorf("Authorization is %q, not %q", got, want)
		}
	}
}

func TestNothingPrintedOfAClientShowsItsKey(t *testing.T) {
	transport := answeringItem(t)
	client := clientOf(t, key, transport)
	if _, _, err := read(t, client); err != nil {
		t.Fatal(err)
	}
	config := client.GetConfig()

	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		for _, value := range []any{client, *client, config, *config, config.HTTPClient, *config.HTTPClient, config.HTTPClient.Transport} {
			if printed := fmt.Sprintf(format, value); strings.Contains(printed, key) {
				t.Errorf("%s of a %T shows the key", format, value)
			}
		}
	}
}

func TestNewLeavesTheClientItIsGivenAsItWas(t *testing.T) {
	transport := answeringItem(t)
	given := transport.Client()

	if _, err := xipdrive.New(key, xipdrive.WithHTTPClient(given)); err != nil {
		t.Fatal(err)
	}

	if given.Transport != http.RoundTripper(transport) || given.CheckRedirect != nil {
		t.Errorf("the client given was changed")
	}
}

func TestAFilesContentIsAnsweredAsItsRedirectAndNotFollowed(t *testing.T) {
	transport := &standin.Transport{
		Answer: standin.Same(http.StatusFound, ""),
		Header: http.Header{"Location": {location}},
	}

	response, err := clientOf(t, key, transport).FilesAPI.GetFileContent(context.Background(), exampleID).Execute()

	if err != nil {
		t.Fatalf("the redirect answered %v", err)
	}
	if response.StatusCode != http.StatusFound || response.Header.Get("Location") != location {
		t.Errorf("answered %d and %q", response.StatusCode, response.Header.Get("Location"))
	}
	if requests := transport.Requests(); len(requests) != 1 {
		t.Errorf("%d requests were sent, so the redirect was followed", len(requests))
	}
}

func TestEachRequestNamesTheVersionTheSDKIsGeneratedFrom(t *testing.T) {
	transport := answeringItem(t)
	if _, _, err := read(t, clientOf(t, key, transport)); err != nil {
		t.Fatal(err)
	}
	if got := transport.Requests()[0].Header.Values("Xip-Version"); !reflect.DeepEqual(got, []string{xipdrive.APIVersion}) {
		t.Errorf("Xip-Version is %q, not %q", got, xipdrive.APIVersion)
	}
}

func TestARefusalIsTheAPIsOwnError(t *testing.T) {
	refusal := `{"error":{"code":"unauthorized","details":[],"request_id":"` + exampleID + `","doc_url":"https://developer.xipdrive.com/docs/api/"}}`
	transport := &standin.Transport{Answer: standin.Same(http.StatusUnauthorized, refusal)}

	item, response, err := read(t, clientOf(t, key, transport))

	if item != nil {
		t.Errorf("a refusal answered %v", item)
	}
	if response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Errorf("the response is %v, not the 401", response)
	}
	var refused *xipdrive.GenericOpenAPIError
	if !errors.As(err, &refused) {
		t.Fatalf("the error is %T, %v, not a *GenericOpenAPIError", err, err)
	}
	apiErr, ok := refused.Model().(xipdrive.APIError)
	if !ok {
		t.Fatalf("its model is %T, not an APIError", refused.Model())
	}
	if apiErr.Error.Code != "unauthorized" || apiErr.Error.RequestID != exampleID {
		t.Errorf("the refusal reads %+v", apiErr.Error)
	}
	if string(refused.Body()) != refusal {
		t.Errorf("the refusal's body is %q", refused.Body())
	}
}

func TestAnErrorThatIsNoRefusalKeepsItsStatusLineAndNothingOfTheAnswer(t *testing.T) {
	for name, answer := range map[string]struct {
		status     int
		kind, body string
	}{
		"a page":               {http.StatusBadGateway, "text/html", "<html>signature=example</html>"},
		"no JSON":              {http.StatusUnauthorized, "application/json", "<html>signature=example</html>"},
		"no error member":      {http.StatusUnauthorized, "application/json", `{"signature":"example"}`},
		"an undocumented one":  {http.StatusTeapot, "application/json", `{"signature":"example"}`},
		"a redirect not asked": {http.StatusNotModified, "text/plain", "signature=example"},
	} {
		transport := &standin.Transport{
			Answer: standin.Same(answer.status, answer.body),
			Header: http.Header{"Content-Type": {answer.kind}},
		}

		_, _, err := read(t, clientOf(t, key, transport))

		var refused *xipdrive.GenericOpenAPIError
		if !errors.As(err, &refused) {
			t.Fatalf("%s: the error is %T, %v", name, err, err)
		}
		if !strings.HasPrefix(err.Error(), strconv.Itoa(answer.status)) || strings.Contains(err.Error(), "signature") {
			t.Errorf("%s: the error says %q", name, err)
		}
		if len(refused.Body()) > 0 || refused.Model() != nil {
			t.Errorf("%s: the error keeps a body of %d bytes and a model %v", name, len(refused.Body()), refused.Model())
		}
	}
}

func TestAnAnswerThatGainsAMemberAndAValueIsReadAndCarriesThemThrough(t *testing.T) {
	// The document's Additions rule: within a version, an answer may gain a member, and an open set
	// a new value. Here the item gains `starred`, and its type is one the SDK has never seen.
	gained := with(t, exampleOf(t, documentOf(t), "getItem"), func(members map[string]any) {
		members["starred"] = true
		members["type"] = "shortcut"
	})
	transport := &standin.Transport{Answer: standin.Same(http.StatusOK, gained)}

	item, _, err := read(t, clientOf(t, key, transport))

	if err != nil {
		t.Fatalf("an answer that gained a member was refused: %v", err)
	}
	if item.Type != "shortcut" || item.AdditionalProperties["starred"] != true {
		t.Errorf("the new value reads %q and the new member %v", item.Type, item.AdditionalProperties["starred"])
	}
}

func TestAnEventOfATypeTheSDKWasMadeBeforeIsReadWithItsData(t *testing.T) {
	list := with(t, exampleOf(t, documentOf(t), "listEvents"), func(members map[string]any) {
		event, _ := members["data"].([]any)[0].(map[string]any)
		event["type"] = "space.archived"
		event["data"] = map[string]any{"reason": "stand-in"}
	})
	transport := &standin.Transport{Answer: standin.Same(http.StatusOK, list)}

	events, _, err := clientOf(t, key, transport).EventsAPI.ListEvents(context.Background()).Execute()

	if err != nil {
		t.Fatalf("a list holding a new type of event was refused: %v", err)
	}
	if got := events.Data[0]; got.Type != "space.archived" || got.Data["reason"] != "stand-in" {
		t.Errorf("the event reads %q with %v", got.Type, got.Data)
	}
}

func TestTheAuditTrailsLinesAreAnsweredAsTheyCame(t *testing.T) {
	lines := exampleOf(t, documentOf(t), "listAuditEvents")
	transport := &standin.Transport{
		Answer: standin.Same(http.StatusOK, lines),
		Header: http.Header{"Content-Type": {"application/x-ndjson"}},
	}

	got, _, err := clientOf(t, key, transport).AuditAPI.ListAuditEvents(context.Background()).Execute()

	if err != nil || got != lines {
		t.Errorf("answered %q and %v, not the lines sent", got, err)
	}
}

func TestASizePast32BitsIsReadAndSent(t *testing.T) {
	const size int64 = 5 << 30
	large := with(t, exampleOf(t, documentOf(t), "getItem"), func(members map[string]any) {
		members["size_bytes"] = size
	})

	item, _, err := read(t, clientOf(t, key, &standin.Transport{Answer: standin.Same(http.StatusOK, large)}))

	if err != nil {
		t.Fatalf("a large file's item was refused: %v", err)
	}
	if got := item.SizeBytes.Get(); got == nil || *got != size {
		t.Errorf("the size reads %v, not %d", got, size)
	}
	opened := &standin.Transport{Answer: standin.Same(http.StatusCreated, exampleOf(t, documentOf(t), "createUpload"))}
	_, _, err = clientOf(t, key, opened).PinningAPI.CreateUpload(context.Background()).
		IdempotencyKey("open-1").CreateUpload(*xipdrive.NewCreateUpload(size)).Execute()
	if err != nil {
		t.Fatal(err)
	}
	if body := string(opened.Requests()[0].Body); !strings.Contains(body, `"size_bytes":5368709120`) {
		t.Errorf("the upload was opened with %s", body)
	}
}

func TestAnAnswerThatCannotBeReadIsQuotedByNoError(t *testing.T) {
	timeless := with(t, exampleOf(t, documentOf(t), "getItem"), func(members map[string]any) {
		members["created_at"] = "signature=example"
	})
	for name, answer := range map[string]struct{ kind, body string }{
		"a page":              {"text/html", "<html>signature=example</html>"},
		"no JSON":             {"application/json", "<html>signature=example</html>"},
		"nothing":             {"application/json", ""},
		"null":                {"application/json", "null"},
		"a member missing":    {"application/json", `{"signature":"example"}`},
		"a time it is none":   {"application/json", timeless},
		"text after the JSON": {"application/json", exampleOf(t, documentOf(t), "getItem") + " signature=example"},
	} {
		transport := &standin.Transport{
			Answer: standin.Same(http.StatusOK, answer.body),
			Header: http.Header{"Content-Type": {answer.kind}},
		}

		_, _, err := read(t, clientOf(t, key, transport))

		var refused *xipdrive.GenericOpenAPIError
		if !errors.As(err, &refused) || err.Error() != "The answer could not be read." || len(refused.Body()) > 0 {
			t.Errorf("%s answered %v", name, err)
		}
	}

	page := &standin.Transport{
		Answer: standin.Same(http.StatusOK, "<html></html>"),
		Header: http.Header{"Content-Type": {"text/html"}},
	}
	_, _, err := clientOf(t, key, page).AuditAPI.ListAuditEvents(context.Background()).Execute()
	if err == nil || err.Error() != "The answer could not be read." {
		t.Errorf("a page for the audit trail answered %v", err)
	}
}

func TestADownloadWithNoRedirectItCanReadIsAnErrorThatQuotesNothing(t *testing.T) {
	for name, transport := range map[string]*standin.Transport{
		"a page": {
			Answer: standin.Same(http.StatusOK, "<html></html>"),
			Header: http.Header{"Content-Type": {"text/html"}},
		},
		"no address": {Answer: standin.Same(http.StatusFound, "")},
		"an address it can't parse": {
			Answer: standin.Same(http.StatusFound, ""),
			Header: http.Header{"Location": {"https://storage.example.com/%zz?signature=example"}},
		},
	} {
		_, err := clientOf(t, key, transport).FilesAPI.GetFileContent(context.Background(), exampleID).Execute()

		if err == nil || !strings.Contains(err.Error(), "The answer could not be read.") || strings.Contains(err.Error(), "signature") {
			t.Errorf("%s answered %v", name, err)
		}
	}
}

// sentBy answers the body of the one request a call sends, answered with the operation's example.
func sentBy(t *testing.T, operation string, status int, made func(client *xipdrive.APIClient) error) string {
	t.Helper()
	transport := &standin.Transport{Answer: standin.Same(status, exampleOf(t, documentOf(t), operation))}
	if err := made(clientOf(t, key, transport)); err != nil {
		t.Fatalf("%s answered %v", operation, err)
	}
	return string(transport.Requests()[0].Body)
}

func TestAFilesTypeLeftUnsetIsNotSentAndOneSetAsNullIsSentAsNull(t *testing.T) {
	var unset, null, named xipdrive.SetType
	null.SetDocTypeIDNil()
	named.SetDocTypeID(exampleID)
	for _, c := range []struct {
		name string
		body xipdrive.SetType
		sent string
	}{
		{"unset", unset, `{}`},
		{"null", null, `{"doc_type_id":null}`},
		{"named", named, `{"doc_type_id":"` + exampleID + `"}`},
	} {
		got := sentBy(t, "setFileType", http.StatusOK, func(client *xipdrive.APIClient) error {
			_, _, err := client.FilesAPI.SetFileType(context.Background(), exampleID).
				IdempotencyKey("type-" + c.name).SetType(c.body).Execute()
			return err
		})
		if strings.TrimSpace(got) != c.sent {
			t.Errorf("%s sends %s, not %s", c.name, got, c.sent)
		}
	}
}

func TestACompletedUploadsTypeIsLeftOutUnsetAndSentAsNullWhereNone(t *testing.T) {
	parts := []xipdrive.CompleteUploadPartsInner{*xipdrive.NewCompleteUploadPartsInner(1, `"9b2cf535f27731c9"`)}
	unset := *xipdrive.NewCompleteFileUpload("notes.txt", parts)
	none := *xipdrive.NewCompleteFileUpload("notes.txt", parts)
	none.SetDocTypeIDNil()
	for name, c := range map[string]struct {
		body xipdrive.CompleteFileUpload
		null bool
	}{"unset": {unset, false}, "none": {none, true}} {
		got := sentBy(t, "completeFileUpload", http.StatusCreated, func(client *xipdrive.APIClient) error {
			_, _, err := client.FilesAPI.CompleteFileUpload(context.Background(), exampleID).
				IdempotencyKey("complete-" + name).CompleteFileUpload(c.body).Execute()
			return err
		})
		if strings.Contains(got, `"doc_type_id":null`) != c.null || strings.Contains(got, "doc_type_id") != c.null {
			t.Errorf("%s sends %s", name, got)
		}
	}
}

func TestAnUploadsPartAddressesPrintAsAStar(t *testing.T) {
	opened := exampleOf(t, documentOf(t), "createFileUpload")
	transport := &standin.Transport{Answer: standin.Same(http.StatusCreated, opened)}
	upload, _, err := clientOf(t, key, transport).FilesAPI.CreateFileUpload(context.Background()).
		IdempotencyKey("open-1").CreateUpload(*xipdrive.NewCreateUpload(524288)).Execute()
	if err != nil {
		t.Fatal(err)
	}
	address := upload.Parts[0].URL
	for _, printed := range []string{
		fmt.Sprint(upload.Parts),
		fmt.Sprintf("%v", *upload),
		fmt.Sprintf("%+v", upload),
		fmt.Sprintf("%#v", upload.Parts),
		fmt.Sprintf("%s", upload.Parts[0]),
	} {
		if address == "" || strings.Contains(printed, address) || !strings.Contains(printed, "URL:*") {
			t.Errorf("a part printed as %s", printed)
		}
	}
}

func TestAFilesKeywordsAreReadAsAValueAMaskOrMoney(t *testing.T) {
	transport := &standin.Transport{Answer: standin.Same(http.StatusOK, exampleOf(t, documentOf(t), "getFileKeywords"))}
	held, _, err := clientOf(t, key, transport).FilesAPI.GetFileKeywords(context.Background(), exampleID).Execute()
	if err != nil {
		t.Fatal(err)
	}
	money, _ := held.Values[2].Value.(map[string]any)
	if held.Values[0].Value != "LN20431" || held.Values[1].Value != nil || held.Values[1].GetMasked() != "4471" ||
		money["amount_minor"] != float64(25000000) || money["currency"] != "USD" {
		t.Errorf("the keywords read %v", held.Values)
	}
}

func TestAKindOfKeywordMadeAfterTheSDKIsReadWithTheRest(t *testing.T) {
	later := with(t, exampleOf(t, documentOf(t), "listKeywords"), func(members map[string]any) {
		members["data"] = []any{map[string]any{"id": exampleID, "name": "Shade", "kind": "color"}}
	})
	transport := &standin.Transport{Answer: standin.Same(http.StatusOK, later)}
	page, _, err := clientOf(t, key, transport).FilesAPI.ListKeywords(context.Background()).Execute()
	if err != nil || len(page.Data) != 1 || page.Data[0].Kind != "color" {
		t.Errorf("answered %v and %v", page, err)
	}
}
