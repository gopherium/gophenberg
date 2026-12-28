Feature: Grouping fields and placing them by rule
  Fields live in groups, and a group's location rules decide which
  content types it appears on. Two groups may hold the same field key
  only while they never meet on one type, so a group that is edited
  into another's company is refused before it can shadow a value.
  A group edit carries the stamp the administrator read, so a save made
  in between is never lost without a word.

  Background:
    Given a running Gophenberg with the default content types
    And a signed in administrator

  Scenario: A site starts with no field groups
    When the administrator lists the field groups
    Then no field groups are listed

  Scenario: Creating a group that names one content type
    When the administrator creates the group "Article details" for "post"
    Then the group "Article details" is listed
    And the group "Article details" appears on "post"

  Scenario: A group needs a title
    When the administrator creates the group " " for "post"
    Then the request is refused with the code "group_title_required"

  Scenario: A rule naming a source nothing declares is refused
    When the administrator creates the group "Extras" reading the source "vanished"
    Then the request is refused with the code "rule_source_unknown"

  Scenario: The any rule places a group on every content type
    Given the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    When the administrator creates the group "Everywhere" for any content type
    Then the group "Everywhere" appears on "post"
    And the group "Everywhere" appears on "recipe"

  Scenario: Excluding every content type is refused
    When the administrator creates the group "Nowhere" excluding any content type
    Then the request is refused with the code "rule_any_negated"

  Scenario: Renaming a group
    Given the group "Article details" for "post"
    When the administrator renames the group "Article details" to "Article extras"
    Then the group "Article extras" is listed

  Scenario: A group edit carrying the stamp it read is stored
    Given the group "Article details" for "post"
    When the administrator renames the group "Article details" to "Article extras" holding the stamp it read
    Then the group "Article extras" is listed

  Scenario: A group edit carrying an older stamp is rejected as changed elsewhere
    Given the group "Article details" for "post"
    And someone renamed the group "Article details" to "Article facts" after the administrator read it
    When the administrator renames the group "Article facts" to "Article extras" holding the stamp it read
    Then the request is rejected with the code "content_stale_update"
    And the group "Article facts" is listed

  Scenario: A group edit without a stamp is rejected
    Given the group "Article details" for "post"
    When the administrator renames the group "Article details" to "Article extras" without a stamp
    Then the request is rejected with the code "body_field_required"
    And the group "Article details" is listed

  Scenario: One group edit carries the title, the rules and the active flag together
    Given the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    And the resting group "Article details" for "post"
    When the administrator renames the group "Article details" to "Recipe details", places it on "recipe" and wakes it in one edit
    Then the group "Recipe details" appears on "recipe"

  Scenario: A field edit leaves its group's stamp as it was
    Given the group "Article details" for "post"
    And the administrator read the group "Article details"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the administrator relabels the field "subtitle" in "Article details" as "Strapline"
    When the administrator renames the group "Article details" to "Article extras" holding the stamp it read
    Then the group "Article extras" is listed

  Scenario: A resting group serves its fields nowhere
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    When the administrator rests the group "Article details"
    Then the field "subtitle" is not served on "post"

  Scenario: Declaring a field inside a group
    Given the group "Article details" for "post"
    When the administrator adds the "text" field "subtitle" labeled "Subtitle" to "Article details"
    Then the field "subtitle" is served on "post"

  Scenario: A key another group already places on the type is refused
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the group "Extras" for "post"
    When the administrator adds the "text" field "subtitle" labeled "Subtitle" to "Extras"
    Then the request is refused with the code "field_taken"

  Scenario: The same key stands on groups that never meet
    Given the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    And the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the group "Recipe details" for "recipe"
    When the administrator adds the "text" field "subtitle" labeled "Subtitle" to "Recipe details"
    Then the field "subtitle" is served on "post"
    And the field "subtitle" is served on "recipe"

  Scenario: Waking a group into a collision is refused
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the resting group "Extras" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Extras"
    When the administrator wakes the group "Extras"
    Then the request is refused with the code "field_taken"

  Scenario: Moving a field to another group
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the group "Extras" for "post"
    When the administrator moves the field "subtitle" from "Article details" to "Extras"
    Then the field "subtitle" is served on "post"

  Scenario: Moving a field to another group on the same content keeps its values
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the group "Extras" for "post"
    And a published post "Hello world" holding "A short tagline" in "subtitle"
    When the administrator moves the field "subtitle" from "Article details" to "Extras"
    Then the post "Hello world" holds "A short tagline" in "subtitle"

  Scenario: Moving a field off content another group still serves there keeps its values
    Given the group "Recipe extras" for "recipe"
    And the "text" field "subtitle" labeled "Subtitle" in "Recipe extras"
    And the group "Recipe facts" for "recipe"
    And the "text" field "subtitle" labeled "Subtitle" in "Recipe facts"
    And the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    And the group "Article details" for "post"
    And the recipe "Bread" holding "A short tagline" in "subtitle"
    When the administrator moves the field "subtitle" from "Recipe facts" to "Article details"
    Then the recipe "Bread" holds "A short tagline" in "subtitle"

  Scenario: Moving a field to a group on other content lets the values it leaves behind go
    Given the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    And the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the group "Recipe details" for "recipe"
    And a published post "Hello world" holding "A short tagline" in "subtitle"
    When the administrator moves the field "subtitle" from "Article details" to "Recipe details"
    Then the post "Hello world" holds no field "subtitle"

  Scenario: A group a plugin declared cannot be renamed
    Given the plugin "events" declared the group "Event details" for "post"
    When the administrator renames the group "Event details" to "Happenings"
    Then the request is refused with the code "definition_read_only"

  Scenario: A group a plugin declared cannot be deleted
    Given the plugin "events" declared the group "Event details" for "post"
    When the administrator deletes the group "Event details"
    Then the request is refused with the code "definition_read_only"

  Scenario: A group a plugin declared can still rest
    Given the plugin "events" declared the group "Event details" for "post"
    When the administrator rests the group "Event details"
    And the administrator lists the field groups
    Then the group "Event details" is listed as declared by "events"

  Scenario: The site's definitions download as a file without what plugins declared
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the plugin "events" declared the group "Event details" for "post"
    When the administrator downloads the definitions
    Then the download holds the group "Article details" with the field "subtitle"
    And the download leaves out the group "Event details"

  Scenario: The site's own definitions plan as nothing to change, and the site stands untouched
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    When the administrator plans the file the site exports
    Then the plan holds no changes
    When the administrator lists the field groups
    Then the group "Article details" is listed

  Scenario: A definitions file the administrator applies reshapes the site
    Given the group "Article details" for "post"
    When the administrator applies a file renaming the group "Article details" to "Article facts"
    And the administrator lists the field groups
    Then the group "Article facts" is listed

  Scenario: An import whose new default type would use a route word in use is refused with its own code
    Given the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    And the site's file brings the default type "chapter" labeled "Chapter" and "Recipes"
    When the administrator plans the file
    Then the request is refused with the code "derived_route_word_taken"

  Scenario: An import whose new default type would use a malformed route word is refused with its own code
    Given the site's file brings the default type "page" labeled "3D Page" and "3D Pages"
    When the administrator plans the file
    Then the request is refused with the code "derived_route_word_malformed"

  Scenario: An import refuses a type key with spaces around it
    Given the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    And the site's file puts spaces around the type key "recipe"
    When the administrator plans the file
    Then the request is refused with the code "type_key_malformed"

  Scenario: An import refuses a field key with spaces around it
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the site's file puts spaces around the field key "subtitle" in "Article details"
    When the administrator plans the file
    Then the request is refused with the code "field_key_malformed"

  Scenario: An import takes nothing away that nobody confirmed
    Given the group "Article details" for "post"
    When the administrator applies a file holding no field groups
    And the administrator lists the field groups
    Then the group "Article details" is listed

  Scenario: An import takes away the group whose loss the administrator confirmed
    Given the group "Article details" for "post"
    When the administrator applies a file giving up the group "article-details"
    And the administrator lists the field groups
    Then no field groups are listed

  Scenario: An import moving a field into a new group while giving up its old group whole is applied
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the site's file moves "subtitle" from "Article details" into a new group "Article facts"
    And the site's file leaves out the group "Article details"
    And the administrator confirms the loss of the group "Article details"
    When the administrator imports the file
    Then the import is applied
    And the group "Article facts" holds "subtitle"
    And no group is titled "Article details"

  Scenario: An import moving a field to another group on the same content keeps its values
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And a published post "Hello world" holding "A short tagline" in "subtitle"
    And the site's file moves "subtitle" from "Article details" into a new group "Article facts"
    And the administrator confirms the loss of "subtitle" in "Article details"
    When the administrator imports the file
    Then the import is applied
    And the group "Article facts" holds "subtitle"
    And the post "Hello world" holds "A short tagline" in "subtitle"

  Scenario: An import rebuilding a group under a new key keeps the values it carries over
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And a published post "Hello world" holding "A short tagline" in "subtitle"
    And the site's file moves "subtitle" from "Article details" into a new group "Article facts"
    And the site's file leaves out the group "Article details"
    And the administrator confirms the loss of the group "Article details"
    When the administrator imports the file
    Then the import is applied
    And no group is titled "Article details"
    And the post "Hello world" holds "A short tagline" in "subtitle"

  Scenario: An import moving a field to a group on other content lets its values go
    Given the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    And the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And a published post "Hello world" holding "A short tagline" in "subtitle"
    And the site's file moves "subtitle" from "Article details" into a new group "Recipe facts"
    And the site's file places "Recipe facts" on "recipe"
    And the administrator confirms the loss of "subtitle" in "Article details"
    When the administrator imports the file
    Then the import is applied
    And the post "Hello world" holds no field "subtitle"

  Scenario: An import whose move is left unticked leaves out the new group and says so
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the site's file moves "subtitle" from "Article details" into a new group "Article facts"
    When the administrator imports the file
    Then the import is applied
    And no group is titled "Article facts"
    And the group "Article details" holds "subtitle"
    And the import left the group "Article facts" undone
    And the import left the field "subtitle" in "Article facts" undone

  Scenario: An import standing a field in a new group while its old group stays writes nothing
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the site's file moves "subtitle" from "Article details" into a new group "Article facts"
    And the site's file leaves out the group "Article details"
    When the administrator imports the file
    Then the request is refused with the code "field_taken"
    And no group is titled "Article facts"
    And the group "Article details" holds "subtitle"

  Scenario: A definitions file from a release the site cannot read is refused
    When the administrator plans a file written in format "9.0.0"
    Then the request is refused with the code "definitions_format_unsupported"

  Scenario: Deleting a group takes its fields with it
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    When the administrator deletes the group "Article details"
    Then no field groups are listed
    And the field "subtitle" is not served on "post"

  Scenario: Deleting a resting group's field keeps the value another group serves
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the resting group "Extras" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Extras"
    And a published post "Hello world" holding "A short tagline" in "subtitle"
    When the administrator deletes the field "subtitle" from "Extras"
    Then the group "Extras" no longer holds the field "subtitle"
    And the post "Hello world" holds "A short tagline" in "subtitle"

  Scenario: The order the groups are read in decides which field comes first
    Given the group "Article details" for "post"
    And the "text" field "subtitle" labeled "Subtitle" in "Article details"
    And the group "Extras" for "post"
    And the "text" field "footnote" labeled "Footnote" in "Extras"
    When the administrator orders the groups "Extras" then "Article details"
    Then "post" serves the fields "footnote" then "subtitle"

  Scenario: An order leaving a group out is refused
    Given the group "Article details" for "post"
    And the group "Extras" for "post"
    When the administrator orders the groups "Extras"
    Then the request is refused with the code "group_order_incomplete"

  Scenario: The rule sources a location may read are offered
    When the administrator lists the rule sources
    Then the source "content_type" is offered with a choice for "post"

  Scenario: The rule sources offer a type saved after an earlier listing
    Given the administrator lists the rule sources
    And the type "recipe" labeled "Recipe" and "Recipes" under "recipes"
    When the administrator lists the rule sources
    Then the source "content_type" is offered with a choice for "recipe"
