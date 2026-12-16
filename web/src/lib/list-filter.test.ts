import { afterEach, describe, expect, it } from "vitest";
import {
  DEFAULT_LIST_FILTER,
  getStoredListFilter,
  isDefaultListFilter,
  listFilterQuery,
  listFilterStorageKey,
  setStoredListFilter,
} from "./list-filter";

afterEach(() => window.localStorage.clear());

describe("list-filter", () => {
  it("maps active time options to active_within and defaults to hiding run sessions", () => {
    expect(listFilterQuery(DEFAULT_LIST_FILTER)).toEqual({ active_within: "72h", hide_run: true });
    expect(listFilterQuery({ ...DEFAULT_LIST_FILTER, activeWithin: "7d" })).toEqual({ active_within: "168h", hide_run: true });
    expect(listFilterQuery({ ...DEFAULT_LIST_FILTER, activeWithin: "30d" })).toEqual({ active_within: "720h", hide_run: true });
    expect(listFilterQuery({ ...DEFAULT_LIST_FILTER, activeWithin: "all", showRun: true })).toEqual({
      active_within: undefined,
      hide_run: undefined,
    });
    expect(isDefaultListFilter(DEFAULT_LIST_FILTER)).toBe(true);
    expect(isDefaultListFilter({ ...DEFAULT_LIST_FILTER, showRun: true })).toBe(false);
  });

  it("stores the filter per port and falls back to defaults for missing or invalid fields", () => {
    expect(listFilterStorageKey("4100")).not.toBe(listFilterStorageKey("4200"));
    setStoredListFilter({ ...DEFAULT_LIST_FILTER, activeWithin: "7d", onlyErrors: true }, "4100");
    expect(getStoredListFilter("4100")).toEqual({ ...DEFAULT_LIST_FILTER, activeWithin: "7d", onlyErrors: true });
    // 其他端口仍是默认值
    expect(getStoredListFilter("4200")).toEqual(DEFAULT_LIST_FILTER);

    window.localStorage.setItem(listFilterStorageKey("4100"), JSON.stringify({ activeWithin: "9d", showRun: "yes", origin: "bogus" }));
    expect(getStoredListFilter("4100")).toEqual(DEFAULT_LIST_FILTER);
  });
});
