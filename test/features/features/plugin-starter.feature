Feature: Start a new plugin with one command
  gophenberg plugin:create writes a small plugin into a new folder. The
  plugin is a notice board. Every visitor reads the notices, and an
  account that enters the admin writes them. Its package, its address, its
  setting and its table all get their names from the id the author picks.
  It works before the author changes a line, so its own tests pass and
  gophenberg dev runs it on a site of its own. Its files are under
  Apache-2.0, the license of Gophenberg itself. An id no site would run
  and a folder that is there already are rejected, and then the command
  writes nothing.

  Scenario: A new plugin passes its own tests
    When the author runs gophenberg plugin:create "events-pro"
    Then the folder "events-pro" holds the files of a plugin
    And the tests of the plugin "events-pro" pass

  Scenario: A new plugin runs on a site of its own
    Given the author ran gophenberg plugin:create "hello"
    When the author runs gophenberg dev in the folder "hello"
    Then the command says that the plugin "hello" is active
    And a visitor reads no notice
    When the editor writes the notice "The shop opens at nine"
    Then a visitor reads the notice "The shop opens at nine"
    When a member tries to write the notice "Free bread for all"
    Then the notice is rejected with the status 403
    And a visitor reads the notice "The shop opens at nine"

  Scenario: A new plugin has the license of Gophenberg
    When the author runs gophenberg plugin:create "events-pro"
    Then the folder "events-pro" holds the text of Gophenberg's license

  Scenario: An id no site would run is rejected
    When the author runs gophenberg plugin:create "Hello"
    Then the command fails, saying "lowercase letters"
    And the folder the author is in holds nothing

  Scenario: A folder that is there already stays as it is
    Given a folder "hello" that holds only the file "ideas.txt"
    When the author runs gophenberg plugin:create "hello"
    Then the command fails, saying "hello is there already"
    And the folder "hello" holds only the file "ideas.txt"
