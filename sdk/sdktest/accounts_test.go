// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"errors"
	"fmt"
	"maps"
	"sync"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

var (
	// editorID is the id of the editor the accounts tests hold.
	editorID = sdk.ID{0x01}
	// disabledAuthorID is the id of the disabled author the accounts tests hold.
	disabledAuthorID = sdk.ID{0x02}
	// missingPersonID is the id of a person the accounts of the accounts tests do not hold.
	missingPersonID = sdk.ID{0x03}
)

// errorText returns the text of err, empty when err is nil.
func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// editor returns the editor the accounts tests hold.
func editor() sdk.Person {
	return sdk.Person{ID: editorID, Name: "Maria Perez", Role: "editor", Avatar: "https://example.com/avatar/editor.png"}
}

// disabledAuthor returns the author the accounts tests hold, a disabled account.
func disabledAuthor() sdk.Person {
	return sdk.Person{ID: disabledAuthorID, Role: "author", Disabled: true}
}

func TestAccountsAnswerThePeopleTheyHoldAmongTheIDsAsked(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor(), disabledAuthor())

	people, err := accounts.People(t.Context(), []sdk.ID{editorID, missingPersonID, editorID}, 64)

	if err != nil {
		t.Fatalf("People() error = %v, want nil", err)
	}
	if want := map[sdk.ID]sdk.Person{editorID: editor()}; !maps.Equal(people, want) {
		t.Errorf("People(editor, a missing person, editor) = %v, want the editor alone, %v", people, want)
	}
}

func TestAccountsAnswerEachPersonAsked(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor(), disabledAuthor())

	people, err := accounts.People(t.Context(), []sdk.ID{disabledAuthorID, editorID}, 64)

	want := map[sdk.ID]sdk.Person{editorID: editor(), disabledAuthorID: disabledAuthor()}
	if err != nil || !maps.Equal(people, want) {
		t.Errorf("People(disabled author, editor) = %v, %v, want %v and no error", people, err, want)
	}
}

func TestAccountsAnswerAnEmptyMapForNoIDs(t *testing.T) {
	t.Parallel()

	people, err := NewAccounts(editor()).People(t.Context(), nil, 64)

	if err != nil || people == nil || len(people) != 0 {
		t.Errorf("People(no ids) = %v, %v, want an empty map that is not nil and no error", people, err)
	}
}

func TestAccountsKeepTheirPeopleWhenAReaderChangesItsAnswer(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())

	people, _ := accounts.People(t.Context(), []sdk.ID{editorID}, 64)
	delete(people, editorID)
	peopleAgain, _ := accounts.People(t.Context(), []sdk.ID{editorID}, 64)

	if want := map[sdk.ID]sdk.Person{editorID: editor()}; !maps.Equal(peopleAgain, want) {
		t.Errorf("People() = %v, want %v, untouched by a change to an earlier answer", peopleAgain, want)
	}
}

func TestAccountsAnswerEachAvatarSizeTheSiteDraws(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())

	for _, avatarSize := range []int{1, 2048} {
		people, err := accounts.People(t.Context(), []sdk.ID{editorID}, avatarSize)
		if want := map[sdk.ID]sdk.Person{editorID: editor()}; err != nil || !maps.Equal(people, want) {
			t.Errorf("People(editor, %d) = %v, %v, want %v and no error", avatarSize, people, err, want)
		}
	}
}

func TestAccountsRejectAnAvatarSizeTheSiteDoesNotDrawWithTheSitesReason(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())

	for _, avatarSize := range []int{0, -64, 2049} {
		people, err := accounts.People(t.Context(), []sdk.ID{editorID}, avatarSize)
		want := fmt.Sprintf("sdktest: avatar size out of range: %d pixels, want 1 to 2048", avatarSize)
		if !errors.Is(err, errAvatarSize) || errorText(err) != want || people != nil {
			t.Errorf("People(editor, %d) = %v, %v, want no people and %q", avatarSize, people, err, want)
		}
	}
}

func TestClosedAccountsGiveTheClosedReasonBeforeTheAvatarSizeOne(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())
	accounts.close()

	_, err := accounts.People(t.Context(), []sdk.ID{editorID}, 0)

	if !errors.Is(err, errAccountsClosed) || !accounts.wasReadWhileClosed() {
		t.Errorf("People(editor, 0) on closed accounts = %v, read while closed = %t, want %v and true",
			err, accounts.wasReadWhileClosed(), errAccountsClosed)
	}
}

func TestAccountsAreOpenInAnAuthorsOwnTest(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())

	_, err := accounts.People(t.Context(), []sdk.ID{editorID}, 64)

	if err != nil || accounts.wasReadWhileClosed() {
		t.Errorf("People() error = %v, read while closed = %t, want an open reader and no error",
			err, accounts.wasReadWhileClosed())
	}
}

func TestClosedAccountsRejectAReadWithTheSitesReason(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())
	accounts.close()

	people, err := accounts.People(t.Context(), []sdk.ID{editorID}, 64)

	if !errors.Is(err, errAccountsClosed) || people != nil {
		t.Errorf("People() on closed accounts = %v, %v, want no people and %v", people, err, errAccountsClosed)
	}
	if want := "sdktest: accounts are read from Start on, once every plugin registered"; errorText(err) != want {
		t.Errorf("People() on closed accounts error = %q, want %q", errorText(err), want)
	}
	if !accounts.wasReadWhileClosed() {
		t.Error("wasReadWhileClosed() = false after a read on closed accounts, want true")
	}
}

func TestClosedAccountsNoOneReadWereNotReadWhileClosed(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())
	accounts.close()

	if accounts.wasReadWhileClosed() {
		t.Error("wasReadWhileClosed() = true with no read, want false")
	}
}

func TestOpenedAccountsAnswerAgainAndStillTellOfTheReadWhileClosed(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())
	accounts.close()
	_, _ = accounts.People(t.Context(), []sdk.ID{editorID}, 64)
	accounts.open()

	people, err := accounts.People(t.Context(), []sdk.ID{editorID}, 64)

	if want := map[sdk.ID]sdk.Person{editorID: editor()}; err != nil || !maps.Equal(people, want) {
		t.Errorf("People() on opened accounts = %v, %v, want %v and no error", people, err, want)
	}
	if !accounts.wasReadWhileClosed() {
		t.Error("wasReadWhileClosed() = false once opened, want it to keep the read made while closed")
	}
}

func TestAccountsAnswerReadsFromManyGoroutines(t *testing.T) {
	t.Parallel()

	accounts := NewAccounts(editor())
	var goroutines sync.WaitGroup
	for range 20 {
		goroutines.Go(func() {
			accounts.close()
			_, _ = accounts.People(t.Context(), []sdk.ID{editorID}, 64)
			accounts.open()
			_ = accounts.wasReadWhileClosed()
		})
	}
	goroutines.Wait()

	if _, err := accounts.People(t.Context(), []sdk.ID{editorID}, 64); err != nil {
		t.Errorf("People() error = %v once every goroutine opened the accounts, want nil", err)
	}
}
