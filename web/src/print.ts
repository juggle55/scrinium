/**
 * Prints a page that was made by printPage. The frame allows no scripts, so
 * giving it our origin is safe; it is what lets us call print.
 */
export function printFrame(html: string) {
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-same-origin allow-modals");
  frame.setAttribute("aria-hidden", "true");
  frame.tabIndex = -1;
  // Not display: none, which some browsers print as an empty page.
  frame.style.cssText = "position: fixed; width: 210mm; height: 297mm; left: -300mm; top: 0; border: 0; visibility: hidden";
  frame.onload = () => {
    const view = frame.contentWindow;
    if (!view) {
      return;
    }
    const remove = () => window.setTimeout(() => frame.remove(), 1000);
    view.addEventListener("afterprint", remove);
    window.setTimeout(remove, 10 * 60_000); // if a browser does not say when it is done
    view.focus();
    view.print();
  };
  frame.srcdoc = html;
  document.body.append(frame);
}
