+++
title = "Background Jobs"
description = "Work that goes on when the page is closed or the daemon restarts, and how you hear that it ended."
icon = "pending_actions"
draft = false
toc = true
weight = 154
tags = ["dashboard", "jobs", "notifications"]
+++

A background job is work that runs outside the daemon. It goes on when you reload or close the page, and when the daemon restarts or updates itself. It does not survive a reboot.

## What Runs as a Job

A silent [cantrip](../cantrip-palette/) run from the dashboard is a job, one for each repository. A detached cantrip is not.

## What You Need

Jobs run in [pueue](https://github.com/Nukesor/pueue) 4.0, so `pueue` and `pueued` have to be on your `PATH`. Arcanum starts a `pueued` of its own when a job first needs it, apart from any queue that you use yourself. Without pueue there are no jobs, and the dashboard works as it did before them. macOS is untested.

## When a Job Ends

A job that you cancelled is not reported.

A command that ran as a job is reported like any other command: in the **Commands** category, and only if it ran for 30 seconds or more.

A cantrip is reported in the **Jobs** category if it failed, was interrupted, or ran for 30 seconds or more. A quick one that succeeds says nothing more.

Every other kind of job is reported in the **Jobs** category however it ended:

| Notification | Meaning |
|--------------|---------|
| Job done | It succeeded |
| Job failed | It ended with an error |
| Job interrupted | It was stopped, or vanished, without anyone asking, as by a logout or a reboot |

A job that ended while the daemon was not running is reported when it starts again, once. To hear less, change the category in [Settings → Notifications](../settings/) or see [Notifications](../../configuration/notifications/).

## Output

The output of a job is kept with it: standard output and standard error, in one. A finished job and its output are kept for 14 days, and no more than the last 200 are. **The size of an output has no limit**, so a job that prints without end fills the disk until it is stopped.

The [API](../../api-reference/jobs/) lists jobs, streams their output, and cancels and removes them.
