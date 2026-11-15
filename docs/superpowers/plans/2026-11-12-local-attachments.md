# Managed Local Attachments Implementation Plan

> **For agentic workers:** Use the OpenSpec tasks and dispatch independent storage, frontend and chunk work with review before completion.

**Goal:** Make local disk uploads validated, private when requested, traceable and recoverable.
**Architecture:** Keep Router -> API -> Service -> Model and the current OSS interface. Extend metadata, add references and keep private paths outside the public root.
**Tech Stack:** Go/Gin/GORM, Vue/Element Plus, existing image libraries.
**Spec:** openspec/changes/local-attachment-management/specs/managed-attachments/spec.md

## Global Constraints

- Preserve unrelated user changes and existing upload-response fixes.
- No commit, push, deployment or migration against a running production database.
- Existing public media URLs remain valid; new private attachments are owner-only.
- Use the explicit API and storage contracts in the change design.

## Review Focus

- Spoofed MIME and oversized bytes must never publish a file.
- Private paths must never be reachable through static routing or a different owner.
- SQL registration failure must not leave a successful object.
- Binding/cleanup must never delete a saved business reference.
- Completion retries must not append or create duplicate managed attachments.

## Execution

Follow the checkbox tasks in openspec/changes/local-attachment-management/tasks.md. Add focused failing tests for each behavior, implement, run those tests, then run integrated checks. Root owns lifecycle/API/business integration; storage, frontend and chunks have separate file ownership. Review results and diff before marking tasks complete.
