// Package eventlog is the event model of rig task logs: the Event and its
// payload types, Fold into a Task with its Findings and Notes, Merge of two
// logs, finding dedupe, and the feed Cursor.
//
// # Compatibility promise
//
// The log format is a compatibility promise. Writers and readers of
// different versions share the same logs, so a change that alters how an
// existing event folds, or the JSON of Event, Task, Finding or Note, is a
// breaking change and needs a new major version. New event kinds and new
// optional fields are additive; a reader skips a version or kind it does not
// know. The golden files in testdata pin the JSON.
//
// # Token usage
//
// A usage event holds a running total of tokens per source, session, agent and
// model. A later event in log order with the same four replaces the record,
// even with lower counts, so reporting the same work twice does not count it
// twice. A reader older than v0.6.0 counts each usage event as skipped, so
// write none to a shared log until every reader is upgraded.
package eventlog
