# Working on KubeMask

Read [CONTRIBUTING.md](CONTRIBUTING.md) for checks and [SECURITY.md](SECURITY.md) for privacy boundaries. Use fictional fixtures. Keep real manifests, credentials, private identifiers and decoded answers out of commits, test logs and PRs.

## Keep the changelog current

1. For a change to the CLI, Go API, privacy behavior, permissions, installation or contributor workflow, update [CHANGELOG.md](CHANGELOG.md) in the same PR. Skip formatting, internal refactors and test-only changes when they have no observable effect.
2. Add a short bullet under **Unreleased**. Use **Added**, **Changed**, **Deprecated**, **Removed**, **Fixed** or **Security** as needed. Group related edits into one entry and omit empty categories.
3. Describe what someone can do differently. Include the relevant command or flag, any changed defaults and any action needed to upgrade. Use only confirmed behavior. Link a PR or issue when its number is known.
4. Before submitting, compare the entry with the diff and the relevant test or help output. Check links and remove duplicates. Report security issues privately as described in [SECURITY.md](SECURITY.md).

## When preparing a requested release

- Compare **Unreleased** with the commits since the latest release. Move only the changes shipping in this release into a new section immediately below **Unreleased**.
- Follow the existing version headings. Use the actual tag, link to its GitHub release and use the release date in UTC (`YYYY-MM-DD`). Keep the newest release first.
- Keep **Unreleased** at the top and update its comparison link to `<new-tag>...main`. Preserve pending entries and previously published history.
- A changelog edit does not authorize creating a tag or publishing a release.
