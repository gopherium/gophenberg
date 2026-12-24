Feature: The updates overview names a failed scheduled backup
  On a SQLite site the scheduled backup runs as a cron job. When its
  last run failed, the updates overview names when that run ended and
  the error it gave, even while the backups folder holds no backup. A
  later run that takes a backup or finds nothing changed clears it.
  While the schedule is off, the overview names no failure, whatever an
  older run left. A PostgreSQL site has no scheduled backup and names
  none.

  Background:
    Given the settings turn the checks for a newer version off
    And the site runs its cron jobs only through the cron address

  Scenario: A scheduled backup that stopped on too little free space is named while the folder holds no backup
    Given the settings point at an empty SQLite file
    And GOPHENBERG_UPDATE_DISK_MARGIN_MB is "1073741824"
    And the site serves
    And the host's cron called the cron address with the cron secret
    And the site stopped
    When an administrator asks the site for its updates
    Then the site names a scheduled backup that failed in the last minute, saying "MB for the copy and GOPHENBERG_UPDATE_DISK_MARGIN_MB, so free some disk space first"
    And the backups folder holds no backup

  Scenario: A scheduled backup that runs well after a failure clears it
    Given the settings point at an empty SQLite file
    And the operator ran "migrate"
    And the scheduled backup failed an hour ago, saying "the disk is full"
    And the scheduled backup is due again
    And the site serves
    And the host's cron called the cron address with the cron secret
    And the site stopped
    When an administrator asks the site for its updates
    Then the site names no failed scheduled backup
    And the backups folder holds 1 scheduled backup

  Scenario: A site whose schedule is off names no failed scheduled backup
    Given the settings point at an empty SQLite file
    And GOPHENBERG_SQLITE_BACKUP_INTERVAL is "0"
    And the operator ran "migrate"
    And the scheduled backup failed an hour ago, saying "the disk is full"
    When an administrator asks the site for its updates
    Then the site names no failed scheduled backup

  Scenario: A PostgreSQL site names no failed scheduled backup
    Given the settings point at an empty PostgreSQL database
    When an administrator asks the site for its updates
    Then the site names no failed scheduled backup
