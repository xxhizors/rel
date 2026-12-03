import { expect, test } from "@playwright/test";

// Each test gets a fresh browser context, so a new reader (cookie) with no
// history.
test("a deck read partway resumes, shows on home, and reads as Read once finished", async ({ page, context }) => {
  await page.goto("/");
  const cookie = (await context.cookies()).find((c) => c.name === "rel_learner");
  expect(cookie?.httpOnly).toBe(true);
  await expect(page.getByRole("heading", { name: "Continue reading" })).toHaveCount(0);

  await page.getByRole("link", { name: /^Replication basics/ }).first().click();
  const position = page.getByText(/^\d+ of \d+$/);
  await expect(position).toHaveText(/^1 of \d+$/);
  const total = Number((await position.textContent())!.split(" of ")[1]);
  const deck = new URL(page.url()).pathname;

  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await expect(position).toHaveText(`3 of ${total}`);

  // Home offers the deck to continue, with how far the reader got. The last
  // turn's report travels as the page unloads, so home may need a moment.
  await expect(async () => {
    await page.goto("/");
    const resume = page.getByRole("region", { name: "Continue reading" });
    await expect(resume.getByRole("link", { name: new RegExp(`^Replication basics, 2 of ${total} read`) })).toBeVisible({ timeout: 500 });
  }).toPass();

  // Opening it again, with no card in the URL, lands where the reader left off.
  await page.goto(deck);
  await expect(position).toHaveText(`3 of ${total}`);

  for (let n = 4; n <= total; n++) await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await expect(page).toHaveURL(/\/finish/);

  await expect(async () => {
    await page.goto("/");
    await expect(page.getByRole("link", { name: /^Replication basics, Read/ }).first()).toBeVisible({ timeout: 500 });
  }).toPass();
  await expect(page.getByRole("heading", { name: "Continue reading" })).toHaveCount(0);
});
