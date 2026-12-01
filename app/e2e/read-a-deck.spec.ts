import { expect, test } from "@playwright/test";

test("home → open the seeded deck → read to the finish screen", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1, name: "REL" })).toBeVisible();

  await page.getByRole("link", { name: /^Replication basics/ }).first().click();
  await expect(page).toHaveURL(/\/decks\/[^/]+$/);

  const position = page.getByText(/^\d+ of \d+$/);
  await expect(position).toHaveText(/^1 of \d+$/);
  const total = Number((await position.textContent())!.split(" of ")[1]);

  for (let n = 2; n <= total; n++) {
    await page.getByRole("button", { name: "Next card" }).click();
    await expect(position).toHaveText(`${n} of ${total}`);
    await expect(page).toHaveURL(new RegExp(`card=${n}$`));
  }

  // A reload lands on the same card.
  await page.reload();
  await expect(position).toHaveText(`${total} of ${total}`);

  await page.getByRole("link", { name: "Finish deck" }).click();
  await expect(page.getByRole("heading", { name: "You finished Replication basics" })).toBeVisible();

  await page.getByText("Show answer").first().click();
  await expect(page.getByText("Hide answer").first()).toBeVisible();

  await page.getByRole("link", { name: "Back to home" }).click();
  await expect(page).toHaveURL("/");
});
