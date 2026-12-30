// The reading order of the documentation: a page uses only what the pages
// above it explain. See CLAUDE.md in this folder before you change it.
const section = (label, items) => ({ type: "category", label, collapsible: false, items });

export default {
  docs: [
    "index",
    section("Get started", ["install", "quickstart"]),
    section("Concepts", ["how-it-works", "terms"]),
    section("Choose and group commits", ["configuration", "range", "routing", "already-shipped"]),
    section("Add Jira", ["jira", "release-list"]),
    section("Change the output", ["output", "links", "templates", "template-examples", "test-template", "render"]),
    section("Automate", ["overrides", "ci-gate", "github-actions"]),
    section("Reference", ["cli", "config-keys", "json-output"]),
  ],
};
