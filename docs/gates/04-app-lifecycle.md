# Gate 4. App lifecycle, extensions and background work

[Roadmap](../PLAN.md) · [Current handoff](../STATUS.md)

Implement site and app install/remove, fixtures, hook dispatch, model sync and pre/post sync patches, then upgrades. Define the JavaScript SDK and prove tenant isolation before enabling tenant-authored scripts. Add Redis cache, queues, workers, scheduler and workflow execution. Evaluate engines against pinned cases before adoption.

## End-to-end acceptance

Install a sample app with patches and fixtures, upgrade it twice, run scheduled and queued work, and verify retries, site isolation, and failed-patch behavior. Verify a site cannot reach another site's data or capabilities through a script or job.
