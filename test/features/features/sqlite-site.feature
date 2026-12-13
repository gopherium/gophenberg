Feature: A site serves from a SQLite file
  A small site can keep its whole database in one SQLite file instead
  of a PostgreSQL server. serve starts the site on that file. It
  migrates the file, backs it up first when a new version migrates it,
  and serves the admin and the public site. A command such as
  account:create-admin can run beside the site on the same file. The
  scheduled backup runs as a cron job of the site. It takes no new
  copy while the site's data stays the same, such as after a restart,
  a sign-in or a run of the cron jobs. A SQLite site updates by hand,
  so the admin says so and starts no update. A plugin transaction holds
  the file's only write lock while every other write waits, so the site
  does not start when a plugin transaction may last as long as that
  wait.

  Background:
    Given the settings point at an empty SQLite file
    And the settings turn the checks for a newer version off
    And the site runs its cron jobs only through the cron address

  Scenario: The site serves from a new SQLite file
    When the site serves
    Then the file records this binary as the version that last migrated it
    And the backups folder holds no backup

  Scenario: An administrator created beside the running site signs in
    Given the site serves
    When the operator creates the administrator "admin@example.com" with a password on standard input
    Then the command succeeds
    And "admin@example.com" signs in to the site with that password

  Scenario: The site backs up a file an older version migrated before it migrates it
    Given the operator ran "migrate"
    And the file records Gophenberg "0.0.1" as the version that last migrated it
    When the site serves
    Then the backups folder holds 1 update backup
    And the file records this binary as the version that last migrated it

  Scenario: The site stops on a file a newer Gophenberg migrated
    Given a Gophenberg migrated the database and left the minimum version "99.0.0"
    When the site is started
    Then the site stops with code 1
    And the error says "this database needs Gophenberg 99.0.0 or newer"
    And the backups folder holds no backup

  Scenario: The site stops on a plugin transaction timeout that reaches the busy timeout
    Given GOPHENBERG_PLUGIN_TX_TIMEOUT is "5s"
    When the site is started
    Then the site stops with code 1
    And the error holds the line "gophenberg: GOPHENBERG_PLUGIN_TX_TIMEOUT: must stand below the 5s of GOPHENBERG_SQLITE_BUSY_TIMEOUT on a SQLite database, got "5s""

  Scenario: The host's cron takes the scheduled backup through the cron address
    Given the site serves
    When the host's cron calls the cron address with the cron secret
    Then the cron address answers that no job failed
    And the backups folder holds 1 scheduled backup

  Scenario: The host's cron takes no new scheduled backup when the site's data did not change
    Given the site serves
    And the administrator "admin@example.com"
    And the host's cron called the cron address with the cron secret
    And the site started again
    And "admin@example.com" signed in to the site with that password
    And the scheduled backup is due again
    When the host's cron calls the cron address with the cron secret
    Then the cron address answers that no job failed
    And the backups folder holds 1 scheduled backup
    And the site logged "backup skipped, nothing changed"

  Scenario: The host's cron takes a new scheduled backup once an account was added
    Given the site serves
    And the host's cron called the cron address with the cron secret
    And the editor "editor@example.com"
    And the scheduled backup is due again
    When the host's cron calls the cron address with the cron secret
    Then the cron address answers that no job failed
    And the backups folder holds 2 scheduled backups

  Scenario: A SQLite site says it updates by hand and starts no update
    When an administrator starts the update to "9.9.9" from the admin
    Then the start is rejected with the reason "sqlite_site"
    And a second start is rejected with the reason "sqlite_site"
    And the Updates overview names the reason "sqlite_site"
