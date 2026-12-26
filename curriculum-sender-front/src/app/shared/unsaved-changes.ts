import { CanDeactivateFn } from '@angular/router';

/** A page that can tell whether leaving it now would lose the Owner's work. */
export interface HasUnsavedChanges {
  hasUnsavedChanges(): boolean;
}

/**
 * Runs before the router leaves a page (canDeactivate in the routes):
 * with unsaved changes, it asks first. window.confirm is the browser's own
 * dialog: blocking and plain, but nothing else is needed for one question.
 * Without a session there is no page on the screen, and `page` is null.
 * Closing or reloading the tab is not a navigation the router sees; the
 * page handles that with the beforeunload event.
 */
export const unsavedChangesGuard: CanDeactivateFn<HasUnsavedChanges | null> = (page) =>
  !page?.hasUnsavedChanges() ||
  window.confirm('As alterações no currículo não foram salvas. Sair mesmo assim?');
