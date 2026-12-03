import assert from "node:assert/strict";
import test from "node:test";
import {
    COMPARE_FILTERS,
    compareFilterCounts,
    compareOverlapMessage,
    compareRowActions,
    compareStatusLabel,
    compareSummaryText,
    compareTypeText,
    normalizeCompareFilter,
} from "../frontend/compare_folder.js";

test("summary counts base games and mentions ignored and skipped files only when present", () => {
    assert.equal(compareSummaryText({base_games: 3, new: 2, in_library: 1, ignored_updates_dlc: 0, skipped: 0}),
        "3 base games found: 2 new, 1 in library.");
    assert.equal(compareSummaryText({base_games: 1, new: 1, in_library: 0, ignored_updates_dlc: 1, skipped: 1}),
        "1 base game found: 1 new, 0 in library. 1 update/DLC file not listed. 1 file skipped (unsupported, unreadable or duplicate).");
    assert.equal(compareSummaryText({base_games: 0, new: 0, in_library: 0, ignored_updates_dlc: 4, skipped: 2}),
        "0 base games found: 0 new, 0 in library. 4 update/DLC files not listed. 2 files skipped (unsupported, unreadable or duplicate).");
    assert.equal(compareSummaryText(undefined), "0 base games found: 0 new, 0 in library.");
});

test("filters count rows and fall back to all for unknown values", () => {
    assert.deepEqual(COMPARE_FILTERS.map(filter => filter.value), ["all", "new", "in_library"]);
    assert.deepEqual(compareFilterCounts({base_games: 5, new: 3, in_library: 2}), {all: 5, new: 3, in_library: 2});
    assert.deepEqual(compareFilterCounts(null), {all: 0, new: 0, in_library: 0});
    for (const value of ["all", "new", "in_library"]) assert.equal(normalizeCompareFilter(value), value);
    for (const value of [undefined, "", "missing", "ALL"]) assert.equal(normalizeCompareFilter(value), "all");
});

test("status labels, type text and overlap messages", () => {
    assert.equal(compareStatusLabel("in_library"), "In library");
    assert.equal(compareStatusLabel("new"), "New");
    assert.equal(compareTypeText({format: "nsp"}), "nsp");
    assert.equal(compareTypeText({format: "xci", is_split: true, multi_content: true}), "xci, split, multi-content");
    assert.equal(compareTypeText({format: ""}), "unknown");
    assert.match(compareOverlapMessage({kind: "same", library_folder: "/lib"}), /one of your library folders \(\/lib\)/);
    assert.match(compareOverlapMessage({kind: "inside", library_folder: "/lib"}), /inside a library folder \(\/lib\)/);
    assert.match(compareOverlapMessage({kind: "contains", library_folder: "/lib/a"}), /contains a library folder \(\/lib\/a\)/);
    assert.equal(compareOverlapMessage({kind: "other"}), "");
});

test("row actions show the compared file and, for owned games, the library copy", () => {
    assert.deepEqual(compareRowActions({status: "new", path: "/dl/a.nsp", library_path: ""}),
        [{type: "show-in-folder", path: "/dl/a.nsp", label: "Show in folder"}]);
    assert.deepEqual(compareRowActions({status: "in_library", path: "C:\\dl\\b.xci", library_path: "C:\\lib\\b.nsp"}), [
        {type: "show-in-folder", path: "C:\\dl\\b.xci", label: "Show in folder"},
        {type: "show-in-folder", path: "C:\\lib\\b.nsp", label: "Show library copy in folder"}
    ]);
    assert.deepEqual(compareRowActions({status: "in_library", path: ""}), []);
    assert.deepEqual(compareRowActions(undefined), []);
});
