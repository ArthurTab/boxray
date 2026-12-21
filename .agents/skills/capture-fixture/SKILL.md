---
name: capture-fixture
description: Use when recording command output or config files from a real machine to test a boxray collector. Covers what to capture and how to remove secrets before anything enters the repository.
---

# Capture a fixture

Fixtures are real output with the identifying parts replaced. Invented output hides the quirks that tests exist to catch.

Layout: `.agents/docs/testing.md`.

## 1. Capture outside the repository

Raw output contains secrets. Keep it out of the working tree so that it cannot be committed.

```bash
raw="$(mktemp -d)"
ssh <host> '<the exact command the collector runs>' > "$raw/out.txt"
```

Ask before running anything on a machine, and run only read-only commands. Record the version of the tool: it goes in the fixture's name or a comment in the test.

## 2. Reduce

Keep the smallest input that shows the behaviour: two or three containers, not forty. Keep the odd parts, such as empty lists, `null` and unusual spacing.

## 3. Sanitise

| Found | Replace with |
|---|---|
| Domains | `example.com`, `app.example.com` |
| Public IPv4 | `192.0.2.0/24`, `198.51.100.0/24` |
| Public IPv6 | `2001:db8::/32` |
| User names, machine names | `alice`, `testhost` |
| Container IDs | Repeated digits of the same length |
| Passwords, tokens, keys, hashes | `BOXRAY_TEST_SECRET` |
| Company and project names | `acme`, `myapp` |

Use the same replacement for the same value everywhere, or correlation between files breaks. Private addresses such as `172.18.0.2` can stay.

Do not delete the places where secrets were. Leaving `BOXRAY_TEST_SECRET` there is what proves that the collector drops them.

## 4. Check

Read the files in full before adding them, then search:

```bash
grep -rnEi 'password|passwd|secret|token|apikey|api_key|authorization|BEGIN .*PRIVATE' testdata/
```

Every hit must be a placeholder. The search is a safety net, not a replacement for reading.

## 5. Clean up

Delete the raw directory. If a real secret was ever committed, removing the file is not enough: tell the maintainer so that it can be revoked.
