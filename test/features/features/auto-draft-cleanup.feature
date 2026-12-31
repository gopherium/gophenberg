Feature: The site deletes old auto-drafts
  A post somebody opened with Add Post and never saved is stored as an
  auto-draft. Once a day a cron job deletes the auto-drafts older than
  seven days, as WordPress does. It never deletes a post that was saved,
  however old that post is.

  Background:
    Given the settings point at an empty database
    And the settings turn the checks for a newer version off
    And the site runs its cron jobs only through the cron address
    And an administrator account exists

  Scenario: An auto-draft older than seven days is deleted
    When the site serves
    And the administrator signs in
    And the administrator leaves the auto-draft "Opened and left"
    And "Opened and left" was created 8 days ago
    And the host's cron calls the cron address with the cron secret
    Then the cron address answers that no job failed
    And the site holds no post "Opened and left"
    And the site logged "deleted old auto-drafts"

  Scenario: An auto-draft younger than seven days stays
    When the site serves
    And the administrator signs in
    And the administrator leaves the auto-draft "Opened and left"
    And "Opened and left" was created 6 days ago
    And the host's cron calls the cron address with the cron secret
    Then the cron address answers that no job failed
    And the site still holds the post "Opened and left"

  Scenario: A draft somebody saved stays, however old it is
    When the site serves
    And the administrator signs in
    And the administrator writes the draft "Saved words"
    And "Saved words" was created 8 days ago
    And the host's cron calls the cron address with the cron secret
    Then the cron address answers that no job failed
    And the site still holds the post "Saved words"

  Scenario: The environment sets another age
    Given GOPHENBERG_AUTO_DRAFT_MAX_AGE is "48h"
    When the site serves
    And the administrator signs in
    And the administrator leaves the auto-draft "Opened and left"
    And "Opened and left" was created 3 days ago
    And the host's cron calls the cron address with the cron secret
    Then the cron address answers that no job failed
    And the site holds no post "Opened and left"

  Scenario: The site stops on an age of zero
    Given GOPHENBERG_AUTO_DRAFT_MAX_AGE is "0"
    When the site is started
    Then the site stops with code 1
    And the error says "GOPHENBERG_AUTO_DRAFT_MAX_AGE: must stand above zero"
