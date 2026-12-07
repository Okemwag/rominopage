import { expect, test } from "@playwright/test";

test("home page presents SalesFlow", async ({ page }) => {
    await page.goto("/");
    await expect(page).toHaveTitle(/SalesFlow/);
    await expect(page.getByRole("heading", { level: 1 })).toContainText("Never lose");
    await expect(page.getByText("Romino")).toHaveCount(0);
    for (const id of ["features", "dashboard", "channels", "pricing"]) {
        await expect(page.locator(`#${id}`)).toBeAttached();
    }
});

test("pricing shows Kenyan shilling plans and switches to annual", async ({ page }) => {
    await page.goto("/#pricing");
    const pricing = page.locator("#pricing");
    await expect(pricing.getByRole("heading", { name: "Starter" })).toBeVisible();
    await expect(pricing.getByText("Billed monthly").first()).toBeVisible();
    await pricing.getByRole("switch", { name: "Bill annually" }).click();
    await expect(pricing.getByText("Billed yearly, save 15%").first()).toBeVisible();
});

test("workspace sends visitors without a session to sign in", async ({ page }) => {
    await page.goto("/acme/leads?status=new");
    await expect(page).toHaveURL(/\/login\?next=%2Facme%2Fleads%3Fstatus%3Dnew$/);
    await expect(page.getByRole("heading", { level: 1, name: "Sign in to SalesFlow" })).toBeVisible();
});
