Feature: The events example keeps reservations in a table of its own
  The events example plugin keeps its reservations in one table, which
  its one migration file creates on either engine. A visitor reserves
  seats for an event through the plugin's public routes and reads how
  many seats the event holds. One reservation takes from 1 seat up to
  the plugin's max_seats setting, 4 unless the operator sets another.
  The site runs the migration file once, so the reservations stay across
  a restart and a later start runs nothing for the plugin. The feature
  runs on PostgreSQL only until the plugin database share opens on
  SQLite.

  Background:
    Given the settings point at an empty database
    And the events example plugin is compiled into the site

  Scenario: A visitor's reservations are kept across a restart, each event with its own total
    When the site serves
    Then the site logged that the migrations of "events" ran up to the file 1
    And the database holds the table "plugin_events__reservations"
    When a visitor reserves 3 seats for the event "gophercon"
    Then the site accepts the reservation
    When a visitor reserves 2 seats for the event "go-meetup"
    Then the site accepts the reservation
    When the site restarts
    Then the event "gophercon" holds 3 reserved seats
    And the event "go-meetup" holds 2 reserved seats

  Scenario: A reservation over the seat cap is rejected, naming the cap
    When the site serves
    And a visitor reserves 9 seats for the event "gophercon"
    Then the site rejects the reservation, saying "seats must be from 1 to 4"
    And the event "gophercon" holds 0 reserved seats

  Scenario: An operator raises the seat cap through the plugin's setting
    Given GOPHENBERG_PLUGIN_EVENTS__MAX_SEATS is "10"
    When the site serves
    And a visitor reserves 9 seats for the event "gophercon"
    Then the site accepts the reservation
    And the event "gophercon" holds 9 reserved seats

  Scenario: The second start runs no migration file of events
    Given the site served once
    When the site serves
    Then the plugin records hold "events" as active with no error
    And the record of "events" holds the migration version of its files up to 1
    And the site logged no run of the migrations of "events"
