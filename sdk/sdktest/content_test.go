// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

// itemOf returns an item of contentType titled title and published on the given day of July 2026.
func itemOf(contentType, title string, day int) sdk.Item {
	return sdk.Item{Type: contentType, Title: title, PublishedAt: time.Date(2026, 7, day, 10, 0, 0, 0, time.UTC)}
}

// titlesOf returns the title of each item, in order.
func titlesOf(items []sdk.Item) []string {
	titles := make([]string, len(items))
	for i, item := range items {
		titles[i] = item.Title
	}
	return titles
}

func TestContentAnswersTheNewestItemsOfTheAskedTypeUpToTheLimit(t *testing.T) {
	t.Parallel()

	content := NewContent(
		itemOf("post", "Oldest post", 1), itemOf("page", "A page", 4),
		itemOf("post", "Newest post", 3), itemOf("post", "Middle post", 2),
	)

	posts, err := content.ListPublished(t.Context(), "post", 2)

	if err != nil {
		t.Fatalf("ListPublished() error = %v, want nil", err)
	}
	if got, want := titlesOf(posts), []string{"Newest post", "Middle post"}; !slices.Equal(got, want) {
		t.Errorf("ListPublished(post, 2) = %q, want the two newest posts %q", got, want)
	}
}

func TestContentAnswersEveryItemOfTheTypeUnderALimitAboveTheirCount(t *testing.T) {
	t.Parallel()

	content := NewContent(itemOf("post", "First post", 1), itemOf("post", "Second post", 2))

	posts, err := content.ListPublished(t.Context(), "post", 20)

	if got, want := titlesOf(posts), []string{"Second post", "First post"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ListPublished(post, 20) = %q, %v, want both posts %q and no error", got, err, want)
	}
}

func TestContentAnswersNoItemUnderALimitBelowOne(t *testing.T) {
	t.Parallel()

	content := NewContent(itemOf("post", "A post", 1))

	for _, limit := range []int{0, -1} {
		posts, err := content.ListPublished(t.Context(), "post", limit)
		if err != nil || len(posts) != 0 {
			t.Errorf("ListPublished(post, %d) = %q, %v, want no item and no error", limit, titlesOf(posts), err)
		}
	}
}

func TestContentWithNoItemsAnswersNone(t *testing.T) {
	t.Parallel()

	posts, err := NewContent().ListPublished(t.Context(), "post", 20)

	if err != nil || len(posts) != 0 {
		t.Errorf("ListPublished() = %q, %v, want no item and no error", titlesOf(posts), err)
	}
}

func TestContentKeepsItsItemsWhenTheCallerChangesItsOwn(t *testing.T) {
	t.Parallel()

	callerItems := []sdk.Item{itemOf("post", "A post", 1)}
	content := NewContent(callerItems...)
	callerItems[0].Title = "Changed by the caller"

	posts, _ := content.ListPublished(t.Context(), "post", 20)
	for i := range posts {
		posts[i].Title = "Changed by the reader"
	}
	postsAgain, _ := content.ListPublished(t.Context(), "post", 20)

	if got, want := titlesOf(postsAgain), []string{"A post"}; !slices.Equal(got, want) {
		t.Errorf("ListPublished() = %q, want the item as NewContent took it, %q", got, want)
	}
}

// eventWithNestedFields returns an event whose fields hold a map, a list and a map inside the list.
func eventWithNestedFields() sdk.Item {
	event := itemOf("event", "Spring fair", 1)
	event.Fields = map[string]any{
		"price": 12.5,
		"venue": map[string]any{"city": "Porto"},
		"tags":  []any{"music", map[string]any{"name": "food"}},
	}
	return event
}

// valueAs returns value as a T, and fails the test when it is not one.
func valueAs[T any](t *testing.T, value any) T {
	t.Helper()
	typedValue, isT := value.(T)
	if !isT {
		t.Fatalf("value = %#v, want a %T", value, typedValue)
	}
	return typedValue
}

// changeFieldsAtEveryDepth changes a value at each depth of fields shaped as eventWithNestedFields shapes them.
func changeFieldsAtEveryDepth(t *testing.T, fields map[string]any) {
	t.Helper()
	fields["price"] = 0.0
	valueAs[map[string]any](t, fields["venue"])["city"] = "Changed city"
	tags := valueAs[[]any](t, fields["tags"])
	tags[0] = "Changed tag"
	valueAs[map[string]any](t, tags[1])["name"] = "Changed name"
}

// onlyEventOf returns the one event content answers, and fails the test when the read answers otherwise.
func onlyEventOf(t *testing.T, content *Content) sdk.Item {
	t.Helper()
	events, err := content.ListPublished(t.Context(), "event", 20)
	if err != nil {
		t.Fatalf("ListPublished(event, 20) error = %v, want nil", err)
	}
	if len(events) != 1 {
		t.Fatalf("ListPublished(event, 20) = %q, want the one event", titlesOf(events))
	}
	return events[0]
}

func TestContentKeepsItsFieldsWhenAReaderChangesAnAnsweredItem(t *testing.T) {
	t.Parallel()

	content := NewContent(eventWithNestedFields())
	changeFieldsAtEveryDepth(t, onlyEventOf(t, content).Fields)

	if got, want := onlyEventOf(t, content).Fields, eventWithNestedFields().Fields; !reflect.DeepEqual(got, want) {
		t.Errorf("ListPublished() fields = %v, want %v, untouched by a change to an earlier answer", got, want)
	}
}

func TestContentKeepsItsFieldsWhenTheCallerChangesTheItemItGave(t *testing.T) {
	t.Parallel()

	callerEvent := eventWithNestedFields()
	content := NewContent(callerEvent)
	changeFieldsAtEveryDepth(t, callerEvent.Fields)

	if got, want := onlyEventOf(t, content).Fields, eventWithNestedFields().Fields; !reflect.DeepEqual(got, want) {
		t.Errorf("ListPublished() fields = %v, want %v, as NewContent took them", got, want)
	}
}

func TestContentAnswersNoFieldsForAnItemGivenNone(t *testing.T) {
	t.Parallel()

	content := NewContent(itemOf("event", "Spring fair", 1))

	if fields := onlyEventOf(t, content).Fields; fields != nil {
		t.Errorf("ListPublished() fields = %#v, want nil as the item was given", fields)
	}
}

// eventWithTypedFields returns an event whose fields hold a []string, a map[string]string and an int.
func eventWithTypedFields() sdk.Item {
	event := itemOf("event", "Spring fair", 1)
	event.Fields = map[string]any{
		"price": 12,
		"venue": map[string]string{"city": "Porto"},
		"tags":  []string{"music"},
	}
	return event
}

// typedFieldsAsJSONDecodesThem returns the fields of eventWithTypedFields in the shapes encoding/json decodes.
func typedFieldsAsJSONDecodesThem() map[string]any {
	return map[string]any{
		"price": float64(12),
		"venue": map[string]any{"city": "Porto"},
		"tags":  []any{"music"},
	}
}

func TestContentAnswersFieldsInTheShapesEncodingJSONDecodesThem(t *testing.T) {
	t.Parallel()

	content := NewContent(eventWithTypedFields())

	if got, want := onlyEventOf(t, content).Fields, typedFieldsAsJSONDecodesThem(); !reflect.DeepEqual(got, want) {
		t.Errorf("ListPublished() fields = %#v, want %#v, as the site serves them", got, want)
	}
}

func TestContentKeepsItsFieldsWhenTheCallerChangesATypedListOrMapItGave(t *testing.T) {
	t.Parallel()

	callerEvent := eventWithTypedFields()
	content := NewContent(callerEvent)
	valueAs[[]string](t, callerEvent.Fields["tags"])[0] = "Changed tag"
	valueAs[map[string]string](t, callerEvent.Fields["venue"])["city"] = "Changed city"

	if got, want := onlyEventOf(t, content).Fields, typedFieldsAsJSONDecodesThem(); !reflect.DeepEqual(got, want) {
		t.Errorf("ListPublished() fields = %#v, want %#v, as NewContent took them", got, want)
	}
}

func TestContentAnswersTheEncodeErrorForAReadThatIncludesAnItemWhoseFieldsJSONCannotEncode(t *testing.T) {
	t.Parallel()

	channelEvent := itemOf("event", "Spring fair", 1)
	channelEvent.Fields = map[string]any{"updates": make(chan int)}
	content := NewContent(channelEvent, itemOf("event", "Summer fair", 2), itemOf("post", "A post", 3))

	events, err := content.ListPublished(t.Context(), "event", 20)

	var unsupportedType *json.UnsupportedTypeError
	wantText := `sdktest: encode field values of "Spring fair": json: unsupported type: chan int`
	if !errors.As(err, &unsupportedType) || err.Error() != wantText || events != nil {
		t.Errorf("ListPublished(event, 20) = %q, %v, want no item and the error %q", titlesOf(events), err, wantText)
	}
	newestEvents, newestErr := content.ListPublished(t.Context(), "event", 1)
	if got, want := titlesOf(newestEvents), []string{"Summer fair"}; newestErr != nil || !slices.Equal(got, want) {
		t.Errorf("ListPublished(event, 1) = %q, %v, want %q and no error", got, newestErr, want)
	}
	if posts, postsErr := content.ListPublished(t.Context(), "post", 20); postsErr != nil || len(posts) != 1 {
		t.Errorf("ListPublished(post, 20) = %q, %v, want the post and no error", titlesOf(posts), postsErr)
	}
}

func TestContentRecordsEachRequestInOrder(t *testing.T) {
	t.Parallel()

	content := NewContent()
	if requests := content.Requests(); len(requests) != 0 {
		t.Fatalf("Requests() = %v before any read, want none", requests)
	}

	_, _ = content.ListPublished(t.Context(), "post", 20)
	_, _ = content.ListPublished(t.Context(), "page", 5)

	want := []ContentRequest{{Type: "post", Limit: 20}, {Type: "page", Limit: 5}}
	if got := content.Requests(); !slices.Equal(got, want) {
		t.Errorf("Requests() = %v, want %v", got, want)
	}
}

func TestRequestsAnswersANewSliceOnEveryCall(t *testing.T) {
	t.Parallel()

	content := NewContent()
	_, _ = content.ListPublished(t.Context(), "post", 20)

	earlierRequests := content.Requests()
	for i := range earlierRequests {
		earlierRequests[i].Type = "changed by the caller"
	}

	if got, want := content.Requests(), []ContentRequest{{Type: "post", Limit: 20}}; !slices.Equal(got, want) {
		t.Errorf("Requests() = %v, want %v, untouched by a change to an earlier answer", got, want)
	}
}

func TestFailReadsMakesEveryLaterReadAnswerTheError(t *testing.T) {
	t.Parallel()

	content := NewContent(itemOf("post", "A post", 1))
	errDatabaseDown := errors.New("database down")

	itemsBefore, errBefore := content.ListPublished(t.Context(), "post", 20)
	content.FailReads(errDatabaseDown)
	firstItems, firstErr := content.ListPublished(t.Context(), "post", 20)
	secondItems, secondErr := content.ListPublished(t.Context(), "post", 20)

	if errBefore != nil || len(itemsBefore) != 1 {
		t.Errorf("ListPublished() before FailReads = %q, %v, want the post and no error",
			titlesOf(itemsBefore), errBefore)
	}
	if !errors.Is(firstErr, errDatabaseDown) || !errors.Is(secondErr, errDatabaseDown) {
		t.Errorf("ListPublished() after FailReads = %v then %v, want %v both times", firstErr, secondErr, errDatabaseDown)
	}
	if len(firstItems)+len(secondItems) != 0 {
		t.Errorf("ListPublished() after FailReads = %q then %q, want no item",
			titlesOf(firstItems), titlesOf(secondItems))
	}
	if requests := content.Requests(); len(requests) != 3 {
		t.Errorf("Requests() = %v, want all three reads, the failed ones too", requests)
	}
}

func TestFailReadsWithNilLetsReadsAnswerAgain(t *testing.T) {
	t.Parallel()

	content := NewContent(itemOf("post", "A post", 1))
	content.FailReads(errors.New("database down"))
	content.FailReads(nil)

	posts, err := content.ListPublished(t.Context(), "post", 20)

	if err != nil || len(posts) != 1 {
		t.Errorf("ListPublished() = %q, %v, want the post and no error", titlesOf(posts), err)
	}
}

func TestContentRecordsReadsFromManyGoroutines(t *testing.T) {
	t.Parallel()

	content := NewContent(itemOf("post", "A post", 1))
	var readers sync.WaitGroup
	for range 20 {
		readers.Go(func() {
			_, _ = content.ListPublished(t.Context(), "post", 20)
			_ = content.Requests()
		})
	}
	readers.Wait()

	if requests := content.Requests(); len(requests) != 20 {
		t.Errorf("Requests() holds %d reads, want 20", len(requests))
	}
}
