// Package note holds the .backbone/NOTE.md text.
package note

// NoteMD is the exact note, LF line endings.
const NoteMD = "# Backbone: nothing is scanned yet\n" +
	"\n" +
	"Backbone scans only what backbone.config.mts declares. Add at least one\n" +
	"entry to \"directories\" and declare the node types to track in \"nodeTypes\"\n" +
	"(a tracked type or a language primitive such as\n" +
	"\"languagePrimitives.ts.function.exported\").\n"
