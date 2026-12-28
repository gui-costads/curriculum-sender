import { Component, afterNextRender, inject, signal } from '@angular/core';
import { FormField, form, required, submit, validate } from '@angular/forms/signals';
import { ActivatedRoute, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { ApiService } from '../../api/api.service';
import { FieldErrors } from '../../shared/field-errors';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';
import { Session } from '../session';
import { sessionErrorMessage } from '../session-errors';

/** Same limit as the API (account.CheckPassword), in characters, not bytes. */
const MIN_PASSWORD = 12;

type Link = 'invitation' | 'recovery';

/**
 * Where the links with a code lead: an invitation (/convite#CODE) creates an
 * account, a recovery link (/recuperar#CODE) changes its password. Both show
 * whose it is, take a password and sign in. The code comes after the "#",
 * which browsers never send to a server, and leaves the address at once, so
 * it stays out of the history, screenshots and shared links.
 */
@Component({
  selector: 'app-new-password',
  imports: [FormField, FieldErrors, PageHeader, ProblemBox],
  templateUrl: './new-password.html',
  styleUrl: '../session-form.css',
})
export class NewPassword {
  private readonly api = inject(ApiService);
  private readonly session = inject(Session);
  private readonly router = inject(Router);

  private readonly route = inject(ActivatedRoute).snapshot;
  private readonly token = this.route.fragment ?? '';
  protected readonly link: Link = this.route.data['link'];
  protected readonly email = signal<string | null>(null);

  private readonly model = signal({ password: '', repeated: '' });
  // Written twice: a typo here would lock the person out of the new account.
  protected readonly passwordForm = form(this.model, (f) => {
    required(f.password, { message: 'Escolha uma senha.' });
    validate(f.password, ({ value }) =>
      value() && [...value()].length < MIN_PASSWORD
        ? { kind: 'short', message: `A senha precisa ter pelo menos ${MIN_PASSWORD} caracteres.` }
        : undefined,
    );
    validate(f.repeated, ({ value, valueOf }) =>
      value() !== valueOf(f.password)
        ? { kind: 'different', message: 'As duas senhas não são iguais.' }
        : undefined,
    );
  });

  protected readonly sending = signal(false);
  protected readonly problem = signal<string | null>(null);

  constructor() {
    if (!this.token) {
      this.problem.set(
        'Falta o código do link. Abra o link completo que você recebeu, incluindo a parte depois do #.',
      );
      return;
    }
    // Through the router, which would otherwise keep the full address and
    // could put it back. Afterwards: this navigation is still finishing.
    afterNextRender(
      () => void this.router.navigateByUrl('/' + this.route.url.join('/'), { replaceUrl: true }),
    );
    const whose =
      this.link === 'recovery'
        ? this.api.getRecoveringEmail(this.token)
        : this.api.getInvitedEmail(this.token);
    whose.subscribe({
      next: (email) => this.email.set(email),
      error: (err: unknown) => this.problem.set(sessionErrorMessage(err)),
    });
  }

  protected async send(event: Event): Promise<void> {
    event.preventDefault();
    const email = this.email();
    if (this.sending() || email === null) {
      return;
    }
    this.problem.set(null);
    await submit(this.passwordForm, async () => {
      this.sending.set(true);
      try {
        const { password } = this.model();
        await firstValueFrom(
          this.link === 'recovery'
            ? this.api.resetPassword(this.token, password)
            : this.api.acceptInvitation(this.token, password),
        );
        // The password is stored from here on. The app itself asks for the
        // code next, or for the password again if this fails.
        await this.session.signIn(email, password).catch(() => undefined);
        await this.router.navigateByUrl('/vagas');
      } catch (err) {
        this.problem.set(sessionErrorMessage(err));
      } finally {
        this.sending.set(false);
      }
      return undefined;
    });
  }
}
