# `routing` — the routing rules engine

The engine that decides which groups a commit goes into, which tags it carries and which gate failures it records. A Rule is one Condition plus actions; Classify runs the configured rules over a commit in order. All, Any and Not combine conditions; every leaf condition lives in `conditions/`.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Services
  classify.service.go            Classify: ordered rules -> a commit's groups, or skip, and each matching rule's step.
Entities
  rule.entity.go                 Rule: its id, a condition and the actions to run when it holds.
Conditions
  all.condition.go               All: holds when every condition holds.
  any.condition.go               Any: holds when at least one condition holds.
  not.condition.go               Not: holds when its condition does not.
Ports
  condition.port.go              Condition: one test a rule applies to a commit.
DTOs
  action.dto.go                  One step a matching rule takes.
  commit.dto.go                  What a condition can see of one commit.
  result.dto.go                  What the rules decided for one commit.
  step.dto.go                    What one matching rule did to one commit.
  ticket.dto.go                  What a condition can see of one ticket.
Enums
  action_kind.enum.go            AddGroup, Skip, Break, Tag or Fail, and each one's config spelling.
Helpers
  regex.go                       ParseRegex: the config's /pattern/flags notation -> Go regexp.
Folders
  conditions/                    Every leaf condition, one file each, and their registry.
Tests
  classify.service_test.go       Rule order, groups, tags, gate failures, skip and break.
  combinators.condition_test.go  All, Any and Not.
  regex_test.go                  Regex notation and its rejections.
```
