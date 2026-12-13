import { Component, input } from '@angular/core';
import { FieldTree } from '@angular/forms/signals';

/** A field's validation messages, once the Owner has touched it (or tried to save). */
@Component({
  selector: 'app-field-errors',
  template: `
    @let state = field()();
    @if (state.touched() && state.invalid()) {
      <p class="field-error">
        @for (e of state.errors(); track $index) {
          {{ e.message }}
        }
      </p>
    }
  `,
  styles: `
    .field-error {
      color: var(--danger);
      font-size: 0.875rem;
      margin: 0;
    }
  `,
})
export class FieldErrors {
  readonly field = input.required<FieldTree<string>>();
}
