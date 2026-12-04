# Releasing

> This is for maintainers cutting a new version of ON Suite itself. If you
> just want to deploy an existing release, see
> [`docs/self-hosting/deploying.md`](../self-hosting/deploying.md).

Releases are just a git tag. Pushing a tag matching `v*` triggers
[`.github/workflows/release.yml`](../../.github/workflows/release.yml), which
runs [goreleaser](https://goreleaser.com) to build, package, and publish a
GitHub Release — there's no separate release script or manual build step.

## Versioning

Releases follow ordinary [semver](https://semver.org). ON Suite is past 1.0
(tags `v1.0.0`, `v1.1.0`, ... exist), so the bump is derived straight from
the [Conventional Commits](../../CONTRIBUTING.md#commit-messages) merged
since the last tag, the same classification `.goreleaser.yaml`'s
`changelog.groups` already uses:

| Commits since the last tag                                   | Bump               |
| -------------------------------------------------------------- | ------------------ |
| a `BREAKING CHANGE:` footer / `type!:`                          | major (`(N+1).0.0`) |
| any `feat:` (no breaking change)                                | minor (`N.(M+1).0`) |
| only `fix:`/`refactor:`/`perf:`/`chore:` (or unlabeled)         | patch (`N.M.(P+1)`) |
| only `docs:`/`test:`                                            | no release needed  |

A major bump may also be chosen by hand for a product milestone, such as a
new app or a big set of features, even with no breaking change. That's
what v2.0.0 (admin tools and built-in help) and v3.0.0 (ON Later) are.
`next-version.sh` applies only the table above, so its output is a
suggestion: when a release is a milestone, tag the next major instead.

## Cutting a release

1. Make sure `main` is up to date and its CI is green on the commit you'll
   tag. The release workflow doesn't run the tests again, so this is the
   gate:

   ```bash
   git checkout main && git pull
   gh run list --branch main --workflow CI --limit 1
   ```

   If that commit only changed docs (the changelog entry, say), its CI ran
   just the docs check. That's fine: the code it carries is the code the
   full suite already passed on the `main` commit before it.

2. Pick the next version ([semver](https://semver.org)) and tag it. Cutting a
   release is ad hoc — whenever a batch of merged work feels release-worthy,
   not on a schedule or a fixed set of triggers.

   See [Versioning](#versioning) above for the bump rule.

   [`scripts/next-version.sh`](../../scripts/next-version.sh) applies this
   rule for you — it only prints a suggestion, review it before tagging:

   ```bash
   ./scripts/next-version.sh
   # v2.0.0
   ```

   Then add the release to [`docs/user/changelog.md`](../user/changelog.md),
   in a PR, and merge it before tagging. That file is the in-app **What's
   new** page (`/help/changelog`); users see a badge on their user menu
   until they've opened it after an upgrade. Add a new entry at the top:

   ```markdown
   ## 1.1.0: ON Flash - Major UI update

   *27 September 2026*

   Flash cards are beautiful again! Plus, a lot of bug fixes, accessibility
   and performance improvements.
   ```

   The heading is the version without its `v` and the release's friendly
   name; the summary is a few plain, friendly sentences about what changed.
   `TestChangelogEntries` (in `docs/`) checks the shape: newest first, a
   date line under every heading. Set the date to the day you tag.

   Once it's merged, tag from it. [`scripts/tag-message.sh`](../../scripts/tag-message.sh)
   prints the top entry as a tag message (the name, a blank line, the
   summary) and refuses if the top entry isn't the version you're tagging,
   so the app and GitHub always say the same thing:

   ```bash
   git checkout main && git pull
   scripts/tag-message.sh 1.1.0 | git tag -a v1.1.0 -F -
   git show v1.1.0   # check the message
   git push origin v1.1.0
   ```

   The name and summary become the release's title and the text above its
   generated changelog:

   ```markdown
   # ON Flash - Major UI update (v1.1.0)

   Flash cards are beautiful again! Plus, a lot of bug fixes, accessibility
   and performance improvements.

   ## Changelog
   ...
   ```

   Every release gets a changelog entry, even a small patch, since that's
   what tells users their server was updated. Once the tag is pushed, fix a
   typo by editing the GitHub Release text and `changelog.md` (in a PR)
   instead of re-tagging.

   The tag must start with `v` — that's what the workflow's `on.push.tags:
   ['v*']` filter matches.

3. Watch the run under the repo's Actions tab. Goreleaser will:
   - re-run `go mod tidy` ([`.goreleaser.yaml`](../../.goreleaser.yaml)
     `before.hooks`). It doesn't re-run the tests: CI on `main` already
     ran them on the commit you're tagging, which is why step 1 asks for
     a green `main`,
   - cross-compile `onsuite` for `linux/amd64`, `linux/arm64`, `darwin/arm64`,
     `windows/amd64` with `CGO_ENABLED=0`, stamping the version (the tag
     without its leading `v`, so `2.0.0`) into `main.version`,
   - package each binary into a `.tar.gz` (`.zip` for Windows) alongside
     `README.md`, `LICENSE`, `docs/self-hosting/deploying.md`, and
     `docs/self-hosting/onsuite.service`, plus a `checksums.txt`,
   - sign `checksums.txt` with [cosign](https://docs.sigstore.dev/cosign/overview/)
     using keyless (Sigstore) signing, producing `checksums.txt.sig` and
     `checksums.txt.pem`,
   - build a multi-arch (`linux/amd64`, `linux/arm64`) Docker image from
     [`Dockerfile.release`](../../Dockerfile.release) — packaging the `linux`
     binaries already built above, not rebuilding from source — and push it to
     `ghcr.io/iliafrenkel/on-suite` tagged with the version and `latest`,
     signing it the same keyless way as the checksums,
   - generate release notes from `git log`, grouped into New Features, Bug
     Fixes, Improvements, and Everything Else (for the curious) based on each
     commit's Conventional Commits type — see
     [`CONTRIBUTING.md`](../../CONTRIBUTING.md#commit-messages) for the type-to-section
     mapping. Commits starting with `docs:` or `test:`, and merge commits,
     are dropped entirely,
   - publish everything as a GitHub Release, titled and introduced by the
     tag's message (see step 2).

`actions/checkout` and `goreleaser-action` use `permissions: contents:
write` as before. Signing needs one more: `permissions: id-token: write`,
which lets the workflow request a short-lived GitHub OIDC token — that
token *is* the signing identity, so there's no private key for this project
to generate, store, or rotate. Pushing the Docker image needs a third:
`permissions: packages: write`, and the workflow logs in to GHCR with the
same `GITHUB_TOKEN` — no separate registry credential to manage.

## Cleaning up old releases

[`.github/workflows/cleanup.yml`](../../.github/workflows/cleanup.yml) keeps
the 10 newest GitHub Releases (by publish date) and the 10 newest Docker
images (by push date, plus `latest`), and deletes the rest. It runs
automatically after every successful Release run. **Git tags are never
deleted**, so an old release can be re-created from its tag by re-running
the Release workflow on it.

Each image is a multi-arch index with one untagged image per platform and a
cosign signature (`sha256-<digest>.sig`), so a plain "keep the newest N
package versions" would break the kept images. The workflow uses
[`dataaxiom/ghcr-cleanup-action`](https://github.com/dataaxiom/ghcr-cleanup-action),
which deletes platform images and signatures only together with the image
they belong to.

To run it by hand, open **Actions → Cleanup → Run workflow**. It's a dry run
by default: the log lists what it would delete and nothing changes. Untick
**Only log what would be deleted** for a real run.

If deleting images fails with a permissions error, give the repository admin
access to the package: **Packages → on-suite → Package settings → Manage
Actions access**, and set this repository's role to **Admin**.

## Verifying a release

Anyone downloading a release can confirm it was actually built by this
repo's release workflow, not just that the file wasn't corrupted in
transit:

```bash
cosign verify-blob --certificate checksums.txt.pem --signature checksums.txt.sig \
  --certificate-identity-regexp 'https://github.com/iliafrenkel/on-suite/.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
sha256sum --check --ignore-missing checksums.txt
```

The first command verifies the signature over `checksums.txt` itself; the
second then verifies every archive's checksum against it. Verifying only
the archive's checksum without the signature just confirms the download
wasn't corrupted — not who built it.

The Docker image is signed the same way, but against its digest rather than
a checksums file:

```bash
cosign verify --certificate-identity-regexp 'https://github.com/iliafrenkel/on-suite/.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/iliafrenkel/on-suite:2.0.0
```

## If something goes wrong

Goreleaser refuses to reuse a tag. To redo a release, delete the tag both
locally and on the remote, fix the problem, and tag again:

```bash
git tag -d v2.0.0
git push origin :refs/tags/v2.0.0
```

Then also delete the (likely partial) GitHub Release it created before
re-pushing the tag, or goreleaser will fail on the name collision.

## What this doesn't cover

- **Deploying a release to a server** — see
  [`docs/self-hosting/deploying.md`](../self-hosting/deploying.md).
