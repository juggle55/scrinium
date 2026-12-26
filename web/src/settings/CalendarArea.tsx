import DavSettings from "./DavSettings";
import ImportExport from "./ImportExport";
import OtherCalendars from "./OtherCalendars";

/** The login to the calendar and contacts server, and moving in and out. */
export default function CalendarArea() {
  return (
    <>
      <DavSettings />
      <OtherCalendars />
      <ImportExport />
    </>
  );
}
