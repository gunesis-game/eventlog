# Test traceability backlog

Tests that do not yet name the acceptance scenario they verify, as the [Testing Standard](../standards/testing.md#obligations-for-every-test) requires and [testing-strategy.md](testing-strategy.md#test-traceability) defines. `scripts/check-test-ids.sh` enforces this list in CI: a non-compliant test missing from it fails the check, and so does an entry for a test that now complies or no longer exists.

**Rule for this list:** entries are only removed, never added. A new or changed test must comply. The only exception is a new test for a planned scenario that acceptance.md does not yet define; add it here classified as *Missing coverage* in the same commit that adds the test, and add the scenario before the feature is called built.

**End condition:** the list is empty. It was emptied on 2026-11-28: every test now names its acceptance ID. Keep this file so the check and its rule stay in place; the exception above is the only way an entry may return.

**Classifications:**

- *Traced in acceptance.md*: acceptance.md already names this test for a scenario; add that ID to the test's comment.
- *Missing coverage*: the behavior has no scenario; add one to acceptance.md.
- *Unclassified*: written before the rule (2026-11-28); classify it when the test or its component is next changed.

| File | Test | Classification |
|---|---|---|
