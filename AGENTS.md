# models

neozp's package for sqlc-generated database models.

- Read [docs/roadmap.md](docs/roadmap.md), then the newest entry of
  [docs/status.md](docs/status.md). The design is
  [ADR 0001](docs/adr/0001-models-on-sqlc.md);
  [docs/brief.md](docs/brief.md) is the history before it.
- Claude owns this repository until v1.0.0, on the terms of
  [docs/ownership.md](docs/ownership.md) (delegated 2026-11-14). API design
  and the interface freeze are epistemer's.
- Load the `genx` skill before touching a manifest, a metafile or a labels
  file, and the `i18n` and `cfgx` skills when the work uses them.
- zp (`/home/epistemer/zp`) is private and read-only. Never run a
  generator inside it, and keep its schema, table names and enum names out
  of this repository, which is public. `codegen_request.json` is ignored by
  git for that reason.
- Every working session adds an entry to docs/status.md.

## Skills

- This package's skill is `models` and neozp's design rules are the `neozp` skill: `.claude/skills/<name>/SKILL.md` for Claude Code, with identical copies at `.agents/skills/<name>/SKILL.md` for Gemini and agy. Read both before you write or review code here.
- Update this package's skill in the same pull request as any exported API change, in both copies, and add each new release tag to its line "Release tags this skill is written for:". CI fails otherwise (neozp's `tools/agents/check`); before pushing a tag, run `<neozp checkout>/tools/agents/check -release <tag> .` from this repository.
- `.claude/skills/neozp/`, `.agents/skills/neozp/` and `.agents/rules/neozp.md` are vendored from epistemer/neozp with its `tools/skills/sync`: change them there.
- The skills of the neozp packages this one uses are in their own repositories: [genx](https://github.com/epistemer/genx/blob/main/.claude/skills/genx/SKILL.md), [i18n](https://github.com/epistemer/i18n/blob/main/.claude/skills/i18n/SKILL.md). Read the ones your change touches.

@.agents/rules/neozp.md
