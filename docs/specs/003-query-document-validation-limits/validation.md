# 003 — Validation

Date: 2026-12-21
Result: PASS

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestParseRequest/one_result_per_operation_in_order` | PASS |
| AC-2 | `TestParseRequest/malformed_body` | PASS |
| AC-3 | `TestParseRequest/no_operations`, `TestParseRequest/batch_limit` | PASS |
| AC-4 | `TestParseRequest/one_invalid_operation` | PASS |
| AC-5 | `TestParseRequest/malformed_document`, `TestParseRequest/no_selections` | PASS |
| AC-6 | `TestOperationType` | PASS |
| AC-7 | `TestReferences/by_id_and_by_name` | PASS |
| AC-8 | `TestReferences/exactly_one_reference` | PASS |
| AC-9 | `TestReferences/refs_mode` | PASS |
| AC-10 | `TestReferences/unknown_reference` | PASS |
| AC-11 | `TestSelectionShape` | PASS |
| AC-12 | `TestMerge/duplicates_merged_recursively`, `TestMerge/root_with_the_same_arguments` | PASS |
| AC-12a | `TestMerge/root_with_different_arguments` | PASS |
| AC-13 | `TestArguments/allowed_on_root_fields_with_input`, `TestVariables/zero_input_without_arguments` | PASS |
| AC-14 | `TestArguments` (non-root field, fragment spread, root without input) | PASS |
| AC-15 | `TestVariables/missing_variable`, `TestVariables/duplicate_variable`, `TestDirectives/missing_directive_variable` | PASS |
| AC-16 | `TestVariables/input_fails_to_decode` | PASS |
| AC-17 | `TestVariables/unused_variable_ignored` | PASS |
| AC-18 | `TestFragments/expanded_against_the_spread_type` | PASS |
| AC-19 | `TestFragments` (unknown, duplicate, cycle, self cycle) | PASS |
| AC-20 | `TestFragments/unused_fragment_ignored` | PASS |
| AC-21 | `TestDirectives` (include, skip, both, root, spread, nested through spread) | PASS |
| AC-22 | `TestDirectives/all_children_dropped_keeps_an_empty_selection` | PASS |
| AC-23 | `TestLimits/depth`, `TestLimits/depth_through_fragments`, `TestLimits/30_levels_accepted` | PASS |
| AC-24 | `TestLimits/selection_count`, `TestLimits/selection_count_includes_skipped_selections`, `TestLimits/fragment_bomb`, `TestLimits/empty_fragment_chain` | PASS |
| AC-25 | `TestNew/limits`, `TestNew/depth_30_accepted` | PASS |
| AC-26 | `TestCache/hit_reuses_the_validated_document`, `TestVariables/new_variables_on_a_cached_document` | PASS |
| AC-27 | `TestCache/least_recently_used_evicted` | PASS |
| AC-28 | `TestCache/invalid_document_not_stored` | PASS |
| AC-29 | `TestParseConcurrent` (under `-race`, cache smaller than the document set) | PASS |
| AC-30 | `TestSignature` (absent, wrong key, truncated, cached document resent) | PASS |
| AC-31 | `TestSignature` (no key) | PASS |
| AC-32 | `TestParseRequest/error_carries_the_path` | PASS |
| AC-33 | `FuzzParse`, 30 s | PASS |
| AC-34 | `TestNew/plans_built_once`, `TestNew/root_index_by_id` | PASS |

## Code smells
- Blocking: none.
- Warnings:
  - `internal/request/validate.go:86` `selections` and `validate.go:124` `spread` take 6
    parameters, and `validate.go:138` `field` takes 5. They carry the expansion state
    (parent, path, depth, conds, out) down the recursion.
  - `internal/request/cache.go:12` uses `[32]byte` where `[sha256.Size]byte` would name
    the size.

## Gates
- tasks.md: 15/15 ticked (PASS)
- gofmt -l .: empty (PASS)
- go vet ./...: PASS
- staticcheck ./... (v0.8.2 built from the local module cache, `GOTOOLCHAIN=go1.27.5`):
  PASS
- go test -race ./...: PASS
- coverage: 96.7% total (PASS, minimum 90%)
- FuzzParse, 30 s: PASS, 4.5 M executions, no crash
- dependencies: `go list -deps ./...` shows no Gin or Fiber (PASS)
- drift: `internal/request` is internal, so it adds nothing to the public API in
  `docs/syntax.md`; no open deviations (PASS)
- requirements: FR-05, FR-06 (operation type), FR-07, FR-08 (parsing), FR-13, FR-20,
  FR-21, FR-22 and NFR-03, NFR-06, NFR-08 hold (PASS). The FR-22 note about browser
  keys belongs to 005.

## Findings
- none.

## Notes
- AC-16: the test asserts the error names the root field (`Path == ["user"]`), but not
  that the detail repeats the decoder's message; the code puts it there
  (`bind.go:63`).
- AC-30: the constant-time comparison cannot be tested; the code uses `hmac.Equal`
  (`parse.go:81`).
- `parse.go:80` does not check the result of `hash.Hash.Write`. This is not an ignored
  error: the `hash.Hash` contract says Write never returns one.
- `RefsBoth` has no reference besides its declaration. It is the zero value and the
  default mode, which 005 maps from `flatql.RefsBoth`; this is not dead code.
- AC-34 is covered structurally: the plans come from `New`, and `Parse` uses them
  unchanged. The request path decodes with `reflect.Value` but never analyzes a type.
