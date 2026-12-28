import { Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Session } from './session/session';
import { SignIn } from './session/sign-in/sign-in';
import { ProblemBox } from './shared/ui/problem-box';

/**
 * The shell: a header and the place (<router-outlet>) where the router shows
 * the page that matches the URL. It also decides whether there is a page at
 * all: without a session the outlet is not on the screen, so no page is
 * created and nothing is requested. Routes with `data: { open: true }` are
 * the exception.
 */
@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, SignIn, ProblemBox],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {
  private readonly session = inject(Session);
  private readonly router = inject(Router);

  protected readonly state = this.session.state;
  protected readonly email = this.session.email;
  protected readonly signOutFailed = signal(false);

  // null until the first address is resolved: before that, showing the
  // sign-in could be wrong.
  private readonly open = signal<boolean | null>(null);

  protected readonly pageExists = computed(
    () =>
      this.state() !== 'leaving' &&
      !this.session.pageIsSomeoneElses() &&
      (this.open() || this.state() === 'signed-in' || this.state() === 'locked'),
  );
  protected readonly asksToSignIn = computed(
    () =>
      this.open() === false &&
      this.state() !== 'leaving' &&
      // A step can start with a session open: a link used in someone's browser.
      (this.state() === 'signed-out' || this.state() === 'locked' || this.session.step() !== null),
  );

  constructor() {
    this.router.events.pipe(takeUntilDestroyed()).subscribe((event) => {
      if (event instanceof NavigationEnd) {
        const route = this.router.routerState.snapshot.root.firstChild;
        this.open.set(route?.data['open'] === true);
      }
    });
    this.check();
  }

  protected check() {
    void this.session.check();
  }

  protected async signOut(): Promise<void> {
    this.signOutFailed.set(false);
    // Leaving the page first lets it ask about unsaved changes; false means
    // the person chose to stay. (Already being there also gives false.)
    if (this.router.url !== '/vagas' && !(await this.router.navigateByUrl('/vagas'))) {
      return;
    }
    try {
      await this.session.signOut();
    } catch {
      this.signOutFailed.set(true);
    }
  }
}
