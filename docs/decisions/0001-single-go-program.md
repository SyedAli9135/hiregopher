# 0001: One Go program

**Status:** Accepted, 2026-12-26

## Context
One person runs the app on one computer. It needs a dashboard and background work.

## Decision
Build one Go program with separate internal packages.

## Rejected options
- **Microservices and message queues:** more to run and debug, with no benefit at this size.
- **Cloud hosting:** adds cost and moves private data off the computer.
- **Separate JavaScript frontend:** a second toolchain for a few simple pages.

## Consequences
Installation and debugging stay simple. Background work stops when the computer is off.
Reconsider if the app ever needs to support several users.
