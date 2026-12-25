import DavSettings from "./DavSettings";
import ImportExport from "./ImportExport";

/** The login to the calendar and contacts server, and moving in and out. */
export default function CalendarArea() {
  return (
    <>
      <DavSettings />
      <ImportExport />
    </>
  );
}
