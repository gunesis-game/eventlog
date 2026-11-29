# Coding Standard

## Purpose

This coding standard establishes consistent expectations for code organization, naming, implementation, and maintainability. It applies across the project and must be interpreted according to the language, framework, and tooling used by the project.

## Architectural Alignment

Code organization, naming, and implementation must align with the architecture defined in [`docs/project/architecture.md`](../project/architecture.md).

- Architectural decisions determine structural boundaries, responsibilities, dependencies, and placement of code units.
- Coding standards govern consistency and quality of implementation within those boundaries; they must not introduce architectural decisions independently.
- New code must follow the established architecture unless an architectural change is intentionally approved and documented.
- Implementation must not disguise an architectural change as an ordinary code change. Where implementation requires a deviation from established architecture, the architectural documentation must be addressed accordingly.
- Language and framework conventions remain applicable, provided they do not conflict with the project's documented architecture or standards.

## Code Structure and File Ownership

### Principle

Code must be organized into clearly named, cohesive, maintainable units. Each file must have an identifiable primary code unit and responsibility.

### Rules

1. **One primary code unit per file.** A file must not contain multiple independent classes, types, modules, or equivalent primary code units.
2. **Filename alignment.** The file name must correspond to and clearly identify its primary code unit. Where the language supports classes, the filename must match the class name using the language's established convention.
3. **No class splitting.** A class must not be distributed across multiple files unless the language, framework, or tooling explicitly requires or conventionally supports that mechanism. Any such exception must be documented.
4. **No class aggregation.** Multiple independent classes must not be combined in one file for convenience.
5. **Cohesive ownership.** Methods, functions, and related implementation details must remain with the code unit responsible for their behavior.
6. **Single responsibility.** Each code unit must have a clear responsibility. Independent or unrelated responsibilities must be separated into distinct code units and files.
7. **Language-aware application.** These rules must be interpreted according to the language and ecosystem. In languages without classes, apply the same principles to the equivalent primary code unit (such as a module, function, script, or named type).
8. **Explicit exceptions.** Deviations must be justified by language, framework, tooling, or architectural requirements—not convenience alone.
9. **Test files.** A test file's primary code unit is the test suite for one production unit. The test doubles and fixtures that suite uses may live in the same file, within the limits of the [Testing Standard](testing.md#test-doubles-and-test-only-code).

## No Speculative Production Code

- **Interfaces require multiple implementations.** Do not introduce an interface unless at least two concrete production implementations exist for it. Prefer concrete types when there is only one implementation. Mocking, dependency injection, testing convenience, and hypothetical extensibility are not reasons to introduce an interface; test doubles do not count as production implementations.
- Production interfaces, capabilities, and endpoints must have a production implementation and a production caller in the same change, or an approved decision ID that records the planned implementation.
- The decision-ID exception covers only the production code's existence. It never permits a test double to be the only implementation of that interface, capability, or endpoint, or a test to count as covering it; the [Testing Standard](testing.md#test-doubles-and-test-only-code) governs tests and wins where the two differ. Until the planned implementation lands, the capability is recorded as not built.
- Code used only by tests is test code and lives in test files. A production type or method must not exist only so that a test can exercise it.

## Comments

Code files hold code. Explanations live in markdown documentation, where they are reviewed, linked, and kept current with the specification.

- **No explanatory comments.** Code files (Go sources, tests, and scripts) must not contain comments that explain, describe, or annotate the code. This includes doc comments on exported and unexported identifiers, package comments, inline and trailing comments, commented-out code, and Python docstrings.
- **Allowed: references to markdown documentation.** A comment may consist only of a repository-relative path to a markdown file, optionally with a heading anchor, on a line of its own: `// docs/code/storage.md#storego` in Go, `# docs/code/scripts.md#check-test-idssh` in scripts. The document and the heading must exist.
- **Allowed: test and benchmark ID lines.** The one-line doc comment of a test or benchmark function holds only the acceptance, benchmark, and decision IDs it verifies, in the format of [testing-strategy.md](../project/testing-strategy.md#test-traceability): `// MD-07, MD-08, D-058`. The IDs refer to the documents that define them.
- **Allowed: tool directives.** Lines the toolchain reads as instructions, not prose: Go's `//go:` directives (such as `//go:build` and `//go:embed`) and a script's first-line `#!` interpreter line.
- **Where the explanation goes.** What a comment would have said is written in the documentation instead: design, contracts, and decisions in the owning specification under `docs/project/`; how a particular file or function works, and why, in the code notes under [`docs/code/`](../code/), one document per package with one section per file. Each file with notes carries one reference line to its section, placed above its `package` clause and separated from it by a blank line, so that it is not a package doc comment (Go), or after its `#!` line (scripts).
- **Keep them in step.** A change to code updates its code notes in the same commit, and a renamed or moved file updates its reference and its section heading.
- **Enforced.** `go run ./scripts/checkcomments` fails on any other comment; it is a blocking CI step ([testing-strategy.md](../project/testing-strategy.md#comment-check)).

## Naming

- Names must clearly communicate the responsibility or purpose of the code unit or member.
- File and primary code-unit names must correspond, following the language's conventional casing and naming rules.
- Naming conventions must be applied consistently within the project and must respect the language and framework idioms.
- Avoid vague or catch-all names such as `Utils`, `Helpers`, `Common`, or `Misc` unless their scope and purpose are clearly justified by the architecture.
- Methods and functions should use names that communicate the action or behavior they provide. Use verbs where appropriate.
- Avoid context-free names such as `DoWork`, `Process`, `Handle`, `Execute`, `GetData`, or `Check` when a more specific name can express intent.
- When a code unit is renamed, update its filename and all relevant references, imports, registrations, and documentation.
- Naming and placement decisions must be consistent with `docs/project/architecture.md`.

## Class and Code-Unit Responsibility

- Each class or equivalent code unit must have a coherent, clearly defined responsibility.
- A code unit must not become a container for unrelated functionality.
- Responsibilities should be separated when doing so improves cohesion, reduces coupling, or clarifies ownership.
- Do not create additional code units solely to meet arbitrary size or line-count targets. Split based on responsibility, cohesion, coupling, and clarity.
- Avoid oversized units that accumulate unrelated responsibilities or become difficult to understand, test, or maintain.

## Methods and Functions

- Methods and functions must have a clear, focused purpose.
- Keep behavior close to the code unit that owns it, consistent with the architecture.
- Avoid unnecessarily long methods that combine unrelated steps or responsibilities.
- Prefer clear, direct control flow over clever or unnecessarily complex implementations.
- Avoid hidden side effects; behavior and dependencies should be understandable from the implementation and its interface.
- Extract methods or functions when doing so meaningfully improves clarity, reuse, or testability—not merely to reduce line count.

## Callback Functions

- Avoid inline callback arrow functions (for example, `items.map(item => ...)`) when a named function or method can be used instead.
- Prefer named functions or methods for callbacks to improve readability, reuse, debugging, and testability.
- Keep callback bodies simple and declarative. If a callback contains branching, multiple operations, or meaningful business logic, extract it into a named function.
- Use inline arrow callbacks only when they are genuinely trivial and the surrounding code remains clear; do not use them as a substitute for named, reusable behavior.
- Apply this standard in languages and frameworks that support callback-style arrow functions, while respecting documented language-specific requirements.

## Braces and Block Formatting

- In languages that use braces to define blocks, always use braces for function, method, control-flow, and other block statements.
- Prefer explicit braces even when the language allows a single-line statement without braces.
- Do not place an entire block or an empty block on the same line as its opening brace. Use a multi-line format, including for empty blocks.

**Preferred:**
```
name() {
}
```

**Avoid:**
```
name() {}
```

- Keep the opening brace on the declaration or statement line, and place the closing brace on its own line.
- Apply the convention consistently, while respecting unavoidable language or formatter requirements.

## Exceptions and Language-Specific Conventions

- Language, framework, and tooling requirements may necessitate supporting declarations or special file structures.
- Exceptions must be narrowly scoped, idiomatic, and consistent with the architectural intent.
- Exceptions must not be used as a loophole to combine unrelated code units or split a code unit without a justified requirement.
- Where a language or framework imposes a required structure, follow that structure and document any meaningful deviation from the baseline standards.

## Consistency and Maintenance

- Follow established project conventions rather than introducing competing styles without a clear need.
- Changes must preserve or improve clarity, cohesion, and maintainability.
- When standards or architectural conventions need to change, update the governing documentation instead of relying on undocumented local practices.
