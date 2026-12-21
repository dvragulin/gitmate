[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Hide and restore repositories

Use visibility controls when you want to keep a checkout on disk and reduce the number of rows in the catalog.

- `h` hides selected projects. Open `:hidden`, select them and press `h` again to restore them. `u` undoes the last hide.
- If you hide a server project before scanning, its matching checkouts appear in `:hidden` without an extra server row. Restoring one checkout leaves the others hidden.
- `H` changes the archived-project filter independently. Both visibility controls leave files on disk.

## Check the result

Open `:hidden` and verify the affected paths. Clear any active search first. When a project has several copies, restore only the paths you need. Hiding a project leaves scheduled operations enabled.

To remove files from disk, follow [Delete a local checkout](delete-repositories.md).
