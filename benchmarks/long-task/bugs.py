"""Six bugs planted into Snow's own source, each caught by an existing test."""

# The workspace is exported from this commit, so the bugs always apply.
COMMIT = "0181afd"

# (file, original, broken, package, test that fails while the bug is present)
BUGS = [
    ("internal/provider/provider.go",
     "if max > 0 && delay > max {\n\t\treturn max", "if max > 0 && delay > max {\n\t\treturn delay",
     "internal/provider", "TestParseRetryAfterFormsAndBounds"),
    ("internal/tools/builtin/read_window.go",
     "(lineLimit >= 0 && shown >= lineLimit) ||", "(lineLimit >= 0 && shown > lineLimit) ||",
     "internal/tools/builtin", "TestRead_OffsetLimit"),
    ("internal/permission/permission.go",
     '; d == DecisionDeny {\n\t\t\treturn d, true', '; d != "" {\n\t\t\treturn d, true',
     "internal/permission", "TestLegacyBashAllowDoesNotAuthorizeScopedRequest"),
    ("internal/process/output.go",
     "func (r *outputRing) newest(maxBytes int) int64 {",
     "func (r *outputRing) newest(maxBytes int) int64 {\n\tmaxBytes *= 2",
     "internal/process", "TestManagerLogsWaitForExitPatternAndInterrupt"),
    ("internal/tools/builtin/search_ignore.go",
     "if rule.matches(rel, isDir) {\n\t\t\tignored = !rule.negate\n\t\t}\n\t}\n\t// Per-call",
     "if !ignored && rule.matches(rel, isDir) {\n\t\t\tignored = !rule.negate\n\t\t}\n\t}\n\t// Per-call",
     "internal/tools/builtin", "TestSearchHonorsNestedGitignoreNegationHiddenAndBypass"),
    ("internal/tools/builtin/edit.go",
     "if a.ReplaceAll && count > maxReplacements {", "if a.ReplaceAll && count > maxReplacements+1 {",
     "internal/tools/builtin", "TestEditReplaceAllHonorsReplacementLimit"),
]

# What a user would report, in BUGS order: symptoms only, so they must be traced.
REPORTS = [
    "A rate-limited request sometimes leaves Snow sitting for hours.",
    "Asking to see a few lines of a file shows slightly more than asked.",
    "Something approved long ago now runs commands without asking, although they should be asked about.",
    "Checking on a background job after waiting for it shows stale output instead of the latest.",
    "Search results are missing files that the project's ignore rules explicitly keep.",
    "A very large bulk replacement goes through although it is just over the allowed size.",
]
