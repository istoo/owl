package claudecode

// LetGoIdleClaudeCode ends the Claude Code runs every subscription bridge
// keeps waiting for their conversations' next turns, each one's session
// shelved for that turn as a run let go past idleMost is, and waits for
// them to have exited. It says how many it ended. An update of Claude
// Code by npm on Windows asks it first (agent.UpdateCLI): a run holds the
// package's claude.exe for up to idleLongest, which npm can't remove
// while it runs (EPERM), so the update stopped partway and left
// %APPDATA%\npm without claude.cmd (CLJY on Discord). A run in a turn is
// left to finish it. Set by the gateway's init; nil ends none and says
// zero, as a process with no bridge has none.
var LetGoIdleClaudeCode func() int
