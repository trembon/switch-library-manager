// Display helpers for the Compare tab. The comparison itself runs in Go.

export const COMPARE_FILTERS = Object.freeze([
    {value: "all", label: "All"},
    {value: "new", label: "New"},
    {value: "in_library", label: "In library"}
]);

const plural = (count, one, many) => count + " " + (count === 1 ? one : many);

export function compareStatusLabel(status) {
    return status === "in_library" ? "In library" : "New";
}

export function compareFilterCounts(summary) {
    return {
        all: Number(summary?.base_games) || 0,
        new: Number(summary?.new) || 0,
        in_library: Number(summary?.in_library) || 0
    };
}

// One sentence per group, so each count reads on its own.
export function compareSummaryText(summary) {
    const counts = compareFilterCounts(summary);
    const parts = [
        plural(counts.all, "base game", "base games") + " found: " + counts.new + " new, " + counts.in_library + " in library."
    ];
    const ignored = Number(summary?.ignored_updates_dlc) || 0;
    if (ignored) parts.push(plural(ignored, "update/DLC file", "update/DLC files") + " not listed.");
    const skipped = Number(summary?.skipped) || 0;
    if (skipped) parts.push(plural(skipped, "file", "files") + " skipped (unsupported, unreadable or duplicate).");
    return parts.join(" ");
}

export function compareOverlapMessage(overlap) {
    const folder = overlap?.library_folder || "";
    switch (overlap?.kind) {
    case "same":
        return "This is one of your library folders (" + folder + "), so every game in it is already in the library.";
    case "inside":
        return "This folder is inside a library folder (" + folder + "), so its games are already part of the library.";
    case "contains":
        return "This folder contains a library folder (" + folder + "), so the library's own games are included and listed as in library.";
    default:
        return "";
    }
}

export function normalizeCompareFilter(value) {
    return COMPARE_FILTERS.some(filter => filter.value === value) ? value : "all";
}

// Row menu actions: the compared file, and the library copy when there is one.
export function compareRowActions(data) {
    const actions = [];
    if (data?.path) actions.push({type: "show-in-folder", path: data.path, label: "Show in folder"});
    if (data?.status === "in_library" && data.library_path) {
        actions.push({type: "show-in-folder", path: data.library_path, label: "Show library copy in folder"});
    }
    return actions;
}

// Container format plus how it is packaged, e.g. "nsp" or "xci, split".
export function compareTypeText(row) {
    const parts = [row?.format || "unknown"];
    if (row?.is_split) parts.push("split");
    if (row?.multi_content) parts.push("multi-content");
    return parts.join(", ");
}
