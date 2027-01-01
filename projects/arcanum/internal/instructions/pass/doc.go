// Package pass has an agent work on the text of one instruction file in the
// background, and makes a proposal of its answer. The only kind is KindTighten,
// which asks for a shorter text with the same rules.
//
// The text can come from a repository, and may tell the agent to do anything. That
// a model ignores it cannot be enforced, so the agent is given nothing to do harm
// with. ADR 034 has the reasons. These rules hold, each covered by tests of its
// name:
//
//   - A-1, the agent never writes: it has no tools. Its answer is read from its
//     output and handed to proposal.Store.Create, and the user approves it there. An
//     answer that does not parse is an error, shown with the output. See parse.go.
//   - A-2, no network: no tool that fetches or searches, and no MCP server. The CLI
//     itself does reach its model. The flags and variables are in agentcli
//     (CLI.ToollessArgv, CLI.ToollessEnv), and the CLI runs in an empty directory of
//     its own. See workdir.go.
//   - A-3, the file's text is data: it comes after the instructions, between two
//     lines with a random number that it does not contain, on standard input. Only
//     what instructions.File.Read serves is sent. See prompt.go.
//   - A-4, a pass is for a single file.
//   - A-5, bounded: one pass at a time, a deadline, and limits for what goes in and
//     comes out. It can be cancelled. The last pass is kept in memory with the end
//     of its output, until Forget.
//   - A-6, nothing is sent without a click: Start is called only for a request of
//     the user's, on one target.
//
// Entry points: New, Runner.Start, Runner.Current, Runner.Cancel and Runner.Forget.
package pass
