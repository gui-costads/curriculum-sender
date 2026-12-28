import { Location } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Observable, of, throwError } from 'rxjs';
import { ApiService } from '../../api/api.service';
import { Session } from '../session';
import { NewPassword } from './new-password';

@Component({ template: '' })
class Blank {}

const refused = (status: number, code: string) =>
  throwError(() => new HttpErrorResponse({ status, error: { code, error: 'x' } }));

class FakeApi {
  asked: string[] = [];
  accepted: string[][] = [];
  email: Observable<string> = of('ada@example.com');
  answer: Observable<void> = of(undefined);

  getInvitedEmail(token: string) {
    this.asked.push(token);
    return this.email;
  }

  getRecoveringEmail(token: string) {
    this.asked.push('recovery ' + token);
    return this.email;
  }

  resetPassword(token: string, password: string) {
    this.accepted.push(['recovery', token, password]);
    return this.answer;
  }

  acceptInvitation(token: string, password: string) {
    this.accepted.push([token, password]);
    return this.answer;
  }
}

class FakeSession {
  signedIn: string[][] = [];
  answer: () => Promise<void> = async () => undefined;

  signIn(email: string, password: string) {
    this.signedIn.push([email, password]);
    return this.answer();
  }
}

async function open(address: string, api = new FakeApi(), session = new FakeSession()) {
  TestBed.configureTestingModule({
    providers: [
      provideRouter([
        { path: 'convite', component: NewPassword, data: { link: 'invitation' } },
        { path: 'recuperar', component: NewPassword, data: { link: 'recovery' } },
        { path: 'vagas', component: Blank },
      ]),
      { provide: ApiService, useValue: api },
      { provide: Session, useValue: session },
    ],
  });
  const harness = await RouterTestingHarness.create();
  await harness.navigateByUrl(address);
  const settle = async () => {
    await harness.fixture.whenStable();
  };
  await settle();
  const page = harness.routeNativeElement!;
  const send = async (password: string, repeated = password) => {
    for (const [id, value] of [
      ['password', password],
      ['repeated', repeated],
    ]) {
      const input = page.querySelector<HTMLInputElement>('#' + id)!;
      input.value = value;
      input.dispatchEvent(new Event('input'));
    }
    page.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await settle();
    await settle();
  };
  return { api, session, page, send, router: TestBed.inject(Router) };
}

const good = 'cavalo bateria grampo';

describe('NewPassword', () => {
  it('shows who is invited and takes the secret out of the address', async () => {
    const { api, page, router } = await open('/convite#SECRET');

    expect(api.asked).toEqual(['SECRET']);
    expect(page.querySelector<HTMLInputElement>('#email')?.value).toBe('ada@example.com');
    expect(router.url).toBe('/convite');
    expect(TestBed.inject(Location).path(true)).toBe('/convite');
    expect(page.innerHTML).not.toContain('SECRET');
  });

  it('creates the account, signs in and opens the app', async () => {
    const { api, session, send, router } = await open('/convite#SECRET');
    await send(good);

    expect(api.accepted).toEqual([['SECRET', good]]);
    expect(session.signedIn).toEqual([['ada@example.com', good]]);
    expect(router.url).toBe('/vagas');
  });

  // The account exists: the app then shows the ordinary sign-in screen.
  it('opens the app even if signing in failed after creating the account', async () => {
    const session = new FakeSession();
    session.answer = () => Promise.reject(new HttpErrorResponse({ status: 0 }));
    const { send, router } = await open('/convite#SECRET', new FakeApi(), session);
    await send(good);

    expect(router.url).toBe('/vagas');
  });

  it.each([
    ['onze letras', 'onze letras', 'pelo menos 12'],
    [good, good + 'x', 'não são iguais'],
  ])('checks the password before sending it (%#)', async (password, repeated, message) => {
    const { api, page, send } = await open('/convite#SECRET');
    await send(password, repeated);

    expect(api.accepted).toEqual([]);
    expect(page.textContent).toContain(message);
  });

  it('explains a password the API refuses and lets the person try another', async () => {
    const api = new FakeApi();
    api.answer = refused(422, 'password_common');
    const { page, send, session, router } = await open('/convite#SECRET', api);
    await send('senha1234567');

    expect(page.querySelector('[role="alert"]')?.textContent).toContain('fácil de adivinhar');
    expect(page.querySelector('form')).not.toBeNull();
    expect(session.signedIn).toEqual([]);
    expect(router.url).toBe('/convite');
  });

  it('shows no form for an invitation that no longer works', async () => {
    const api = new FakeApi();
    api.email = refused(404, 'invitation_invalid');
    const { page } = await open('/convite#SECRET', api);

    expect(page.querySelector('[role="alert"]')?.textContent).toContain('convite');
    expect(page.querySelector('form')).toBeNull();
  });

  it('asks for the whole link when the address has no code', async () => {
    const { api, page } = await open('/convite');

    expect(api.asked).toEqual([]);
    expect(page.querySelector('[role="alert"]')?.textContent).toContain('link completo');
  });

  it('changes the password with a recovery link, then signs in', async () => {
    const { api, session, page, send, router } = await open('/recuperar#SECRET');
    expect(api.asked).toEqual(['recovery SECRET']);
    expect(router.url).toBe('/recuperar');
    expect(page.textContent).toContain('Trocar a senha');
    await send(good);

    expect(api.accepted).toEqual([['recovery', 'SECRET', good]]);
    expect(session.signedIn).toEqual([['ada@example.com', good]]);
    expect(router.url).toBe('/vagas');
  });
});
