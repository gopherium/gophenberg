Feature: Managing content types
  A site defines its own kinds of content. The registry drives what the admin
  serves, so changing it must stay safe while content exists.

  Background:
    Given a running Gophenberg with the default content types
    And a signed in administrator

  Scenario: The install knows the post type
    When the administrator lists the content types
    Then the types are "post"
    And "post" is the default type

  Scenario: Creating a content type
    When the administrator creates the type "car" labeled "Car" and "Cars" under "cars"
    Then the type "car" is listed as active
    And a car named "Ford Focus" can be created

  Scenario: A taken type key is refused
    When the administrator creates the type "post" labeled "Story" and "Stories" under "stories"
    Then the request is refused

  Scenario: A reserved route word is refused
    When the administrator creates the type "car" labeled "Car" and "Cars" under "admin"
    Then the request is refused

  Scenario: The page word is refused as a route word
    When the administrator creates the type "car" labeled "Car" and "Cars" under "page"
    Then the request is refused with the code "route_word_reserved"

  Scenario: A route word in use is refused
    Given the type "car" labeled "Car" and "Cars" under "cars"
    When the administrator creates the type "van" labeled "Van" and "Vans" under "cars"
    Then the request is refused

  Scenario: A second type cannot take the root
    Given the type "page" labeled "Page" and "Pages" under "pages"
    When the administrator sends "page" to the root
    Then the request is refused

  Scenario: The root is handed to another type in one act
    Given the type "page" labeled "Page" and "Pages" under "pages"
    When the administrator makes "page" the default type
    Then "page" is the default type
    And the type "page" answers under ""
    And the type "post" answers under "posts"

  Scenario: The root stays while the old root's label makes the page word
    Given the type "page" labeled "Page" and "Pages" under "pages"
    When the administrator relabels "post" as "Page" and "Page"
    And the administrator asks to make "page" the default type
    Then the request is refused with the code "derived_route_word_reserved"
    And "post" is the default type

  Scenario: The root stays while another type answers under the word the old root would take
    Given the type "page" labeled "Page" and "Pages" under "pages"
    And the type "story" labeled "Story" and "Stories" under "posts"
    When the administrator asks to make "page" the default type
    Then the request is refused with the code "derived_route_word_taken"
    And "post" is the default type

  Scenario: The root stays while the label of a type keyed page makes a malformed word
    Given the type "page" labeled "3D Page" and "3D Pages" under "pages"
    When the administrator makes "page" the default type
    And the administrator asks to make "post" the default type
    Then the request is refused with the code "derived_route_word_malformed"
    And "page" is the default type

  Scenario: Relabeling a type leaves its key and address alone
    When the administrator relabels "post" as "Story" and "Stories"
    Then the type "post" carries the labels "Story" and "Stories"
    And the type "post" answers under ""

  Scenario: The install describes the post type
    When the administrator lists the content types
    Then the type "post" carries the description "Manage the posts on this site."

  Scenario: A type registered with a description serves it
    When the administrator creates the type "car" labeled "Car" and "Cars" under "cars" described as "Cars for sale."
    Then the type "car" carries the description "Cars for sale."

  Scenario: Describing a type leaves its labels and address alone
    When the administrator describes "post" as "Stories from the team."
    Then the type "post" carries the description "Stories from the team."
    And the type "post" carries the labels "Post" and "Posts"
    And the type "post" answers under ""

  Scenario: Clearing a description
    When the administrator describes "post" as "Stories from the team."
    And the administrator describes "post" as ""
    Then the type "post" carries the description ""

  Scenario: The default type cannot be deactivated
    When the administrator deactivates the type "post"
    Then the request is refused

  Scenario: Deactivating a type refuses edits to its content
    Given the type "car" labeled "Car" and "Cars" under "cars"
    And a car named "Ford Focus"
    When the administrator deactivates the type "car"
    Then editing the car "Ford Focus" is refused
    And reactivating the type "car" allows the edit again

  Scenario: Deleting a type that holds content is refused
    Given the type "car" labeled "Car" and "Cars" under "cars"
    And a car named "Ford Focus"
    When the administrator deletes the type "car"
    Then the request is refused

  Scenario: Deleting an empty type removes it
    Given the type "car" labeled "Car" and "Cars" under "cars"
    When the administrator deletes the type "car"
    Then the type "car" is not listed
