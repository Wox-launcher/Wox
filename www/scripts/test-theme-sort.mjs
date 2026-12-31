import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import {
  filterStoreThemes,
  isImageTheme,
  isStandardTheme,
  isDynamicTheme,
  sortStoreThemes,
} from "../docs/.vitepress/theme/components/themeSort.mjs";

const storeThemes = JSON.parse(readFileSync(new URL("../../store-theme.json", import.meta.url), "utf8"));

test("sorts by newest created date by default without mutating source order", () => {
  const themes = [
    { LocalizedName: "Old", DateCreated: "2025-01-01 00:00:00", DateUpdated: "2026-06-01 00:00:00" },
    { LocalizedName: "Invalid", DateCreated: "not-a-date", DateUpdated: "2026-07-01 00:00:00" },
    { LocalizedName: "Tie B", DateCreated: "2026-02-01 12:00:00", DateUpdated: "2026-02-02 00:00:00" },
    { LocalizedName: "Tie A", DateCreated: "2026-02-01 12:00:00", DateUpdated: "2026-02-02 00:00:00" },
    { LocalizedName: "Newer Update", DateCreated: "2026-02-01 12:00:00", DateUpdated: "2026-03-01 00:00:00" },
    { LocalizedName: "Missing" },
  ];

  assert.deepEqual(
    sortStoreThemes(themes, undefined, "en-US").map((item) => item.LocalizedName),
    ["Newer Update", "Tie A", "Tie B", "Old", "Invalid", "Missing"],
  );
  assert.deepEqual(
    themes.map((item) => item.LocalizedName),
    ["Old", "Invalid", "Tie B", "Tie A", "Newer Update", "Missing"],
  );
});

test("sorts by recently updated and localized name", () => {
  const themes = [
    { LocalizedName: "Zebra", DateCreated: "2026-01-01 00:00:00", DateUpdated: "2026-05-01 00:00:00" },
    { LocalizedName: "Alpha", DateCreated: "2026-03-01 00:00:00", DateUpdated: "invalid" },
    { LocalizedName: "Beta", DateCreated: "2026-02-01 00:00:00", DateUpdated: "2026-04-01 00:00:00" },
  ];

  assert.deepEqual(
    sortStoreThemes(themes, "updated", "en-US").map((item) => item.LocalizedName),
    ["Zebra", "Beta", "Alpha"],
  );
  assert.deepEqual(
    sortStoreThemes(themes, "name", "en-US").map((item) => item.LocalizedName),
    ["Alpha", "Beta", "Zebra"],
  );
});

test("filters themes by independent type capabilities including mixed themes", () => {
  const themes = [
    { LocalizedName: "Plain", ImageTheme: false, DynamicTheme: false },
    { LocalizedName: "Raster", ImageTheme: true, DynamicTheme: false },
    { LocalizedName: "Vector", ImageTheme: false, DynamicTheme: true },
    { LocalizedName: "Mixed", ImageTheme: true, DynamicTheme: true },
  ];

  assert.equal(isStandardTheme(themes[0]), true);
  assert.equal(isImageTheme(themes[1]), true);
  assert.equal(isDynamicTheme(themes[2]), true);
  assert.equal(isStandardTheme(themes[3]), false);
  assert.equal(isImageTheme(themes[3]), true);
  assert.equal(isDynamicTheme(themes[3]), true);

  assert.deepEqual(
    filterStoreThemes(themes, { type: "all" }).map((item) => item.LocalizedName),
    ["Plain", "Raster", "Vector", "Mixed"],
  );
  assert.deepEqual(
    filterStoreThemes(themes, { type: "dynamic" }).map((item) => item.LocalizedName),
    ["Vector", "Mixed"],
  );
  assert.deepEqual(
    filterStoreThemes(themes, { type: "image" }).map((item) => item.LocalizedName),
    ["Raster", "Mixed"],
  );
  assert.deepEqual(
    filterStoreThemes(themes, { type: "standard" }).map((item) => item.LocalizedName),
    ["Plain"],
  );
});

test("matches localized queries, English fallback, and type keywords while ignoring unresolved i18n keys", () => {
  const theme = {
    Name: "i18n:koi_name",
    Description: "i18n:koi_description",
    Author: "qianlifeng",
    LocalizedName: "锦鲤绕砚",
    LocalizedDescription: "宣纸铺底，荷叶承雨。",
    DynamicTheme: true,
    ImageTheme: false,
    I18n: {
      en_US: { koi_name: "Koi & Inkstone", koi_description: "A cinnabar koi glides beneath." },
      zh_CN: { koi_name: "锦鲤绕砚" },
    },
  };

  const match = (query) => filterStoreThemes([theme], { query, lang: "zh-CN" }).length === 1;
  assert.equal(match("锦鲤"), true);
  assert.equal(match("koi"), true);
  assert.equal(match("cinnabar"), true);
  assert.equal(match("Dynamic Theme"), true);
  assert.equal(match("动态主题"), true);
  assert.equal(match("dynamic"), true);
  assert.equal(match("qianlifeng"), true);
  assert.equal(match("i18n"), false);
  assert.equal(match("koi_name"), false);
});

test("orders and filters actual store-theme.json catalog", () => {
  const sorted = sortStoreThemes(storeThemes, "newest", "en-US");
  assert.equal(sorted.length, storeThemes.length);
  assert.equal(sorted[0].I18n?.en_US?.theme_name || sorted[0].I18n?.en_US?.koi_name || sorted[0].Name, "Koi & Inkstone");

  const dynamicThemes = filterStoreThemes(storeThemes, { type: "dynamic" });
  assert.ok(dynamicThemes.length >= 1);
  assert.equal(dynamicThemes[0].DynamicTheme, true);
});
