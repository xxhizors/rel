import { expect, test } from "@playwright/test";

// Ask about a card: the question is saved and the card's text plus the
// question is handed to the reader's AI app. Headless Chromium has no share
// sheet, so this covers the copy path.
test("ask about a card: the question is saved and copied with the card", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/");
  await page.getByRole("link", { name: /^How the REL frontend/ }).first().click();
  await expect(page.getByText(/^1 of \d+$/)).toBeVisible();

  const saved = page.waitForResponse((r) => r.url().endsWith("/api/questions") && r.request().method() === "POST");
  await page.getByRole("button", { name: "Ask about this card" }).click();
  await page.getByRole("textbox", { name: "Ask about this card" }).fill("e2e: what does the gateway add here?");
  await page.getByRole("button", { name: "Ask in my AI app" }).click();

  expect((await saved).status()).toBe(204);
  await expect(page.getByRole("status")).toContainText("Copied. Paste it into your AI app.");
  const copied = await page.evaluate(() => navigator.clipboard.readText());
  expect(copied).toContain("What happens between tapping a deck and seeing its first card?");
  expect(copied).toContain("My question: e2e: what does the gateway add here?");
});
