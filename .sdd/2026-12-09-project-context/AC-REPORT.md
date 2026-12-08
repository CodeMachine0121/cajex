# Acceptance Report — Project Context

**HEAD:** 07eabd7
**Command:** `go test -tags acceptance -count=1 ./test/acceptance/...`
**Result:** 37/37 project scenarios pass; whole suite `ok` (exit 0).

No test edits were needed and no scenario failed, so there is no failure output.

| Group | Scenario | Result |
| :--- | :--- | :--- |
| TestProject_Register | Registering a repository's top folder creates a closed Project named after it | PASS |
| TestProject_Register | Registering a folder inside a repository registers the repository's top folder | PASS |
| TestProject_Register | A plain folder cannot be registered | PASS |
| TestProject_Register | A folder that does not exist cannot be registered | PASS |
| TestProject_Register | A folder is required to register | PASS |
| TestProject_Uniqueness | A repository already registered is refused from a folder inside it | PASS |
| TestProject_Uniqueness | A repository reached through a link is still the same repository | PASS |
| TestProject_Uniqueness | The Developer can choose the display name | PASS |
| TestProject_Uniqueness | A default name that is already taken is refused | PASS |
| TestProject_Uniqueness | A different name resolves a name clash | PASS |
| TestProject_Uniqueness | A blank name is refused | PASS |
| TestProject_Find | Listing shows every Project with its open state, ordered by name | PASS |
| TestProject_Find | Listing with no Projects is empty | PASS |
| TestProject_Find | A Project can be looked up by its identifier | PASS |
| TestProject_Find | Looking up an unknown identifier is refused | PASS |
| TestProject_Find | A Project can be referred to by its name | PASS |
| TestProject_OpenClose | Opening a closed Project gives it a Project Context | PASS |
| TestProject_OpenClose | Opening an open Project again changes nothing | PASS |
| TestProject_OpenClose | Closing an open Project drops its Project Context | PASS |
| TestProject_OpenClose | Closing a closed Project changes nothing | PASS |
| TestProject_OpenClose | Opening an unknown Project is refused | PASS |
| TestProject_OpenClose | A Project whose repository is gone cannot be opened | PASS |
| TestProject_OpenClose | Closing one Project leaves other Projects open | PASS |
| TestProject_Remove | Removing a closed Project forgets it and leaves the repository alone | PASS |
| TestProject_Remove | An open Project cannot be removed | PASS |
| TestProject_Remove | Removing an unknown Project is refused | PASS |
| TestProject_Remove | A removed repository can be registered again | PASS |
| TestProject_Restart | After a restart every Project is still registered and closed | PASS |
| TestProject_CommandLine | The command line adds a Project | PASS |
| TestProject_CommandLine | The command line adds a Project with a chosen name | PASS |
| TestProject_CommandLine | The command line takes a relative folder from where the Developer stands | PASS |
| TestProject_CommandLine | The command line lists Projects with their open state | PASS |
| TestProject_CommandLine | The command line opens, closes and removes a Project by name or identifier | PASS |
| TestProject_CommandLine | The command line reports a refusal and ends unsuccessfully | PASS |
| TestProject_CommandLine | The command line says when the Daemon cannot be reached | PASS |
| TestProject_CommandLine | An unknown project action shows the project command list | PASS |
| TestProject_CommandLine | No project action shows the project command list | PASS |
