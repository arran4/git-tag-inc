# git-tag-inc

Increments the version number and tags it. (You will need to push)

# Usage

```
./git-tag-inc [--allow-backwards] [--skip-forwards] [major[<n>]] [minor[<n>]] [patch[<n>]] [release[<n>]] [alpha|beta|rc|next[<n>]] [test|uat[<n>]]
--version [--print-version-only]
```

Use `--version` to display build information and credits.
Use `--print-version-only` to output the next version without tagging.

`--mode arraneous` switches to the legacy naming (patch becomes `release`).

Numeric suffixes can be added to any command to set a specific counter. For example,
`test5` produces `-test5`, `rc02` produces `-rc02` and `major3` moves directly to
`v3.0.0`. When a numeric suffix would decrease a counter compared to the previous tag
the command fails unless either `--allow-backwards` is provided or `--skip-forwards`
is used. `--allow-backwards` applies the requested number directly, while
`--skip-forwards` automatically bumps the patch component first so the resulting tag
still increases. For instance, `git-tag-inc --skip-forwards test2` upgrades
`v1.0.0-test3` to `v1.0.1-test2`.

## git-tag-inc then, one or more of:
* `major        => v0.0.1-test1 => v1.0.0`
* `minor        => v0.0.1-test1 => v0.1.0`
* `patch        => v0.0.1-test1 => v0.0.2`
* `release      => v0.0.1-test1 => v0.0.1-test2`
* `release      => v0.0.1 => v0.0.1.1`
* `test         => v0.0.1-test1 => v0.0.1-test2`
* `uat          => v0.0.1-uat1  => v0.0.1-uat2`
* `alpha        => v0.0.1-alpha1 => v0.0.1-alpha2`
* `beta         => v0.0.1-beta1  => v0.0.1-beta2`
* `rc           => v0.0.1-rc1    => v0.0.1-rc2`
* `next         => v0.0.1-next1  => v0.0.1-next2`
* `rc5          => v0.0.1-rc1    => v0.0.1-rc5`
* `major4       => v0.0.1        => v4.0.0`

## Combinations work:
* `patch test   => v0.0.1-test1 => v0.1.0-test1`
* `patch rc2    => v0.1.0-rc4  => v0.1.1-rc2`

## Preventing backwards moves:
* `test1` (when the last tag was `test3`) errors unless `--allow-backwards` is supplied.
* `--skip-forwards test1` turns the same command into `vX.Y.(Z+1)-test1` automatically.

```bash
$ git-tag-inc --allow-backwards test2
# v1.0.0-test3 -> v1.0.0-test2
$ git-tag-inc --skip-forwards test2
# v1.0.0-test3 -> v1.0.1-test2
$ git-tag-inc --allow-backwards major1
# v3.0.0 -> v1.0.0
$ git-tag-inc --skip-forwards release2
# v1.2.3-test3.5 -> v1.2.4.2
```

## Duplications don't:
* `test test    => v0.0.1-test1 => v0.0.1-test2`

# Install

You can use the packages provided. Put them in your `$PATH` or `%path%` depending on OS. You can also use:
```
$ go install github.com/arran4/git-tag-inc
```

# GitHub Action

You can use the [git-tag-inc-action](https://github.com/arran4/git-tag-inc-action) GitHub Action in your workflows.

## Usage

```yaml
name: Example workflow
on: [push]

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Use git-tag-inc Action
        uses: arran4/git-tag-inc-action@v1
        with:
          # Optional: specify an action
          action: 'patch'
```

# Example:

```
$ git-tag-inc.exe test
Largest: v0.0.1-test1
Creating v0.0.1-test2

$ git-tag-inc.exe uat
Largest: v0.0.1-test2
Creating v0.0.1-uat2

$ git-tag-inc.exe uat
Largest: v0.0.1-uat2
Creating v0.0.1-uat3

$ git-tag-inc.exe test
Largest: v0.0.1-uat3
Creating v0.0.1-test4

$ git-tag-inc.exe minor
Largest: v0.0.1-test4
Creating v0.1.0

$ git-tag-inc.exe minor test
Largest: v0.1.0
Creating v0.2.0-test01

$ git-tag-inc.exe minor major test
Largest: v0.2.0-test1
Creating v1.1.0-test01

$ git-tag-inc.exe patch
Largest: v1.1.0-test1
Creating v1.1.1

$ git-tag-inc.exe release
Largest: v1.1.1-test1
Creating v1.1.1-test1.1

$ git-tag-inc.exe --skip-forwards test2
Largest: v1.1.1-test3
Creating v1.1.2-test2
```

## Manual page

The repository contains a pre-built manual at `man/git-tag-inc.1`.
If you install `go-md2man` you can regenerate it from the Markdown source:

```bash
go-md2man -in=man/git-tag-inc.md -out=man/git-tag-inc.1
```

## git-tag-cmp

You can use the included `git-tag-cmp` tool to compare tags or directories containing git repositories.

```bash
$ git-tag-cmp v1.2.3 <= v2.0.0
true

$ git-tag-cmp ../project1-old newer-than ../project1-new
false
```

See the `man/git-tag-cmp.md` manual for the full list of supported operators.

## Release planning and remote preparation

The optional commands below support a stable-based release policy without changing
ordinary local tagging or existing tag naming rules. They work with any configured
Git remote; no hosting-provider API or release publisher is involved.

```sh
git-tag-inc plan-release --remote origin patch rc
git-tag-inc prepare-release --remote origin --branch main --commit "$(git rev-parse HEAD)" minor
git-tag-inc prepare-release --remote origin --branch main --commit "$(git rev-parse HEAD)" --existing-tag v1.2.3
```

The planner reads the remote tag inventory, selects the highest plain stable
version (or v0.0.0), and increments major, minor or patch. An optional alpha,
beta, rc, next, test or uat suffix continues the corresponding counter only
on the intended version line. Naming mode is configurable with `--mode`
(default legacy); ordinary tag increment commands remain unchanged.

Preparation requires an exact full commit hash, matching local HEAD and the
authoritative remote branch. It pushes a single lightweight tag without force,
checks the remote result, and accepts annotated or lightweight recovery tags
only if their peeled target matches that commit. Recovery is explicit and
never creates a missing tag. Use `--dry` to validate without pushing. A remote
must have a single matching fetch and push URL. Git credentials are managed
by the caller. A remote branch can still move after the last check; use a
repository's release serialization and branch protection as appropriate.

Both commands print only the exact tag to standard output on success. The
caller owns build/test validation, release publication and any subsequent
workflow dispatch.

For ordinary local tagging, `--output-tag` prints the exact resulting tag after a successful operation (including dry runs); it does not change the operation itself. `--print-version-only` remains a calculation-only mode.
