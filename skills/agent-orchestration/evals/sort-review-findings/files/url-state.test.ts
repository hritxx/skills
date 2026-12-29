import { test, expect } from "@playwright/test";
test("filters survive reload", async ({ page }) => {
  await page.goto("/orders");
  await page.getByLabel("Status").selectOption("refunded");
  await page.reload();
  await expect(page).toHaveURL(/status=refunded/);
});
