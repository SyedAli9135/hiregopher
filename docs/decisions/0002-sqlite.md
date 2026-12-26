# 0002: SQLite for storage

**Status:** Accepted, 2026-12-26

## Context
The app stores thousands of jobs, drafts and status changes for one user.

## Decision
Use one SQLite file, with migrations stored in the program.

## Rejected options
- **PostgreSQL:** reliable, but needs a server to install and maintain.
- **JSON files:** simple at first, but weak for searching, relations and safe updates.

## Consequences
Setup and backups are easy. Only one write can happen at a time, which is enough here.
The Go driver is chosen in milestone 1. A pure Go driver is preferred for easier builds.
