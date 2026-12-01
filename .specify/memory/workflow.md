# Spec Kit command choice

Which path to run. Constitution v1.3.0 Delivery Workflow is the rule;
this table is the lookup. Do not invent a new numbered spec or a new
bug slug to satisfy a template.

## Pick a path

| What you have | Do this | Do not |
|---|---|---|
| New command, casino, game, protocol, or session lifecycle | `/speckit-specify` → `/speckit-plan` → `/speckit-tasks` → `/speckit-implement` | Assess first unless the idea might be killed |
| Follow-up inside an existing feature (same command, extra flag, spec gap) | Edit that feature's `spec.md` and `tasks.md` (and `plan.md` if design changes), then `/speckit-implement` | Open `specs/NNN-…` |
| Defect, test failure, CI break, operator-visible bug | Bug loop on **one** slug (below) | A new feature spec; a second `.specify/bugs/<slug>/`; `-2`/`-3` folders |
| Idea that might be killed or still needs evidence | `/speckit-assess-intake` … `/speckit-assess-decide`; specify only on **go** | Assess a change already decided |
| Docs, comments, skills, constitution, CI that operators cannot see | Edit the files | A spec, plan, tasks, or bug folder |

A merge of product behavior MUST cite a spec scenario, task id, or bug slug.

## Bug loop (one assessment)

One directory, one assessment, until `verified`. The living document is
`.specify/bugs/<slug>/assessment.md`.

1. **Find or create the slug.** Reuse an existing directory when the
   symptom, failing test, error string, or operator report already has
   an assessment. If the given slug ends in `-<digits>` and the stem
   directory exists, use the stem. Never append `-2`, `-3`, or a date
   to avoid a collision.
2. **Assess once.** If `assessment.md` does not exist, write it. If it
   exists, **append** `## Loop N` (N = 1 + existing Loop headings) with
   new evidence, the updated hypothesis, and the updated remediation.
   Do not replace the original body. Do not open another bug folder.
3. **Fix** (`/speckit-bug-fix` on that slug). If `fix.md` exists, append
   a matching `## Loop N` section. If the hypothesis was wrong, append
   that to `assessment.md` in the same run, then keep fixing. Do not
   start `/speckit-bug-assess` as a new slug.
4. **Test** (`/speckit-bug-test` on that slug). If `test.md` exists,
   append `## Loop N`.
5. **If result is not `verified`:** append evidence to `assessment.md`
   as the next `## Loop N`, then go to step 3 on the **same** slug.
6. **Stop** when the latest test result is `verified`. Set assessment
   **Status** to `verified`.

Do not run `/speckit-specify` to address a defect. A new feature spec is
allowed only when the fix is new operator-visible behavior that no
existing spec covers — and that is a separate feature path, not a
continuation of the bug loop.

## Optional commands (not defaults)

| Command | Run when | Skip when |
|---|---|---|
| `/speckit-clarify` | Spec still has `[NEEDS CLARIFICATION]` | Spec is already decided |
| `/speckit-checklist` | A review asked for a feature-specific checklist | Routine feature work |
| `/speckit-analyze` | Spec, plan, and tasks may disagree | They already match |
| `/speckit-converge` | After implement, remaining gaps are suspected | As a closing ritual |

Assess stages after intake are also skippable: `define` is enough when
the problem is already clear; `research`/`shape` only when evidence or
options are actually missing.

## Plan artifacts to skip

`/speckit-plan` MUST NOT add empty design files:

| File | Write only if |
|---|---|
| `research.md` | Alternatives or unknowns need a recorded decision |
| `data-model.md` | Entities or registry fields change |
| `contracts/*` | Operator, socket, or binding interface is new or changed (one file per interface) |
| `quickstart.md` | Default tests do not already prove the feature |

Otherwise put the choice in the plan Technical Context.
