import { useRestOpensDrawer } from "../dragging";
import { t } from "../i18n";
import { layoutOf, readPlace } from "../place.ts";
import { openDrawer, useDrawer, usePath } from "../router";
import { useScreen } from "../screen";
import { IconButton } from "../ui/IconButton";

/** Opens the drawer, where the folders have no column. Belongs at the start of the bar on top of each page. */
export function MenuButton() {
  const open = useDrawer();
  const rest = useRestOpensDrawer();
  const { drawer } = layoutOf(useScreen(), readPlace(usePath()).part);
  return drawer ? <IconButton {...rest} icon="menu" label={t.menu} data-menu aria-haspopup="dialog" aria-expanded={open} onClick={openDrawer} className="shrink-0 not-in-[[role=toolbar]]:-ml-2" /> : null;
}
