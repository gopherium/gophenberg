Feature: The updates overview counts the backups of a SQLite file
  A SQLite site keeps its backups in one folder: the backups folder of
  its data folder or install root, else a folder beside its file. The
  updates overview counts the update and scheduled backups there
  against GOPHENBERG_SQLITE_BACKUPS_KEEP and names when the newest was
  taken. It counts the backups database:backup took apart, since no
  prune deletes them. The count of the PostgreSQL dumps stays apart, so
  a PostgreSQL site counts only its dumps of updates and names no SQLite
  backup count.

  Background:
    Given the settings turn the checks for a newer version off

  Scenario: A SQLite site counts the backups beside its file, the ones database:backup took apart
    Given the settings point at an empty SQLite file
    And GOPHENBERG_SQLITE_BACKUPS_KEEP is "5"
    And a backup named "0.20.0-20261204T091500Z-update.sqlite" waits in the backups folder
    And a backup named "0.21.0-20261205T031500Z-scheduled-9c41f0e27d3b8a65.sqlite" waits in the backups folder
    And a backup named "0.21.0-20261206T031500Z-scheduled-0123456789abcdef.sqlite" waits in the backups folder
    And a backup named "0.21.0-20261205T101500Z-manual.sqlite" waits in the backups folder
    And a backup named "0.21.0-20261206T101500Z-manual.sqlite" waits in the backups folder
    When an administrator asks the site for its updates
    Then the site counts 0 backups kept out of 3
    And the site counts 3 update and scheduled SQLite backups kept out of 5, the newest taken at "2026-12-06T03:15:00Z"
    And the site counts 2 SQLite backups database:backup took, the newest taken at "2026-12-06T10:15:00Z"

  Scenario: A PostgreSQL site counts only its dumps and names no SQLite backup count
    Given the settings point at an empty PostgreSQL database
    And an install root running this version as an official build
    And the install root keeps 2 database backups, the newest taken at "2026-12-05T14:02:00Z"
    And a backup named "0.20.0-20261206T101500Z-manual.sqlite" waits in the backups folder
    When an administrator asks the site for its updates
    Then the site counts 2 backups kept out of 3, the newest taken at "2026-12-05T14:02:00Z"
    And the site names no SQLite backup count
