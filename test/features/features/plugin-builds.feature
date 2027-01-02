Feature: A server install switches between builds of one version
  A server install keeps each build of Gophenberg in its own folder under
  an install root, with a current link naming the build that runs and a
  previous link naming the build before it. The official build of a
  version is named after that version. A build linked with plugins adds
  the word plugins and twelve letters and digits that stand for what was
  linked into it, so two builds with different plugins never share a
  folder.
  Switching to another build of the version that runs works like an
  update. The site links the new program, checks what it says it is,
  keeps a backup of the database and points current at the new build,
  then asks for a restart. A healthy first start keeps the switch. When
  the new build fails its start check, the site goes back to the build
  before it. A linked build that failed is taken again only when a person
  retries it. The official build of the version that runs needs no retry.
  A build the site still holds is not linked again. The official build of
  the version that runs is always kept and always a way back.
  The backups taken before these switches have a count of their own, so
  they never push out the backups of updates.
  An official archive never replaces a linked build, and a linked build
  never replaces a custom one. The Updates screen names the version that
  runs and leaves out a switch between two builds of it.

  Background:
    Given the settings point at an empty database
    And the operator ran "migrate"

  Scenario: Switching to a linked build keeps the official one
    Given an install root running this version as an official build
    When the site switches to the build linked with "events"
    Then the command exits with code 75
    And the command asks for a restart to start the build linked with "events"
    And the current build is the build linked with "events"
    And the previous build is this version
    And the install root keeps a database backup named after this version and the word plugins
    And the update status says the switch to the build linked with "events" waits for its first start

  Scenario: A switch to a linked build never pushes out the backups of updates
    Given an install root running this version as an official build
    And the settings keep 3 backups
    And the install root keeps 3 database backups, the newest taken at "2026-10-21T14:02:00Z"
    And the install root keeps 3 database backups of plugin changes, the newest taken at "2026-11-05T09:30:00Z"
    When the site switches to the build linked with "events"
    Then the command exits with code 75
    And the install root keeps 3 database backups of updates
    And the install root keeps 3 database backups of plugin changes

  Scenario: A healthy first start keeps a linked build
    Given an install root where the site switched from this version to the build linked with "events"
    When the site starts
    Then the update status says the switch to the build linked with "events" is kept
    And the current build is still the build linked with "events"
    And the previous build is still this version

  Scenario: A linked build that keeps failing to start goes back to the official one
    Given an install root where the site switched from this version to the build linked with "events"
    And the new build already tried to start 3 times
    When the site starts
    Then the command exits with code 76
    And the current build is this version
    And the update status lists the build linked with "events" as the only one refused

  Scenario: The service manager takes a linked build back
    Given an install root where the site switched from this version to the build linked with "events"
    When the service manager runs "update:rollback -after-failure" with MONITOR_SERVICE_RESULT set to "exit-code"
    Then the command succeeds
    And the current build is this version
    And the update status lists the build linked with "events" as the only one refused

  Scenario: A rollback goes from one linked build to the one before it
    Given an install root where the site switched from the build linked with "events" to the build linked with "events and forms"
    And the new build passed its check
    When the operator runs "update:rollback"
    Then the command exits with code 75
    And the command asks for a restart to start the build linked with "events"
    And the current build is the build linked with "events"
    And the update status lists the build linked with "events and forms" as the only one refused

  Scenario: A linked build that failed is not taken again on its own
    Given an install root running this version as an official build
    And the build linked with "events" failed its start check after a switch and went back
    When the site switches to the build linked with "events"
    Then the command exits with code 1
    And the error says "failed its start check or was taken back before"
    And the current build is still this version

  Scenario: A person retries a linked build that failed
    Given an install root running this version as an official build
    And the build linked with "events" failed its start check after a switch and went back
    When a person retries the switch to the build linked with "events"
    Then the command exits with code 75
    And the current build is the build linked with "events"
    And the site linked no program
    And the update status lists no refused version

  Scenario: Switching to the build that runs changes nothing
    Given an install root running the build linked with "events"
    When the site switches to the build linked with "events"
    Then the command exits with code 1
    And the error says "this site runs that build already"
    And the site linked no program
    And the install root keeps no backup and no state

  Scenario: A linked build the site still holds is not linked again
    Given an install root running this version as an official build
    And the install root holds the build linked with "events"
    When the site switches to the build linked with "events"
    Then the command exits with code 75
    And the current build is the build linked with "events"
    And the site linked no program

  Scenario: A link that fails leaves the site as it was
    Given an install root running this version as an official build
    And the link of the new program fails, saying "undefined: events.New"
    When the site switches to the build linked with "events"
    Then the command exits with code 1
    And the error says "undefined: events.New"
    And the current build is still this version
    And the install root holds no folder of the build linked with "events"

  Scenario: Going back to the official build keeps it when the switch stops halfway
    Given an install root running the build linked with "events"
    And the database backup fails
    When the site switches back to the official build of this version
    Then the command exits with code 1
    And the current build is still the build linked with "events"
    And the install root still holds the official build of this version

  Scenario Outline: The site rejects a linked program that <fault>
    Given an install root running this version as an official build
    And the linked program <fault>
    When the site switches to the build linked with "events"
    Then the command exits with code 1
    And the error says "<error>"
    And the current build is still this version
    And the install root holds no folder of the build linked with "events"

    Examples:
      | fault                                | error                                            |
      | names another version                | its about -json names version                     |
      | names the build of other plugins     | its about -json names version                     |
      | carries the stamp of official builds | its about -json names version                     |
      | does not answer in time              | the time GOPHENBERG_UPDATE_VERIFY_TIMEOUT allows |

  Scenario: A linked build does not replace a custom one
    Given an install root running this version as a custom build
    When the site switches to the build linked with "events"
    Then the command exits with code 1
    And the error says "this is a custom build of Gophenberg"
    And the site linked no program
    And the current build is still this version

  Scenario: An official archive does not replace a linked build
    Given an install root running the build linked with "events"
    And an update site offering version "99.0.0" that keeps the minimum version of this binary
    When the operator runs "update:apply"
    Then the command exits with code 1
    And the error says "this is a linked build of Gophenberg"
    And the current build is still the build linked with "events"

  Scenario: The site names the version that runs and leaves out a switch between its builds
    Given an install root where the site switched from this version to the build linked with "events"
    And the new build passed its check
    When an administrator asks the site for its updates
    Then the site names this version as the one that runs
    And the site names no refused version and no update

  Scenario: A healthy first start deletes only the old linked builds
    Given an install root where the site switched from the build linked with "events" to the build linked with "events and forms"
    And the install root holds the older build linked with "shop"
    And the settings keep 1 build of each kind
    When the site starts
    Then the install root holds no folder of the build linked with "shop"
    And the install root still holds the build linked with "events"
    And the install root still holds the build linked with "events and forms"
    And the install root still holds the official build of this version

  Scenario: About names the version and the build
    Given an install root running the build linked with "events"
    When the operator runs "about -json"
    Then the command succeeds
    And the answer names this version and the build linked with "events"

  Scenario: The official build that failed its start check needs no retry
    Given an install root running the build linked with "events"
    And the official build of this version failed its start check after a switch and went back
    When the site switches back to the official build of this version
    Then the command exits with code 75
    And the current build is this version
    And the update status lists no refused version

  Scenario: A switch is rejected while the last update stays failed
    Given an install root running this version as an official build
    And the update from "0.18.0" to this version raised the minimum version and stays failed
    When the site switches to the build linked with "events"
    Then the command exits with code 1
    And the error says "restore the backup taken before the update"
    And the site linked no program
    And the current build is still this version
