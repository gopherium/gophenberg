Feature: A site runs each plugin's migration files on either engine
  A plugin keeps its own tables through numbered SQL files it hands the
  site in a migrations folder. That folder holds up to three folders:
  shared, whose files every engine runs, and postgres and sqlite, whose
  files only that engine runs. A plugin with migration files lists the
  engines it runs on in its manifest. A site runs the files of its own
  engine and the shared ones as one list, in number order, each file
  once and in a transaction of its own, under a version table of the
  plugin's own. That transaction also records the version of the files
  up to that one on the plugin's record, so a start runs nothing for a
  plugin whose files did not change. A plugin whose files break a rule,
  changed after they ran or fail is paused at the step migrate with its
  own error, the rest of the site serves, and every start tries it
  again.

  Background:
    Given the settings point at an empty database
    And the compiled plugin "links", which keeps no tables
    And the compiled plugin "notes", which lists both engines

  Scenario: The first start runs a plugin's shared migration file
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    When the site serves
    Then the route of "notes" answers 200
    And the plugin records hold "notes" as active with no error
    And the database holds the table "plugin_notes__items"
    And the site logged that the migrations of "notes" ran up to the file 1

  Scenario: A start runs nothing for a plugin whose migration files did not change
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And the site served once
    When the site serves
    Then the route of "notes" answers 200
    And the plugin records hold "notes" as active with no error
    And the record of "notes" holds the migration version of its files up to 1
    And the site logged no run of the migrations of "notes"

  Scenario: A plugin still has the rows it wrote to the table of its migration file after a restart
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And "notes" keeps its notes in the table its migration file creates
    When the site serves
    And a visitor adds the note "bread at six" through the route of "notes"
    And the site restarts
    Then the route of "notes" lists the note "bread at six" alone
    And the site logged no run of the migrations of "notes"

  Scenario: A migration file added in a new release runs alone at the next start
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And the site served once
    And a new release of "notes" adds the migration file "shared/00002_create_tags.sql", which creates the table "plugin_notes__tags"
    When the site serves
    Then the route of "notes" answers 200
    And the database holds the table "plugin_notes__tags"
    And the site logged that the migrations of "notes" ran up to the file 2
    And the version table of "notes" holds each of the files 1 and 2 once

  Scenario: A file of the site's engine runs after the shared file it builds on, as one list
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And "notes" ships the migration file "00002_index_titles.sql" in the folder of the site's engine, which indexes the titles of "plugin_notes__items"
    And "notes" ships the migration file "00002_fill_missing.sql" in the folder of the other engine, which fills the table "plugin_notes__missing"
    When the site serves
    Then the route of "notes" answers 200
    And the database holds the index "plugin_notes__items_title"
    And the site logged that the migrations of "notes" ran up to the file 2

  Scenario: A plugin whose migration file fails is paused, keeps its earlier files and runs once the file is fixed
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And "notes" ships the migration file "shared/00002_fill_missing.sql", which fills the table "plugin_notes__missing"
    When the site serves
    Then the route of "links" answers 200
    And the route of "notes" answers 404
    And the plugin records hold "notes" as paused at the step "migrate", its error saying "version:2"
    And the database holds the table "plugin_notes__items"
    And the record of "notes" holds the migration version of its files up to 1
    When the migration file "shared/00002_fill_missing.sql" of "notes" is fixed so it creates the table "plugin_notes__missing"
    And the site restarts
    Then the route of "notes" answers 200
    And the plugin records hold "notes" as active with no error
    And the database holds the table "plugin_notes__missing"

  Scenario: A plugin whose applied migration file changed is paused and told to add a new file
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And the site served once
    And the applied migration file "shared/00001_create_items.sql" of "notes" is changed so it creates the table "plugin_notes__tags"
    When the site serves
    Then the route of "links" answers 200
    And the route of "notes" answers 404
    And the plugin records hold "notes" as paused at the step "migrate", its error saying "the files numbered up to 1 changed after the site applied them, add each change as a new file numbered above 1"
    And the database holds no table "plugin_notes__tags"

  Scenario: A plugin is paused when a file that ran before a failing one changes, as for any applied file
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And "notes" ships the migration file "shared/00002_fill_missing.sql", which fills the table "plugin_notes__missing"
    And the site served once
    And the applied migration file "shared/00001_create_items.sql" of "notes" is changed so it creates the table "plugin_notes__tags"
    And the migration file "shared/00002_fill_missing.sql" of "notes" is fixed so it creates the table "plugin_notes__missing"
    When the site serves
    Then the route of "links" answers 200
    And the route of "notes" answers 404
    And the plugin records hold "notes" as paused at the step "migrate", its error saying "the files numbered up to 1 changed after the site applied them, add each change as a new file numbered above 1"
    And the database holds no table "plugin_notes__missing"

  Scenario: A plugin whose migration files are older than its record starts and keeps the newer record
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And "notes" ships the migration file "shared/00002_create_tags.sql", which creates the table "plugin_notes__tags"
    And the site served once
    And the site runs an older build of "notes", which lacks the migration file "shared/00002_create_tags.sql"
    When the site serves
    Then the route of "notes" answers 200
    And the plugin records hold "notes" as active with no error
    And the site logged no run of the migrations of "notes"
    And the record of "notes" still holds the migration version of its files up to 2

  Scenario Outline: A plugin whose migration files break a rule is paused at the step migrate with the rule's words
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And "notes" ships the migration file "00002_index_titles.sql" in the folder of the other engine, which indexes the titles of "plugin_notes__items"
    And <trouble>
    When the site serves
    Then the route of "links" answers 200
    And the route of "<id>" answers 404
    And the plugin records hold "<id>" as paused at the step "migrate", its error saying "<words>"
    And the database holds no table "plugin_notes__items"

    Examples:
      | trouble                                                                                                                                       | id             | words                                                                                  |
      | "notes" ships the migration file "00001_index_titles.sql" in the folder of the site's engine, which indexes the titles of "plugin_notes__items" | notes          | share the number 1                                                                     |
      | "notes" ships the migration file "shared/create_tags.sql", which creates the table "plugin_notes__tags"                                       | notes          | migrations/shared/create_tags.sql must be named as a number above zero                 |
      | "notes" ships the migration file "mysql/00002_create_tags.sql", which creates the table "plugin_notes__tags"                                  | notes          | migrations/mysql is not one of the folders shared, postgres and sqlite                 |
      | "notes" lists no engines                                                                                                                      | notes          | lists no engines, but a plugin with migration files must list each engine it runs on   |
      | "notes" lists only the site's engine                                                                                                          | notes          | holds files for an engine the plugin does not list                                     |
      | "notes" ships the migration file "shared/00002_create_tags.sql", which creates the table "plugin_notes__tags" outside a transaction           | notes          | migrations/shared/00002_create_tags.sql is marked NO TRANSACTION                       |
      | "notes" is compiled under the id "notes--archive"                                                                                             | notes--archive | must not hold two hyphens in a row or end with one when the plugin has migration files |
      | "notes" has a Migrate method                                                                                                                  | notes          | has a Migrate method, ship migration files instead                                     |

  Scenario: A plugin that lists only the other engine is paused at the step migrate, its error naming both engines
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    And "links" lists only the other engine
    When the site serves
    Then the route of "notes" answers 200
    And the route of "links" answers 404
    And the plugin records hold "links" as paused at the step "migrate", its error naming the engine it lists and the engine of the site

  Scenario: gophenberg migrate runs a plugin's migration files and the next start runs none
    Given "notes" ships the migration file "shared/00001_create_items.sql", which creates the table "plugin_notes__items"
    When the operator runs "migrate"
    Then the command succeeds
    And the site logged that the migrations of "notes" ran up to the file 1
    And the database holds the table "plugin_notes__items"
    When the site serves
    Then the route of "notes" answers 200
    And the site logged no run of the migrations of "notes"
