import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, RouterStateSnapshot } from '@angular/router';
import { HasUnsavedChanges, unsavedChangesGuard } from './unsaved-changes';

function leave(page: HasUnsavedChanges | null) {
  return TestBed.runInInjectionContext(() =>
    unsavedChangesGuard(
      page,
      {} as ActivatedRouteSnapshot,
      {} as RouterStateSnapshot,
      {} as RouterStateSnapshot,
    ),
  );
}

describe('unsavedChangesGuard', () => {
  afterEach(() => vi.restoreAllMocks());

  it('lets the Owner leave a page with nothing unsaved, without asking', () => {
    const confirm = vi.spyOn(window, 'confirm');

    expect(leave({ hasUnsavedChanges: () => false })).toBe(true);
    expect(confirm).not.toHaveBeenCalled();
  });

  // Signed out, the router changes address but no page was created.
  it('lets go of a page that is not on the screen', () => {
    expect(leave(null)).toBe(true);
  });

  it.each([true, false])('asks before leaving unsaved changes and obeys (%s)', (answer) => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(answer);

    expect(leave({ hasUnsavedChanges: () => true })).toBe(answer);
    expect(confirm).toHaveBeenCalledWith(expect.stringContaining('não foram salvas'));
  });
});
