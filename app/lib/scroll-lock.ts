/**
 * Stops the page scrolling under sheets and dialogs. Counted, so sheets that
 * overlap (a preview closing as the deck it opens rises) unlock only when
 * the last one closes.
 */
let locks = 0;
let saved = "";

export function lockScroll(): () => void {
  if (locks++ === 0) {
    saved = document.body.style.overflow;
    document.body.style.overflow = "hidden";
  }
  let released = false;
  return () => {
    if (released) return;
    released = true;
    if (--locks === 0) document.body.style.overflow = saved;
  };
}
