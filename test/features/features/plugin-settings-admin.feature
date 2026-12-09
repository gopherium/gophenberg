Feature: An administrator reads and saves a plugin's settings in the admin
  A plugin lists its settings in its plugin.json, and the admin shows
  each one with its value, where that value comes from and whether it is
  locked. An administrator saves a change, which reaches the plugin on its
  next read with no restart and is kept when the site restarts. A value in
  the environment wins over a saved one and locks its field, and the saved
  value waits under it. A saved value the plugin no longer takes, such as
  one above a maximum an update lowered, falls back to the default and is
  kept. A save is checked whole before anything is kept, so one rejected
  value saves nothing. A secret comes from the environment only and never
  shows. A plugin paused at start still takes a save, unless its settings
  were the reason it paused. A plugin the records hold as inactive or not
  installed, or one the site does not hold, has no settings to read or
  save, and the values saved for it wait. Only an account that may manage
  the settings reads or saves them.

  Background:
    Given the settings point at an empty database
    And the plugin "notes" declares these settings:
      | key      | type     | default | min | max | options        |
      | title    | text     | Notes   |     |     |                |
      | per_page | count    | 10      | 1   | 50  |                |
      | open     | flag     | false   |     |     |                |
      | keep_for | duration | 720h    |     |     |                |
      | order    | choice   | newest  |     |     | newest, oldest |
      | tags     | lines    | news    |     |     |                |
      | api_key  | secret   |         |     |     |                |

  Scenario: An administrator reads each setting with its value, where it comes from and whether it is locked
    Given an administrator account exists
    And the site served once
    And "Field Notes" is saved for "title" of "notes"
    And GOPHENBERG_PLUGIN_NOTES__PER_PAGE is "25"
    When the site serves
    And the administrator signs in
    And the administrator reads the settings of "notes"
    Then the settings of "notes" show "title" as "Field Notes" from "saved"
    And the settings of "notes" show "per_page" as "25" from "environment"
    And the settings of "notes" show "per_page" locked by "GOPHENBERG_PLUGIN_NOTES__PER_PAGE"
    And the settings of "notes" show "open" as "false" from "default"
    And the settings of "notes" show "keep_for" as "720h" from "default"
    And the settings of "notes" show "order" as "newest" from "default"
    And the settings of "notes" show "tags" as "news" from "default"
    And the settings of "notes" show the secret "api_key" as not set

  Scenario: The Plugins list says which plugins have settings
    Given an administrator account exists
    And the plugin "gallery" declares no settings
    When the site serves
    And the administrator signs in
    And the administrator reads the plugin list
    Then the Plugins list shows "notes" with settings
    And the Plugins list shows "gallery" without settings

  Scenario: Values an administrator saves reach the plugin on its next read, with no restart
    Given an administrator account exists
    When the site serves
    And the administrator signs in
    And the administrator saves these settings of "notes":
      | key      | value        |
      | title    | Field Notes  |
      | per_page | 25           |
      | open     | true         |
      | keep_for | 48h          |
      | order    | oldest       |
      | tags     | news, events |
    Then the settings of "notes" show "title" as "Field Notes" from "saved"
    And the settings of "notes" show "per_page" as "25" from "saved"
    And the settings of "notes" show "open" as "true" from "saved"
    And the settings of "notes" show "keep_for" as "48h" from "saved"
    And the settings of "notes" show "order" as "oldest" from "saved"
    And the settings of "notes" show "tags" as "news, events" from "saved"
    And the plugin "notes" reads these settings:
      | key      | value        |
      | title    | Field Notes  |
      | per_page | 25           |
      | open     | true         |
      | keep_for | 48h          |
      | order    | oldest       |
      | tags     | news, events |

  Scenario: A value an administrator saved is kept when the site restarts
    Given an administrator account exists
    When the site serves
    And the administrator signs in
    And the administrator saves "Field Notes" for "title" of "notes"
    And the site restarts
    And the administrator signs in
    And the administrator reads the settings of "notes"
    Then the settings of "notes" show "title" as "Field Notes" from "saved"
    And the plugin "notes" reads "Field Notes" for "title"

  Scenario: A value in the environment locks its field and wins over a saved one, which waits under it
    Given an administrator account exists
    And the site served once
    And "Field Notes" is saved for "title" of "notes"
    And GOPHENBERG_PLUGIN_NOTES__TITLE is "Garden Notes"
    When the site serves
    And the administrator signs in
    And the administrator reads the settings of "notes"
    Then the settings of "notes" show "title" as "Garden Notes" from "environment"
    And the settings of "notes" show "title" locked by "GOPHENBERG_PLUGIN_NOTES__TITLE"
    And the plugin "notes" reads "Garden Notes" for "title"
    And "Field Notes" is still saved for "title" of "notes"

  Scenario: A save that holds a locked field is rejected whole and saves nothing
    Given an administrator account exists
    And GOPHENBERG_PLUGIN_NOTES__TITLE is "Garden Notes"
    When the site serves
    And the administrator signs in
    And the administrator saves these settings of "notes":
      | key      | value       |
      | title    | Field Notes |
      | per_page | 25          |
    Then the request is rejected with 422 and the code "setting_locked"
    And the rejection names the key "title" locked by "GOPHENBERG_PLUGIN_NOTES__TITLE"
    And the plugin "notes" reads "Garden Notes" for "title"
    And the plugin "notes" reads "10" for "per_page"

  Scenario Outline: A value its type rejects is rejected with its reason and saves nothing
    Given an administrator account exists
    When the site serves
    And the administrator signs in
    And the administrator saves "<value>" for "<key>" of "notes"
    Then the request is rejected with 422 and the code "setting_invalid"
    And the rejection names the key "<key>" with the reason "<reason>"
    And the plugin "notes" reads "<read>" for "<key>"

    Examples:
      | key      | value           | reason           | read   |
      | per_page | banana          | not_whole        | 10     |
      | per_page |                 | not_whole        | 10     |
      | per_page | 0               | below_min        | 10     |
      | per_page | 60              | above_max        | 10     |
      | open     | maybe           | not_flag         | false  |
      | open     |                 | not_flag         | false  |
      | keep_for | soon            | not_duration     | 720h   |
      | keep_for |                 | not_duration     | 720h   |
      | keep_for | -1h             | not_positive     | 720h   |
      | order    | random          | not_option       | newest |
      | order    |                 | not_option       | newest |
      | api_key  | key-for-example | environment_only |        |

  Scenario: A key the plugin does not declare is rejected and saves nothing
    Given an administrator account exists
    When the site serves
    And the administrator signs in
    And the administrator saves these settings of "notes":
      | key    | value       |
      | title  | Field Notes |
      | colour | green       |
    Then the request is rejected with 422 and the code "plugin_setting_unknown"
    And the rejection names the plugin "notes" and the key "colour"
    And the plugin "notes" reads "Notes" for "title"

  Scenario: An empty text an administrator saves is kept and wins over the default
    Given an administrator account exists
    When the site serves
    And the administrator signs in
    And the administrator saves "" for "title" of "notes"
    Then the settings of "notes" show "title" as "" from "saved"
    And the plugin "notes" reads "" for "title"

  Scenario Outline: A body that is not an object of text values is rejected as malformed and saves nothing
    Given an administrator account exists
    When the site serves
    And the administrator signs in
    And the administrator sends the body "<body>" to the settings of "notes"
    Then the request is rejected with 400 and the code "body_malformed"
    And the plugin "notes" reads "Notes" for "title"

    Examples:
      | body                                       |
      | null                                       |
      | {"title": "Field Notes", "per_page": null} |
      | {"title": "Field Notes", "per_page": 25}   |

  Scenario: A secret cannot be saved and its value never shows
    Given an administrator account exists
    And GOPHENBERG_PLUGIN_NOTES__API_KEY is "key-for-example-184467235"
    When the site serves
    And the administrator signs in
    And the administrator reads the settings of "notes"
    Then the settings of "notes" show the secret "api_key" as set
    And the settings of "notes" show "api_key" locked by "GOPHENBERG_PLUGIN_NOTES__API_KEY"
    When the administrator saves "another-key-for-example" for "api_key" of "notes"
    Then the request is rejected with 422 and the code "setting_locked"
    And the rejection names the key "api_key" locked by "GOPHENBERG_PLUGIN_NOTES__API_KEY"
    And the settings of "notes" never show "key-for-example-184467235"
    And the plugin "notes" reads "key-for-example-184467235" for "api_key"

  Scenario Outline: A plugin the records hold as <state> has no settings to read or save and keeps its saved values
    Given an administrator account exists
    And the plugin records already hold "notes" as <state>
    And "Field Notes" is saved for "title" of "notes"
    When the site serves
    And the administrator signs in
    And the administrator <request>
    Then the request is rejected with 404 and the code "plugin_unknown"
    And the rejection names the plugin "notes"
    And "Field Notes" is still saved for "title" of "notes"

    Examples:
      | state         | request                                     |
      | inactive      | reads the settings of "notes"               |
      | inactive      | saves "Garden Notes" for "title" of "notes" |
      | not installed | reads the settings of "notes"               |
      | not installed | saves "Garden Notes" for "title" of "notes" |

  Scenario: A plugin paused at another step shows its step and its reason and still takes a save
    Given an administrator account exists
    And the Start of "notes" fails with "no route table"
    When the site serves
    And the administrator signs in
    And the administrator reads the settings of "notes"
    Then the settings of "notes" show the plugin paused at the step "start", its reason reading "no route table"
    When the administrator saves "Field Notes" for "title" of "notes"
    Then the settings of "notes" show "title" as "Field Notes" from "saved"

  Scenario: A saved value the plugin no longer takes falls back to the default and is logged once
    Given an administrator account exists
    And the site served once
    And "60" is saved for "per_page" of "notes"
    When the site serves
    And the administrator signs in
    And the administrator reads the settings of "notes"
    Then the settings of "notes" show "per_page" as "10" from "default"
    And the plugin "notes" reads "10" for "per_page"
    And the site's log holds one line "plugin setting stored value rejected, the default applies" for the plugin "notes" and the key "per_page"
    And "60" is still saved for "per_page" of "notes"

  Scenario: A plugin whose settings were rejected at start shows why and takes no save
    Given an administrator account exists
    And GOPHENBERG_PLUGIN_NOTES__PER_PAGE is "banana"
    When the site serves
    And the administrator signs in
    And the administrator reads the settings of "notes"
    Then the settings of "notes" show the plugin paused at the step "register", its reason reading "GOPHENBERG_PLUGIN_NOTES__PER_PAGE: must be a whole number, got "banana""
    When the administrator saves "Field Notes" for "title" of "notes"
    Then the request is rejected with 409 and the code "plugin_settings_rejected"
    And the rejection names the plugin "notes" with the reason "GOPHENBERG_PLUGIN_NOTES__PER_PAGE: must be a whole number, got "banana""

  Scenario Outline: A plugin the site does not hold has no settings to read or save
    Given an administrator account exists
    When the site serves
    And the administrator signs in
    And the administrator <request>
    Then the request is rejected with 404 and the code "plugin_unknown"
    And the rejection names the plugin "drafts"

    Examples:
      | request                                     |
      | reads the settings of "drafts"              |
      | saves "Field Notes" for "title" of "drafts" |

  Scenario Outline: An editor can neither read nor save a plugin's settings
    Given an editor account exists
    When the site serves
    And the editor signs in
    And the editor <request>
    Then the request is rejected with 403 and the code "capability_missing"
    And the plugin "notes" reads "Notes" for "title"

    Examples:
      | request                                    |
      | reads the settings of "notes"              |
      | saves "Field Notes" for "title" of "notes" |

  Scenario: The feed carries the title an administrator saved
    Given the feed plugin is compiled into the site
    And three published posts
    When the site serves
    And the administrator signs in
    And the administrator saves "Field Notes" for "title" of "feed"
    Then the feed carries 3 posts under the title "Field Notes"
