import { expect, test } from "@playwright/test";

test("home → open the seeded deck → read to the finish screen", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("link", { name: "Home" })).toBeVisible();

  await page.getByRole("link", { name: /^Replication basics/ }).first().click();
  await expect(page).toHaveURL(/\/decks\/[^/]+$/);

  const position = page.getByText(/^\d+ of \d+$/);
  await expect(position).toHaveText(/^1 of \d+$/);
  const total = Number((await position.textContent())!.split(" of ")[1]);

  // A tap on the right of the content goes to the next card…
  const { width } = page.viewportSize()!;
  await page.getByRole("heading", { level: 2 }).click({ position: { x: width - 60, y: 5 } });
  await expect(page).toHaveURL(/card=2$/);
  await expect(position).toHaveText(`2 of ${total}`);

  // …and so does the right arrow key, to the last card.
  for (let n = 3; n <= total; n++) {
    await page.keyboard.press("ArrowRight");
    await expect(position).toHaveText(`${n} of ${total}`);
    await expect(page).toHaveURL(new RegExp(`card=${n}$`));
  }

  // A reload lands on the same card.
  await page.reload();
  await expect(position).toHaveText(`${total} of ${total}`);

  // A tap on the left goes back; the right arrow returns to the last card.
  await page.getByRole("heading", { level: 2 }).click({ position: { x: 5, y: 5 } });
  await expect(position).toHaveText(`${total - 1} of ${total}`);
  await page.keyboard.press("ArrowRight");
  await expect(position).toHaveText(`${total} of ${total}`);

  // The last screen turns into the finish screen (the link is there for screen readers).
  await expect(page.getByRole("link", { name: "Finish deck" })).toHaveAttribute("href", /\/finish/);
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("heading", { name: "You finished Replication basics" })).toBeVisible();

  await page.getByText("Show answer").first().click();
  await expect(page.getByText("Hide answer").first()).toBeVisible();

  await page.getByRole("link", { name: "Back to home" }).click();
  await expect(page).toHaveURL("/");
});
