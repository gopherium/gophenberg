Feature: A plugin author checks a plugin against the plugin rules from its own tests
  A plugin author calls the conformance kit from a test in the plugin's
  own module. The kit reads the plugin's plugin.json and Go files, then
  registers, starts and stops the plugin over fakes of the parts only the
  site builds, and calls the method of each site hook the plugin lists
  once. It runs every rule first, then reports each rule as a subtest
  named after it. Each finding names its rule, what is wrong, how to fix
  it and the part of the docs that explains the rule. The kit reads its
  time limits from settings with defaults, and a setting that is not a
  duration above zero is a finding too. The kit's settings reader also
  fails the author's own tests on a misread.

  Scenario: The feed as it ships gives no finding
    Given a copy of the feed plugin
    When the author runs the kit on the copy
    Then the kit gives no finding

  Scenario: A plugin that keeps every rule gives no finding
    Given the plugin "events", which keeps every rule
    When the author runs the kit on "events"
    Then the kit gives no finding

  Scenario Outline: A plugin.json the site rejects is named under its rule
    Given a copy of the feed plugin
    And the copy's plugin.json <change>
    When the author runs the kit on the copy
    Then the kit gives a finding under the rule "<rule>" whose problem reads: <problem>

    Examples:
      | change                                      | rule        | problem                                                      |
      | spells the key "name" as "Name"             | manifest    | plugin.json: the key "Name" must be spelled "name"           |
      | lists an empty hook                         | manifest    | plugin.json: hooks[0]: must not be empty                     |
      | has the id "core"                           | reserved-id | id "core" is reserved                                        |
      | has the id "database"                       | reserved-id | id "database" is reserved                                    |
      | has the id "fmt"                            | reserved-id | id "fmt" collides with the generated Go wiring               |
      | has the setting key "job_items" for "items" | settings    | settings[1] job_items: a key must not start with job_ or db_ |

  Scenario Outline: Hooks in plugin.json that differ from the plugin's methods are named
    Given a copy of the feed plugin
    And the copy's plugin.json lists <hooks>
    When the author runs the kit on the copy
    Then the kit gives a finding under the rule "hooks-listed" whose problem reads: <problem>

    Examples:
      | hooks                                              | problem                                                                  |
      | the hook "public.head-tag"                         | feed lists public.head-tag, a hook neither the site nor a plugin defines |
      | the hook "public.head-tag"                         | feed has a HeadTags method but does not list public.head-tags            |
      | the hook "public.head-tags" twice                  | feed lists public.head-tags twice                                        |
      | the hooks "public.head-tags" and "content.changed" | feed lists content.changed but has no ContentChanged method              |
      | no hook                                            | feed has a HeadTags method but does not list public.head-tags            |

  Scenario Outline: A plugin that breaks a rule while it runs is named under the rule
    Given the plugin "events", which keeps every rule
    And the plugin "events" <fault>
    When the author runs the kit on "events"
    Then the kit gives a finding under the rule "<rule>" whose problem reads: <problem>

    Examples:
      | fault                                                                 | rule                   | problem                                                                         |
      | answers the error "no database" from Register                         | register               | Register answered the error: no database                                        |
      | calls itself "news"                                                   | register               | Register answered a plugin that calls itself "news", not "events"               |
      | runs a statement on the database share in Register                    | register-opens-nothing | Register ran a statement on the database share before Start                     |
      | reads the accounts in Register                                        | register-opens-nothing | Register read the accounts before Start                                         |
      | answers no handler from Routes                                        | routes-before-start    | Routes before Start answered no handler                                         |
      | answers the error "nothing to close" from Stop before any Start       | stop-without-start     | Stop before any Start answered the error: nothing to close                      |
      | answers the error "already started" from the second Start             | start-stop-again       | the second Start answered the error: already started                            |
      | panics with "already closed" in the second Stop after the first Start | stop-twice             | the second of two Stops panicked: already closed                                |
      | panics with "boom" in HeadTags                                        | hook-calls             | HeadTags panicked on a plain page: boom                                         |
      | reads the undeclared key "max_seats" in Start                         | settings-reads         | events read max_seats, a key its plugin.json does not declare                   |
      | reads the count setting "seats" with Text in Start                    | settings-reads         | events read seats, a count setting, with Text                                   |
      | reads the core setting "SITE_NAME" in Start                           | settings-reads         | events read the core setting SITE_NAME, which the site does not lend to plugins |

  Scenario: A Stop that fails only after the hook calls is named under hook-calls
    Given the plugin "events", which keeps every rule
    And the plugin "events" answers the error "cache not saved" from Stop after HeadTags
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule       | problem                                                       |
      | hook-calls | Stop after the hook calls answered the error: cache not saved |

  Scenario: A Stop that fails only after a Start with the site's context is named under start-stop-again when no hook is listed
    Given the plugin "events", which keeps every rule
    And the plugin "events" lists no hook and has no hook method
    And the plugin "events" answers the error "nothing to close" from Stop after a Start whose context has no deadline
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule             | problem                                                                                       |
      | start-stop-again | Stop after the Start with a context that has no deadline answered the error: nothing to close |

  Scenario: A Start that fails only with a context that has no deadline, as the site gives, is named once
    Given the plugin "events", which keeps every rule
    And the plugin "events" answers the error "no deadline to connect by" from a Start whose context has no deadline
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule             | problem                                                                                 |
      | start-stop-again | Start with a context that has no deadline answered the error: no deadline to connect by |

  Scenario: A Start that answers an error pointer it never set is named with the text the site logs for it
    Given the plugin "events", which keeps every rule
    And the plugin "events" answers an error pointer it never set from a Start whose context has no deadline
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule             | problem                                                             |
      | start-stop-again | Start with a context that has no deadline answered the error: <nil> |

  Scenario: A Stop that fails after a Start that failed with the site's context is named under start-stop-again
    Given the plugin "events", which keeps every rule
    And the plugin "events" answers the error "no deadline to connect by" from a Start whose context has no deadline
    And the plugin "events" answers the error "nothing to close" from Stop after a failed Start
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule             | problem                                                                                 |
      | start-stop-again | Start with a context that has no deadline answered the error: no deadline to connect by |
      | start-stop-again | Stop after the failed Start answered the error: nothing to close                        |

  Scenario: A Start that fails with any context is named once, under the first Start
    Given the plugin "events", which keeps every rule
    And the plugin "events" answers the error "no database" from every Start
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule             | problem                                         |
      | start-stop-again | the first Start answered the error: no database |

  Scenario: A Register slower than the kit's step budget is named, and the budget is a setting
    Given the plugin "events", which keeps every rule
    And the plugin "events" takes 1s in Register
    And GOPHENBERG_SDKTEST_STEP_BUDGET is "200ms"
    When the author runs the kit on "events"
    Then the kit gives a finding under the rule "register-time" whose problem reads: Register did not return within 200ms

  Scenario: A Register that fails only for the run that starts the plugin as the site does is named under register
    Given the plugin "events", which keeps every rule
    And the plugin "events" answers the error "no seats left" from every Register after the first 6
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule     | problem                                                                                       |
      | register | Register of the run that starts the plugin as the site does answered the error: no seats left |

  Scenario: A Register slower than the kit's step budget only for the run that starts the plugin as the site does is named under register-time
    Given the plugin "events", which keeps every rule
    And the plugin "events" takes 1s in every Register after the first 6
    And GOPHENBERG_SDKTEST_STEP_BUDGET is "200ms"
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule          | problem                                                                                 |
      | register-time | Register of the run that starts the plugin as the site does did not return within 200ms |

  Scenario: A Register that answers a plugin pointer it never set is named once, under register
    Given the plugin "events", which keeps every rule
    And the plugin "events" answers a plugin pointer it never set from Register
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule     | problem                     |
      | register | Register answered no plugin |

  Scenario: A goroutine the plugin leaves running after Start is named once the kit's wait ends
    Given the plugin "events", which keeps every rule
    And the plugin "events" leaves a goroutine running after Start
    And GOPHENBERG_SDKTEST_GOROUTINE_WAIT is "100ms"
    When the author runs the kit on "events"
    Then the kit gives a finding under the rule "no-standing-goroutines" whose problem reads: events left 1 goroutine running 100ms after Start returned

  Scenario: A goroutine left running by a Start that failed with the site's context is named after that Start
    Given the plugin "events", which keeps every rule
    And the plugin "events" launches a goroutine from Start that runs until the context of Start ends
    And the plugin "events" answers the error "no deadline to connect by" from a Start whose context has no deadline
    And GOPHENBERG_SDKTEST_GOROUTINE_WAIT is "100ms"
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule                   | problem                                                                                 |
      | start-stop-again       | Start with a context that has no deadline answered the error: no deadline to connect by |
      | no-standing-goroutines | events left 1 goroutine running 100ms after Start returned                              |

  Scenario: A plugin file that refers to sdk.HostOnly is named with its file and line, and a test file is left alone
    Given the plugin "events", which keeps every rule
    And the plugin "events" has a file "fake.go" that embeds sdk.HostOnly on line 9
    And the plugin "events" has a file "fake_test.go" that embeds sdk.HostOnly on line 9
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule      | problem                          |
      | host-only | fake.go:9 refers to sdk.HostOnly |

  Scenario Outline: A kit setting that is not a duration above zero is named, and the kit runs on its default
    Given the plugin "events", which keeps every rule
    And <name> is "<value>"
    When the author runs the kit on "events"
    Then the kit gives these findings, in this order:
      | rule         | problem                                        |
      | kit-settings | <name> is "<value>", not a duration above zero |

    Examples:
      | name                              | value |
      | GOPHENBERG_SDKTEST_STEP_BUDGET    | soon  |
      | GOPHENBERG_SDKTEST_HOOK_BUDGET    | 0s    |
      | GOPHENBERG_SDKTEST_GOROUTINE_WAIT | -1s   |

  Scenario: A finding prints its problem, its fix and the docs part of its rule
    Given a copy of the feed plugin
    And the copy's plugin.json lists no hook
    When the author runs the kit on the copy
    Then the finding under the rule "hooks-listed" prints as:
      """
      feed has a HeadTags method but does not list public.head-tags
      Fix: List under hooks in plugin.json each hook the plugin has a method for, once, by the name the site gives it.
      Rule: https://docs.gophenberg.org/extending/test-a-plugin/#hooks-listed
      """

  Scenario: A misread in the author's own test fails that test, names the rule and answers the zero value
    Given a copy of the feed plugin
    When the author's own test reads the count setting "items" with Text from the kit's settings for the copy
    Then that test fails, naming the rule "settings-reads" and the problem: feed read items, a count setting, with Text
    And the read answers ""

  Scenario: The kit's settings for the author's own test start at the defaults and take a change
    Given a copy of the feed plugin
    When the author's own test sets "items" to "5" on the kit's settings for the copy
    Then the kit's settings for the copy answer 5 for the count setting "items"
    And the kit's settings for the copy answer "Gophenberg" for the text setting "title"
    And that test has not failed
