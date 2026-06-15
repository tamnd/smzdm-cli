# smzdm

A command line for SMZDM deals.

`smzdm` is a single pure-Go binary. It reads public smzdm data
over plain HTTPS, shapes it into clean records, and prints output that pipes
into the rest of your tools. No API key, nothing to run alongside it.

The same package is also a [resource-URI driver](#use-it-as-a-resource-uri-driver),
so a host program like [ant](https://github.com/tamnd/ant) can address
smzdm as `smzdm://` URIs.

## Install

```bash
go install github.com/tamnd/smzdm-cli/cmd/smzdm@latest
```

Or grab a prebuilt binary from the [releases](https://github.com/tamnd/smzdm-cli/releases), or run
the container image:

```bash
docker run --rm ghcr.io/tamnd/smzdm:latest --help
```

## Usage

```bash
smzdm page <path>                      # fetch one page as a record
smzdm page <path> -o json              # as JSON, ready for jq
smzdm page <path> --template '{{.Body}}'  # just the readable body text
smzdm links <path>                     # the pages it links to, one per line
smzdm --help                           # the whole command tree
```

Every command shares one output contract: `-o table|json|jsonl|csv|tsv|url|raw`,
`--fields` to pick columns, `--template` for a custom line, and `-n` to limit.
The default adapts to where output goes (a table on a terminal, JSONL in a
pipe), so the same command reads well by hand and parses cleanly downstream.

This is a fresh scaffold. It ships one example resource type, `page`, wired end
to end. Model the real smzdm records in `smzdm/` and declare their
operations in `smzdm/domain.go`; each one becomes a command, an HTTP
route, and an MCP tool at once.

## Serve it

The same operations are available over HTTP and as an MCP tool set for agents,
with no extra code:

```bash
smzdm serve --addr :7777    # GET /v1/page/<path>  returns NDJSON
smzdm mcp                   # speak MCP over stdio
```

## Use it as a resource-URI driver

`smzdm` registers a `smzdm` domain the way a program registers a
database driver with `database/sql`. A host enables it with one blank import:

```go
import _ "github.com/tamnd/smzdm-cli/smzdm"
```

Then [ant](https://github.com/tamnd/ant) (or any program that links the package)
dereferences `smzdm://` URIs without knowing anything about smzdm:

```bash
ant get smzdm://page/<path>   # fetch the record
ant cat smzdm://page/<path>   # just the body text
ant ls  smzdm://page/<path>   # the pages it links to, each addressable
ant url smzdm://page/<path>   # the live https URL
```

## Development

```
cmd/smzdm/   thin main: hands cli.NewApp to kit.Run
cli/                 assembles the kit App from the smzdm domain
smzdm/                the library: HTTP client, data models, and domain.go (the driver)
docs/                tago documentation site
```

```bash
make build      # ./bin/smzdm
make test       # go test ./...
make vet        # go vet ./...
```

## Releasing

Push a version tag and GitHub Actions runs GoReleaser, which builds the
archives, Linux packages, the multi-arch GHCR image, checksums, SBOMs, and a
cosign signature:

```bash
git tag v0.1.0
git push --tags
```

The Homebrew and Scoop steps self-disable until their tokens exist, so the first
release works with no extra secrets.

## License

Apache-2.0. See [LICENSE](LICENSE).
