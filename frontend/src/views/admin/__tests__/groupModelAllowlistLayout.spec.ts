import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, resolve } from "node:path";

import { describe, expect, it } from "vitest";

const currentDir = dirname(fileURLToPath(import.meta.url));
const groupsViewSource = readFileSync(
  resolve(currentDir, "../GroupsView.vue"),
  "utf8",
);

describe("groups model allowlist layout", () => {
  it("keeps the toolbar outside of the scrolling list content", () => {
    expect(groupsViewSource).toContain("overflow-hidden rounded-lg border");
    expect(groupsViewSource).toContain("max-h-64 space-y-2 overflow-y-auto p-2");
    expect(groupsViewSource).not.toContain("sticky top-0");
  });

  it("uses a drawer and keeps model pricing controls responsive", () => {
    expect(groupsViewSource).toContain('<GroupEditorDrawer :open="showCreateModal"');
    expect(groupsViewSource).toContain('<GroupEditorDrawer :open="showEditModal"');
    const pricingHeaders = groupsViewSource.split('<div class="flex flex-wrap items-start justify-between gap-3">')
      .slice(1).map(section => section.split("</AntButton>")[0])
      .filter(section => section.includes("admin.groups.modelPricing.title"));
    expect(pricingHeaders).toHaveLength(2);
    for (const form of ["createForm", "editForm"]) {
      expect(pricingHeaders.some(header =>
        header.includes('class="min-w-0 flex-1"') &&
        header.includes(`addGroupPricing(${form}.model_pricing)`)
      )).toBe(true);
    }
  });
});
