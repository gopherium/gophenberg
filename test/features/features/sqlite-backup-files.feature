Feature: An administrator downloads and deletes the backups of a SQLite site
  A SQLite site keeps its backups in its backups folder, on the same
  server as its file. A copy on the server is no backup, so an
  administrator takes each one off the server from the admin, then
  deletes it there. GET /api/sqlite-backups lists the backups in the
  folder, the newest first. GET /api/sqlite-backups/{name} sends one as
  a file the browser saves, and a download that broke resumes from
  where it stopped. Both ask for download_backups. DELETE
  /api/sqlite-backups/{name} deletes one for good and asks for
  delete_backups. Of the core's roles only the administrator carries
  either. A name that is no backup in the folder answers 404, and each
  download and each delete is written to the server log with the
  account that did it. The role and the account are read again for
  every request, each part of a download and each delete included. A
  PostgreSQL site keeps no such folder, so the addresses answer 404
  there.

  Background:
    Given the settings turn the checks for a newer version off

  Scenario: An administrator lists the backups of a SQLite site, the newest first
    Given the settings point at an empty SQLite file
    And a backup named "0.20.0-20261201T091500Z-update.sqlite" waits in the backups folder
    And a backup named "0.21.0-20261207T031500Z-scheduled-0123456789abcdef.sqlite" waits in the backups folder
    And a backup named "0.21.0-20261207T101500Z-manual.sqlite" waits in the backups folder
    And a file named "0.21.0-20261207T111500Z-manual.sqlite.dbkit-snapshot.partial" waits in the backups folder
    And a file named ".dbkit-snapshot.lock" waits in the backups folder
    When an administrator asks the site for its SQLite backups
    Then the site lists the SQLite backups "0.21.0-20261207T101500Z-manual.sqlite", "0.21.0-20261207T031500Z-scheduled-0123456789abcdef.sqlite" and "0.20.0-20261201T091500Z-update.sqlite", in that order

  Scenario: An administrator downloads a backup whole, as a file to save
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    When an administrator downloads the manual backup
    Then the download holds every byte of the manual backup
    And the download comes as an attachment named for the manual backup
    And the site logged the download of the manual backup by "admin@example.com"

  Scenario: A download that broke resumes from where it stopped
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    When an administrator downloads the manual backup from byte 100
    Then the site answers the part of the manual backup from byte 100

  Scenario: A resume after the administrator became an editor answers 403
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    And the administrator "maria@example.com"
    When an administrator downloads the manual backup from byte 100
    Then the site answers the part of the manual backup from byte 100
    When the operator runs "account:role admin@example.com editor -yes -as maria@example.com"
    Then the command exits with code 0
    When the same browser asks for the manual backup from byte 100 again
    Then the site rejects the request with the code "capability_missing" naming "download_backups"
    When the same browser deletes the manual backup
    Then the site rejects the request with the code "capability_missing" naming "delete_backups"
    And the manual backup is still in the backups folder

  Scenario: A resume after the account was disabled answers 401
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    And the administrator "maria@example.com"
    When an administrator downloads the manual backup from byte 100
    Then the site answers the part of the manual backup from byte 100
    When the operator runs "account:disable admin@example.com -yes -as maria@example.com"
    Then the command exits with code 0
    When the same browser asks for the manual backup from byte 100 again
    Then the site answers 401 with the code "session_absent"
    When the same browser deletes the manual backup
    Then the site answers 401 with the code "session_absent"
    And the manual backup is still in the backups folder

  Scenario Outline: A name that is no backup in the backups folder answers 404
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    And a file named ".dbkit-snapshot.lock" waits in the backups folder
    When an administrator downloads "<name>"
    Then the site answers 404 with the code "route_not_found"
    And the site logged no download
    When an administrator downloads the manual backup
    Then the download holds every byte of the manual backup

    Examples:
      | name                                  |
      | .dbkit-snapshot.lock                  |
      | 0.21.0-20261207T101500Z-manual.sqlite |
      | ..%2Fsite.db                          |

  Scenario: An editor cannot list the backups
    Given the settings point at an empty SQLite file
    And the editor "editor@example.com"
    When the editor "editor@example.com" asks the site for its SQLite backups
    Then the site rejects the request with the code "capability_missing" naming "download_backups"

  Scenario: An editor cannot download a backup
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    And the editor "editor@example.com"
    When the editor "editor@example.com" downloads the manual backup
    Then the site rejects the request with the code "capability_missing" naming "download_backups"
    And the site logged no download

  Scenario: An administrator deletes a backup from the server
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    When an administrator deletes the manual backup
    Then the site answers 204 with no body
    And the manual backup is no longer in the backups folder
    And the site logged the delete of the manual backup by "admin@example.com"
    And the site no longer lists the manual backup
    When an administrator downloads the manual backup from byte 100
    Then the site answers 404 with the code "route_not_found"

  Scenario Outline: A name that is no backup in the backups folder cannot be deleted
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    And a file named ".dbkit-snapshot.lock" waits in the backups folder
    When an administrator deletes "<name>"
    Then the site answers 404 with the code "sqlite_backup_not_found"
    And the site logged no delete
    And the backups folder still holds ".dbkit-snapshot.lock"
    And the SQLite file still exists
    When an administrator deletes the manual backup
    Then the manual backup is no longer in the backups folder

    Examples:
      | name                                  |
      | .dbkit-snapshot.lock                  |
      | 0.21.0-20261207T101500Z-manual.sqlite |
      | ..%2Fsite.db                          |

  Scenario: An editor cannot delete a backup
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the operator ran "database:backup"
    And the editor "editor@example.com"
    When the editor "editor@example.com" deletes the manual backup
    Then the site rejects the request with the code "capability_missing" naming "delete_backups"
    And the manual backup is still in the backups folder
    And the site logged no delete

  Scenario: A PostgreSQL site answers 404 for its SQLite backups
    Given the settings point at an empty PostgreSQL database
    When an administrator asks the site for its SQLite backups
    Then the site answers 404 with the code "route_not_found"
    When an administrator deletes "0.21.0-20261207T101500Z-manual.sqlite"
    Then the site answers 404 with the code "route_not_found"
