import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component, inject } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { BrowserTabs } from './browser-tabs';
import { FakeTabs } from './fake-tabs';
import { Session } from './session';
import { sessionInterceptor } from './session-interceptor';

const signedOut = [
  { code: 'signed_out', error: 'not signed in' },
  { status: 401, statusText: 'Unauthorized' },
] as const;

// Lets pending promises run: HttpTestingController answers synchronously,
// but Session awaits.
const settle = () => new Promise((resolve) => setTimeout(resolve));

@Component({ template: "@if (session.state() !== 'leaving') { <input /> }" })
class OpenPage {
  protected readonly session = inject(Session);
}

describe('Session', () => {
  let session: Session;
  let http: HttpTestingController;
  let client: HttpClient;
  let tabs: FakeTabs;

  beforeEach(() => {
    tabs = new FakeTabs();
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([sessionInterceptor])),
        provideHttpClientTesting(),
        { provide: BrowserTabs, useValue: tabs },
      ],
    });
    session = TestBed.inject(Session);
    http = TestBed.inject(HttpTestingController);
    client = TestBed.inject(HttpClient);
  });

  afterEach(() => http.verify());

  async function signIn(email: string) {
    const done = session.signIn(email, 'cavalo bateria grampo');
    http.expectOne({ method: 'POST', url: '/api/session' }).flush({ email });
    await done;
    await enterCode({ email });
  }

  async function enterCode(answer: { email: string; recoveryCodes?: string[] }) {
    const done = session.enterCode('123456');
    const sent = http.expectOne({ method: 'POST', url: '/api/session/code' });
    expect(sent.request.body).toEqual({ code: '123456' });
    sent.flush(answer);
    await done;
  }

  it('finds the session the browser already has', async () => {
    const done = session.check();
    expect(session.state()).toBe('checking');
    http.expectOne('/api/session').flush({ email: 'ada@example.com' });
    await done;

    expect(session.state()).toBe('signed-in');
    expect(session.email()).toBe('ada@example.com');
  });

  it('tells no session from an API that does not answer', async () => {
    let done = session.check();
    http.expectOne('/api/session').flush(...signedOut);
    await done;
    expect(session.state()).toBe('signed-out');

    done = session.check();
    http.expectOne('/api/session').error(new ProgressEvent('error'));
    await done;
    expect(session.state()).toBe('unreachable');
  });

  it('needs the code after the password', async () => {
    const done = session.signIn('ada@example.com', 'cavalo bateria grampo');
    http
      .expectOne({ method: 'POST', url: '/api/session' })
      .flush({ email: 'ada@example.com', setup: { key: 'KEY', qr: { size: 1, path: 'M0 0' } } });
    await done;
    expect(session.state()).not.toBe('signed-in');
    expect(tabs.told).toEqual([]);
    expect(session.step()).toEqual({
      kind: 'code',
      email: 'ada@example.com',
      setup: { key: 'KEY', qr: { size: 1, path: 'M0 0' } },
    });

    // The session exists now, but the codes are shown only this once.
    await enterCode({ email: 'ada@example.com', recoveryCodes: ['AAAA'] });
    expect(tabs.told).toEqual(['ada@example.com']);
    expect(session.state()).not.toBe('signed-in');
    expect(session.step()).toEqual({ kind: 'codes', email: 'ada@example.com', codes: ['AAAA'] });

    session.finish();
    expect(session.state()).toBe('signed-in');
    expect(session.step()).toBeNull();
  });

  it('goes back to the password when the sign-in expired, but not for a wrong code', async () => {
    session.step.set({ kind: 'code', email: 'ada@example.com' });
    for (const [code, left] of [
      ['code_invalid', true],
      ['sign_in_expired', false],
    ] as const) {
      const done = session.enterCode('000000');
      http
        .expectOne('/api/session/code')
        .flush({ code, error: 'x' }, { status: 401, statusText: 'Unauthorized' });
      await expect(done).rejects.toMatchObject({ status: 401 });
      expect(session.step() !== null).toBe(left);
    }
  });

  // From the second step on the cookie is Bia's: Ada's page must be gone even
  // while Bia still reads the recovery codes.
  it('says the open page is someone else’s while the codes are shown', async () => {
    await signIn('ada@example.com');
    session.step.set({ kind: 'code', email: 'bia@example.com' });
    expect(session.pageIsSomeoneElses()).toBe(false);
    await enterCode({ email: 'bia@example.com', recoveryCodes: ['AAAA'] });
    expect(session.pageIsSomeoneElses()).toBe(true);
    session.finish();
    expect(session.state()).toBe('leaving');
  });

  it('locks the page when the session ends and sends the refused request again afterwards', async () => {
    await signIn('ada@example.com');
    const answers: unknown[] = [];
    client.put('/api/resume', { name: 'Ada' }).subscribe((a) => answers.push(a));
    http.expectOne('/api/resume').flush(...signedOut);

    expect(session.state()).toBe('locked');
    expect(answers).toEqual([]);

    await signIn('ada@example.com');
    expect(session.state()).toBe('signed-in');
    const again = http.expectOne('/api/resume');
    expect(again.request.body).toEqual({ name: 'Ada' });
    again.flush({ version: 2 });
    expect(answers).toEqual([{ version: 2 }]);
    expect(tabs.startedOver).toBe(0);
  });

  // The important one: what Ada typed must never be saved in Bia's account.
  it('starts over when someone else signs in, without sending what was waiting', async () => {
    await signIn('ada@example.com');
    client.put('/api/resume', { name: 'Ada' }).subscribe();
    http.expectOne('/api/resume').flush(...signedOut);

    await signIn('bia@example.com');

    expect(session.state()).toBe('leaving');
    expect(tabs.startedOver).toBe(1);
    http.expectNone('/api/resume');
  });

  // The page may ask "leave without saving?" and cancel the reload, so it has
  // to be gone by then.
  it('removes the page before loading the app again', async () => {
    await signIn('ada@example.com');
    const fixture = TestBed.createComponent(OpenPage);
    await fixture.whenStable();
    const page = fixture.nativeElement as HTMLElement;
    expect(page.querySelector('input')).not.toBeNull();
    let gone = false;
    tabs.startOver = () => (gone = page.querySelector('input') === null);

    await signIn('bia@example.com');
    expect(gone).toBe(true);
  });

  it('passes other errors on, wrong passwords included', async () => {
    await signIn('ada@example.com');
    let status = 0;
    client.get('/api/jobs/x').subscribe({ error: (e) => (status = e.status) });
    http.expectOne('/api/jobs/x').flush({ error: 'x' }, { status: 404, statusText: 'Not Found' });
    expect(status).toBe(404);

    const wrong = session.signIn('ada@example.com', 'x');
    http
      .expectOne('/api/session')
      .flush(
        { code: 'credentials_invalid', error: 'x' },
        { status: 401, statusText: 'Unauthorized' },
      );
    await expect(wrong).rejects.toMatchObject({ status: 401 });
    expect(session.state()).toBe('signed-in');
  });

  // The API refuses before reading the files, and a browser still sending
  // them can see a broken connection instead of the 401.
  it('checks the session before uploading files', async () => {
    await signIn('ada@example.com');
    client.post('/api/resume/import', new FormData()).subscribe();
    http.expectNone('/api/resume/import');
    http.expectOne({ method: 'GET', url: '/api/session' }).flush(...signedOut);
    expect(session.state()).toBe('locked');

    await signIn('ada@example.com');
    http.expectOne({ method: 'GET', url: '/api/session' }).flush({ email: 'ada@example.com' });
    http.expectOne('/api/resume/import').flush({});
  });

  it('signs out on the server first, then clears everything', async () => {
    await signIn('ada@example.com');
    const done = session.signOut();
    expect(session.state()).toBe('signed-in');
    http
      .expectOne({ method: 'DELETE', url: '/api/session' })
      .flush(null, { status: 204, statusText: 'No Content' });
    await done;

    expect(session.state()).toBe('leaving');
    expect(tabs.startedOver).toBe(1);
    expect(tabs.told).toEqual(['ada@example.com', null]);
  });

  it('does not pretend to have signed out when the API did not answer', async () => {
    await signIn('ada@example.com');
    const done = session.signOut();
    http.expectOne('/api/session').error(new ProgressEvent('error'));
    await expect(done).rejects.toBeDefined();
    expect(session.state()).toBe('signed-in');
  });

  // Every tab shares one cookie: if Bia signs in elsewhere, Ada's open page
  // would silently start saving into Bia's account.
  describe('another tab', () => {
    beforeEach(() => signIn('ada@example.com'));

    it('signs someone else in: this one starts over', () => {
      tabs.hear('bia@example.com');
      expect(session.state()).toBe('leaving');
      expect(tabs.startedOver).toBe(1);
    });

    it('signs out and the same person comes back: locked, then open, and nothing is told back', async () => {
      tabs.told.length = 0;
      tabs.hear(null);
      expect(session.state()).toBe('locked');
      tabs.hear('ada@example.com');
      expect(session.state()).toBe('signed-in');
      await settle();
      expect(tabs.told).toEqual([]);
      expect(tabs.startedOver).toBe(0);
    });
  });
});
