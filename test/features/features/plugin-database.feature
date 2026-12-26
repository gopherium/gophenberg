Feature: A plugin keeps its own rows in the site's database
  A plugin reaches the site's database through the share the site lends
  it, on a PostgreSQL database and on a SQLite file alike. It never opens
  the database itself. It keeps its rows in tables named after its id and
  writes every parameter as $N on both engines. A transaction it rolls
  back leaves no row behind.

  Background:
    Given the settings point at an empty database
    And the settings turn the checks for a newer version off
    And the compiled plugin "notes", which keeps its notes in the site's database

  Scenario: A plugin writes a row and reads it back
    Given the site serves
    When a visitor adds the note "bread at six" through the route of "notes"
    Then the route of "notes" lists the note "bread at six" alone
    And the site's database holds 1 note of "notes"

  Scenario: A transaction the plugin rolls back leaves no row
    Given the site serves
    When a visitor adds the note "milk" through the route of "notes" in a transaction the plugin rolls back
    Then the route of "notes" lists no note
    And the site's database holds 0 notes of "notes"
