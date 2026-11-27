import { test, expect } from "@playwright/test";

test("login screen renders LeadPulse sign-in and demo options", async ({ page }) => {
  await page.goto("/login");
  await expect(page.getByRole("heading", { name: "Sign in to LeadPulse" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Sales Rep (Sam)" })).toBeVisible();
});
