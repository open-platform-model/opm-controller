# Proposal

## Why

A controller that stops keeps its leader lease, so the next pod waits until the lease expires. An upgrade or a roll back then has about 20 seconds with no active controller (issue 381).

## What Changes

- The controller gives up its lease when it stops, after its reconcilers have returned.

The first upgrade from a version without this change still has the gap, because the pod that stops needs the change.
