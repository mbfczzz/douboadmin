// A paid answer that comes back while its page is hidden (a picture preview,
// another page, WeChat in the background) waits for the page to show again,
// so its question or error appears on that page and is not lost.
type Shown = { visible?: boolean; destroyed: boolean };

export function whenShown(page: Shown, every = 500): Promise<void> {
  return new Promise((resolve) => {
    const check = () => (page.destroyed || page.visible !== false ? resolve() : setTimeout(check, every));
    check();
  });
}
