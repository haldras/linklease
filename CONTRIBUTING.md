# Contributing to linklease

Use [issues] for questions, bug reports and proposals. For a bug, include
the commit, your Go version and the smallest example that shows the
problem. Report [security issues] privately.

Send a pull request against `main`. Keep it to one change and explain
why it's needed. Add or update tests when you change behaviour. For a
bug fix, include a test that fails without it.

Give each behaviour its own test. Use `require` when the test can't
continue and `assert` for the result.

We use [Copywrite] for copyright headers. Run `copywrite headers` from
the root of the repo for new Go files. For GitHub configuration, run
`copywrite headers --dirPath .github`.

## Build and test

Use the Go version in [go.mod]. From the root of the repo, run

```sh
go build ./...
go test -race ./...
```

The library uses the Go assembler in cilium/ebpf. You can build the
Linux binary without Clang or a C compiler. The race detector needs a
C compiler. Run the [integration tests] on Linux if you change the
filters or how we manage a lease.

On each pull request and push to `main`, [CI] runs the unit and
integration tests with the race detector, runs the integration tests
offline in Docker and fuzzes deadlines and duration parsing.

## Dependencies

We use cilium/ebpf to load and pin the filters, x/sys for Linux system
calls and Testify in tests. We keep the networking helpers for the kernel
tests in a [separate module]. If you need a new dependency, explain
what it buys us over the standard library.

Go downloads the modules listed in each `go.mod` and checks them against
`go.sum`. Commit both files when you change a dependency. [Dependabot]
checks both modules, the GitHub Actions and the Docker base image weekly.

## Releases

Once the checks on `main` pass, tag that commit as `vMAJOR.MINOR.PATCH`.
Pushing the tag starts the [release workflow]. GoReleaser builds the Linux
binaries and source archive, signs the checksums with Cosign and opens
a draft on GitHub.
The workflow attaches the build provenance to the draft.

From the checkout you tagged, download the draft assets and verify that
the release workflow built each archive from that commit.

```sh
tag=$(git describe --tags --exact-match)
dir=$(mktemp -d)
gh release download "$tag" --dir "$dir"
for archive in "$dir"/linklease*.tar.gz; do
  gh attestation verify "$archive" --repo haldras/linklease \
    --bundle "$dir/provenance.intoto.jsonl" --source-ref "refs/tags/$tag" \
    --source-digest "$(git rev-parse HEAD)" \
    --signer-workflow haldras/linklease/.github/workflows/release.yaml
done
```

Add release notes before publishing.

[issues]: https://github.com/haldras/linklease/issues
[security issues]: SECURITY.md
[go.mod]: go.mod
[integration tests]: integration/TESTING.md
[Copywrite]: https://github.com/hashicorp/copywrite
[CI]: .github/workflows
[separate module]: integration/go.mod
[Dependabot]: .github/dependabot.yml
[release workflow]: .github/workflows/release.yaml
