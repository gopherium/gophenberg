Feature: Auto-drafts
  A post somebody opened with Add Post and never saved is stored as an
  auto-draft. The list leaves it out until its first save or its first
  autosave turns it into a draft. Only a new item starts as an
  auto-draft, and no other item is filed under one.

  Background:
    Given a running Gophenberg with the default content types
    And a signed in administrator

  Scenario: A list naming the status auto-draft holds only the auto-drafts
    Given the post "Evening Draft"
    And the auto-draft "Opened and left"
    When the administrator lists the posts with the status "auto-draft"
    Then the list holds "Opened and left"

  Scenario: A new post that names no status is a draft
    When the administrator creates the post "Hello world"
    Then "Hello world" holds the status "draft"

  Scenario: A new post that names the status published is rejected
    When the administrator creates the post "Hello world" with the status "published"
    Then the request is rejected with the code "status_transition_not_allowed"

  Scenario: The first save puts an auto-draft in the list and keeps no revision
    Given the auto-draft "Hello world"
    When the editor saves "Hello world" as "Hello again"
    And the administrator lists the posts
    Then the list holds "Hello again"
    And "Hello world" holds the status "draft"
    And "Hello world" holds no revision

  Scenario: A first save that names the status auto-draft stores a draft too
    Given the auto-draft "Hello world"
    When the editor saves "Hello world" with the status "auto-draft"
    Then "Hello world" holds the status "draft"

  Scenario: The first save may publish an auto-draft
    Given the auto-draft "Hello world"
    When the administrator publishes "Hello world"
    Then "Hello world" holds the status "published"

  Scenario: The first autosave puts an auto-draft in the list
    Given the auto-draft "Hello world"
    When the editor autosaves "Hello world" as "Hello again"
    And the administrator lists the posts
    Then the list holds "Hello again"
    And "Hello world" holds the status "draft"

  Scenario: An autosave with no new words leaves an auto-draft as it is
    Given the auto-draft "Hello world"
    When the editor autosaves "Hello world" as "Hello world"
    Then "Hello world" holds the status "auto-draft"

  Scenario: An auto-draft leaves the address of its title to a saved post
    Given the auto-draft "Hello world"
    When the administrator creates the post "Hello world"
    Then the post answers at "hello-world"

  Scenario: A saved post never becomes an auto-draft
    Given the post "Hello world"
    When the editor saves "Hello world" with the status "auto-draft"
    Then the request is rejected with the code "status_transition_not_allowed"

  Scenario: A new page is not filed under an auto-draft
    Given the type "page" labeled "Page" and "Pages" under "pages" that nests
    And the auto-draft page "About"
    When the administrator files the page "Team" under "About"
    Then the request is rejected with the code "parent_wrong_type"

  Scenario: A stored page is not moved under an auto-draft
    Given the type "page" labeled "Page" and "Pages" under "pages" that nests
    And the auto-draft page "About"
    And the page "Team"
    When the administrator files "Team" under "About"
    Then the request is rejected with the code "parent_wrong_type"

  Scenario: A relation field takes no auto-draft
    Given the type "category" labeled "Category" and "Categories" under "categories"
    And the "relation" field "categories" on "post" targeting "category" holding many
    And the auto-draft category "News"
    And the post "Hello world"
    When the administrator files "Hello world" in "categories" under "News"
    Then the request is rejected with the code "target_not_found"

  Scenario: Deleting a type deletes its auto-drafts
    Given the type "car" labeled "Car" and "Cars" under "cars"
    And the auto-draft car "Ford Focus"
    When the administrator deletes the type "car"
    Then the type "car" is not listed
    And "Ford Focus" is gone
