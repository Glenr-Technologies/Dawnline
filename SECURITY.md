# Security policy

## Reporting a vulnerability

Please don't open a public issue. Report it privately through GitHub:
**Security**, **Report a vulnerability** on this repository.

Include what you found, how to reproduce it, and what an attacker could do
with it. We will confirm we received it within 3 working days, keep you
posted, and credit you in the release notes unless you'd rather not be.

Please give us time to release a fix before you talk about it in public.

## What counts

Anything that breaks one of these is a serious bug:

- A customer can see or change another org's data.
- A customer can see internal notes or AI drafts.
- AI-written text reaches a customer without a person approving it.
- An AI agent can read outside its scope.
- An event or email carries ticket text it shouldn't.

Also: authentication or session flaws, token leaks, CSRF, XSS, SSRF, SQL
injection and privilege escalation.

Out of scope: problems that need an admin to configure something unsafe on
purpose, missing hardening on a `DEV_MODE=true` installation, and reports
from automated scanners with no working example.

## Supported versions

We fix security issues in the latest release. Upgrade to get the fix.
