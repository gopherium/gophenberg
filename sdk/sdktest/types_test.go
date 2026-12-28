// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

// eventDetails returns the field group the events plugin declares, holding fields.
func eventDetails(fields ...sdk.FieldDeclaration) sdk.GroupDeclaration {
	return sdk.GroupDeclaration{
		Key: "event-details", Title: "Event details", Fields: fields,
		Location: [][]sdk.Rule{{{Source: "content_type", Operator: "==", Value: "event"}}},
	}
}

// checkDeclarations fails the test unless types holds wantTypes and wantGroups, in order.
func checkDeclarations(
	t *testing.T, types *Types, wantTypes []sdk.TypeDeclaration, wantGroups []sdk.GroupDeclaration,
) {
	t.Helper()
	if got := types.DeclaredTypes(); !reflect.DeepEqual(got, wantTypes) {
		t.Errorf("DeclaredTypes() = %+v, want %+v", got, wantTypes)
	}
	if got := types.DeclaredGroups(); !reflect.DeepEqual(got, wantGroups) {
		t.Errorf("DeclaredGroups() = %+v, want %+v", got, wantGroups)
	}
}

func TestTypesHoldsNothingUntilAPluginDeclaresIt(t *testing.T) {
	t.Parallel()

	checkDeclarations(t, NewTypes(), nil, nil)
}

func TestTypesHoldsEachDeclarationInTheOrderDeclared(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	event, venue := sdk.TypeDeclaration{Key: "event", RouteWord: "events"}, sdk.TypeDeclaration{Key: "venue"}
	details := eventDetails(sdk.FieldDeclaration{Key: "price", Kind: "number", Settings: map[string]any{"min": 0}})
	contact := sdk.GroupDeclaration{Key: "contact", Title: "Contact"}

	err := errors.Join(
		types.DeclareType(t.Context(), event), types.DeclareGroup(t.Context(), details),
		types.DeclareType(t.Context(), venue), types.DeclareGroup(t.Context(), contact),
	)

	if err != nil {
		t.Fatalf("declaring two types and two groups = %v, want nil", err)
	}
	checkDeclarations(t, types, []sdk.TypeDeclaration{event, venue}, []sdk.GroupDeclaration{details, contact})
}

func TestTypesAddsAFieldToTheDeclaredGroupAndLeavesTheFieldsThePluginGave(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	price, city := sdk.FieldDeclaration{Key: "price", Kind: "number"}, sdk.FieldDeclaration{Key: "city", Kind: "text"}
	pluginFields := []sdk.FieldDeclaration{price, {Key: "unused"}}

	err := errors.Join(
		types.DeclareGroup(t.Context(), eventDetails(pluginFields[:1]...)),
		types.DeclareField(t.Context(), "event-details", city),
	)

	if err != nil {
		t.Fatalf("declaring a group and one more field = %v, want nil", err)
	}
	checkDeclarations(t, types, nil, []sdk.GroupDeclaration{eventDetails(price, city)})
	if pluginFields[1].Key != "unused" {
		t.Errorf("the plugin's own fields hold %q after its first one, want them untouched", pluginFields[1].Key)
	}
}

// ticketPrice returns a number field with a setting and a condition, as the events plugin declares it.
func ticketPrice() sdk.FieldDeclaration {
	return sdk.FieldDeclaration{
		Key: "price", Kind: "number", Settings: map[string]any{"min": 0},
		Conditions: [][]sdk.Rule{{{Source: "ticketed", Operator: "==", Value: "true"}}},
	}
}

// venueSection returns the section the events plugin declares, holding fields.
func venueSection(fields ...sdk.FieldDeclaration) sdk.FieldDeclaration {
	return sdk.FieldDeclaration{Key: "venue", Kind: "section", Fields: fields}
}

// ticketsAndVenue returns the event details with a number field and a section that holds a street.
func ticketsAndVenue() sdk.GroupDeclaration {
	return eventDetails(ticketPrice(), venueSection(sdk.FieldDeclaration{Key: "street", Kind: "text"}))
}

// changeTicketsAndVenue writes over each slice and map of a group ticketsAndVenue returned.
func changeTicketsAndVenue(group sdk.GroupDeclaration) {
	group.Location[0][0].Value = "changed"
	group.Fields[0].Settings["min"] = "changed"
	group.Fields[0].Conditions[0][0].Value = "changed"
	group.Fields[0].Key = "changed"
	group.Fields[1].Fields[0].Key = "changed"
}

func TestTypesHoldsAGroupAsItWasWhenThePluginDeclaredIt(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	details := ticketsAndVenue()

	err := types.DeclareGroup(t.Context(), details)
	changeTicketsAndVenue(details)

	if err != nil {
		t.Fatalf("DeclareGroup() = %v, want nil", err)
	}
	checkDeclarations(t, types, nil, []sdk.GroupDeclaration{ticketsAndVenue()})
}

func TestTypesKeepsTheFieldsOfAGroupDeclaredAgain(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	city := sdk.FieldDeclaration{Key: "city", Kind: "text"}

	err := errors.Join(
		types.DeclareGroup(t.Context(), eventDetails(ticketPrice())),
		types.DeclareGroup(t.Context(), eventDetails(city)),
	)

	if err != nil {
		t.Fatalf("declaring a group twice = %v, want nil", err)
	}
	checkDeclarations(t, types, nil, []sdk.GroupDeclaration{eventDetails(ticketPrice(), city)})
}

func TestTypesKeepsTheFieldsInsideASectionDeclaredAgain(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	street, city := sdk.FieldDeclaration{Key: "street", Kind: "text"}, sdk.FieldDeclaration{Key: "city", Kind: "text"}
	labeledStreet := sdk.FieldDeclaration{Key: "street", Kind: "text", Label: "Street"}

	err := errors.Join(
		types.DeclareGroup(t.Context(), eventDetails(venueSection(street))),
		types.DeclareField(t.Context(), "event-details", venueSection(city, labeledStreet)),
	)

	if err != nil {
		t.Fatalf("declaring a section twice = %v, want nil", err)
	}
	checkDeclarations(t, types, nil, []sdk.GroupDeclaration{eventDetails(venueSection(labeledStreet, city))})
}

func TestTypesPutsALaterDeclarationInPlaceOfTheOneUnderItsKey(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	price, city := sdk.FieldDeclaration{Key: "price", Kind: "number"}, sdk.FieldDeclaration{Key: "city", Kind: "text"}
	labeledPrice := sdk.FieldDeclaration{Key: "price", Kind: "number", Label: "Price"}

	err := errors.Join(
		types.DeclareType(t.Context(), sdk.TypeDeclaration{Key: "event"}),
		types.DeclareType(t.Context(), sdk.TypeDeclaration{Key: "venue"}),
		types.DeclareType(t.Context(), sdk.TypeDeclaration{Key: "event", PluralLabel: "Events"}),
		types.DeclareGroup(t.Context(), sdk.GroupDeclaration{Key: "event-details", Title: "Details"}),
		types.DeclareGroup(t.Context(), eventDetails(price, city)),
		types.DeclareField(t.Context(), "event-details", labeledPrice),
	)

	if err != nil {
		t.Fatalf("declaring each definition twice = %v, want nil", err)
	}
	checkDeclarations(t, types,
		[]sdk.TypeDeclaration{{Key: "event", PluralLabel: "Events"}, {Key: "venue"}},
		[]sdk.GroupDeclaration{eventDetails(labeledPrice, city)})
}

func TestTypesRejectsAFieldForAGroupNobodyDeclared(t *testing.T) {
	t.Parallel()

	types := NewTypes()

	err := types.DeclareField(t.Context(), "event-details", sdk.FieldDeclaration{Key: "price"})

	if want := "sdktest: field group not found: event-details"; err == nil || err.Error() != want {
		t.Errorf("DeclareField() = %v, want %q", err, want)
	}
	checkDeclarations(t, types, nil, nil)
}

func TestFailDeclarationsMakesEachLaterDeclarationAnswerTheErrorUntilItIsNil(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	errDatabaseDown := errors.New("database down")
	declareAll := func() []error {
		return []error{
			types.DeclareType(t.Context(), sdk.TypeDeclaration{Key: "event"}),
			types.DeclareGroup(t.Context(), eventDetails()),
			types.DeclareField(t.Context(), "event-details", sdk.FieldDeclaration{Key: "price"}),
		}
	}

	types.FailDeclarations(errDatabaseDown)
	for _, err := range declareAll() {
		if !errors.Is(err, errDatabaseDown) {
			t.Errorf("a declaration after FailDeclarations = %v, want %v", err, errDatabaseDown)
		}
	}
	checkDeclarations(t, types, nil, nil)

	types.FailDeclarations(nil)
	if err := errors.Join(declareAll()...); err != nil {
		t.Errorf("the declarations after FailDeclarations(nil) = %v, want nil", err)
	}
	checkDeclarations(t, types, []sdk.TypeDeclaration{{Key: "event"}},
		[]sdk.GroupDeclaration{eventDetails(sdk.FieldDeclaration{Key: "price"})})
}

func TestTypesAnswersNewCopiesOnEveryCall(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	_ = types.DeclareType(t.Context(), sdk.TypeDeclaration{Key: "event"})
	_ = types.DeclareGroup(t.Context(), ticketsAndVenue())

	types.DeclaredTypes()[0].Key = "changed"
	groups := types.DeclaredGroups()
	groups[0].Title = "changed"
	changeTicketsAndVenue(groups[0])

	checkDeclarations(t, types, []sdk.TypeDeclaration{{Key: "event"}}, []sdk.GroupDeclaration{ticketsAndVenue()})
}

func TestTypesLeavesTheGroupsItAnsweredAsALaterDeclarationComesIn(t *testing.T) {
	t.Parallel()

	types := NewTypes()
	_ = types.DeclareGroup(t.Context(), eventDetails(ticketPrice()))

	groups := types.DeclaredGroups()
	_ = types.DeclareField(t.Context(), "event-details", sdk.FieldDeclaration{Key: "price", Label: "Price"})

	if want := []sdk.GroupDeclaration{eventDetails(ticketPrice())}; !reflect.DeepEqual(groups, want) {
		t.Errorf("the groups answered before the field changed = %+v, want %+v", groups, want)
	}
}
