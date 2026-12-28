import { Component, input, output, signal } from '@angular/core';
import { FormField, form, required, submit } from '@angular/forms/signals';
import { newPasswordRules } from '../session/new-password-rules';
import { FieldErrors } from '../shared/field-errors';

/** The current password and the new one, twice. */
@Component({
  selector: 'app-change-password',
  imports: [FormField, FieldErrors],
  styleUrl: '../session/session-form.css',
  template: `
    <form novalidate (submit)="send($event)">
      <div class="field">
        <label for="current">Senha atual</label>
        <input
          id="current"
          type="password"
          autocomplete="current-password"
          [formField]="passwordForm.current"
        />
        <app-field-errors [field]="passwordForm.current" />
      </div>
      <div class="field">
        <label for="password">Senha nova</label>
        <input
          id="password"
          type="password"
          autocomplete="new-password"
          [formField]="passwordForm.password"
        />
        <app-field-errors [field]="passwordForm.password" />
      </div>
      <div class="field">
        <label for="repeated">Repita a senha nova</label>
        <input
          id="repeated"
          type="password"
          autocomplete="new-password"
          [formField]="passwordForm.repeated"
        />
        <app-field-errors [field]="passwordForm.repeated" />
      </div>
      <div class="row">
        <button type="submit" class="btn btn-primary" [disabled]="sending()">Trocar senha</button>
        <button type="button" class="btn-quiet" (click)="cancelled.emit()">Cancelar</button>
        @if (sending()) {
          <p role="status" class="working">Salvando a senha…</p>
        }
      </div>
    </form>
  `,
})
export class ChangePassword {
  readonly sending = input.required<boolean>();
  readonly changed = output<{ current: string; password: string }>();
  readonly cancelled = output<void>();

  private readonly model = signal({ current: '', password: '', repeated: '' });
  protected readonly passwordForm = form(this.model, (f) => {
    required(f.current, { message: 'Digite a senha atual.' });
    newPasswordRules(f);
  });

  protected async send(event: Event): Promise<void> {
    event.preventDefault();
    if (this.sending()) {
      return;
    }
    await submit(this.passwordForm, async () => {
      const { current, password } = this.model();
      this.changed.emit({ current, password });
      return undefined;
    });
  }
}
