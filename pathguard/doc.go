// Package pathguard answers which paths a model's file tools may not change.
//
// Some files belong to the person running the program, not to the model working for them: a policy that decides which features are on.
// A model that could write such a file could widen its own permissions. WriteProtected reports whether a path is one of those files,
// or lies inside one, or is a folder that holds one (so deleting the folder cannot remove it). Reading stays allowed.
//
// File tools call it on every path they are about to write, patch or delete, whatever folders are open. The path is judged after
// symlinks are resolved as far as it exists, so a link into a protected file is seen for what it is, and a file that does not exist
// yet is judged by where it would be.
//
// # Goals
//
//   - One answer, shared by every file tool, so a new tool cannot forget a rule another one has.
//   - Fail closed: a protected path is never reported as free because it does not exist yet.
//
// # Non-goals
//
//   - Credentials: the profiles package guards those, for reading as well as writing.
//   - Stopping a program that runs commands. A shell can write any file its user can; that is a question of which terminal a model
//     is given, not of this check.
//
// # Boundaries
//
// Owns: the list of files the user alone changes, and the test of a path against it.
// Depends on: config-core for where those files are.
// Used by: the file and editor tools of mcp-local.
package pathguard
