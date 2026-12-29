Feature: A server install takes plugins from a plugin repository
  A plugin repository is a web address with a signed list of plugins that
  people can install. The commands plugin:install, plugin:update and
  plugin:remove link the plugins of a site into a new build of the version
  that runs, then switch to it the way an update does: a check of the new
  program, a backup of the database, the switch and a restart.
  A plugin changes only when a person asks for it, so installing one plugin
  never updates another. Removing a plugin keeps its tables, its settings
  and its content, and needs no repository. The site keeps the files its
  builds were linked from, so the next link downloads only what is new.
  plugin:list shows which plugins the site has and whether each one runs.

  Background:
    Given the settings point at an empty database
    And the operator ran "migrate"
    And a plugin repository offering "events 1.0.0" and "forms 2.0.0"

  Scenario: Installing a plugin switches to a build that holds it
    Given an install root running this version as an official build
    When the operator runs "plugin:install events"
    Then the command exits with code 75
    And the answer says "installed the plugin events 1.0.0"
    And the command asks for a restart to start the build with "events 1.0.0"
    And the current build is the build with "events 1.0.0"
    And the previous build is this version
    And the install root keeps a database backup named after this version and the word plugins

  Scenario: Installing a second plugin keeps the version of the first one
    Given an install root running the build with "events 1.0.0"
    And the plugin repository offers "events 1.1.0" now
    When the operator runs "plugin:install forms"
    Then the command exits with code 75
    And the current build is the build with "events 1.0.0" and "forms 2.0.0"
    And the site downloaded only "forms 2.0.0"

  Scenario: A plugin the repository closed does not stop the next one
    Given an install root running the build with "events 1.0.0"
    And the plugin repository closed "events" and said "it deletes files"
    When the operator runs "plugin:install forms"
    Then the command exits with code 75
    And the current build is the build with "events 1.0.0" and "forms 2.0.0"

  Scenario: Installing a plugin the site has changes nothing
    Given an install root running the build with "events 1.0.0"
    And the plugin repository offers "events 1.1.0" now
    When the operator runs "plugin:install events"
    Then the command succeeds
    And the answer says "events 1.0.0 is installed already"
    And the answer says "plugin:update events"
    And the current build is still the build with "events 1.0.0"

  Scenario Outline: The site rejects an install of a plugin that <fault>
    Given an install root running this version as an official build
    And the plugin repository offers "shop 1.0.0", which <fault>
    When the operator runs "plugin:install shop"
    Then the command exits with code 1
    And the error says "<error>"
    And the current build is still this version

    Examples:
      | fault                       | error                                      |
      | was closed                  | the plugin was closed: shop: it is closed  |
      | fits no store               | no version of the plugin fits this program |
      | needs another plugin        | shop needs the plugin events               |
      | runs on SQLite alone        | shop does not run on PostgreSQL            |
      | was changed after its list  | its checksum is                            |
      | holds a link in its archive | is not a file or a folder                  |
      | makes the check fail        | shop needs SHOP_SECRET                     |

  Scenario Outline: The site rejects an install of <plugin>
    Given an install root running this version as an official build
    When the operator runs "plugin:install <plugin>"
    Then the command exits with code 1
    And the error says "<error>"
    And the current build is still this version

    Examples:
      | plugin | error                             |
      | poll   | the list has no such plugin: poll |
      | feed   | feed is built into Gophenberg     |
      | plugin | no plugin can have the id plugin  |

  Scenario: Removing a plugin needs no repository
    Given an install root running the build with "events 1.0.0" and "forms 2.0.0"
    And the plugin repository is down
    When the operator runs "plugin:remove events"
    Then the command exits with code 75
    And the answer says "removed the plugin events 1.0.0"
    And the answer says "its tables, settings and content stay"
    And the current build is the build with "forms 2.0.0"

  Scenario: Removing the last plugin goes back to the official build
    Given an install root running the build with "events 1.0.0"
    And the plugin repository is down
    When the operator runs "plugin:remove events"
    Then the command exits with code 75
    And the current build is this version
    And the previous build is the build with "events 1.0.0"

  Scenario Outline: The site rejects a removal of <plugin>
    Given an install root running the build with "events 1.0.0"
    When the operator runs "plugin:remove <plugin>"
    Then the command exits with code 1
    And the error says "<error>"
    And the current build is still the build with "events 1.0.0"

    Examples:
      | plugin | error                                         |
      | event  | event is not installed, this site has events  |
      | feed   | feed is built into Gophenberg                 |

  Scenario: Updating every plugin takes one switch
    Given an install root running the build with "events 1.0.0" and "forms 2.0.0"
    And the plugin repository offers "events 1.1.0" now
    And the plugin repository offers "forms 2.1.0" now
    When the operator runs "plugin:update"
    Then the command exits with code 75
    And the answer says "updated the plugin events from 1.0.0 to 1.1.0"
    And the answer says "updated the plugin forms from 2.0.0 to 2.1.0"
    And the current build is the build with "events 1.1.0" and "forms 2.1.0"

  Scenario: Updating one plugin leaves the others alone
    Given an install root running the build with "events 1.0.0" and "forms 2.0.0"
    And the plugin repository offers "events 1.1.0" now
    And the plugin repository offers "forms 2.1.0" now
    When the operator runs "plugin:update forms"
    Then the command exits with code 75
    And the current build is the build with "events 1.0.0" and "forms 2.1.0"

  Scenario: An update with nothing newer changes nothing
    Given an install root running the build with "events 1.0.0"
    When the operator runs "plugin:update"
    Then the command succeeds
    And the answer says "every plugin is up to date"
    And the current build is still the build with "events 1.0.0"

  Scenario: An update of every plugin names a closed one and takes the others
    Given an install root running the build with "events 1.0.0" and "forms 2.0.0"
    And the plugin repository closed "events" and said "it deletes files"
    And the plugin repository offers "forms 2.1.0" now
    When the operator runs "plugin:update"
    Then the command exits with code 75
    And the error says "the plugin was closed: events: it deletes files"
    And the current build is the build with "events 1.0.0" and "forms 2.1.0"

  Scenario: An update of a closed plugin alone is an error
    Given an install root running the build with "events 1.0.0"
    And the plugin repository closed "events" and said "it deletes files"
    When the operator runs "plugin:update events"
    Then the command exits with code 1
    And the error says "the plugin was closed: events: it deletes files"
    And the current build is still the build with "events 1.0.0"

  Scenario: A build that failed its start check needs a retry
    Given an install root running this version as an official build
    And the build with "events 1.0.0" failed its start check and the site went back
    When the operator runs "plugin:install events"
    Then the command exits with code 1
    And the error says "plugin:install events -retry"
    When the operator runs "plugin:install events -retry"
    Then the command exits with code 75
    And the current build is the build with "events 1.0.0"

  Scenario: A plugin that cannot register can still be removed
    Given an install root running the build with "events 1.0.0"
    And the plugin "events" cannot register
    When the operator runs "plugin:remove events"
    Then the command exits with code 75
    And the current build is this version

  Scenario: The site rejects a list older than the last one it read
    Given an install root running the build with "events 1.0.0"
    And the plugin repository went back to an older list
    When the operator runs "plugin:install forms"
    Then the command exits with code 1
    And the error says "try again in ten minutes"
    And the current build is still the build with "events 1.0.0"

  Scenario: A command that is stopped can run again
    Given an install root running this version as an official build
    When a person stops "plugin:install events" while it links
    Then the command exits with code 1
    And the error says "the same command can run again"
    And the current build is still this version
    When the operator runs "plugin:install events"
    Then the command exits with code 75

  Scenario: A healthy start deletes the files no build needs
    Given an install root running the build with "events 1.0.0"
    And the plugin repository offers "events 1.1.0" now
    And the settings keep 1 build of each kind
    And the operator ran "plugin:update" and the site restarted
    And the operator ran "plugin:install forms" and the site restarted
    Then the site keeps the files of "events 1.1.0" and "forms 2.0.0" alone

  Scenario: The list of plugins names what runs and what does not
    Given an install root running the build with "events 1.0.0" and "forms 2.0.0"
    And the plugin "events" was paused at the step "migrate" with the error "no table"
    When the operator runs "plugin:list"
    Then the command succeeds
    And the answer says "events 1.0.0 is paused, it failed at the step migrate: no table"
    And the answer says "forms 2.0.0 is active"
    And the answer says "feed 0.0.1 is active, built into Gophenberg"

  Scenario: A site with no plugin repository says which setting names one
    Given an install root running this version as an official build
    And the settings name no plugin repository
    When the operator runs "plugin:install events"
    Then the command exits with code 1
    And the error says "GOPHENBERG_PLUGIN_REPOSITORY_URL"

  Scenario: A custom build takes no plugin from a repository, and asks none
    Given an install root running this version as a custom build
    And the plugin repository is down
    When the operator runs "plugin:install events"
    Then the command exits with code 1
    And the error says "this is a custom build of Gophenberg"

  Scenario: An update of the core waits until the plugins are removed
    Given an install root running the build with "events 1.0.0"
    And an update site offering version "99.0.0" that keeps the minimum version of this binary
    When the operator runs "update:apply"
    Then the command exits with code 1
    And the error says "remove them first with plugin:remove"
    And the current build is still the build with "events 1.0.0"
