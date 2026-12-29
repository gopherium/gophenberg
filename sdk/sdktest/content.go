// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/gopherium/gophenberg/sdk"
)

var _ sdk.ContentReader = (*Content)(nil)

// Content is a content reader that answers the items it holds and records each request.
type Content struct {
	sdk.HostOnly
	mu       sync.Mutex
	items    []encodedItem
	readErr  error
	requests []ContentRequest
}

// ContentRequest is one ListPublished call: the content type and the limit asked for.
type ContentRequest struct {
	Type  string
	Limit int
}

// encodedItem is an item Content holds, its fields kept as JSON or as the error of encoding them.
type encodedItem struct {
	item       sdk.Item
	fieldsJSON []byte
	encodeErr  error
}

// NewContent returns a content reader holding items.
func NewContent(items ...sdk.Item) *Content {
	encodedItems := make([]encodedItem, len(items))
	for i, item := range items {
		encodedItems[i] = encodedItemOf(item)
	}
	return &Content{items: encodedItems}
}

// encodedItemOf returns item with its fields encoded as JSON, so a later change to them does not reach it.
func encodedItemOf(item sdk.Item) encodedItem {
	fieldsJSON, err := json.Marshal(item.Fields)
	item.Fields = nil
	return encodedItem{item: item, fieldsJSON: fieldsJSON, encodeErr: err}
}

// decodedItem returns the item with new fields decoded from its JSON, or the error of encoding them.
func (e encodedItem) decodedItem() (sdk.Item, error) {
	if e.encodeErr != nil {
		return sdk.Item{}, fmt.Errorf("sdktest: encode field values of %q: %w", e.item.Title, e.encodeErr)
	}
	item := e.item
	err := json.Unmarshal(e.fieldsJSON, &item.Fields)
	return item, err
}

// decodedItems returns each of items with its fields decoded, or the first error of encoding them.
func decodedItems(items []encodedItem) ([]sdk.Item, error) {
	var sdkItems []sdk.Item
	for _, item := range items {
		sdkItem, err := item.decodedItem()
		if err != nil {
			return nil, err
		}
		sdkItems = append(sdkItems, sdkItem)
	}
	return sdkItems, nil
}

// FailReads makes every later read answer err, and a nil err lets reads answer the items again.
func (c *Content) FailReads(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readErr = err
}

// Requests returns each request made so far, in order, as a new slice on every call.
func (c *Content) Requests() []ContentRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.requests)
}

// ListPublished returns the newest items of contentType it holds, capped at limit.
func (c *Content) ListPublished(_ context.Context, contentType string, limit int) ([]sdk.Item, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests = append(c.requests, ContentRequest{Type: contentType, Limit: limit})
	if c.readErr != nil {
		return nil, c.readErr
	}
	var itemsOfType []encodedItem
	for _, contentItem := range c.items {
		if contentItem.item.Type == contentType {
			itemsOfType = append(itemsOfType, contentItem)
		}
	}
	slices.SortStableFunc(itemsOfType, func(a, b encodedItem) int {
		return b.item.PublishedAt.Compare(a.item.PublishedAt)
	})
	return decodedItems(itemsOfType[:min(len(itemsOfType), max(limit, 0))])
}
