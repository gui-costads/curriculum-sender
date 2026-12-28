import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { App } from './app';
import { Session, SessionState, SignInStep } from './session/session';

@Component({ template: '<input class="typed" />' })
class Page {
  static created = 0;
  constructor() {
    Page.created++;
  }
}

@Component({ template: 'página aberta' })
class OpenPage {}

class FakeSession {
  state = signal<SessionState>('checking');
  email = signal<string | null>(null);
  step = signal<SignInStep | null>(null);
  pageIsSomeoneElses = signal(false);
  checks = 0;
  signedOut = 0;
  leave: () => Promise<void> = async () => undefined;

  async check() {
    this.checks++;
  }

  signOut() {
    this.signedOut++;
    return this.leave();
  }
}

async function render(url = '/vagas', state: SessionState = 'signed-in', canLeave = true) {
  Page.created = 0;
  const session = new FakeSession();
  session.state.set(state);
  session.email.set(state === 'signed-in' ? 'ada@example.com' : null);
  TestBed.configureTestingModule({
    imports: [App],
    providers: [
      provideRouter([
        { path: 'vagas', component: Page },
        { path: 'curriculo', component: Page, canDeactivate: [() => canLeave] },
        { path: 'convite', component: OpenPage, data: { open: true } },
      ]),
      { provide: Session, useValue: session },
    ],
  });
  const fixture = TestBed.createComponent(App);
  const router = TestBed.inject(Router);
  await router.navigateByUrl(url);
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;
  const signOut = async () => {
    page.querySelector<HTMLButtonElement>('button.sign-out')!.click();
    await fixture.whenStable();
    await fixture.whenStable();
  };
  return { fixture, page, session, router, signOut };
}

describe('App', () => {
  it('shows the app name, the pages and who is signed in', async () => {
    const { page, session } = await render();

    expect(session.checks).toBe(1);
    expect(page.querySelector('header h1')?.textContent).toContain('Curriculum Sender');
    expect(page.querySelector('nav')).not.toBeNull();
    expect(page.querySelector('header')?.textContent).toContain('ada@example.com');
    expect(page.querySelector('.typed')).not.toBeNull();
    expect(page.querySelector('app-sign-in')).toBeNull();
  });

  it('shows only the sign-in without a session: the page is not even created', async () => {
    const { page, router } = await render('/vagas', 'signed-out');

    expect(page.querySelector('app-sign-in')).not.toBeNull();
    expect(page.querySelector('nav')).toBeNull();
    expect(Page.created).toBe(0);
    expect(router.url).toBe('/vagas'); // where the person goes after signing in
  });

  it('waits for the answer before showing either', async () => {
    const { page } = await render('/vagas', 'checking');

    expect(page.querySelector('app-sign-in')).toBeNull();
    expect(Page.created).toBe(0);
  });

  it('offers to try again when the API does not answer', async () => {
    const { page, session } = await render('/vagas', 'unreachable');

    expect(page.querySelector('[role="alert"]')?.textContent).toContain('A API não respondeu');
    page.querySelector<HTMLButtonElement>('button.retry')!.click();
    expect(session.checks).toBe(2);
  });

  it('hides the page when the session ends and gives it back as it was', async () => {
    const { fixture, page, session } = await render('/curriculo');
    page.querySelector<HTMLInputElement>('.typed')!.value = 'half a resume';

    session.state.set('locked');
    await fixture.whenStable();
    expect(page.querySelector('app-sign-in')).not.toBeNull();
    expect(page.querySelector('.typed')!.closest('[hidden]')).not.toBeNull();
    expect(page.querySelector('header')?.textContent).not.toContain('ada@example.com');

    session.state.set('signed-in');
    await fixture.whenStable();
    expect(page.querySelector('app-sign-in')).toBeNull();
    expect(page.querySelector('.typed')!.closest('[hidden]')).toBeNull();
    expect(page.querySelector<HTMLInputElement>('.typed')!.value).toBe('half a resume');
    expect(Page.created).toBe(1);
  });

  // Destroying it also removes its "leave without saving?" question, which
  // could keep the previous person's page open.
  it('destroys the page when it is starting over', async () => {
    const { fixture, page, session } = await render('/curriculo');
    session.state.set('leaving');
    await fixture.whenStable();

    expect(page.querySelector('.typed')).toBeNull();
    expect(page.querySelector('app-sign-in')).toBeNull();
  });

  // Someone used a link in a browser where another person is signed in.
  it('asks for the code even with a session, and removes a page of someone else', async () => {
    const { fixture, page, session } = await render('/curriculo');
    session.step.set({ kind: 'code', email: 'bia@example.com' });
    await fixture.whenStable();
    expect(page.querySelector('app-sign-in')).not.toBeNull();
    expect(page.querySelector('.typed')!.closest('[hidden]')).not.toBeNull();

    session.pageIsSomeoneElses.set(true);
    await fixture.whenStable();
    expect(page.querySelector('.typed')).toBeNull();
  });

  it('shows the invitation page to someone without a session', async () => {
    const { page } = await render('/convite', 'signed-out');

    expect(page.textContent).toContain('página aberta');
    expect(page.querySelector('app-sign-in')).toBeNull();
  });

  it.each(['/curriculo', '/vagas'])('signs out from %s', async (url) => {
    const { session, signOut } = await render(url);
    await signOut();
    expect(session.signedOut).toBe(1);
  });

  it('stays signed in when the person chooses not to leave unsaved changes', async () => {
    const { session, signOut } = await render('/curriculo', 'signed-in', false);
    await signOut();
    expect(session.signedOut).toBe(0);
  });

  it('warns when signing out failed: the session is still open', async () => {
    const { page, session, signOut } = await render();
    session.leave = () => Promise.reject(new Error('offline'));
    await signOut();
    await vi.waitFor(() =>
      expect(page.querySelector('[role="alert"]')?.textContent).toContain('ainda está aberta'),
    );
  });
});
