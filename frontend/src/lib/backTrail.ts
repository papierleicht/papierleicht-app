/**
 * The pages the user came through, one per change of the area, for the back
 * button of the mouse. Within an area the page's own way back applies.
 */
export function createBackTrail<P extends { section: string }>(limit = 50) {
  let trail: P[] = [];
  let shown: P | null = null;
  return {
    /** Every page shown; a new area keeps the page it was reached from. */
    visit(page: P) {
      if (shown && shown.section !== page.section) trail = [...trail, shown].slice(-limit);
      shown = page;
    },
    peek: () => trail.at(-1),
    /** The page is shown as a way back, so it leaves nothing to return to. */
    returnTo(page: P) {
      if (trail.at(-1)?.section === page.section) trail = trail.slice(0, -1);
      shown = page;
    },
    clear() {
      trail = [];
      shown = null;
    },
  };
}
