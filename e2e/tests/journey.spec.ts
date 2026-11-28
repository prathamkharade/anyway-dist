import { test, expect } from "@playwright/test";
import { randomPhone, signInAdmin, signInPhone, watchConsole } from "./helpers";

// Requires the demo catalogue (DEMO_MODE=true).
test("browse → product → cart → OTP sign-in → order request → admin sees it", async ({ page }) => {
  const errors = watchConsole(page);
  await page.goto("/lang/en?next=/categories");

  // categories page: instant filter, then a category and one of its subcategories
  await page.getByLabel("Search in this list").fill("tractor");
  await page.getByRole("link", { name: "Tractor spare parts" }).click();
  await page.getByRole("link", { name: "Clutch & brakes" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Clutch & brakes" })).toBeVisible();

  // sort by price (htmx swaps results and updates the URL)
  await page.getByLabel("Sort").selectOption("low");
  await expect(page).toHaveURL(/sort=low/);

  // product page: price, call / WhatsApp, add to cart
  await page.getByRole("link", { name: /Clutch plate assembly/ }).click();
  await expect(page.getByRole("link", { name: /Call .* directly/ }).first()).toBeVisible();
  await page.getByRole("button", { name: "+1" }).click();
  await page.getByRole("button", { name: /Add to cart/ }).click();
  await expect(page.getByText("Added to cart.")).toBeVisible();

  // cart → checkout requires sign-in
  await page.goto("/cart");
  await page.getByRole("link", { name: "Place order request" }).click();
  await expect(page).toHaveURL(/\/login/);
  await signInPhone(page, randomPhone());
  await expect(page).toHaveURL(/\/checkout/);
  await page.getByLabel("Your name").fill("E2E Farmer");
  await page.getByLabel(/Delivery address/).fill("At post Test, Tal. Baramati");
  await page.getByRole("button", { name: "Send order request" }).click();
  await expect(page.getByRole("heading", { name: "Order request received!" })).toBeVisible();

  // admin sees the order with call buttons
  await page.context().clearCookies();
  await signInAdmin(page);
  await page.goto("/admin/orders");
  await expect(page.getByRole("link", { name: "E2E Farmer" }).first()).toBeVisible();
  expect(errors).toEqual([]);
});

test("language switch translates the interface", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "हिन्दी" }).first().click();
  await expect(page.locator("html")).toHaveAttribute("lang", "hi");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("सही पुर्ज़ा");
});

test("mobile: sticky call bar is visible", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 740 });
  await page.goto("/products");
  await expect(page.getByRole("region", { name: "Call" }).getByRole("link", { name: "Call" })).toBeVisible();
});
