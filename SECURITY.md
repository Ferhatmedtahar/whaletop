# Security policy

whaletop talks to your Docker Engine, which can control everything on the machine, so security reports matter.

## Reporting a problem

Please don't open a public issue. Report it privately through GitHub instead:
[open a security advisory](https://github.com/Ferhatmedtahar/whaletop/security/advisories/new).

Include what you found, how to reproduce it and what an attacker could do with it. You'll get a reply within a week, and a fix or a plan as soon as possible after that.

## Supported versions

Only the latest release gets security fixes.

## How whaletop handles access

- It only talks to the Docker socket you already have access to. It never asks for extra rights.
- Every action that changes or removes something asks `y / n` first.
- It never deletes folders on your machine, only Docker objects you confirm.
- It sends nothing over the network apart from the Docker API.
