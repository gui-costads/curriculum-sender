import { ApplicationRef, Injectable, inject, signal } from '@angular/core';
import { Observable, Subject, firstValueFrom, take } from 'rxjs';
import { ApiService, apiError } from '../api/api.service';
import { BrowserTabs } from './browser-tabs';

/**
 * checking:    the first answer has not come yet
 * unreachable: the API did not answer
 * signed-out:  nobody; no page was created
 * signed-in:   the app as usual
 * locked:      the session ended with a page open: it is hidden, not lost
 * leaving:     everything is being cleared
 */
export type SessionState =
  'checking' | 'unreachable' | 'signed-out' | 'signed-in' | 'locked' | 'leaving';

/**
 * Who is using the app. The session itself is a cookie no script can read:
 * this only follows what the API says about it. Hiding a page protects from
 * whoever looks at the screen; the data is protected by the API.
 */
@Injectable({ providedIn: 'root' })
export class Session {
  private readonly api = inject(ApiService);
  private readonly tabs = inject(BrowserTabs);
  private readonly app = inject(ApplicationRef);

  readonly state = signal<SessionState>('checking');
  /** Who signed in; kept while locked, to notice if someone else comes back. */
  readonly email = signal<string | null>(null);

  // Tells the requests the API refused that they can go again.
  private readonly back = new Subject<void>();

  constructor() {
    // Every tab shares one cookie, so what happens in one is true in all.
    this.tabs.listen((email) => (email === null ? this.lock() : this.enter(email)));
  }

  async check(): Promise<void> {
    this.state.set('checking');
    try {
      this.enter(await firstValueFrom(this.api.getSession()));
    } catch (err) {
      this.state.set(apiError(err).code === 'signed_out' ? 'signed-out' : 'unreachable');
    }
  }

  async signIn(email: string, password: string): Promise<void> {
    const signedIn = await firstValueFrom(this.api.signIn(email, password));
    this.tabs.tell(signedIn);
    this.enter(signedIn);
  }

  /** Fails, and changes nothing, if the API did not end the session. */
  async signOut(): Promise<void> {
    await firstValueFrom(this.api.signOut());
    this.tabs.tell(null);
    this.startOver();
  }

  /** The API refused a request for lack of a session; emits when there is one again. */
  waitForSignIn(): Observable<void> {
    this.lock();
    return this.back.pipe(take(1));
  }

  private lock() {
    if (this.state() === 'signed-in') {
      this.state.set('locked');
    }
  }

  private enter(email: string) {
    const before = this.email();
    if (before !== null && before !== email) {
      // The open page is someone else's: requests that were waiting never
      // go, or one person's resume would be saved in the other's account.
      this.startOver();
      return;
    }
    this.email.set(email);
    this.state.set('signed-in');
    this.back.next();
  }

  private startOver() {
    this.state.set('leaving');
    // Destroy the page now, not on the next frame: with it goes its "leave
    // without saving?" question, which could cancel the reload.
    this.app.tick();
    this.tabs.startOver();
  }
}
