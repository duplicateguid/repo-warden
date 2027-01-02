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

The commands that you start with a button: build, deploy and validate on a repository's [Golem tab](../repository-detail/), runs across all repositories in the **Fleet Operations** pane, and those of the [clusters](../clusters/) page. Reload the page while one runs, and the Golem tab and the Fleet Operations pane show it again, with all of its output. The clusters page does not, but the command goes on.

If the daemon restarts, the output pauses and then goes on where it was. The command is in the repository's history once it has ended, whether or not a page was open. A repository can have 3 commands that run or wait, and a fourth is refused. In total 10 run at once, and the others wait their turn.

A silent [cantrip](../cantrip-palette/) run from the dashboard on a repository is a job. A detached cantrip is not. One run on **All repositories** is a command of the Fleet Operations pane, so it is one job for them all.

An [agent session](../instructions/#working-with-an-agent) is a job too. It ends when you end it or the agent exits, and has no time limit. A repository can have one, and four can run in all. One more is refused.

A [fix of CVEs](../repository-detail/#security) is a job, with the steps that the Security tab shows. A repository has one at a time, and four can run in all. One more is refused. Cancel it on either page. Dismissing it here leaves the saved fix and its worktree alone: remove those with **Clear & Reset** on the Security tab.

## What You Need

Jobs run in [pueue](https://github.com/Nukesor/pueue) 4.0, so `pueue` and `pueued` have to be on your `PATH`. Arcanum starts a `pueued` of its own when a job first needs it, apart from any queue that you use yourself. Without pueue there are no jobs, and the dashboard works as it did before them. macOS is untested.

The [setup strip](../instructions/#setup) of the Instructions tab says whether pueue is there, has a version that Arcanum can use, and runs or starts with the first job. To do without jobs although pueue is installed, or while it gives trouble, turn off **Background jobs** under [Settings, General](../settings/#general). Jobs that there are go on.

## The Jobs Button

While a job is unfinished, or ended in the last 5 minutes, the bar at the top has a **Jobs** button with a count: the unfinished jobs, or those that have just ended when none is left. It opens a short list of them, with the last job to finish. Select a row to open that job in the Jobs tab. An agent session also has **Open terminal** while it runs, or **Resume** once it has ended, which go to the Familiars page and show it in the terminal there. With the `familiars` aspect off, the list is all there is: its rows lead nowhere.

## The Jobs Tab

The [Familiars](../familiars/) page has a **Jobs** tab between its Sessions and Instructions tabs. It is there when pueue is installed.

| Part | What it shows |
|------|---------------|
| Filter | All jobs, the running and waiting ones, the agent sessions that wait for you, agent sessions and CVE fixes, or those that failed or were interrupted |
| Slots | How many agent sessions and fixes there are, and how many commands and cantrips run, of those that may at once |
| Runtime | The version of pueue and whether its daemon runs, or why jobs cannot run |
| Running and Recent | Each job's kind, name, repository, state and time |
| Details | The selected job's state and steps, what can be done with it, and its output as it comes |

While there are no jobs, the tab says what shows up there.

In the details, **Cancel** stops a job that has not finished, and **Dismiss** removes a finished one with its output. It never touches a worktree.

An agent session has buttons of its own:

| Button | What it does |
|--------|--------------|
| **Open terminal** | Shows the running session in the terminal at the foot of the page, in place of the one shown there |
| **End** | Ends the session |
| **Resume** | Goes on with the conversation of an ended Claude session, as a new job. Copilot sessions cannot be resumed |

What a session prints is in its terminal, not in the details. Agent sessions are also listed on the [Sessions tab](../familiars/#sessions-started-by-arcanum).

A fix of CVEs shows the step it is at. Once done, it links to its draft pull request, or says that nothing changed. **Open the Security tab** leads to the rest of it.

The output is followed live and read again from the start after a reload. The page holds its last 5000 lines. **Open full output** shows them in a larger window, and **Copy** copies them.

The address keeps the filter and the selected job, so you can bookmark them. The list is read again every 3 seconds while a job is unfinished and the page is visible.

## When a Job Ends

A job that you cancelled is not reported.

A command that ran as a job is reported like any other command: in the **Commands** category, and only if it ran for 30 seconds or more.

A cantrip is reported in the **Jobs** category if it failed, was interrupted, or ran for 30 seconds or more. A quick one that succeeds says nothing more.

A fix of CVEs is reported in the **Security** category, as complete or failed, however it ran.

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
