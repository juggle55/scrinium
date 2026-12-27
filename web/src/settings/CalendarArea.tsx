import DavSettings from "./DavSettings";
import ImportExport from "./ImportExport";
import OtherCalendars from "./OtherCalendars";
import TaskSettings from "./TaskSettings";

/** The login to the calendar and contacts server, and moving in and out. */
export default function CalendarArea() {
  return (
    <>
      <DavSettings />
      <OtherCalendars />
      <TaskSettings />
      <ImportExport />
    </>
  );
}
