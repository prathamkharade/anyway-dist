import { expect, Page } from "@playwright/test";

// Collects console errors (including CSP violations) so tests can assert none happened.
export function watchConsole(page: Page): string[] {
  const errors: string[] = [];
  page.on("console", (m) => { if (m.type() === "error") errors.push(m.text()); });
  page.on("pageerror", (e) => errors.push(e.message));
  return errors;
}

// A fresh 10-digit Indian mobile number per test run.
export function randomPhone(): string {
  return "9" + String(Date.now()).slice(-9);
}

// Signs in with mobile + OTP. Needs DEMO_MODE=true and SMS_PROVIDER=log (code is shown on screen).
// Call it on the /login page (or a page that redirected there).
export async function signInPhone(page: Page, phone: string): Promise<void> {
  await page.getByLabel("Mobile number").fill(phone);
  await page.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Send code" }).click();
  const demo = page.getByText(/Demo mode: your code is \d{6}/);
  await expect(demo).toBeVisible();
  const code = (await demo.textContent())!.match(/\d{6}/)![0];
  await page.getByLabel("6-digit code").fill(code);
  await page.getByRole("button", { name: "Verify and continue" }).click();
}

export async function signInAdmin(page: Page): Promise<void> {
  await page.goto("/admin/login");
  await page.getByLabel("Username").fill("admin");
  await page.getByLabel("Password").fill("Admin@12345");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/admin$/);
}
