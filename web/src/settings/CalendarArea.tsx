import Collections from "./Collections";
import ImportExport from "./ImportExport";
import OtherCalendars from "./OtherCalendars";
import TaskSettings from "./TaskSettings";

/** Calendars, address books and tasks, and moving in and out. */
export default function CalendarArea() {
  return (
    <>
      <Collections />
      <OtherCalendars />
      <TaskSettings />
      <ImportExport />
    </>
  );
}
