# Contributing to whaletop

Thanks for wanting to help. Bug reports, ideas, new sailors and code are all welcome.

## Getting started

You need Go 1.26 or newer. Docker is optional, because the demo mode has fake containers.

```sh
git clone https://github.com/Ferhatmedtahar/whaletop
cd whaletop
make demo    # run with fake containers
make test    # go vet and the tests
make build   # build ./whaletop
```

## Making a change

1. Open an issue first for anything bigger than a small fix, so we can agree on the idea before you spend time on it.
2. Create a branch from `main`.
3. Keep the change focused on one thing, and run `make test` before you push.
4. Open a pull request and fill in the template.

## Code style

- Run `gofmt`. CI checks `go vet` and the tests.
- Keep comments short, and only where the code doesn't explain itself.
- Anything that changes or removes something in Docker must ask `y / n` first.
- New dependencies need a good reason. whaletop talks to Docker with plain `net/http` on purpose.

## Where things live

| Folder | What's there |
| --- | --- |
| `cmd/whaletop` | the command and its flags |
| `cmd/web` | the demo compiled to WebAssembly for the website |
| `internal/docker` | the Docker Engine API client and the demo source |
| `internal/scene` | the ship, the sailors and their animations |
| `internal/app` | the screens, layout and keys |
| `site` | the website |

## Adding a sailor

Sailors live in `internal/scene/crew.go`. Each one is a few rows of pixel text, a palette per mood and a flag for whether it faces sideways. Add it to `Crew`, run `make test`, and check it with `whaletop --demo --crew <name>`.

## License

By contributing, you agree that your work is released under the MIT license, like the rest of whaletop.
