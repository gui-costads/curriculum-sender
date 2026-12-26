import { Injectable } from '@angular/core';

/**
 * The browser around the app: its other tabs and the page itself. Apart so
 * tests need no real tabs or page loads.
 */
@Injectable({ providedIn: 'root' })
export class BrowserTabs {
  // Only pages of this same origin hear a BroadcastChannel.
  private readonly channel = new BroadcastChannel('curriculum-sender-session');

  listen(fn: (email: string | null) => void) {
    this.channel.onmessage = (event: MessageEvent<string | null>) => fn(event.data);
  }

  /** Who is signed in now, or null after signing out. */
  tell(email: string | null) {
    this.channel.postMessage(email);
  }

  /** Loads the app from scratch: nothing the page had in memory survives. */
  startOver() {
    window.location.replace('/vagas');
  }
}
