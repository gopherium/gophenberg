// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/gopherium/gophenberg/sdk"
)

var _ sdk.AccountReader = (*Accounts)(nil)

// largestAvatarSize is the widest avatar in pixels the site's account reader draws.
const largestAvatarSize = 2048

// errAccountsClosed is why the accounts reject a read while a plugin registers, the reason the site's reader gives.
var errAccountsClosed = errors.New("sdktest: accounts are read from Start on, once every plugin registered")

// errAvatarSize is why the accounts reject an avatar size the site's reader does not draw, the reason it gives.
var errAvatarSize = errors.New("sdktest: avatar size out of range")

// Accounts is the site's account reader for tests, answering the people it holds.
type Accounts struct {
	sdk.HostOnly
	mu               sync.Mutex
	people           map[sdk.ID]sdk.Person
	isClosed         bool
	readsWhileClosed int
}

// NewAccounts returns an open account reader holding people.
func NewAccounts(people ...sdk.Person) *Accounts {
	peopleByID := make(map[sdk.ID]sdk.Person, len(people))
	for _, person := range people {
		peopleByID[person.ID] = person
	}
	return &Accounts{people: peopleByID}
}

// People returns the people it holds among ids, keyed by id, or why the site's reader rejects avatarSize.
func (a *Accounts) People(_ context.Context, ids []sdk.ID, avatarSize int) (map[sdk.ID]sdk.Person, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.isClosed {
		a.readsWhileClosed++
		return nil, errAccountsClosed
	}
	if avatarSize < 1 || avatarSize > largestAvatarSize {
		return nil, fmt.Errorf("%w: %d pixels, want 1 to %d", errAvatarSize, avatarSize, largestAvatarSize)
	}
	peopleOfIDs := make(map[sdk.ID]sdk.Person, len(ids))
	for _, id := range ids {
		if person, isKnown := a.people[id]; isKnown {
			peopleOfIDs[id] = person
		}
	}
	return peopleOfIDs, nil
}

// close makes the reader reject each read, as the site's does while the plugins register.
func (a *Accounts) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.isClosed = true
}

// open lets the reader answer again, as the site's does once every plugin registered.
func (a *Accounts) open() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.isClosed = false
}

// wasReadWhileClosed reports whether a read reached the reader while it was closed.
func (a *Accounts) wasReadWhileClosed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.readsWhileClosed > 0
}
