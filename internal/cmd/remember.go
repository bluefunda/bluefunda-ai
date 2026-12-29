package cmd

// rememberedNotePrefix starts the system message a /remember note becomes in
// the running session.
const rememberedNotePrefix = "The user asked you to remember (saved with /remember): "

// addRememberedNote gives the running session a note saved with /remember: a
// system message at the end of history, so the model has it from the next
// request on. It is appended rather than put with the leading context so the
// positions /rewind keeps stay valid. Saved sessions drop system messages on
// resume and new sessions read the note from the notes file, so it is never
// loaded twice.
func addRememberedNote(history []codeMessage, note string) []codeMessage {
	return append(history, codeMessage{Role: "system", Content: rememberedNotePrefix + note})
}
