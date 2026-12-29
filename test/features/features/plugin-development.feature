Feature: Run a plugin on the author's own computer
  gophenberg dev, started in the folder of a plugin, builds a site with
  that plugin and runs it on the author's computer, on a SQLite file of
  its own, with the demo posts and the demo accounts. The site stays in a
  folder of its own, so the plugin's folder holds nothing new and the
  content is still there the next time. While the command runs it looks
  at the plugin's files. A change builds the site again and starts it
  again. A change that does not build leaves the site as it was. A plugin
  the site pauses does not end the site, so the command says at which
  step it was paused and why. A migration file that changes after it ran
  pauses a plugin until the change is undone. While it runs, the command
  keeps a copy of the database from before the migration files the author
  added last, so a change to one of those brings the site back to that
  copy. The flag -reset starts again with a new site.

  Background:
    Given a plugin "notes" in a folder of its own, whose route "/greeting" answers "hello"

  Scenario: A plugin runs on a new site with the demo accounts
    When the author runs gophenberg dev
    Then the command says that the plugin "notes" is active
    And the route "/greeting" of the plugin answers "hello"
    And the demo administrator can sign in
    And the folder of the plugin holds no new file

  Scenario: A changed file is on the site without a new start of the command
    Given the author runs gophenberg dev
    When the route "/greeting" is changed to answer "good morning"
    Then the route "/greeting" of the plugin answers "good morning"

  Scenario: A change that does not build leaves the site as it was
    Given the author runs gophenberg dev
    When the plugin is changed so that it does not build
    Then the command names the file and the line of the error
    And the route "/greeting" of the plugin answers "hello"
    When the route "/greeting" is changed to answer "good morning"
    Then the route "/greeting" of the plugin answers "good morning"

  Scenario: A paused plugin is named with its step and its reason
    When the plugin is changed so that it fails to register with "the key is missing"
    And the author runs gophenberg dev
    Then the command says that the plugin "notes" is paused at the step "register", with "the key is missing"
    And the site answers its public pages

  Scenario: A changed setting in the plugin's .env reaches the plugin
    Given the route "/title" of the plugin answers its setting "title"
    And the author runs gophenberg dev
    When the author writes "GOPHENBERG_PLUGIN_NOTES__TITLE=My notes" into the .env of the plugin
    Then the route "/title" of the plugin answers "My notes"

  Scenario: The content is still there the next time
    Given the plugin keeps its notes in a table of its own
    And the author runs gophenberg dev
    And a note "buy milk" is saved
    When the author stops the command and runs it again
    Then the plugin holds the note "buy milk"

  Scenario: A new migration file can be finished after it was saved half written
    Given the plugin keeps its notes in a table of its own
    And the author runs gophenberg dev
    And a note "buy milk" is saved
    When a second migration file is saved with only its first line
    And the second migration file is finished, adding the column "color"
    Then the command says that the site goes back to the database from before the second file ran
    And the command says that the plugin "notes" is active
    And the plugin holds the note "buy milk"

  Scenario: A new site replaces the old one with -reset
    Given the plugin keeps its notes in a table of its own
    And the author runs gophenberg dev
    And a note "buy milk" is saved
    When the author stops the command and runs it again with -reset
    Then the plugin holds no note

  Scenario: One plugin runs on one site at a time
    Given the author runs gophenberg dev
    When the author runs gophenberg dev in a second terminal
    Then the second command fails, naming the address of the site that runs

  Scenario: The site ends when the command is killed
    Given the author runs gophenberg dev
    When the command is killed
    Then nothing answers at the address of the site
