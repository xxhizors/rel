import { expect, test } from "@playwright/test";

// Needs a published track with a nested track, e.g. from
// `go run ./cmd/relify -proposal research/proposals/frontend-stack.yaml -accept-all -publish`.
test("home → nested track → part 1 → finish → next part", async ({ page }) => {
  await page.goto("/");
  // A nested track's tile (its label starts with the title and says "Part n"),
  // not the row title or the See all tile, which open the whole path.
  const tile = page.locator(".shelf-track a[href^='/tracks/'][aria-label*='Part']").first();
  test.skip((await tile.count()) === 0, "no nested track published");

  await tile.click();
  await expect(page).toHaveURL(/\/tracks\//);
  const parts = page.locator("ol a");
  // Labels read "Part 2, <title>, <facts…>".
  const second = (await parts.nth(1).getAttribute("aria-label"))!.split(", ")[1]!;
  await parts.first().click();
  await expect(page).toHaveURL(/\/decks\/[^/?]+\?track=/);

  // Jump to the finish screen of part 1 and take the next part.
  await page.goto(page.url().replace("?", "/finish?"));
  const next = page.getByRole("link", { name: /^Next: / });
  await expect(next).toHaveText(`Next: ${second}`);
  await next.click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(second);
  await expect(page).toHaveURL(/\?track=/);

  // Closing returns to the track, not home.
  await page.getByRole("link", { name: "Close deck" }).click();
  await expect(page).toHaveURL(/\/tracks\//);
});

test("home → See all opens the track's list of parts", async ({ page }) => {
  await page.goto("/");
  const seeAll = page.getByRole("link", { name: /^See all \d+ parts$/ }).first();
  test.skip((await seeAll.count()) === 0, "no track published");
  await seeAll.click();
  await expect(page).toHaveURL(/\/tracks\//);
  await expect(page.locator("ol a").first()).toBeVisible();
});
