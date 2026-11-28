# Testing Standard

## Purpose and authority

This standard defines the minimum engineering expectations for designing, selecting, executing, and evidencing tests. The project-specific [testing strategy](../project/testing-strategy.md) defines the actual suites, commands, architecture-to-test relationships, environments, and gates.

Testing is a design and engineering activity, not a final phase added after implementation. Test design begins with the requirements and evolves with the implementation.

## Core principles

- Tests must verify observable behavior and meaningful contracts, not merely mirror implementation details.
- Prefer deterministic, repeatable, isolated tests with explicit setup and cleanup.
- Make failures diagnosable: identify the behavior, component, inputs, and relevant environment.
- Keep test data controlled and representative; avoid hidden dependence on external mutable services or wall-clock timing.
- Test public interfaces and component boundaries, including compatibility and error behavior where relevant.
- Avoid redundant tests that add maintenance cost without meaningful additional confidence.
- Do not weaken or skip required checks merely to obtain a green result. Record justified exclusions in the project strategy and obtain approval where they change an accepted quality gate.

## Test design and levels

Projects select applicable test levels and define their purpose and boundaries. Common levels include:

- **Unit/component:** focused behavior within one component, using controlled collaborators.
- **Contract/interface:** compatibility and behavioral guarantees at public or internal boundaries.
- **Integration:** interactions among components, infrastructure, persistence, or external systems.
- **End-to-end/system:** important user-visible or system-wide workflows.
- **Regression:** retained coverage for previously fixed defects and critical behavior.
- **Platform/compatibility:** supported runtime, operating system, architecture, or dependency combinations.
- **Property/fuzz/stress:** broad input spaces, invariants, robustness, and load-sensitive behavior where applicable.

The project strategy must identify which levels apply, what each suite covers, and what is intentionally out of scope. A test's label alone does not establish its coverage.

## Architecture-aware test partitioning

A project must document its architectural components, dependencies, public contracts, and the tests that protect them. Use that map to select focused feedback:

1. A change isolated to one component runs that component's focused tests.
2. Changes affecting a component boundary run the relevant contract and integration tests.
3. Changes to a shared foundation, public interface, or cross-cutting behavior run tests for all affected downstream dependants and consumers.
4. Cross-component changes run the affected integration and end-to-end paths.
5. Unrelated suites need not run on every iteration, provided the selection rationale is documented and the full required suite remains a mandatory gate.

Selection must be based on known architectural impact, not solely on changed file paths or directory naming. When impact cannot be established confidently, broaden the selection or run the full relevant suite.

## Feedback tiers and gates

The project strategy must define explicit feedback tiers, their triggers, suites, expected duration, and blocking behavior. At minimum:

- **Fast feedback:** changed component, directly affected dependants, and relevant interface/contract tests. Run on each meaningful implementation iteration.
- **Integration feedback:** affected component boundaries and important end-to-end paths. Run when boundary or cross-component impact warrants it and at defined integration checkpoints.
- **Full verification:** all required test levels, supported platform checks, regression suites, and other required quality checks. This is mandatory before a change is considered complete.

A green fast-feedback result does not replace integration checks or full verification. A skipped, cancelled, missing, or still-running required check is not a pass. Failed required feedback blocks progression until diagnosed and resolved or explicitly handled through an approved exception.

## Test quality

The project strategy must address, where applicable:

- Test naming, organization, ownership, and traceability to requirements or contracts.
- Isolation, fixtures, test data lifecycle, cleanup, and safe parallel execution.
- Determinism, time/randomness control, retries, flakiness detection, and quarantine policy.
- Mocks, fakes, simulators, and real dependencies: use the least coupled approach that still verifies the required behavior.
- Security-sensitive, boundary, invalid-input, concurrency, cancellation, and failure-path coverage.
- Coverage metrics as diagnostic signals; coverage percentages are not substitutes for behavioral adequacy.
- Test environment reproducibility and dependency/version control.

Flaky tests must be investigated and corrected; repeated retries must not conceal instability. Any temporary quarantine needs an owner, rationale, and removal condition.

## Obligations for every test

The rest of this standard tells the project strategy what to define. This section applies directly to every individual test and to every change that adds or alters one. Authors check their tests against it, and reviewers check every test in a change against it. Each rule is a "must": breaking one is a blocking finding, never a nit, and an approved decision cannot waive it unless the decision names the rule and says why.

These rules apply to existing tests as well as new ones. When a rule is introduced or tightened, the project strategy must record the existing tests that do not yet comply as a tracked backlog with an end condition, and must enforce that the backlog does not grow. A test on the backlog is a known violation, not a compliant test.

### Traceability

- Every test names the requirement or acceptance ID it verifies, in the format the project strategy defines. A decision ID alone does not satisfy this rule.
- A test with no ID either reveals missing coverage in the acceptance matrix or is out of scope, and the author must say which. Missing coverage is closed by adding the scenario; an out-of-scope test is removed.
- The project strategy must make this rule machine-checkable and run the check as a blocking gate.

### Coverage of each behavior

A test suite for a behavior covers more than its success path. For each behavior a change adds or alters, the tests must cover, where they apply: invalid input, every distinct failure and error result, the end of a stream or resource, cancellation, concurrency, and security-sensitive paths such as missing or wrong credentials. A path left untested must be named in the change's report with the reason.

### Test doubles and test-only code

Tests verify the product. They must not supply the product behavior they claim to verify.

- A test double may replace a collaborator only when that collaborator has a production implementation. An approved decision that plans a collaborator does not make a test double acceptable on its own: until the production implementation exists, the capability is not built, and a test whose subject would otherwise be only the double must not be counted as covering it.
- Tests must never be the only implementation of a production interface, capability, or endpoint. Where the rule above and any other text disagree, this sentence wins.
- A test double contains only the control needed to drive the test: canned responses, recorded calls, injected faults, or a controlled clock. Behavior that a product component should own belongs in that component.
- When a test needs behavior the product lacks, implement it in production code or stop and report the gap. Never satisfy a test by adding that behavior to test code.

### Evidence in commits

A commit whose message claims a test or verification ("Test …", "Verify …") must contain that test or the recorded result. A commit that changes no files is not evidence of anything.

### Changes made with the code

Tests, acceptance scenarios, suite locations, and benchmarks change in the same commit as the code. The project's list of what must change is in the [README's "What must change with the code"](../../README.md#what-must-change-with-the-code); a test change is incomplete until every item there that applies is done.

## Evidence and reporting

Every reported test result must identify the exact commit SHA, workflow/run or local command, selected suites, environment where material, result, and relevant failure evidence. Distinguish passed, failed, skipped, cancelled, not triggered, inaccessible, and not run. A workflow being triggered or a commit being accepted is not evidence of success.

For CI, inspect the actual run and relevant jobs, steps, logs, and artifacts. Confirm that the run tested the exact revision under discussion. If a workflow tests a different SHA, it is not evidence for the current revision.

## Project strategy and exceptions

Before implementation begins, the project testing strategy must be approved. It records the project's architecture-to-test map, suite definitions, tiers, triggers, commands, environments, CI workflows, required gates, and justified exclusions. If the project has no meaningful applicability for a test level, document why rather than silently omitting it.

Changes to required coverage, suite selection, or blocking gates are material quality-policy decisions and must be approved and recorded through the project's decision process.
